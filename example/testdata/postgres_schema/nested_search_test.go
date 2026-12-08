package bootstrap_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/internal/postgres_read"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_record/nested_collection_record"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_record/nested_record"
	core "example.com/forge-bootstrap-fixture/generated/mutation/core"
	"example.com/forge-bootstrap-fixture/generated/permissions"
)

func TestGeneratedJSONBTextSearch(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	work, _, stores := patchFixture(t, ctx, "jsonb_text_search")
	store := stores["work"]

	for i, body := range []any{
		nil,
		`{"empty":{},"attached":{"document":{"count":0}}}`,
		`{"empty":{},"attached":{"document":{"count":0,"nullableText":null}}}`,
		`{"empty":{},"attached":{"document":{"count":0,"nullableText":""}}}`,
		`{"empty":{},"attached":{"document":{"count":0,"nullableText":"O'Reilly $4","privateText":"secret"}},"omitted":{"count":0,"nullableText":"secret"}}`,
		`{"empty":{},"attached":{"document":{"count":0,"nullableText":42}}}`,
		`{"empty":{},"attached":[{"document":{"count":0,"nullableText":"O'Reilly $4"}}]}`,
		`{"empty":{},"attached":{"document":{"count":0,"nullableText":"o'reilly $4"}}}`,
	} {
		if _, err := work.Pool.Exec(ctx, "INSERT INTO "+store.Table(nested_record.TableName)+
			" (id,body) VALUES ($1,$2::pg_catalog.jsonb)", fmt.Sprintf("%024x", i+1), body); err != nil {
			t.Fatal(err)
		}
	}

	const literal = "O'Reilly $4"
	const fieldName = "body.attached.document.nullableText"
	field := func(name string) core.Field[string] {
		return core.NewField[string](core.FieldSpec{Model: "NestedRecord", Name: name})
	}
	actor := &patchActor{actorType: permissions.ActorTypeWorker}
	privileged := permissions.NewSuperActor()
	for _, tc := range []struct {
		name      string
		who       permissions.Actor
		predicate core.Predicate
		want      []string
	}{
		{"binary text equality", actor, field(fieldName).Eq(literal), []string{"000000000000000000000005"}},
		{"empty text", actor, field(fieldName).Eq(""), []string{"000000000000000000000004"}},
		{"membership", actor, field(fieldName).In("", literal), []string{"000000000000000000000004", "000000000000000000000005"}},
		{"numeric JSON does not match a string", actor, field(fieldName).Eq("42"), nil},
		{"JSON null does not match a string", actor, field(fieldName).Eq("null"), nil},
		{"privileged leaf read", privileged, field("body.attached.document.privateText").Eq("secret"), []string{"000000000000000000000005"}},
		{"privileged inherited read", privileged, field("body.omitted.nullableText").Eq("secret"), []string{"000000000000000000000005"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows, fields, total, err := nested_record.ReadSearchPage(ctx, store, tc.who, &tc.predicate, nil, nil, postgres_read.PageBounds{Limit: 10})
			if err != nil || fields != nil || total != int64(len(tc.want)) {
				t.Fatalf("nested search projection=%v total=%d err=%v", fields, total, err)
			}
			got := make([]string, 0, len(rows))
			for _, row := range rows {
				if row.Body != nil {
					t.Fatal("filter returned an unselected document")
				}
				got = append(got, row.Id)
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("matched %v, want %v", got, tc.want)
			}
		})
	}

	predicate := field(fieldName).Eq(literal)
	sql, args, err := nested_record.AuthorizeSearchFilter(ctx, store, actor, &predicate, 1)
	if err != nil || strings.Contains(sql, literal) || strings.Contains(sql, "nullableText") ||
		!strings.Contains(sql, "$2::pg_catalog.text[]") || !strings.Contains(sql, "$3::pg_catalog.text") || len(args) != 2 {
		t.Fatalf("nested predicate failed to bind its path and operand: %q, %v, %v", sql, args, err)
	}
	path, ok := args[0].([]string)
	if !ok || !slices.Equal(path, []string{"attached", "document", "nullableText"}) || args[1] != literal {
		t.Fatalf("unexpected bound arguments %v", args)
	}

	// The returned arguments must not give callers a handle on the generated
	// path used to authorize future filters.
	path[2] = "privateText"
	rows, _, total, err := nested_record.ReadSearchPage(ctx, store, actor, &predicate, nil, nil, postgres_read.PageBounds{Limit: 10})
	if err != nil || total != 1 || len(rows) != 1 || rows[0].Id != "000000000000000000000005" {
		t.Fatalf("mutating bound arguments changed the generated path: %+v, %d, %v", rows, total, err)
	}

	for _, tc := range []struct {
		name      string
		predicate core.Predicate
		want      error
	}{
		{"hidden leaf", field("body.attached.document.privateText").Eq("secret"), core.ErrUnauthorized},
		{"hidden ancestor", field("body.omitted.nullableText").Eq("secret"), core.ErrUnauthorized},
		{"unknown path", field("body.attached.document.absent").Eq("probe"), core.ErrInvalid},
		{"unknown reference path", field("body.attached.owner.name").Eq("probe"), core.ErrInvalid},
		{"whole object field", field("body.empty").Exists(), core.ErrUnsupported},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sql, args, err := nested_record.AuthorizeSearchFilter(ctx, store, actor, &tc.predicate, 0)
			if sql != "" || args != nil || !errors.Is(err, tc.want) {
				t.Fatalf("invalid nested filter returned %q, %v, %v", sql, args, err)
			}
		})
	}
	for _, guard := range []core.Predicate{field(fieldName).Ne(literal), field(fieldName).NotIn(literal), field(fieldName).Lte(literal)} {
		sql, args, err := nested_record.CompilePredicate(guard, 0)
		if sql != "" || args != nil || !errors.Is(err, core.ErrInvalid) {
			t.Fatalf("nested search widened typed mutation predicates: %q, %v, %v", sql, args, err)
		}
	}

	collection := core.NewField[string](core.FieldSpec{Model: "NestedCollectionRecord", Name: "body.profiles.emptyText"}).Eq(literal)
	sql, args, err = nested_collection_record.AuthorizeSearchFilter(ctx, store, privileged, &collection, 0)
	if sql != "" || args != nil || !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("nested filter traversed a collection: %q, %v, %v", sql, args, err)
	}
	sql, args, err = nested_record.AuthorizeSearchFilter(ctx, store, actor, &predicate, 65534)
	if sql != "" || args != nil || !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("nested path exceeded the binding budget: %q, %v, %v", sql, args, err)
	}

	for _, tc := range []struct {
		selection []string
		sort      []postgres_read.SortTerm
	}{
		{selection: []string{"body.attached.document.unknown"}},
		{sort: []postgres_read.SortTerm{{Field: fieldName}}},
	} {
		rows, fields, total, err := nested_record.ReadSearchPage(ctx, store, actor, &predicate, tc.selection, tc.sort, postgres_read.PageBounds{Limit: 10})
		if rows != nil || fields != nil || total != 0 || !errors.Is(err, core.ErrInvalid) {
			t.Fatalf("predicate metadata widened projection or sort: %+v, %v, %d, %v", rows, fields, total, err)
		}
	}
}
