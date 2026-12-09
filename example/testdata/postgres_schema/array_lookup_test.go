package scoped_array_record_api

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/actor_role"
	"example.com/forge-bootstrap-fixture/generated/coded_error"
	"example.com/forge-bootstrap-fixture/generated/enum_role"
	record "example.com/forge-bootstrap-fixture/generated/internal/postgres_record/scoped_array_record"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_search_fixture"
	core "example.com/forge-bootstrap-fixture/generated/mutation/core"
	"example.com/forge-bootstrap-fixture/generated/permissions"
	model "example.com/forge-bootstrap-fixture/generated/scoped_array_record"
)

type arrayLookupActor struct {
	postgres_search_fixture.Worker
	tenant string
}

func (actor *arrayLookupActor) GetActorRoles() []actor_role.Model {
	return []actor_role.Model{{Role: enum_role.TenantUser, TenantId: actor.tenant}}
}

func (actor *arrayLookupActor) GetRoleMap() permissions.RoleMap {
	return permissions.BuildRoleMap(actor.GetActorRoles())
}

func TestGeneratedNativeArrayCreateScope(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	store := postgres_search_fixture.Stores(t, ctx, "array_create_scope", trace)[record.StoreName]
	actor := &arrayLookupActor{tenant: "alpha"}
	client, err := newPostgresMutationClient(store, MutationHooks{})
	if err != nil {
		t.Fatal(err)
	}
	selected := model.Projection{TenantId: true, Texts: true, Ranks: true}
	value := model.Model{TenantId: "beta", Texts: []string{"written"}, Ranks: []int32{42}}
	trace.Statement = ""
	if _, _, err := client.Create(ctx, actor, value, selected); coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized || trace.Statement != "" {
		t.Fatalf("cross-tenant Create returned %v and SQL %q", err, trace.Statement)
	}
	value.TenantId = "alpha"
	result, visible, err := client.Create(ctx, actor, value, selected)
	if err != nil || result.Id == "" || result.TenantId != "alpha" || !slices.Equal(result.Texts, value.Texts) ||
		!visible.Texts || visible.Ranks || result.Ranks != nil || result.Created.ActorId != actor.GetActorId() {
		t.Fatalf("scoped Create returned %+v, %+v and %v", result, visible, err)
	}
	actor.tenant = "beta"
	if _, _, err := client.SelectById(ctx, actor, model.SelectByIdQuery{Id: result.Id}, NewProjection(true)); coded_error.ResolveErrorCode(err) != coded_error.CodeNotFound {
		t.Fatalf("other tenant could read the created row: %v", err)
	}
	var tenant string
	var texts []string
	var ranks []int32
	err = store.Executor().QueryRow(ctx, "SELECT \"tenantId\",texts,ranks FROM "+store.Table(record.TableName)+" WHERE id=$1", result.Id).
		Scan(&tenant, &texts, &ranks)
	if err != nil || tenant != "alpha" || !slices.Equal(texts, value.Texts) || ranks != nil {
		t.Fatalf("stored tenant and arrays = %q, %v, %v and %v", tenant, texts, ranks, err)
	}
}

