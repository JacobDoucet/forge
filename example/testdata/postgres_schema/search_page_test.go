package create_record_api

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/create_record"
	"example.com/forge-bootstrap-fixture/generated/enum_role"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_read"
	record "example.com/forge-bootstrap-fixture/generated/internal/postgres_record/create_record"
	core "example.com/forge-bootstrap-fixture/generated/mutation/core"
)

func TestGeneratedPostgresSearchPage(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	probe := &scalarReadProbe{}
	store := createFixtureStore(t, ctx, probe)
	actor := &fixtureActor{role: enum_role.TenantUser, tenant: "alpha"}

	const hidden = "000000000000000000000001"
	const first = "000000000000000000000002"
	const second = "000000000000000000000003"
	const third = "000000000000000000000004"
	const unknown = "000000000000000000000005"
	table := store.Table(record.TableName)
	if _, err := store.Executor().Exec(ctx, "INSERT INTO "+table+`
        (id,label,"tenantId","counter32","writeOnly",created)
        VALUES ($4,'third','alpha',23,'sensitive',NULL),
               ($3,'second','alpha',NULL,'sensitive',NULL),
               ($2,'first','alpha',0,'sensitive','{"actorId":"worker:fixture","actorType":"Worker","actorName":"Hidden Actor Name","at":"2026-12-08T00:00:00Z"}'),
               ($1,'hidden','beta',8,'sensitive',NULL)`, hidden, first, second, third); err != nil {
		t.Fatal(err)
	}

	selection := NewProjection(false)
	selection.Label = true
	selection.Counter32 = true
	selection.WriteOnly = true
	selection.Created = true
	selection.CreatedFields.ActorId = true
	where := create_record.WhereClause{IdIn: searchValue([]string{third, second, first, hidden})}
	result, visible, err := readPostgresSearchPage(ctx, store, actor, where, selection, create_record.SortParams{}, 2)
	if err != nil || len(result) != 2 {
		t.Fatalf("bounded search returned %+v, %v", result, err)
	}
	if result[0].Id != first || result[1].Id != second || result[0].Label != "first" || result[1].Label != "second" ||
		result[0].Counter32 != 0 || result[0].WriteOnly != "" || result[0].Created.ActorId != actor.GetActorId() ||
		result[0].Created.ActorName != "" || result[0].Created.ActorType != "" || !result[0].Created.At.IsZero() ||
		result[1].Created.ActorId != "" || !visible.Label || !visible.Counter32 || visible.WriteOnly || visible.TenantId ||
		!visible.Created || visible.CreatedFields != selection.CreatedFields {
		t.Fatalf("unexpected projected page %+v with %+v", result, visible)
	}

	reads := probe.Queries()
	if len(reads) != 1 || strings.Contains(reads[0], `"writeOnly"`) || strings.Contains(reads[0], first) ||
		strings.Contains(reads[0], `candidate."tenantId"`) || !strings.Contains(reads[0], `candidate."created"`) ||
		!strings.Contains(reads[0], `LIMIT $1::pg_catalog.int4`) || !strings.Contains(reads[0], `ORDER BY candidate."id"`) {
		t.Fatalf("search fetched the wrong SQL projection: %v", reads)
	}

	rows, fields, err := record.ReadSearchPage(ctx, store, actor, nil, []string{"counter32", "id", "counter32", "writeOnly"}, nil, 3)
	if err != nil || len(rows) != 3 || !slices.Equal(fields, []string{"counter32"}) ||
		rows[0].Id != first || rows[0].Counter32 == nil || *rows[0].Counter32 != 0 || rows[1].Counter32 != nil ||
		rows[2].Counter32 == nil || *rows[2].Counter32 != 23 || rows[0].Label != nil || rows[0].WriteOnly != nil {
		t.Fatalf("storage projection lost presence or authorizations: %+v, %v, %v", rows, fields, err)
	}

	for _, id := range []string{hidden, unknown} {
		rows, projection, err := readPostgresSearchPage(ctx, store, actor, create_record.WhereClause{IdEq: &id}, selection, create_record.SortParams{}, 1)
		if err != nil || rows == nil || len(rows) != 0 || projection != visible {
			t.Fatalf("empty observation changed projection or returned rows: %+v, %+v, %v", rows, projection, err)
		}
	}

	before := len(probe.Queries())
	for _, limit := range []int{-1, 0, 1001} {
		rows, projection, err := readPostgresSearchPage(ctx, store, actor, where, selection, create_record.SortParams{}, limit)
		if rows != nil || projection != (Projection{}) || !errors.Is(err, core.ErrInvalid) {
			t.Fatalf("invalid limit %d returned %+v, %+v, %v", limit, rows, projection, err)
		}
	}
	bad, fields, err := record.ReadSearchPage(ctx, store, actor, nil, []string{"unknown"}, nil, 1)
	if bad != nil || fields != nil || !errors.Is(err, core.ErrInvalid) || len(probe.Queries()) != before {
		t.Fatalf("invalid projection reached storage: %+v, %v, %v", bad, fields, err)
	}

	forbidden := create_record.WhereClause{WriteOnlyIn: searchValue([]string{})}
	result, visible, err = readPostgresSearchPage(ctx, store, actor, forbidden, selection, create_record.SortParams{}, 1)
	if result != nil || visible != (Projection{}) || !errors.Is(err, core.ErrUnauthorized) || len(probe.Queries()) != before {
		t.Fatalf("hidden filter reached storage or exposed a projection: %+v, %+v, %v", result, visible, err)
	}

	if _, err := store.Executor().Exec(ctx, "UPDATE "+table+` SET created='{}'::jsonb WHERE id=$1`, second); err != nil {
		t.Fatal(err)
	}
	result, visible, err = readPostgresSearchPage(ctx, store, actor, where, selection, create_record.SortParams{}, 2)
	if result != nil || visible != (Projection{}) || err == nil || !strings.Contains(err.Error(), "actorType") {
		t.Fatalf("decoding the second row exposed a partial result: %+v, %+v, %v", result, visible, err)
	}
}

