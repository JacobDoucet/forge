package bootstrap_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/enum_state"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_record/note"
	mutation "example.com/forge-bootstrap-fixture/generated/mutation/core"
	"example.com/forge-bootstrap-fixture/generated/persistence/postgres_schema"
	"github.com/jackc/pgx/v5"
)

// Untrusted descriptor metadata is deliberately incorrect. The compiler must
// use the generated column, type and capabilities for this logical identity.
func predicateField[T any](name string) mutation.Field[T] {
	return mutation.NewField[T](mutation.FieldSpec{Model: "Note", Name: name, Path: "ignored", Ordered: true})
}

func TestGeneratedPredicatesOnPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	dsn := fixtureDSN(t)
	admin := newPool(t, ctx, dsn, "")
	work := createStore(t, ctx, admin, dsn, "predicates")
	audit := createStore(t, ctx, admin, dsn, "predicate_audit")
	if err := postgres_schema.CreateStoreSchemas(ctx, postgres_schema.StoreBindings{"work": work, "audit": audit}); err != nil {
		t.Fatal(err)
	}

	const absent = "000000000000000000000001"
	const zero = "000000000000000000000002"
	const other = "abcdef000000000000000003"
	const label = "D'Angelo, 水"
	localTime := time.Date(2026, 6, 15, 12, 0, 0, 123456789, time.FixedZone("local", 3600))
	if _, err := work.Pool.Exec(ctx, `INSERT INTO "notes" ("id", "label", "counter", "rank", "enabled", "details", "observedAt", "state")
        VALUES ($1, 'absent', NULL, NULL, NULL, NULL, NULL, NULL),
               ($2, 'zero', 0, 0, false, '', $4, $5),
               ($3, $6, 7, 2, true, 'x', NULL, NULL)`,
		absent, zero, other, localTime.UTC().Truncate(time.Millisecond), enum_state.Draft, label); err != nil {
		t.Fatal(err)
	}

	counter := predicateField[int]("counter")
	id := predicateField[string]("id")
	for _, tc := range []struct {
		name      string
		predicate mutation.Predicate
		want      []string
	}{
		{"zero", counter.Eq(0), []string{zero}},
		{"negative equality", counter.Ne(0), []string{absent, other}},
		{"not", mutation.Not(counter.Eq(0)), []string{absent, other}},
		{"present", counter.Exists(), []string{zero, other}},
		{"missing", counter.IsMissing(), []string{absent}},
		{"greater", counter.Gt(0), []string{other}},
		{"greater or equal", counter.Gte(0), []string{zero, other}},
		{"less", counter.Lt(7), []string{zero}},
		{"less or equal", counter.Lte(7), []string{zero, other}},
		{"membership", counter.In(0, 7), []string{zero, other}},
		{"negative membership", counter.NotIn(0, 7), []string{absent}},
		{"canonical ID", id.Eq(strings.ToUpper(other)), []string{other}},
		{"table casing and time normalization", predicateField[time.Time]("observedAt").Gte(localTime), []string{zero}},
		{"bool false", predicateField[bool]("enabled").Eq(false), []string{zero}},
		{"nullable empty text", predicateField[string]("details").Eq(""), []string{zero}},
		{"bound text", predicateField[string]("label").Eq(label), []string{other}},
		{"numeric rank", predicateField[int32]("rank").In(2, 4), []string{other}},
		{"typed enum", predicateField[enum_state.Value]("state").Eq(enum_state.Draft), []string{zero}},
		{"nested Boolean groups", mutation.And(mutation.Or(counter.IsMissing(), counter.Gte(7)), mutation.Not(id.Eq(other))), []string{absent}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			where, args, err := note.CompilePredicate(tc.predicate, 1)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(where, label) {
				t.Fatalf("operand entered the generated SQL: %s", where)
			}
			query := `SELECT "id" FROM "notes" WHERE "id" <> $1 AND ` + where + ` ORDER BY "id"`
			for _, mode := range []pgx.QueryExecMode{pgx.QueryExecModeCacheStatement, pgx.QueryExecModeSimpleProtocol, pgx.QueryExecModeExec} {
				params := append([]any{mode, "ffffffffffffffffffffffff"}, args...)
				rows, err := work.Pool.Query(ctx, query, params...)
				if err != nil {
					t.Fatalf("%s: %s args=%#v: %v", mode, where, args, err)
				}
				got, err := pgx.CollectRows(rows, pgx.RowTo[string])
				if err != nil || !slices.Equal(got, tc.want) {
					t.Fatalf("%s: %s produced %v, want %v, err=%v", mode, where, got, tc.want, err)
				}
			}
		})
	}
}

func TestGeneratedPredicateRejection(t *testing.T) {
	counter := predicateField[int]("counter")
	deep := counter.Eq(0)
	for range 17 {
		deep = mutation.Not(deep)
	}
	withExcessNodes := make([]mutation.Predicate, 512)
	for i := range withExcessNodes {
		withExcessNodes[i] = counter.Exists()
	}
	for _, tc := range []struct {
		name      string
		predicate mutation.Predicate
		offset    int
	}{
		{"foreign model", mutation.NewField[int](mutation.FieldSpec{Model: "Event", Name: "counter"}).Eq(0), 0},
		{"forged scalar type", predicateField[int64]("counter").Eq(0), 0},
		{"invalid text", predicateField[string]("label").Eq("\x00"), 0},
		{"invalid timestamp", predicateField[time.Time]("observedAt").Eq(time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)), 0},
		{"invalid enum", predicateField[enum_state.Value]("state").Eq("missing"), 0},
		{"invalid ID", predicateField[string]("id").Eq("bad"), 0},
		{"unordered bool", predicateField[bool]("enabled").Gt(false), 0},
		{"unordered ID", predicateField[string]("id").Lt("000000000000000000000001"), 0},
		{"unordered text", predicateField[string]("label").Gt("A"), 0},
		{"explicit null", counter.IsNull(), 0},
		{"collection", predicateField[string]("tags").Exists(), 0},
		{"nested path", predicateField[int64]("profile.count").Eq(0), 0},
		{"JSON object", predicateField[string]("profile").Exists(), 0},
		{"unknown operator", predicateField[int]("counter").IsEmptyObject(), 0},
		{"empty membership", counter.In(), 0},
		{"excessive membership", counter.In(make([]int, 257)...), 0},
		{"empty group", mutation.And(), 0},
		{"empty child after valid member", mutation.Or(counter.Eq(0), mutation.Predicate{}), 0},
		{"depth limit", deep, 0},
		{"node limit", mutation.Or(withExcessNodes...), 0},
		{"negative offset", counter.Eq(0), -1},
		{"offset beyond cap", counter.Exists(), 65536},
		{"remaining capacity exceeded", mutation.And(counter.Eq(0), counter.Eq(1)), 65534},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sql, args, err := note.CompilePredicate(tc.predicate, tc.offset)
			if sql != "" || args != nil || !errors.Is(err, mutation.ErrInvalid) {
				t.Fatalf("invalid predicate returned SQL %q, args %v and error %v", sql, args, err)
			}
		})
	}
	if sql, args, err := note.CompilePredicate(counter.Eq(7), 65534); err != nil || sql != `COALESCE("counter" OPERATOR(pg_catalog.=) $65535::pg_catalog.int8, FALSE)` || len(args) != 1 || args[0] != int64(7) {
		t.Fatalf("max offset produced SQL %q, args %#v and error %v", sql, args, err)
	}
}
