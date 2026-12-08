package create_record_api

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/actor_trace"
	"example.com/forge-bootstrap-fixture/generated/create_record"
	record "example.com/forge-bootstrap-fixture/generated/internal/postgres_record/create_record"
	core "example.com/forge-bootstrap-fixture/generated/mutation/core"
	"github.com/jackc/pgx/v5"
)

func searchValue[T any](value T) *T { return &value }

func TestGeneratedScalarSearchFilter(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := createFixtureStore(t, ctx)
	const first = "00000000000000000000000a"
	const second = "00000000000000000000000b"
	const empty = "00000000000000000000000c"
	const missing = "00000000000000000000000d"
	const explicitNull = "00000000000000000000000e"
	const text = "O'Reilly $1"
	table := store.Table(record.TableName)
	if _, err := store.Executor().Exec(ctx, "INSERT INTO "+table+`
		(id,label,"tenantId",guarded,"counter32")
		VALUES ($1,'first','tenant',$6,2),($2,'second','tenant',$7,2),
		       ($3,'empty','tenant','',0),($4,'missing','tenant',NULL,NULL),
		       ($5,'null','tenant',NULL,NULL)`, first, second, empty, missing, explicitNull, text, strings.ToLower(text)); err != nil {
		t.Fatal(err)
	}

	var nilMembers []string
	for _, tc := range []struct {
		name  string
		where create_record.WhereClause
		want  []string
	}{
		{"no filter", create_record.WhereClause{}, []string{first, second, empty, missing, explicitNull}},
		{"exact text", create_record.WhereClause{GuardedEq: searchValue(text)}, []string{first}},
		{"empty string", create_record.WhereClause{GuardedEq: searchValue("")}, []string{empty}},
		{"zero", create_record.WhereClause{Counter32Eq: searchValue(int32(0))}, []string{empty}},
		{"membership", create_record.WhereClause{GuardedIn: searchValue([]string{text, ""})}, []string{first, empty}},
		{"empty membership", create_record.WhereClause{GuardedIn: searchValue([]string{})}, nil},
		{"nil slice membership", create_record.WhereClause{GuardedIn: &nilMembers}, nil},
		{"canonical ID", create_record.WhereClause{IdEq: searchValue(strings.ToUpper(first))}, []string{first}},
		{"canonical ID membership", create_record.WhereClause{IdIn: searchValue([]string{strings.ToUpper(first), missing})}, []string{first, missing}},
		{"same field conjunction", create_record.WhereClause{GuardedEq: searchValue(text), GuardedIn: searchValue([]string{""})}, nil},
		{"conjunction", create_record.WhereClause{GuardedIn: searchValue([]string{text, ""}), Counter32Eq: searchValue(int32(0))}, []string{empty}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			filter, args, err := compilePostgresSearchFilter(tc.where, 1)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(filter, text) {
				t.Fatalf("literal leaked into SQL: %s", filter)
			}
			rows, err := store.Executor().Query(ctx, "SELECT id FROM "+table+" WHERE $1::pg_catalog.bool AND "+filter+" ORDER BY id", append([]any{true}, args...)...)
			if err != nil {
				t.Fatal(err)
			}
			got, err := pgx.CollectRows(rows, pgx.RowTo[string])
			if err != nil || !slices.Equal(got, tc.want) {
				t.Fatalf("matched %v, want %v, err=%v", got, tc.want, err)
			}
		})
	}
}

func TestGeneratedScalarSearchRejectsUnsupportedAndInvalidTerms(t *testing.T) {
	for _, tc := range []struct {
		name  string
		where create_record.WhereClause
		err   error
	}{
		{"unsupported alongside supported", create_record.WhereClause{LabelEq: searchValue("valid"), GuardedLike: searchValue("other")}, core.ErrUnsupported},
		{"unsupported alongside empty", create_record.WhereClause{GuardedIn: searchValue([]string{}), Created: &actor_trace.WhereClause{}}, core.ErrUnsupported},
		{"oversized membership", create_record.WhereClause{GuardedIn: searchValue(make([]string, core.MaxPredicateOperands+1))}, core.ErrInvalid},
		{"invalid alongside empty", create_record.WhereClause{GuardedIn: searchValue([]string{}), IdEq: searchValue("bad")}, core.ErrInvalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			filter, args, err := compilePostgresSearchFilter(tc.where, 0)
			if filter != "" || args != nil || !errors.Is(err, tc.err) {
				t.Fatalf("invalid filter returned %q, %v, %v", filter, args, err)
			}
		})
	}
}