func TestGeneratedPostgresSearchOrder(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	probe := &scalarReadProbe{}
	store := createFixtureStore(t, ctx, probe)
	actor := &fixtureActor{role: enum_role.TenantUser, tenant: "alpha"}

	const hidden = "000000000000000000000001"
	const missing = "000000000000000000000002"
	const empty = "000000000000000000000003"
	const lowLabel = "000000000000000000000004"
	const highLabel = "000000000000000000000005"
	const last = "000000000000000000000006"
	if _, err := store.Executor().Exec(ctx, "INSERT INTO "+store.Table(record.TableName)+`
        (id,label,"tenantId","counter32",guarded,"writeOnly")
        VALUES ($6,'last','alpha',0,'z','private'),
               ($5,'Zulu','alpha',1,'A','private'), ($4,'Alpha','alpha',0,'A','private'),
               ($3,'empty','alpha',0,'','private'), ($2,'missing','alpha',NULL,NULL,'private'),
               ($1,'hidden','beta',NULL,NULL,'private')`, hidden, missing, empty, lowLabel, highLabel, last); err != nil {
		t.Fatal(err)
	}

	projection := NewProjection(false)
	projection.Label = true
	where := create_record.WhereClause{}
	for _, tc := range []struct {
		name  string
		order create_record.SortParams
		limit int
		want  []string
	}{
		{"numeric ascending", create_record.SortParams{Counter32: 2}, 5, []string{missing, empty, lowLabel, last, highLabel}},
		{"numeric descending", create_record.SortParams{Counter32: -2}, 5, []string{highLabel, empty, lowLabel, last, missing}},
		{"order before the limit with tied keys", create_record.SortParams{Counter32: -1}, 3, []string{highLabel, empty, lowLabel}},
		{"generated key precedence", create_record.SortParams{Guarded: -1, Counter32: 1}, 5, []string{missing, last, lowLabel, empty, highLabel}},
		{"text ascending and secondary descending", create_record.SortParams{Guarded: 2, Label: -3}, 5, []string{missing, empty, highLabel, lowLabel, last}},
		{"text descending and secondary ascending", create_record.SortParams{Guarded: -2, Label: 3}, 5, []string{last, lowLabel, highLabel, empty, missing}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows, visible, err := readPostgresSearchPage(ctx, store, actor, where, projection, tc.order, tc.limit)
			if err != nil || !visible.Label || visible.Counter32 || visible.Guarded || visible.WriteOnly {
				t.Fatalf("sort leaked projection: %+v, %v", visible, err)
			}
			ids := make([]string, 0, len(rows))
			for _, row := range rows {
				if row.Counter32 != 0 || row.Guarded != "" || row.WriteOnly != "" {
					t.Fatalf("sort key leaked in row: %+v", row)
				}
				ids = append(ids, row.Id)
			}
			if !slices.Equal(ids, tc.want) {
				t.Fatalf("ordered row IDs %v, want %v", ids, tc.want)
			}
		})
	}

	queries := probe.Queries()
	for _, query := range queries {
		outer, _, found := strings.Cut(query, " FROM observation")
		if !found || strings.Contains(outer, `candidate."counter32"`) || strings.Contains(outer, `candidate."guarded"`) ||
			strings.Contains(query, `"writeOnly"`) {
			t.Fatalf("unauthorized or omitted key appeared in projection: %s", query)
		}
	}
	before := len(queries)
	rows, visible, err := readPostgresSearchPage(ctx, store, actor, where, projection, create_record.SortParams{WriteOnly: 1}, 5)
	if rows != nil || visible != (Projection{}) || !errors.Is(err, core.ErrUnauthorized) {
		t.Fatalf("hidden ordering returned %+v, %+v, %v", rows, visible, err)
	}
	for _, order := range [][]postgres_read.SortTerm{
		{{Field: "created.actorId"}},
		{{Field: "label; SELECT 1"}},
		{{Field: "label"}, {Field: "label", Descending: true}},
	} {
		rows, fields, err := record.ReadSearchPage(ctx, store, actor, nil, nil, order, 5)
		if rows != nil || fields != nil || !errors.Is(err, core.ErrInvalid) {
			t.Fatalf("invalid ordering returned %+v, %+v, %v", rows, fields, err)
		}
	}
	if len(probe.Queries()) != before {
		t.Fatalf("invalid sort reached PostgreSQL: %v", probe.Queries()[before:])
	}
}
