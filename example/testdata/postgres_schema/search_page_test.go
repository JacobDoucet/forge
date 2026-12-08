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
	result, visible, err := readPostgresSearchPage(ctx, store, actor, where, selection, create_record.SortParams{}, postgres_read.PageBounds{Limit: 2})
	if err != nil || len(result.Data) != 2 || result.Total != 3 {
		t.Fatalf("bounded search returned %+v, %v", result, err)
	}
	if result.Data[0].Id != first || result.Data[1].Id != second || result.Data[0].Label != "first" || result.Data[1].Label != "second" ||
		result.Data[0].Counter32 != 0 || result.Data[0].WriteOnly != "" || result.Data[0].Created.ActorId != actor.GetActorId() ||
		result.Data[0].Created.ActorName != "" || result.Data[0].Created.ActorType != "" || !result.Data[0].Created.At.IsZero() ||
		result.Data[1].Created.ActorId != "" || !visible.Label || !visible.Counter32 || visible.WriteOnly || visible.TenantId ||
		!visible.Created || visible.CreatedFields != selection.CreatedFields {
		t.Fatalf("unexpected projected page %+v with %+v", result, visible)
	}

	reads := probe.Queries()
	if len(reads) != 1 || strings.Contains(reads[0], `"writeOnly"`) || strings.Contains(reads[0], first) ||
		strings.Contains(reads[0], `candidate."tenantId"`) || !strings.Contains(reads[0], `candidate."created"`) ||
		!strings.Contains(reads[0], `LIMIT $1::pg_catalog.int4`) || !strings.Contains(reads[0], `ORDER BY candidate."id"`) {
		t.Fatalf("search fetched the wrong SQL projection: %v", reads)
	}

	rows, fields, total, err := record.ReadSearchPage(ctx, store, actor, nil, []string{"counter32", "id", "counter32", "writeOnly"}, nil, postgres_read.PageBounds{Limit: 3})
	if err != nil || len(rows) != 3 || total != 3 || !slices.Equal(fields, []string{"counter32"}) ||
		rows[0].Id != first || rows[0].Counter32 == nil || *rows[0].Counter32 != 0 || rows[1].Counter32 != nil ||
		rows[2].Counter32 == nil || *rows[2].Counter32 != 23 || rows[0].Label != nil || rows[0].WriteOnly != nil {
		t.Fatalf("storage projection lost presence or authorizations: %+v, %v, %v", rows, fields, err)
	}

	for _, id := range []string{hidden, unknown} {
		rows, projection, err := readPostgresSearchPage(ctx, store, actor, create_record.WhereClause{IdEq: &id}, selection, create_record.SortParams{}, postgres_read.PageBounds{Limit: 1})
		if err != nil || rows.Data == nil || len(rows.Data) != 0 || rows.Total != 0 || projection != visible {
			t.Fatalf("empty observation changed projection or returned rows: %+v, %+v, %v", rows, projection, err)
		}
	}

	before := len(probe.Queries())
	for _, limit := range []int{-1, 0, 1001} {
		rows, projection, err := readPostgresSearchPage(ctx, store, actor, where, selection, create_record.SortParams{}, postgres_read.PageBounds{Limit: limit})
		if rows.Data != nil || rows.Total != 0 || rows.Skip != 0 || projection != (Projection{}) || !errors.Is(err, core.ErrInvalid) {
			t.Fatalf("invalid limit %d returned %+v, %+v, %v", limit, rows, projection, err)
		}
	}
	bad, fields, total, err := record.ReadSearchPage(ctx, store, actor, nil, []string{"unknown"}, nil, postgres_read.PageBounds{Limit: 1})
	if bad != nil || fields != nil || total != 0 || !errors.Is(err, core.ErrInvalid) || len(probe.Queries()) != before {
		t.Fatalf("invalid projection reached storage: %+v, %v, %v", bad, fields, err)
	}

	for _, forbidden := range []create_record.WhereClause{
		{WriteOnlyIn: searchValue([]string{})},
		{WriteOnlyNin: searchValue([]string{})},
		{WriteOnlyNe: searchValue("sensitive")},
		{WriteOnlyGt: searchValue("s")},
	} {
		result, visible, err = readPostgresSearchPage(ctx, store, actor, forbidden, selection, create_record.SortParams{}, postgres_read.PageBounds{Limit: 1})
		if result.Data != nil || result.Total != 0 || result.Skip != 0 || visible != (Projection{}) || !errors.Is(err, core.ErrUnauthorized) || len(probe.Queries()) != before {
			t.Fatalf("hidden filter reached storage or exposed a projection: %+v, %+v, %v", result, visible, err)
		}
	}

	if _, err := store.Executor().Exec(ctx, "UPDATE "+table+` SET created='{}'::jsonb WHERE id=$1`, second); err != nil {
		t.Fatal(err)
	}
	result, visible, err = readPostgresSearchPage(ctx, store, actor, where, selection, create_record.SortParams{}, postgres_read.PageBounds{Limit: 2})
	if result.Data != nil || result.Total != 0 || result.Skip != 0 || visible != (Projection{}) || err == nil || !strings.Contains(err.Error(), "actorType") {
		t.Fatalf("decoding the second row exposed a partial result: %+v, %+v, %v", result, visible, err)
	}
}

