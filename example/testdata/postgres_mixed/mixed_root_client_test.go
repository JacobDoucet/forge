package api_test

import (
	"context"
	"fmt"
	"maps"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/actor_role"
	"example.com/forge-bootstrap-fixture/generated/api"
	"example.com/forge-bootstrap-fixture/generated/audit_record"
	"example.com/forge-bootstrap-fixture/generated/audit_record_api"
	"example.com/forge-bootstrap-fixture/generated/coded_error"
	"example.com/forge-bootstrap-fixture/generated/directory_record"
	"example.com/forge-bootstrap-fixture/generated/directory_record_api"
	"example.com/forge-bootstrap-fixture/generated/enum_event_type"
	"example.com/forge-bootstrap-fixture/generated/enum_role"
	"example.com/forge-bootstrap-fixture/generated/event"
	"example.com/forge-bootstrap-fixture/generated/event_api"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_search_fixture"
	"example.com/forge-bootstrap-fixture/generated/permissions"
	"example.com/forge-bootstrap-fixture/generated/persistence/postgres_schema"
	"example.com/forge-bootstrap-fixture/generated/profile_record"
	"example.com/forge-bootstrap-fixture/generated/profile_record_api"
	"example.com/forge-bootstrap-fixture/generated/work_record"
	"example.com/forge-bootstrap-fixture/generated/work_record_api"
	"github.com/jackc/pgx/v5"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type tenantActor struct {
	permissions.SuperActor
	super bool
}

func (actor *tenantActor) Actor() permissions.Actor   { return actor }
func (*tenantActor) ActorType() permissions.ActorType { return permissions.ActorTypeWorker }
func (*tenantActor) GetActorId() string               { return "worker:mixed-fixture" }
func (*tenantActor) GetTenantId() string              { return "alpha" }
func (actor *tenantActor) GetActorRoles() []actor_role.Model {
	roles := []actor_role.Model{{Role: enum_role.TenantReader, TenantId: "alpha"}}
	if actor.super {
		roles = append(roles, actor_role.Model{Role: enum_role.Super})
	}
	return roles
}
func (actor *tenantActor) GetRoleMap() permissions.RoleMap {
	return permissions.BuildRoleMap(actor.GetActorRoles())
}

func TestMixedRootClient(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	postgres := postgres_search_fixture.Bindings(t, ctx, "mixed_root")
	directory := fixtureMongo(t, ctx)
	bindings := api.StoreBindings{
		"directory": api.BindMongoStore(directory),
		"work":      api.BindPostgresStore(postgres["work"]),
		"audit":     api.BindPostgresStore(postgres["audit"]),
	}
	for _, tc := range []struct {
		name string
		edit func(api.StoreBindings)
		want string
	}{
		{"missing MongoDB binding", func(b api.StoreBindings) { delete(b, "directory") }, `store "directory" requires a MongoDB`},
		{"missing PostgreSQL binding", func(b api.StoreBindings) { delete(b, "work") }, `store "work" requires a PostgreSQL`},
		{"unexpected binding", func(b api.StoreBindings) { b["extra"] = b["work"] }, "unexpected PostgreSQL schema store binding"},
		{"wrong engine", func(b api.StoreBindings) { b["directory"], b["work"] = b["work"], b["directory"] }, `store "directory" requires a MongoDB`},
		{"nil binding", func(b api.StoreBindings) { b["directory"] = nil }, `store "directory" requires a MongoDB or PostgreSQL binding`},
		{"nil MongoDB handle", func(b api.StoreBindings) { b["directory"] = api.BindMongoStore(nil) }, `store "directory" requires a MongoDB`},
		{"nil PostgreSQL handle", func(b api.StoreBindings) { b["work"] = api.BindPostgresStore(postgres_schema.StoreBinding{}) }, `store "work" requires a PostgreSQL`},
		{"wrong PostgreSQL schema", func(b api.StoreBindings) {
			b["work"] = api.BindPostgresStore(postgres_schema.StoreBinding{
				Pool: postgres["work"].Pool, Schema: postgres["audit"].Schema,
			})
		}, "requires current schema"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			requested := maps.Clone(bindings)
			tc.edit(requested)
			client, err := api.NewMixedStoreBackedClient(ctx, requested, api.PostgresClientOptions{})
			if client != nil || err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("invalid binding set returned %v, %v", client, err)
			}
		})
	}
	if client, err := api.NewStoreBackedClient(api.StoreBindings{"directory": bindings["directory"]}); client != nil ||
		err == nil || !strings.Contains(err.Error(), "mixed persistence") {
		t.Fatalf("MongoDB-only constructor exposed a partial root: %v, %v", client, err)
	}

	searchCalls, auditLookupHooks, profileLookupHooks := 0, 0, 0
	root, err := api.NewMixedStoreBackedClient(ctx, bindings, api.PostgresClientOptions{
		WorkRecord: work_record_api.PostgresClientOptions{Hooks: []work_record_api.Hooks{{
			OnSearch: func(_ context.Context, _ permissions.Actor, _ work_record_api.QueryResult, _ work_record_api.Projection, err error) error {
				searchCalls++
				return err
			},
		}}},
		AuditRecord: audit_record_api.PostgresClientOptions{Hooks: []audit_record_api.Hooks{
			{
				OnBeforeSelectByByLabel: func(_ context.Context, _ permissions.Actor, query audit_record.SelectByByLabelQuery, projection audit_record_api.Projection) (audit_record.SelectByByLabelQuery, audit_record_api.Projection, error) {
					if query.Label == "alias" {
						query.Label = "native arrays"
					}
					return query, projection, nil
				},
				OnBeforeSearch: func(_ context.Context, _ permissions.Actor, where audit_record.WhereClause, options audit_record_api.QueryOptions) (audit_record.WhereClause, audit_record_api.QueryOptions, error) {
					if where.LabelEq != nil && *where.LabelEq == "broaden" {
						where.LabelEq = nil
					}
					return where, options, nil
				},
				OnSelectByByLabel: func(_ context.Context, _ permissions.Actor, value audit_record_api.Model, _ audit_record_api.Projection, _ error) error {
					auditLookupHooks++
					if len(value.Tags) == 0 {
						t.Fatalf("unique lookup hook lost the array: %+v", value)
					}
					value.Tags[0] = "first hook"
					return nil
				},
			},
			{
				OnSelectByByLabel: func(_ context.Context, _ permissions.Actor, value audit_record_api.Model, _ audit_record_api.Projection, _ error) error {
					auditLookupHooks++
					if len(value.Tags) == 0 || value.Tags[0] != "kept" {
						t.Fatalf("the preceding unique lookup hook changed the returned tags: %+v", value)
					}
					return nil
				},
			},
		}},
		ProfileRecord: profile_record_api.PostgresClientOptions{Hooks: []profile_record_api.Hooks{
			{
				OnBeforeSelectByByCode: func(_ context.Context, _ permissions.Actor, query profile_record.SelectByByCodeQuery, projection profile_record_api.Projection) (profile_record.SelectByByCodeQuery, profile_record_api.Projection, error) {
					if query.Code == "alias" {
						query.Code = "profile-code"
					}
					return query, projection, nil
				},
				OnBeforeSearch: func(_ context.Context, _ permissions.Actor, where profile_record.WhereClause, options profile_record_api.QueryOptions) (profile_record.WhereClause, profile_record_api.QueryOptions, error) {
					if where.CodeEq != nil && *where.CodeEq == "broaden" {
						where.CodeEq = nil
					}
					return where, options, nil
				},
				OnSelectByByCode: func(_ context.Context, _ permissions.Actor, value profile_record_api.Model, _ profile_record_api.Projection, _ error) error {
					profileLookupHooks++
					if value.Labels == nil {
						t.Fatalf("unique lookup hook lost the map: %+v", value)
					}
					value.Labels["$literal"] = "first hook"
					return nil
				},
			},
			{
				OnSelectByByCode: func(_ context.Context, _ permissions.Actor, value profile_record_api.Model, _ profile_record_api.Projection, _ error) error {
					profileLookupHooks++
					if value.Labels["$literal"] != "kept" {
						t.Fatalf("the preceding unique lookup hook changed the returned map: %+v", value)
					}
					return nil
				},
			},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := postgres_schema.CreateStoreSchemas(ctx, postgres); err != nil {
		t.Fatal(err)
	}
	const id = "000000000000000000000001"
	const foreign = "000000000000000000000002"
	work := postgres["work"]
	table := pgx.Identifier{work.Schema, "records"}.Sanitize()
	if _, err := work.Pool.Exec(ctx, "INSERT INTO "+table+`(id,label,"tenantId",secret) VALUES
		($1,'postgres','alpha','restricted'),($2,'foreign','beta','restricted')`, id, foreign); err != nil {
		t.Fatal(err)
	}
	recordID, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		t.Fatal(err)
	}
	foreignID, err := primitive.ObjectIDFromHex(foreign)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := directory.Collection("records").InsertMany(ctx, []any{
		bson.M{"_id": recordID, "label": "mongo", "tenantId": "alpha", "secret": "restricted"},
		bson.M{"_id": foreignID, "label": "foreign", "tenantId": "beta", "secret": "restricted"},
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := directory.Collection("events").InsertOne(ctx, bson.M{
		"_id": recordID, "type": enum_event_type.RecordCreated,
	}); err != nil {
		t.Fatal(err)
	}

	var client api.Client = root
	actor := &tenantActor{}
	workProjection := work_record_api.NewProjection(false)
	workProjection.Id, workProjection.Label, workProjection.Secret = true, true, true
	works, workVisible, err := client.WorkRecord().Search(ctx, actor, work_record.WhereClause{}, work_record_api.QueryOptions{Projection: &workProjection})
	if err != nil || works.Total != 1 || len(works.Data) != 1 || works.Data[0].Id != id ||
		works.Data[0].Label != "postgres" || works.Data[0].Secret != "" || workVisible.Secret || !workVisible.Label {
		t.Fatalf("PostgreSQL Search returned %+v, %+v, %v", works, workVisible, err)
	}
	directoryProjection := directory_record_api.NewProjection(false)
	directoryProjection.Id, directoryProjection.Label, directoryProjection.Secret = true, true, true
	records, directoryVisible, err := client.DirectoryRecord().Search(ctx, actor, directory_record.WhereClause{},
		directory_record_api.QueryOptions{Projection: &directoryProjection})
	if err != nil || records.Total != 1 || len(records.Data) != 1 || records.Data[0].Id != id ||
		records.Data[0].Label != "mongo" || records.Data[0].Secret != "" || directoryVisible.Secret || !directoryVisible.Label {
		t.Fatalf("MongoDB Search returned %+v, %+v, %v", records, directoryVisible, err)
	}
	eventProjection := event_api.NewProjection(false)
	eventProjection.Id, eventProjection.Type = true, true
	events, eventVisible, err := client.Event().Search(ctx, actor, event.WhereClause{},
		event_api.QueryOptions{Projection: &eventProjection})
	if err != nil || events.Total != 1 || len(events.Data) != 1 || events.Data[0].Id != id ||
		events.Data[0].Type != enum_event_type.RecordCreated || !eventVisible.Type {
		t.Fatalf("MongoDB Event Search returned %+v, %+v, %v", events, eventVisible, err)
	}
	if searchCalls != 1 {
		t.Fatalf("mixed root lost the PostgreSQL Search hook: %d", searchCalls)
	}
	if _, err := work_record_api.AsMutationClient(client.WorkRecord()); err != nil {
		t.Fatalf("mixed root lost the PostgreSQL mutation capability: %v", err)
	}

	checkNativeArrayAuditClient(t, ctx, client.AuditRecord(), actor, postgres)
	if auditLookupHooks != 2 {
		t.Fatalf("native-array unique lookup invoked %d hooks, want 2", auditLookupHooks)
	}
	checkScalarMapProfileClient(t, ctx, client.ProfileRecord(), actor, postgres)
	if profileLookupHooks != 2 {
		t.Fatalf("scalar-map unique lookup invoked %d hooks, want 2", profileLookupHooks)
	}
}

func checkNativeArrayAuditClient(t *testing.T, ctx context.Context, client audit_record_api.Client, actor permissions.Actor, bindings postgres_schema.StoreBindings) {
	t.Helper()
	selected := audit_record.Projection{Label: true, TenantId: true, Secret: true, Tags: true, Samples: true}
	input := audit_record.Model{Label: "native arrays", TenantId: "beta", Secret: "protected-key", Samples: []int64{9007199254740993}}
	if _, _, err := client.Create(ctx, actor, input, selected); coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized {
		t.Fatalf("cross-tenant audit Create returned %v", err)
	}
	input.TenantId = "alpha"
	created, visible, err := client.Create(ctx, actor, input, selected)
	if err != nil || created.Id == "" || created.Created.ActorId != actor.GetActorId() ||
		!visible.Tags || visible.Samples || created.Tags != nil || created.Samples != nil {
		t.Fatalf("native-array audit Create returned %+v, %+v and %v", created, visible, err)
	}

	projection := audit_record_api.NewProjection(false)
	projection.Id, projection.Tags, projection.Samples = true, true, true
	read := func(want []string) {
		t.Helper()
		got, visible, err := client.SelectById(ctx, actor, audit_record.SelectByIdQuery{Id: created.Id}, projection)
		if err != nil || got.Id != created.Id || !visible.Tags || visible.Samples || got.Samples != nil ||
			!slices.Equal(got.Tags, want) || (got.Tags == nil) != (want == nil) {
			t.Fatalf("native-array audit SelectById returned %+v, %+v and %v, want tags %v", got, visible, err, want)
		}
	}
	read(nil)
	for _, tags := range [][]string{{}, {"kept", "", "kept"}} {
		result, visible, err := client.Update(ctx, actor, audit_record.Model{Id: created.Id, Tags: tags}, audit_record.Projection{Tags: true})
		if err != nil || !visible.Tags || !visible.Updated || !slices.Equal(result.Tags, tags) || result.Tags == nil {
			t.Fatalf("native-array audit Update returned %+v, %+v and %v", result, visible, err)
		}
		read(tags)
	}

	tag := "kept"
	options := audit_record_api.QueryOptions{Projection: &projection}
	page, visiblePage, err := client.Search(ctx, actor, audit_record.WhereClause{TagsEq: &tag}, options)
	if err != nil || page.Total != 1 || len(page.Data) != 1 || page.Data[0].Id != created.Id ||
		!slices.Equal(page.Data[0].Tags, []string{"kept", "", "kept"}) || visiblePage.Samples {
		t.Fatalf("native-array audit Search returned %+v, %+v and %v", page, visiblePage, err)
	}
	sample := input.Samples[0]
	page, _, err = client.Search(ctx, actor, audit_record.WhereClause{SamplesEq: &sample}, options)
	if coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized || page.Data != nil || page.Total != 0 {
		t.Fatalf("protected audit array filter returned %+v and %v", page, err)
	}
	checkUniqueRow := func(value audit_record_api.Model, visible audit_record_api.Projection, err error) {
		t.Helper()
		if err != nil || value.Id != created.Id || !slices.Equal(value.Tags, []string{"kept", "", "kept"}) ||
			!visible.Tags || visible.Samples || value.Samples != nil {
			t.Fatalf("audit unique lookup returned %+v, %+v and %v", value, visible, err)
		}
	}
	checkUniqueRow(client.SelectByByLabel(ctx, actor, audit_record.SelectByByLabelQuery{Label: "alias"}, projection))
	checkUniqueRow(client.SelectByByOwnerLabel(ctx, actor, audit_record.SelectByByOwnerLabelQuery{TenantId: "alpha", Label: input.Label}, projection))
	secretKey := audit_record.SelectByBySecretLabelQuery{Secret: input.Secret, Label: input.Label}
	if _, _, err := client.SelectByBySecretLabel(ctx, actor, secretKey, projection); coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized {
		t.Fatalf("protected unique key returned %v", err)
	}
	onlyTags := audit_record_api.NewProjection(false)
	onlyTags.Tags = true
	checkUniqueRow(client.SelectByBySecretLabel(ctx, &tenantActor{super: true}, secretKey, onlyTags))
	if _, _, err := client.SelectByByOwnerLabel(ctx, actor, audit_record.SelectByByOwnerLabelQuery{TenantId: "beta", Label: input.Label}, projection); coded_error.ResolveErrorCode(err) != coded_error.CodeNotFound {
		t.Fatalf("cross-tenant compound lookup returned %v", err)
	}
	for _, label := range []string{"malformed\x00", "broaden"} {
		if _, _, err := client.SelectByByLabel(ctx, actor, audit_record.SelectByByLabelQuery{Label: label}, projection); coded_error.ResolveErrorCode(err) != coded_error.CodeInvalidRequest {
			t.Fatalf("invalid unique lookup %q returned %v", label, err)
		}
	}

	audit, work := bindings["audit"], bindings["work"]
	var storedSamples []int64
	err = audit.Pool.QueryRow(ctx, "SELECT samples FROM "+pgx.Identifier{audit.Schema, "records"}.Sanitize()+" WHERE id=$1", created.Id).Scan(&storedSamples)
	if err != nil || !slices.Equal(storedSamples, input.Samples) {
		t.Fatalf("audit schema stored samples %v and %v", storedSamples, err)
	}
	var workCount int
	err = work.Pool.QueryRow(ctx, "SELECT count(*) FROM "+pgx.Identifier{work.Schema, "records"}.Sanitize()+" WHERE id=$1", created.Id).Scan(&workCount)
	if err != nil || workCount != 0 {
		t.Fatalf("audit write reached the work schema: count %d and %v", workCount, err)
	}
}

func checkScalarMapProfileClient(t *testing.T, ctx context.Context, client profile_record_api.Client, actor permissions.Actor, bindings postgres_schema.StoreBindings) {
	t.Helper()
	selected := profile_record.Projection{Label: true, TenantId: true, Code: true, Secret: true, Labels: true, Counts: true}
	input := profile_record.Model{
		Label: "scalar map", TenantId: "beta", Code: "foreign-code", Secret: "protected-key",
		Counts: map[string]int64{"exact": 9007199254740993},
	}
	if _, _, err := client.Create(ctx, actor, input, selected); coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized {
		t.Fatalf("cross-tenant profile Create returned %v", err)
	}
	foreign, _, err := client.Create(ctx, &tenantActor{super: true}, input, selected)
	if err != nil || foreign.Id == "" {
		t.Fatalf("authorized foreign fixture Create returned %+v and %v", foreign, err)
	}
	input.TenantId, input.Code = "alpha", "profile-code"
	created, visible, err := client.Create(ctx, actor, input, selected)
	if err != nil || created.Id == "" || created.Created.ActorId != actor.GetActorId() || created.TenantId != "alpha" ||
		!visible.Labels || visible.Counts || created.Labels != nil || created.Counts != nil {
		t.Fatalf("profile Create returned %+v, %+v and %v", created, visible, err)
	}

	projection := profile_record_api.NewProjection(false)
	projection.Id, projection.Labels, projection.Counts = true, true, true
	read := func(want map[string]string) {
		t.Helper()
		row, visible, err := client.SelectById(ctx, actor, profile_record.SelectByIdQuery{Id: created.Id}, projection)
		if err != nil || row.Id != created.Id || !visible.Labels || visible.Counts || row.Counts != nil ||
			!maps.Equal(row.Labels, want) || (row.Labels == nil) != (want == nil) {
			t.Fatalf("profile SelectById returned %+v, %+v and %v, want labels %v", row, visible, err, want)
		}
	}
	read(nil)
	if _, _, err := client.SelectById(ctx, actor, profile_record.SelectByIdQuery{Id: foreign.Id}, projection); coded_error.ResolveErrorCode(err) != coded_error.CodeNotFound {
		t.Fatalf("cross-tenant profile SelectById returned %v", err)
	}
	if _, _, err := client.Update(ctx, actor, profile_record.Model{Id: created.Id, Counts: map[string]int64{"exact": 0}},
		profile_record.Projection{Counts: true}); coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized {
		t.Fatalf("protected profile map Update returned %v", err)
	}

	labels := map[string]string{"literal.key": "", "$literal": "kept"}
	for _, replacement := range []map[string]string{{}, labels} {
		value, visible, err := client.Update(ctx, actor, profile_record.Model{Id: created.Id, Labels: replacement}, profile_record.Projection{Labels: true})
		if err != nil || !visible.Labels || !visible.Updated || value.Labels == nil || !maps.Equal(value.Labels, replacement) {
			t.Fatalf("profile Update returned %+v, %+v and %v", value, visible, err)
		}
		read(replacement)
	}
	page, visiblePage, err := client.Search(ctx, actor, profile_record.WhereClause{LabelEq: &input.Label},
		profile_record_api.QueryOptions{Projection: &projection, Limit: 1})
	if err != nil || page.Total != 1 || len(page.Data) != 1 || page.Data[0].Id != created.Id ||
		!maps.Equal(page.Data[0].Labels, labels) || visiblePage.Counts {
		t.Fatalf("profile Search returned %+v, %+v and %v", page, visiblePage, err)
	}
	checkUniqueRow := func(value profile_record_api.Model, visible profile_record_api.Projection, err error) {
		t.Helper()
		if err != nil || value.Id != created.Id || !maps.Equal(value.Labels, labels) ||
			!visible.Labels || visible.Counts || value.Counts != nil {
			t.Fatalf("profile unique lookup returned %+v, %+v and %v", value, visible, err)
		}
	}
	checkUniqueRow(client.SelectByByCode(ctx, actor, profile_record.SelectByByCodeQuery{Code: "alias"}, projection))
	checkUniqueRow(client.SelectByByOwnerCode(ctx, actor, profile_record.SelectByByOwnerCodeQuery{TenantId: "alpha", Code: input.Code}, projection))
	secretKey := profile_record.SelectByBySecretCodeQuery{Secret: input.Secret, Code: input.Code}
	if _, _, err := client.SelectByBySecretCode(ctx, actor, secretKey, projection); coded_error.ResolveErrorCode(err) != coded_error.CodeUnauthorized {
		t.Fatalf("protected map-model unique key returned %v", err)
	}
	onlyLabels := profile_record_api.NewProjection(false)
	onlyLabels.Labels = true
	checkUniqueRow(client.SelectByBySecretCode(ctx, &tenantActor{super: true}, secretKey, onlyLabels))
	if _, _, err := client.SelectByByOwnerCode(ctx, actor, profile_record.SelectByByOwnerCodeQuery{TenantId: "beta", Code: "foreign-code"}, projection); coded_error.ResolveErrorCode(err) != coded_error.CodeNotFound {
		t.Fatalf("cross-tenant profile compound lookup returned %v", err)
	}
	for _, code := range []string{"malformed\x00", "broaden"} {
		if _, _, err := client.SelectByByCode(ctx, actor, profile_record.SelectByByCodeQuery{Code: code}, projection); coded_error.ResolveErrorCode(err) != coded_error.CodeInvalidRequest {
			t.Fatalf("invalid profile unique lookup %q returned %v", code, err)
		}
	}

	audit, work := bindings["audit"], bindings["work"]
	var storedCounts map[string]int64
	err = audit.Pool.QueryRow(ctx, "SELECT counts FROM "+pgx.Identifier{audit.Schema, "profile_records"}.Sanitize()+" WHERE id=$1", created.Id).
		Scan(&storedCounts)
	if err != nil || !maps.Equal(storedCounts, input.Counts) {
		t.Fatalf("audit schema stored profile counts %v and %v", storedCounts, err)
	}
	var presentInWork bool
	err = work.Pool.QueryRow(ctx, "SELECT pg_catalog.to_regclass($1) IS NOT NULL",
		pgx.Identifier{work.Schema, "profile_records"}.Sanitize()).Scan(&presentInWork)
	if err != nil || presentInWork {
		t.Fatalf("profile table was created in the work schema: %t and %v", presentInWork, err)
	}
}

func fixtureMongo(t *testing.T, ctx context.Context) *mongo.Database {
	t.Helper()
	connection := os.Getenv("FORGE_TEST_MIXED_MONGO_URI")
	uri, err := url.Parse(connection)
	if err != nil || uri.Scheme != "mongodb" || uri.Hostname() != "127.0.0.1" || uri.Port() == "" ||
		uri.User != nil || uri.Path != "" || uri.RawQuery != "" || uri.Fragment != "" {
		t.Fatal("expected a single disposable loopback MongoDB endpoint")
	}
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(connection))
	if err != nil {
		t.Fatal(err)
	}
	db := client.Database(fmt.Sprintf("forge_mixed_%d", time.Now().UnixNano()))
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := db.Drop(cleanup); err != nil {
			t.Errorf("drop disposable MongoDB database %q: %v", db.Name(), err)
		}
		if err := client.Disconnect(cleanup); err != nil {
			t.Errorf("disconnect disposable MongoDB client: %v", err)
		}
	})
	if err := client.Ping(ctx, nil); err != nil {
		t.Fatal(err)
	}
	return db
}
