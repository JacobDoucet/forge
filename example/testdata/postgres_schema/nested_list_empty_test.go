package nested_collection_record_api

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/collection_branch"
	"example.com/forge-bootstrap-fixture/generated/collection_members"
	"example.com/forge-bootstrap-fixture/generated/document"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_read"
	record "example.com/forge-bootstrap-fixture/generated/internal/postgres_record/nested_collection_record"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_search_fixture"
	core "example.com/forge-bootstrap-fixture/generated/mutation/core"
	"example.com/forge-bootstrap-fixture/generated/nested_collection_record"
	"example.com/forge-bootstrap-fixture/generated/permissions"
	"github.com/jackc/pgx/v5"
)

func nestedListValue[T any](value T) *T { return &value }

func TestGeneratedNestedListEmptiness(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := postgres_search_fixture.Stores(t, ctx, "nested_list_empty")[record.StoreName]
	super := permissions.NewSuperActor()
	worker := &postgres_search_fixture.Worker{}
	const missingRoot = "000000000000000000000001"
	const missingParent = "000000000000000000000002"
	const nullParent = "000000000000000000000003"
	const missingList = "000000000000000000000004"
	const nullList = "000000000000000000000005"
	const emptyList = "000000000000000000000006"
	const populated = "000000000000000000000007"
	const malformedParent = "000000000000000000000008"
	const malformedList = "000000000000000000000009"
	table := store.Table(record.TableName)
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+table+` (id,body) VALUES
        ($1,NULL),
        ($2,'{"states":[]}'),
        ($3,'{"states":[],"deep":null}'),
        ($4,'{"states":[],"deep":{}}'),
        ($5,'{"states":[],"deep":{"labels":null},"profiles":null}'),
        ($6,'{"states":[],"deep":{"labels":[]},"profiles":[]}'),
        ($7,'{"states":["ready"],"deep":{"labels":["",""]},"profiles":[{"count":0},{"count":0}]}'),
        ($8,'{"states":[],"deep":[{"labels":[]}],"profiles":{}}'),
        ($9,'{"states":[],"deep":{"labels":"invalid"},"profiles":"invalid"}')`,
		missingRoot, missingParent, nullParent, missingList, nullList, emptyList, populated, malformedParent, malformedList)
	if err != nil {
		t.Fatal(err)
	}

	deep := func(empty bool) *collection_members.WhereClause {
		return &collection_members.WhereClause{Deep: &collection_branch.WhereClause{LabelsEmpty: nestedListValue(empty)}}
	}
	profiles := func(empty bool) *collection_members.WhereClause {
		return &collection_members.WhereClause{ProfilesEmpty: nestedListValue(empty)}
	}
	emptyRows := []string{missingRoot, missingParent, nullParent, missingList, nullList, emptyList}
	for _, tc := range []struct {
		name  string
		body  *collection_members.WhereClause
		actor permissions.Actor
		path  []string
		want  []string
	}{
		{"deep scalar empty", deep(true), worker, []string{"deep", "labels"}, emptyRows},
		{"deep scalar nonempty", deep(false), worker, []string{"deep", "labels"}, []string{populated}},
		{"document empty", profiles(true), super, []string{"profiles"}, emptyRows},
		{"document nonempty", profiles(false), super, []string{"profiles"}, []string{populated}},
		{"required scalar list", &collection_members.WhereClause{StatesEmpty: nestedListValue(false)}, worker, []string{"states"}, []string{populated}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			where := nested_collection_record.WhereClause{Body: tc.body}
			filter, args, err := preparePostgresSearchFilter(ctx, store, tc.actor, where, 1)
			if err != nil || len(args) != 2 || !strings.Contains(filter, "$2::pg_catalog.text[]") ||
				!strings.Contains(filter, "$3::pg_catalog.text[]") || strings.Contains(filter, tc.path[len(tc.path)-1]) {
				t.Fatalf("unexpected filter %q, %v, %v", filter, args, err)
			}
			for _, arg := range args {
				if path, ok := arg.([]string); !ok || !slices.Equal(path, tc.path) {
					t.Fatalf("wrong bound path: %v", arg)
				}
			}
			rows, err := store.Executor().Query(ctx, "SELECT id FROM "+table+" WHERE $1::pg_catalog.bool AND "+filter+" ORDER BY id", append([]any{true}, args...)...)
			if err != nil {
				t.Fatal(err)
			}
			got, err := pgx.CollectRows(rows, pgx.RowTo[string])
			if err != nil || !slices.Equal(got, tc.want) {
				t.Fatalf("matched %v, want %v, err=%v", got, tc.want, err)
			}
			predicate, err := postgresSearchPredicate(where)
			if err != nil {
				t.Fatal(err)
			}
			page, selected, total, err := record.ReadSearchPage(ctx, store, tc.actor, predicate, nil, nil, postgres_read.PageBounds{Limit: 2})
			if err != nil || total != int64(len(got)) || len(page) != min(len(got), 2) || len(selected) != 0 {
				t.Fatalf("page and filter disagreed: %+v, %v, %d, %v", page, selected, total, err)
			}
		})
	}

	filter, args, err := preparePostgresSearchFilter(ctx, store, worker, nested_collection_record.WhereClause{Body: deep(true)}, 65534)
	if filter != "" || args != nil || !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("list filter exceeded parameter budget: %q, %v, %v", filter, args, err)
	}

	for _, tc := range []struct {
		name  string
		body  *collection_members.WhereClause
		actor permissions.Actor
		want  error
	}{
		{"protected descendants", profiles(true), worker, core.ErrUnauthorized},
		{"protected descendants nonempty", profiles(false), worker, core.ErrUnauthorized},
		{"protected ancestor", &collection_members.WhereClause{PrivateBranch: &collection_branch.WhereClause{LabelsEmpty: nestedListValue(true)}}, worker, core.ErrUnauthorized},
		{"document traversal", &collection_members.WhereClause{Profiles: &document.WhereClause{CountEq: nestedListValue(int64(0))}}, super, core.ErrUnsupported},
		{"scalar element filter", &collection_members.WhereClause{LabelsEq: nestedListValue("value")}, super, core.ErrUnsupported},
		{"map presence", &collection_members.WhereClause{NumbersExists: nestedListValue(true)}, super, core.ErrUnsupported},
	} {
		t.Run(tc.name, func(t *testing.T) {
			filter, args, err := preparePostgresSearchFilter(ctx, store, tc.actor, nested_collection_record.WhereClause{Body: tc.body}, 0)
			if filter != "" || args != nil || !errors.Is(err, tc.want) {
				t.Fatalf("unsupported filter returned %q, %v, %v, want %v", filter, args, err, tc.want)
			}
		})
	}
	for _, field := range []string{"body.profiles", "body.profiles.count", "body.documents", "body.deep.values.key"} {
		rows, selected, total, err := record.ReadSearchPage(ctx, store, super, nil, []string{field}, nil, postgres_read.PageBounds{Limit: 2})
		if rows != nil || selected != nil || total != 0 || !errors.Is(err, core.ErrInvalid) {
			t.Fatalf("filter metadata granted projection of %s: %+v, %v, %d, %v", field, rows, selected, total, err)
		}
	}
}