func TestGeneratedPostgresSearchAuthority(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	probe := &scalarReadProbe{}
	stores, _ := createFixtureStores(t, ctx, probe)
	store := stores[record.StoreName]
	actor := &fixtureActor{role: enum_role.TenantUser, tenant: "alpha"}
	const alpha = "000000000000000000000001"
	const beta = "000000000000000000000002"
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+store.Table(record.TableName)+`
        (id,label,"tenantId","writeOnly")
        VALUES ($1,'first','alpha','private'), ($2,'second','beta','private')`, alpha, beta)
	if err != nil {
		t.Fatal(err)
	}

	bounds := postgres_read.PageBounds{Limit: 2}
	authority, err := record.AuthorizeSearch(ctx, store, actor)
	if err != nil || !authority.SameActor(actor) || !authority.SameActor(&fixtureActor{role: enum_role.TenantUser, tenant: "alpha"}) {
		t.Fatalf("initial actor was not captured: %v", err)
	}
	selection := []string{"label", "writeOnly"}
	initial, err := authority.Prepare(ctx, nil, selection, nil, bounds)
	if err != nil {
		t.Fatal(err)
	}
	selection[0] = "tenantId"
	actor.tenant = "beta"
	if authority.SameActor(actor) {
		t.Fatal("accepted a changed tenant claim")
	}
	rows, fields, total, err := initial.Read(ctx)
	if err != nil || total != 1 || len(rows) != 1 || rows[0].Id != alpha ||
		!slices.Equal(fields, []string{"label"}) || rows[0].Label == nil || *rows[0].Label != "first" || rows[0].WriteOnly != nil {
		t.Fatalf("prepared page changed scope or projection: %+v, %v, %d, %v", rows, fields, total, err)
	}

	for _, id := range []string{alpha, beta} {
		predicate, err := postgresSearchPredicate(create_record.WhereClause{IdEq: searchValue(id)})
		if err != nil {
			t.Fatal(err)
		}
		page, err := authority.Prepare(ctx, predicate, nil, nil, bounds)
		if err != nil {
			t.Fatal(err)
		}
		rows, _, total, err := page.Read(ctx)
		want := 0
		if id == alpha {
			want = 1
		}
		if err != nil || total != int64(want) || len(rows) != want || want == 1 && rows[0].Id != alpha {
			t.Fatalf("rewritten page for %s returned %+v, %d, %v", id, rows, total, err)
		}
	}

	lookup, fields, err := record.ReadScalarByID(ctx, store, actor, beta, []string{"label"})
	if err != nil || lookup.Id != beta || !slices.Equal(fields, []string{"label"}) {
		t.Fatalf("direct lookup for the current actor returned %+v, %v, %v", lookup, fields, err)
	}
	before := len(probe.Queries())
	actor.role = enum_role.Super
	if authority.SameActor(actor) {
		t.Fatal("accepted changed role grants")
	}
	forbidden, err := postgresSearchPredicate(create_record.WhereClause{WriteOnlyEq: searchValue("private")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := authority.Prepare(ctx, forbidden, nil, nil, bounds); !errors.Is(err, core.ErrUnauthorized) {
		t.Fatalf("captured field read policy returned %v", err)
	}
	if _, err := record.AuthorizeSearch(ctx, stores["audit"], actor); !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("wrong store returned %v", err)
	}
	var zero record.SearchAuthority
	if zero.SameActor(actor) {
		t.Fatal("zero authority accepted an actor")
	}
	if _, err := zero.Prepare(ctx, nil, nil, nil, bounds); !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("zero authority returned %v", err)
	}
	if _, _, _, err := (record.PreparedSearch{}).Read(ctx); !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("zero page returned %v", err)
	}
	canceled, cancelRead := context.WithCancel(ctx)
	cancelRead()
	if _, err := record.AuthorizeSearch(canceled, store, actor); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled authorization returned %v", err)
	}
	if _, err := authority.Prepare(canceled, nil, nil, nil, bounds); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled preparation returned %v", err)
	}
	if _, _, _, err := initial.Read(canceled); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled execution returned %v", err)
	}
	if len(probe.Queries()) != before {
		t.Fatalf("rejected requests queried PostgreSQL: %v", probe.Queries()[before:])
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
		name          string
		order         create_record.SortParams
		limit, offset int
		want          []string
	}{
		{"numeric ascending", create_record.SortParams{Counter32: 2}, 5, 0, []string{missing, empty, lowLabel, last, highLabel}},
		{"numeric descending", create_record.SortParams{Counter32: -2}, 5, 0, []string{highLabel, empty, lowLabel, last, missing}},
		{"order before the limit with tied keys", create_record.SortParams{Counter32: -1}, 3, 0, []string{highLabel, empty, lowLabel}},
		{"generated key precedence", create_record.SortParams{Guarded: -1, Counter32: 1}, 5, 0, []string{missing, last, lowLabel, empty, highLabel}},
		{"text ascending and secondary descending", create_record.SortParams{Guarded: 2, Label: -3}, 5, 0, []string{missing, empty, highLabel, lowLabel, last}},
		{"text descending and secondary ascending", create_record.SortParams{Guarded: -2, Label: 3}, 5, 0, []string{last, lowLabel, highLabel, empty, missing}},
		{"offset in text ascending order", create_record.SortParams{Guarded: 2, Label: -3}, 2, 2, []string{highLabel, lowLabel}},
		{"offset in text descending order", create_record.SortParams{Guarded: -2, Label: 3}, 2, 1, []string{lowLabel, highLabel}},
		{"offset past matching rows", create_record.SortParams{Guarded: 2, Label: -3}, 2, 5, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows, visible, err := readPostgresSearchPage(ctx, store, actor, where, projection, tc.order, postgres_read.PageBounds{Limit: tc.limit, Offset: tc.offset})
			if err != nil || rows.Total != 5 || rows.Skip != tc.offset || !visible.Label || visible.Counter32 || visible.Guarded || visible.WriteOnly {
				t.Fatalf("sort leaked projection: %+v, %v", visible, err)
			}
			ids := make([]string, 0, len(rows.Data))
			for _, row := range rows.Data {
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

	filtered, _, err := readPostgresSearchOptions(ctx, store, actor, create_record.WhereClause{GuardedEq: searchValue("A")}, QueryOptions{
		Projection: &projection, Sort: create_record.SortParams{Guarded: 2, Label: -3}, Limit: 1, Skip: 1,
	})
	if err != nil || filtered.Total != 2 || filtered.Skip != 1 ||
		len(filtered.Data) != 1 || filtered.Data[0].Id != lowLabel {
		t.Fatalf("filtered count disagreed with the page: %+v, %v", filtered, err)
	}

	negative, _, err := readPostgresSearchOptions(ctx, store, actor, create_record.WhereClause{
		GuardedNin: searchValue([]string{"A", "z"}),
	}, QueryOptions{
		Projection: &projection, Sort: create_record.SortParams{Guarded: 1}, Limit: 1, Skip: 1,
	})
	if err != nil || negative.Total != 2 || negative.Skip != 1 ||
		len(negative.Data) != 1 || negative.Data[0].Id != empty {
		t.Fatalf("negative filter disagreed with the authorized page: %+v, %v", negative, err)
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
	rows, visible, err := readPostgresSearchPage(ctx, store, actor, where, projection, create_record.SortParams{WriteOnly: 1}, postgres_read.PageBounds{Limit: 5})
	if rows.Data != nil || rows.Total != 0 || rows.Skip != 0 || visible != (Projection{}) || !errors.Is(err, core.ErrUnauthorized) {
		t.Fatalf("hidden ordering returned %+v, %+v, %v", rows, visible, err)
	}
	for _, order := range [][]postgres_read.SortTerm{
		{{Field: "created.actorId"}},
		{{Field: "label; SELECT 1"}},
		{{Field: "label"}, {Field: "label", Descending: true}},
	} {
		rows, fields, total, err := record.ReadSearchPage(ctx, store, actor, nil, nil, order, postgres_read.PageBounds{Limit: 5})
		if rows != nil || fields != nil || total != 0 || !errors.Is(err, core.ErrInvalid) {
			t.Fatalf("invalid ordering returned %+v, %+v, %v", rows, fields, err)
		}
	}
	if len(probe.Queries()) != before {
		t.Fatalf("invalid sort reached PostgreSQL: %v", probe.Queries()[before:])
	}
}

func TestGeneratedPostgresSearchOffset(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	probe := &scalarReadProbe{}
	store := createFixtureStore(t, ctx, probe)
	actor := &fixtureActor{role: enum_role.TenantUser, tenant: "alpha"}
	const marker = "scope $4 O'Reilly"
	if _, err := store.Executor().Exec(ctx, "INSERT INTO "+store.Table(record.TableName)+`
        (id,label,"tenantId","counter32",guarded)
        SELECT pg_catalog.lpad(pg_catalog.to_hex(i),24,'0'), pg_catalog.to_hex(i),
               CASE WHEN i = 1 THEN 'beta' ELSE 'alpha' END, 0, $1
        FROM pg_catalog.generate_series(1,106) AS i ORDER BY i DESC`, marker); err != nil {
		t.Fatal(err)
	}

	projection := NewProjection(false)
	projection.Label = true
	order := create_record.SortParams{Counter32: 1}
	where := create_record.WhereClause{GuardedEq: searchValue(marker)}
	for _, tc := range []struct {
		name               string
		limit, skip, count int
		first, last        string
	}{
		{"default options", 0, 0, 100, "2", "65"},
		{"negative options normalize", -5, -3, 100, "2", "65"},
		{"offset skips visible rows", 3, 2, 3, "4", "6"},
		{"short final page", 9, 100, 5, "66", "6a"},
		{"offset beyond visible rows", 9, 105, 0, "", ""},
		{"largest Go offset", 9, int(^uint(0) >> 1), 0, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows, visible, err := readPostgresSearchOptions(ctx, store, actor, where, QueryOptions{
				Projection: &projection, Sort: order, Limit: tc.limit, Skip: tc.skip,
			})
			if err != nil || rows.Data == nil || len(rows.Data) != tc.count || rows.Total != 105 || rows.Skip != tc.skip || visible != projection {
				t.Fatalf("page contained %d of %d rows, skip=%d, projection=%+v, err=%v", len(rows.Data), rows.Total, rows.Skip, visible, err)
			}
			if tc.count != 0 && (rows.Data[0].Label != tc.first || rows.Data[len(rows.Data)-1].Label != tc.last) {
				t.Fatalf("bounds selected %q..%q, want %q..%q", rows.Data[0].Label, rows.Data[len(rows.Data)-1].Label, tc.first, tc.last)
			}
		})
	}
	actor.tenant = "no rows"
	rows, visible, err := readPostgresSearchOptions(ctx, store, actor, where, QueryOptions{Projection: &projection, Sort: order, Limit: 4, Skip: 2})
	if err != nil || rows.Data == nil || len(rows.Data) != 0 || rows.Total != 0 || rows.Skip != 2 || visible != projection {
		t.Fatalf("no in-scope data returned %+v, %+v, %v", rows, visible, err)
	}
	reads := probe.Queries()
	if len(reads) != 7 || !strings.Contains(reads[0], "LIMIT $1::pg_catalog.int4 OFFSET $2::pg_catalog.int8") ||
		strings.Count(reads[0], "$3::pg_catalog.text") != 2 || strings.Count(reads[0], "$4::pg_catalog.text") != 2 || !strings.Contains(reads[0], "pg_catalog.count(*)") || strings.Contains(reads[0], marker) {
		t.Fatalf("unexpected bound page SQL: %v", reads)
	}
	rows, visible, err = readPostgresSearchOptions(ctx, store, actor, where, QueryOptions{Projection: &projection, Limit: 1001, Skip: 2})
	if rows.Data != nil || rows.Total != 0 || rows.Skip != 0 || visible != (Projection{}) || !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("invalid limit returned %+v, %+v, %v", rows, visible, err)
	}
	rows, visible, err = readPostgresSearchPage(ctx, store, actor, where, projection, order, postgres_read.PageBounds{Limit: 1, Offset: -1})
	if rows.Data != nil || rows.Total != 0 || rows.Skip != 0 || visible != (Projection{}) || !errors.Is(err, core.ErrInvalid) || len(probe.Queries()) != len(reads) {
		t.Fatalf("invalid offset reached storage: %+v, %+v, %v", rows, visible, err)
	}
}
