package nested_collection_record_api

import (
	"context"
	"errors"
	"reflect"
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

func TestGeneratedNestedScalarMapPresence(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := postgres_search_fixture.Stores(t, ctx, "nested_map_presence")[record.StoreName]
	actor := &postgres_search_fixture.Worker{}
	const absent = "000000000000000000000001"
	const omittedParent = "000000000000000000000002"
	const nullParent = "000000000000000000000003"
	const omittedLeaf = "000000000000000000000004"
	const explicitNull = "000000000000000000000005"
	const empty = "000000000000000000000006"
	const populated = "000000000000000000000007"
	const malformedLeaf = "000000000000000000000008"
	const malformedParent = "000000000000000000000009"
	table := store.Table(record.TableName)
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+table+` (id,body) VALUES
        ($1,NULL),($2,'{}'),($3,'{"deep":null}'),($4,'{"deep":{}}'),
        ($5,'{"deep":{"values":null},"numbers":null}'),
        ($6,'{"deep":{"values":{}},"numbers":{}}'),
        ($7,'{"deep":{"values":{"literal.key":null}},"numbers":{"exact":9007199254740993}}'),
        ($8,'{"deep":{"values":false}}'),($9,'{"deep":[{"values":{}}]}')`,
		absent, omittedParent, nullParent, omittedLeaf, explicitNull, empty, populated, malformedLeaf, malformedParent)
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		body collection_members.WhereClause
		path []string
		want []string
	}{
		{"deep present", collection_members.WhereClause{Deep: &collection_branch.WhereClause{ValuesExists: nestedListValue(true)}}, []string{"deep", "values"}, []string{explicitNull, empty, populated, malformedLeaf}},
		{"deep missing", collection_members.WhereClause{Deep: &collection_branch.WhereClause{ValuesExists: nestedListValue(false)}}, []string{"deep", "values"}, []string{absent, omittedParent, nullParent, omittedLeaf, malformedParent}},
		{"direct present", collection_members.WhereClause{NumbersExists: nestedListValue(true)}, []string{"numbers"}, []string{explicitNull, empty, populated}},
		{"direct missing", collection_members.WhereClause{NumbersExists: nestedListValue(false)}, []string{"numbers"}, []string{absent, omittedParent, nullParent, omittedLeaf, malformedLeaf, malformedParent}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			where := nested_collection_record.WhereClause{Body: &tc.body}
			filter, args, err := preparePostgresSearchFilter(ctx, store, actor, where, 1)
			if err != nil || !reflect.DeepEqual(args, []any{tc.path}) || !strings.Contains(filter, "$2::pg_catalog.text[]") ||
				strings.Contains(filter, tc.path[len(tc.path)-1]) || strings.Contains(filter, "literal.key") {
				t.Fatalf("unexpected map presence filter: %q, %v, %v", filter, args, err)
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
			page, selected, total, err := record.ReadSearchPage(ctx, store, actor, predicate, nil, nil, postgres_read.PageBounds{Limit: 2})
			if err != nil || total != int64(len(tc.want)) || len(page) != 2 || len(selected) != 0 {
				t.Fatalf("unexpected map presence page: %+v, %v, %d, %v", page, selected, total, err)
			}
		})
	}

	for _, present := range []bool{true, false} {
		for _, body := range []collection_members.WhereClause{
			{PrivateBranch: &collection_branch.WhereClause{ValuesExists: nestedListValue(present)}},
			{SecretValuesExists: nestedListValue(present)},
		} {
			filter, args, err := preparePostgresSearchFilter(ctx, store, actor, nested_collection_record.WhereClause{Body: &body}, 0)
			if filter != "" || args != nil || !errors.Is(err, core.ErrUnauthorized) {
				t.Fatalf("protected map presence reached SQL: %q, %v, %v", filter, args, err)
			}
		}
	}

	for _, body := range []collection_members.WhereClause{
		{Deep: &collection_branch.WhereClause{ValuesEq: nestedListValue("match")}},
		{Documents: &document.WhereClause{CountEq: nestedListValue(int64(0))}},
	} {
		filter, args, err := preparePostgresSearchFilter(ctx, store, permissions.NewSuperActor(), nested_collection_record.WhereClause{Body: &body}, 0)
		if filter != "" || args != nil || !errors.Is(err, core.ErrUnsupported) {
			t.Fatalf("unsupported map filter reached SQL: %q, %v, %v", filter, args, err)
		}
	}
}
