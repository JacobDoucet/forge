package api_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/api"
	"example.com/forge-bootstrap-fixture/generated/coded_error"
	"example.com/forge-bootstrap-fixture/generated/directory_record"
	"example.com/forge-bootstrap-fixture/generated/directory_record_api"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_search_fixture"
	"example.com/forge-bootstrap-fixture/generated/permissions"
	"example.com/forge-bootstrap-fixture/generated/persistence/postgres_schema"
	"example.com/forge-bootstrap-fixture/generated/work_record"
	"example.com/forge-bootstrap-fixture/generated/work_record_api"
	"github.com/jackc/pgx/v5"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestMixedSharedSearch(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	stores := postgres_search_fixture.Bindings(t, ctx, "shared_search", trace)
	directory := fixtureMongo(t, ctx)
	if err := postgres_schema.CreateStoreSchemas(ctx, stores); err != nil {
		t.Fatal(err)
	}
	root, err := api.NewMixedStoreBackedClient(ctx, api.StoreBindings{
		"work":      api.BindPostgresStore(stores["work"]),
		"audit":     api.BindPostgresStore(stores["audit"]),
		"directory": api.BindMongoStore(directory),
	}, api.PostgresClientOptions{})
	if err != nil {
		t.Fatal(err)
	}

	const literal = "c O'Reilly $1"
	const protected = "fixture protected field"
	empty, nonempty := "", "seven"
	type row struct {
		id, label, note, secret, tenant string
	}
	first := row{id: mixedReadFirstID, label: "a"}
	second := row{id: mixedReadSecondID, label: "b", note: nonempty}
	absent := row{id: mixedReadForeignID, label: literal}
	foreign := row{id: mixedReadArrayID, label: "d"}
	work := stores["work"]
	table := pgx.Identifier{work.Schema, "records"}.Sanitize()
	for _, sample := range []struct {
		data   row
		tenant string
		note   *string
	}{
		{data: second, tenant: "alpha", note: &nonempty},
		{data: foreign, tenant: "beta", note: &empty},
		{data: absent, tenant: "alpha"},
		{data: first, tenant: "alpha", note: &empty},
	} {
		if _, err := work.Pool.Exec(ctx, "INSERT INTO "+table+` (id,label,"tenantId",secret,note) VALUES ($1,$2,$3,$4,$5)`,
			sample.data.id, sample.data.label, sample.tenant, protected, sample.note); err != nil {
			t.Fatal(err)
		}
		id, err := primitive.ObjectIDFromHex(sample.data.id)
		if err != nil {
			t.Fatal(err)
		}
		document := bson.M{"_id": id, "label": sample.data.label, "tenantId": sample.tenant, "secret": protected}
		if sample.note != nil {
			document["note"] = *sample.note
		}
		if _, err := directory.Collection("records").InsertOne(ctx, document); err != nil {
			t.Fatal(err)
		}
	}

	type filter struct {
		labelEq                 *string
		labelIn                 *[]string
		noteEq, noteGte, noteLt *string
		noteNin                 *[]string
	}
	type searchCase struct {
		name               string
		query              filter
		limit, skip, total int
		want               []row
		labelSort          int8
		secretSort, idOnly bool
	}
	type result struct {
		rows        []row
		total, skip int
		visible     bool
	}
	backends := []struct {
		name   string
		search func(searchCase, permissions.Actor, bool) (result, error)
	}{
		{"PostgreSQL", func(tc searchCase, actor permissions.Actor, showSecret bool) (result, error) {
			query := work_record.WhereClause{
				LabelEq: tc.query.labelEq, LabelIn: tc.query.labelIn, NoteEq: tc.query.noteEq,
				NoteGte: tc.query.noteGte, NoteLt: tc.query.noteLt, NoteNin: tc.query.noteNin,
			}
			projection := work_record_api.NewProjection(false)
			projection.Id = true
			if !tc.idOnly {
				projection.Label, projection.Note, projection.Secret = true, true, true
			}
			sort := work_record.SortParams{Label: tc.labelSort}
			if tc.secretSort {
				sort.Secret = 1
			} else if sort.Label == 0 {
				sort.Label = 1
			}
			page, visible, err := root.WorkRecord().Search(ctx, actor, query, work_record_api.QueryOptions{
				Projection: &projection, Sort: sort, Limit: tc.limit, Skip: tc.skip,
			})
			projection.Secret = !tc.idOnly && showSecret
			result := result{total: page.Total, skip: page.Skip, visible: visible == projection}
			for _, record := range page.Data {
				result.rows = append(result.rows, row{id: record.Id, label: record.Label, note: record.Note, secret: record.Secret, tenant: record.TenantId})
			}
			return result, err
		}},
		{"MongoDB", func(tc searchCase, actor permissions.Actor, showSecret bool) (result, error) {
			query := directory_record.WhereClause{
				LabelEq: tc.query.labelEq, LabelIn: tc.query.labelIn, NoteEq: tc.query.noteEq,
				NoteGte: tc.query.noteGte, NoteLt: tc.query.noteLt, NoteNin: tc.query.noteNin,
			}
			projection := directory_record_api.NewProjection(false)
			projection.Id = true
			if !tc.idOnly {
				projection.Label, projection.Note, projection.Secret = true, true, true
			}
			sort := directory_record.SortParams{Label: tc.labelSort}
			if tc.secretSort {
				sort.Secret = 1
			} else if sort.Label == 0 {
				sort.Label = 1
			}
			page, visible, err := root.DirectoryRecord().Search(ctx, actor, query, directory_record_api.QueryOptions{
				Projection: &projection, Sort: sort, Limit: tc.limit, Skip: tc.skip,
			})
			projection.Secret = !tc.idOnly && showSecret
			result := result{total: page.Total, skip: page.Skip, visible: visible == projection}
			for _, record := range page.Data {
				result.rows = append(result.rows, row{id: record.Id, label: record.Label, note: record.Note, secret: record.Secret, tenant: record.TenantId})
			}
			return result, err
		}},
	}
	exact := literal
	labels := []string{foreign.label, second.label, first.label}
	excludeEmpty := []string{empty}
	scenarios := []searchCase{
		{name: "literal equality", query: filter{labelEq: &exact}, total: 1, want: []row{absent}},
		{name: "empty text equality excludes absence", query: filter{noteEq: &empty}, total: 1, want: []row{first}},
		{name: "same field bounds", query: filter{noteGte: &empty, noteLt: &nonempty}, total: 1, want: []row{first}},
		{name: "membership is tenant scoped", query: filter{labelIn: &labels}, total: 2, want: []row{first, second}},
		{name: "negative membership includes absence", query: filter{noteNin: &excludeEmpty}, total: 2, want: []row{second, absent}},
		{name: "page sorted before offset", limit: 1, skip: 1, total: 3, want: []row{second}},
		{name: "filtered total before offset", query: filter{labelIn: &labels}, limit: 1, skip: 1, total: 2, want: []row{second}},
		{name: "empty page retains exact total", limit: 1, skip: 3, total: 3},
		{name: "ascending by omitted label", idOnly: true, limit: 1, total: 3, want: []row{{id: first.id}}},
		{name: "descending by omitted label", idOnly: true, labelSort: -1, limit: 1, total: 3, want: []row{{id: absent.id}}},
		{name: "offset by omitted label", idOnly: true, labelSort: -1, limit: 1, skip: 2, total: 3, want: []row{{id: first.id}}},
	}
	for _, backend := range backends {
		t.Run(backend.name, func(t *testing.T) {
			authorizedSecret := absent
			authorizedSecret.secret = protected
			tc := searchCase{query: filter{labelEq: &exact}, total: 1, want: []row{authorizedSecret}}
			got, err := backend.search(tc, permissions.NewSuperActor(), true)
			if err != nil || !got.visible || got.total != tc.total || !slices.Equal(got.rows, tc.want) {
				t.Fatalf("positive projection control returned %+v, %v", got, err)
			}
			t.Run("omitted protected sort key", func(t *testing.T) {
				tc := searchCase{query: filter{labelEq: &exact}, secretSort: true, idOnly: true}
				if _, err := backend.search(tc, &tenantActor{}, false); coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized {
					t.Fatalf("protected sort returned %v, want unauthorized", err)
				}
				got, err := backend.search(tc, permissions.NewSuperActor(), true)
				if err != nil || !got.visible || got.total != 1 || !slices.Equal(got.rows, []row{{id: absent.id}}) {
					t.Fatalf("authorized protected sort returned %+v, %v", got, err)
				}
			})
			for _, tc := range scenarios {
				t.Run(tc.name, func(t *testing.T) {
					got, err := backend.search(tc, &tenantActor{}, false)
					if err != nil || !got.visible || got.total != tc.total || got.skip != tc.skip || !slices.Equal(got.rows, tc.want) {
						t.Fatalf("Search returned %+v, %v, want rows %+v, total %d, skip %d", got, err, tc.want, tc.total, tc.skip)
					}
					if backend.name == "PostgreSQL" && tc.query.labelEq != nil &&
						(strings.Contains(trace.Statement, exact) || !slices.Contains(trace.Arguments, any(exact))) {
						t.Fatal("PostgreSQL Search did not bind the literal independently from its SQL")
					}
				})
			}
		})
	}
}