func TestGeneratedLegacyNativeArrayUpdateScope(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	store := postgres_search_fixture.Stores(t, ctx, "array_update_scope", trace)[record.StoreName]
	actor := &arrayLookupActor{tenant: "alpha"}
	const local = "000000000000000000000001"
	const remote = "000000000000000000000002"
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+store.Table(record.TableName)+`
		(id,"tenantId",texts,ranks)
		VALUES ($1,'alpha','{"original"}','{2}'), ($2,'beta','{"remote"}','{4}')`, local, remote)
	if err != nil {
		t.Fatal(err)
	}
	changeActor := false
	client, err := newPostgresMutationClient(store, MutationHooks{AcknowledgeLegacyUpdateHooks: true}, Hooks{
		OnBeforeUpdate: func(_ context.Context, _ permissions.Actor, value model.Model, projection model.Projection) (model.Model, model.Projection, error) {
			if changeActor {
				actor.tenant = "beta"
			}
			return value, projection, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	trace.Statement = ""
	array := core.NewField[[]string](core.FieldSpec{Model: "ScopedArrayRecord", Name: "texts"})
	request := core.Request{ID: local, Operations: []core.Operation{array.Set([]string{"typed change"})}}
	if _, err := record.PrepareAuthorizedPatch(ctx, store, actor, request); !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("legacy array assignment escaped into the typed mutation path: %v", err)
	}
	id := core.NewField[string](core.FieldSpec{Model: "ScopedArrayRecord", Name: "id"})
	where := id.Eq(local)
	request.Where = &where
	if _, err := record.PrepareAuthorizedLegacyPatch(ctx, store, actor, request); !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("legacy array path accepted a typed mutation condition: %v", err)
	}
	if trace.Statement != "" {
		t.Fatalf("unsupported mutation reached PostgreSQL: %q", trace.Statement)
	}
	_, _, err = client.Update(ctx, actor, model.Model{Id: local, Ranks: []int32{99}}, model.Projection{Ranks: true})
	if err == nil || trace.Statement != "" {
		t.Fatalf("protected-only update reached PostgreSQL: %v, %q", err, trace.Statement)
	}
	changeActor = true
	_, _, err = client.Update(ctx, actor, model.Model{Id: remote, Texts: []string{"rewritten"}}, model.Projection{Texts: true})
	changeActor, actor.tenant = false, "alpha"
	if coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized || trace.Statement != "" {
		t.Fatalf("hook actor change reached PostgreSQL: %v, %q", err, trace.Statement)
	}
	_, _, err = client.Update(ctx, actor, model.Model{Id: remote, Texts: []string{"outside scope"}}, model.Projection{Texts: true})
	if coded_error.ResolveErrorCode(err) != coded_error.CodeNotFound {
		t.Fatalf("scope mismatch returned %v", err)
	}
	value, selected, err := client.Update(ctx, actor, model.Model{Id: local, Texts: []string{"updated"}, Ranks: []int32{99}}, model.Projection{Texts: true, Ranks: true})
	if err != nil || !selected.Texts || selected.Ranks || value.Ranks != nil || !slices.Equal(value.Texts, []string{"updated"}) {
		t.Fatalf("authorized update returned %+v, %+v and %v", value, selected, err)
	}
	for _, tc := range []struct {
		id   string
		text string
		rank int32
	}{{local, "updated", 2}, {remote, "remote", 4}} {
		var texts []string
		var ranks []int32
		err := store.Executor().QueryRow(ctx, "SELECT texts,ranks FROM "+store.Table(record.TableName)+" WHERE id=$1", tc.id).Scan(&texts, &ranks)
		if err != nil || !slices.Equal(texts, []string{tc.text}) || !slices.Equal(ranks, []int32{tc.rank}) {
			t.Fatalf("row %s stored %v, %v and %v", tc.id, texts, ranks, err)
		}
	}
}

func TestGeneratedNativeArraySelectById(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	trace := &postgres_search_fixture.QueryTrace{}
	store := postgres_search_fixture.Stores(t, ctx, "array_lookup", trace)[record.StoreName]
	actor := &arrayLookupActor{tenant: "alpha"}
	const absent = "000000000000000000000001"
	const empty = "000000000000000000000002"
	const present = "000000000000000000000003"
	const denied = "000000000000000000000004"
	const missing = "000000000000000000000005"
	_, err := store.Executor().Exec(ctx, "INSERT INTO "+store.Table(record.TableName)+`
		(id,"tenantId",texts,ranks)
		VALUES ($1,'alpha',NULL,'{1}'), ($2,'alpha','{}','{2}'),
		       ($3,'alpha','{"match","match",""}','{3}'), ($4,'beta','{"hidden"}','{4}')`,
		absent, empty, present, denied)
	if err != nil {
		t.Fatal(err)
	}

	var calls []string
	mode := ""
	veto := errors.New("lookup veto")
	client, err := newPostgresMutationClient(store, MutationHooks{}, Hooks{
		OnBeforeSelectById: func(_ context.Context, _ permissions.Actor, query model.SelectByIdQuery, selection Projection) (model.SelectByIdQuery, Projection, error) {
			calls = append(calls, "before id")
			switch mode {
			case "rewrite":
				query.Id = present
			case "change scope":
				actor.tenant = "beta"
			}
			return query, selection, nil
		},
		OnBeforeSearch: func(_ context.Context, _ permissions.Actor, where model.WhereClause, options QueryOptions) (model.WhereClause, QueryOptions, error) {
			calls = append(calls, "before search")
			switch mode {
			case "widen":
				where.IdEq = nil
			case "add protected predicate":
				rank := int32(4)
				where.RanksEq = &rank
			case "change limit":
				options.Limit = 2
			}
			return where, options, nil
		},
		OnSearch: func(_ context.Context, _ permissions.Actor, result QueryResult, visible Projection, err error) error {
			calls = append(calls, "after search")
			if err == nil && (visible.Ranks || len(result.Data) > 1 || result.Total != len(result.Data)) {
				t.Fatalf("search hook saw invalid lookup response %+v, %+v", result, visible)
			}
			if err == nil && len(result.Data) == 1 && len(result.Data[0].Texts) > 0 {
				result.Data[0].Texts[0] = "search hook"
			}
			return nil
		},
		OnSelectById: func(_ context.Context, _ permissions.Actor, result Model, _ Projection, _ error) error {
			calls = append(calls, "after id first")
			if len(result.Texts) > 0 {
				if result.Texts[0] != "match" {
					t.Fatalf("search hook changed the ID hook result: %+v", result)
				}
				result.Texts[0] = "first ID hook"
			}
			if mode == "veto" {
				return veto
			}
			return nil
		},
	}, Hooks{
		OnSelectById: func(_ context.Context, _ permissions.Actor, result Model, _ Projection, _ error) error {
			calls = append(calls, "after id second")
			if len(result.Texts) > 0 && result.Texts[0] != "match" {
				t.Fatalf("first ID hook changed the second ID hook result: %+v", result)
			}
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	selection := NewProjection(false)
	selection.Texts, selection.Ranks = true, true
	wantVisible := NewProjection(false)
	wantVisible.Texts = true
	fullOrder := []string{"before id", "before search", "after search", "after id first", "after id second"}
	for _, tc := range []struct {
		id, mode, wantID string
		texts            []string
	}{
		{absent, "", absent, nil},
		{empty, "", empty, []string{}},
		{present, "", present, []string{"match", "match", ""}},
		{absent, "rewrite", present, []string{"match", "match", ""}},
	} {
		mode, calls, trace.Statement = tc.mode, nil, ""
		result, visible, err := client.SelectById(ctx, actor, model.SelectByIdQuery{Id: tc.id}, selection)
		if err != nil || result.Id != tc.wantID || !slices.Equal(result.Texts, tc.texts) ||
			(result.Texts == nil) != (tc.texts == nil) || result.Ranks != nil || visible != wantVisible ||
			!slices.Equal(calls, fullOrder) || strings.Contains(trace.Statement, `"ranks"`) ||
			strings.Contains(trace.Statement, tc.wantID) || !slices.Contains(trace.Arguments, any(tc.wantID)) ||
			!slices.Contains(trace.Arguments, any("alpha")) {
			t.Fatalf("lookup %s (%s) returned %+v, %+v, %v, hooks %v, SQL %q, args %v", tc.id, tc.mode, result, visible, err, calls, trace.Statement, trace.Arguments)
		}
	}

	for _, tc := range []struct {
		id, mode string
		code     coded_error.Code
		hooks    []string
		usesSQL  bool
	}{
		{denied, "", coded_error.CodeNotFound, fullOrder[:3], true},
		{missing, "", coded_error.CodeNotFound, fullOrder[:3], true},
		{"invalid", "", coded_error.CodeInvalidRequest, fullOrder[:1], false},
		{present, "widen", coded_error.CodeInvalidRequest, fullOrder[:2], false},
		{present, "add protected predicate", coded_error.CodeInvalidRequest, fullOrder[:2], false},
		{present, "change limit", coded_error.CodeInvalidRequest, fullOrder[:2], false},
		{present, "change scope", coded_error.CodeUnauthorized, fullOrder[:1], false},
	} {
		mode, calls, trace.Statement = tc.mode, nil, ""
		result, visible, err := client.SelectById(ctx, actor, model.SelectByIdQuery{Id: tc.id}, selection)
		if coded_error.ResolveErrorCode(err) != tc.code || result.Id != "" || result.Texts != nil ||
			visible != (Projection{}) || !slices.Equal(calls, tc.hooks) || (trace.Statement != "") != tc.usesSQL {
			t.Fatalf("lookup %s (%s) returned %+v, %+v, %v, hooks %v, SQL %q", tc.id, tc.mode, result, visible, err, calls, trace.Statement)
		}
		if tc.mode == "widen" || tc.mode == "add protected predicate" || tc.mode == "change limit" {
			if !errors.Is(err, core.ErrUnsupported) {
				t.Fatalf("shape error lost unsupported cause: %v", err)
			}
		}
		actor.tenant = "alpha"
	}
	mode, calls = "veto", nil
	result, visible, err := client.SelectById(ctx, actor, model.SelectByIdQuery{Id: present}, selection)
	if !errors.Is(err, veto) || result.Id != "" || result.Texts != nil ||
		visible != (Projection{}) || !slices.Equal(calls, fullOrder[:4]) {
		t.Fatalf("veto returned %+v, %+v, %v, hooks %v", result, visible, err, calls)
	}
}
