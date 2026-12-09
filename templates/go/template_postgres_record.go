package model_template_go

import (
	"bytes"
	_ "embed"
	"fmt"
	"go/format"
	"maps"
	"slices"
	"strconv"
	"strings"
	"text/template"

	"github.com/JacobDoucet/forge/internal/postgres"
	"github.com/JacobDoucet/forge/templates"
	"github.com/JacobDoucet/forge/types"
	"github.com/JacobDoucet/forge/utils"
)

//go:embed postgres_record/scalar.go.tmpl
var postgresScalarTemplate string

//go:embed postgres_record/insert.go.tmpl
var postgresInsertTemplate string

//go:embed postgres_array/array.go.tmpl
var postgresArraySource string

//go:embed postgres_trace/trace.go.tmpl
var postgresTraceTemplate string

//go:embed postgres_json_map/map.go.tmpl
var postgresJSONMapTemplate string

//go:embed postgres_trace/audit.go.tmpl
var postgresAuditTemplate string

func renderPostgresTemplate(name, source string, data any) ([]byte, error) {
	tmpl, err := template.New(name).Funcs(template.FuncMap{"quote": strconv.Quote}).Parse(source)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if err := tmpl.Execute(&out, data); err != nil {
		return nil, err
	}
	return format.Source(out.Bytes())
}

type postgresRecordField struct {
	Name, GoName, Type, LogicalType, Codec, EnumPackage, DocumentPackage string
	Required, Array, Map, DocumentList                                   bool
}

type postgresRecordPlan struct {
	InsertColumnCount                            int
	Package, ValuesImport, Table, Columns        string
	AuditImport                                  string
	BindingImport                                string
	StoreName, TableName                         string
	Imports                                      []string
	Fields                                       []postgresRecordField
	HasArrays, HasScalars, HasMaps, HasDocuments bool
	SupportsInsert                               bool
}

func renderPostgresRecords(params GenParams) ([]templates.OutFile, error) {
	tables, err := postgres.Plan(params.Registry)
	if err != nil {
		return nil, err
	}
	tmpl, err := template.New("postgres_record").Funcs(template.FuncMap{"quote": strconv.Quote}).Parse(postgresScalarTemplate)
	if err != nil {
		return nil, err
	}
	var files []templates.OutFile
	var rootModels []postgresRootModel
	if len(tables) != 0 {
		compiler, err := renderPostgresTemplate("postgres_predicate", postgresPredicateCompilerTemplate, params.PkgRoot)
		if err != nil {
			return nil, fmt.Errorf("render PostgreSQL predicate compiler: %w", err)
		}
		patch, err := renderPostgresTemplate("postgres_patch", postgresPatchTemplate, params.PkgRoot)
		if err != nil {
			return nil, fmt.Errorf("render PostgreSQL patch executor: %w", err)
		}
		authorize, err := renderPostgresTemplate("postgres_patch_authorization", postgresPatchAuthorizationTemplate, params.PkgRoot)
		if err != nil {
			return nil, fmt.Errorf("render PostgreSQL patch authorization: %w", err)
		}
		identity, err := genPostgresActorIdentity(params)
		if err != nil {
			return nil, fmt.Errorf("render PostgreSQL actor identity: %w", err)
		}
		scope, err := renderPostgresTemplate("postgres_authorization_scope", postgresScopeTemplate, params.PkgRoot)
		if err != nil {
			return nil, fmt.Errorf("render PostgreSQL authorization scope: %w", err)
		}
		snapshot, err := renderPostgresTemplate("postgres_actor_snapshot", postgresActorSnapshotTemplate, params.PkgRoot)
		if err != nil {
			return nil, fmt.Errorf("render PostgreSQL actor snapshot: %w", err)
		}
		read, err := renderPostgresTemplate("postgres_read", postgresReadTemplate, params.PkgRoot)
		if err != nil {
			return nil, fmt.Errorf("render PostgreSQL record lookup: %w", err)
		}
		deleteExecutor, err := renderPostgresTemplate("postgres_delete", postgresDeleteTemplate, params.PkgRoot)
		if err != nil {
			return nil, fmt.Errorf("render PostgreSQL deletion: %w", err)
		}
		capabilities, err := renderPostgresTemplate("postgres_patch_fields", postgresPatchFieldsTemplate, nil)
		if err != nil {
			return nil, fmt.Errorf("render PostgreSQL mutation field capabilities: %w", err)
		}
		files = append(files,
			templates.OutFile{Path: params.OutDir + "mutation/scalar_patch.go", Data: capabilities},
			templates.OutFile{Path: params.OutDir + "internal/postgres_patch/authorize.go", Data: authorize},
			templates.OutFile{Path: params.OutDir + "internal/postgres_auth/identity.go", Data: identity},
			templates.OutFile{Path: params.OutDir + "internal/postgres_auth/scope.go", Data: scope},
			templates.OutFile{Path: params.OutDir + "internal/postgres_auth/snapshot.go", Data: snapshot},
			templates.OutFile{Path: params.OutDir + "internal/postgres_read/read.go", Data: read},
			templates.OutFile{Path: params.OutDir + "internal/postgres_delete/delete.go", Data: deleteExecutor},
			templates.OutFile{Path: params.OutDir + "internal/postgres_predicate/compile.go", Data: compiler},
			templates.OutFile{Path: params.OutDir + "internal/postgres_patch/patch.go", Data: patch},
		)
	}
	var hasArrays, hasMaps bool
	embedded := make(map[string]postgresDocumentPlan)
	var audit *postgresAuditPlan
	for _, table := range tables {
		plannedAudit, err := planPostgresAudit(params, table)
		if err != nil {
			return nil, fmt.Errorf("model %q: %w", table.Model, err)
		}
		if audit == nil {
			audit = &plannedAudit
		}
		record, err := planPostgresRecord(params, table, embedded)
		if err != nil {
			return nil, fmt.Errorf("model %q: %w", table.Model, err)
		}
		record.BindingImport = params.PkgRoot + "internal/postgres_binding"
		columnCount := 1 + len(record.Fields) + len(plannedAudit.Fields)
		record.InsertColumnCount = columnCount
		record.SupportsInsert = columnCount == len(table.Columns) && len(table.Junctions) == 0
		var out bytes.Buffer
		if err := tmpl.Execute(&out, record); err != nil {
			return nil, fmt.Errorf("model %q: %w", table.Model, err)
		}
		source, err := format.Source(out.Bytes())
		if err != nil {
			return nil, fmt.Errorf("model %q: %w", table.Model, err)
		}
		path := params.OutDir + "internal/postgres_record/" + record.Package + "/scalar.go"
		files = append(files, templates.OutFile{Path: path, Data: source})
		insert, err := renderPostgresTemplate("postgres_insert", postgresInsertTemplate, record)
		if err != nil {
			return nil, fmt.Errorf("model %q insert: %w", table.Model, err)
		}
		insertPath := params.OutDir + "internal/postgres_record/" + record.Package + "/insert.go"
		files = append(files, templates.OutFile{Path: insertPath, Data: insert})
		createPlan, err := planPostgresCreate(params, table, record, embedded)
		if err != nil {
			return nil, fmt.Errorf("model %q authorized PostgreSQL create plan: %w", table.Model, err)
		}
		predicatePlan, err := planPostgresPredicate(params, table, record, createPlan)
		if err != nil {
			return nil, fmt.Errorf("plan %q predicates: %w", table.Model, err)
		}
		predicatePlan.AuditFields = plannedAudit.Fields
		predicatePlan.SearchDocuments = planPostgresSearchDocuments(table, record, embedded, params.Registry)
		predicatePlan.SearchDocumentNormalize = slices.ContainsFunc(predicatePlan.SearchDocuments, func(field postgresSearchDocumentField) bool {
			return field.Normalize != "" && field.Normalize != "nil"
		})
		documentImports := make(map[string]bool)
		for _, field := range predicatePlan.SearchDocuments {
			if field.EnumPackage != "" {
				documentImports[params.PkgRoot+field.EnumPackage] = true
			}
			if field.StorageType != "" && len(field.Path) > 0 && strings.Count(field.Name, ".") == len(field.Path) {
				root, _, _ := strings.Cut(field.Name, ".")
				predicatePlan.HasPageParents = predicatePlan.HasPageParents || len(field.Parents) > 0
				if field.StorageType == "time.Time" {
					documentImports["time"] = true
				}
				accessors := make([]string, 0, len(field.Path)+1)
				accessors = append(accessors, utils.UCC(root))
				for _, component := range field.Path {
					accessors = append(accessors, utils.UCC(component))
				}
				member := postgresPageMember{
					Name: field.Name, Root: utils.UCC(root), Accessor: utils.UCC(field.Path[len(field.Path)-1]), Required: field.Required, PublicInt: field.PublicInt,
					StorageType: field.StorageType, Normalize: field.Normalize, Parents: field.Parents, Depth: len(field.Parents),
					SQL: field.SQL, Path: field.Path, Kind: postgresPageMemberKind(field.Type), ModelPath: strings.Join(accessors, "."),
				}
				if field.ListElements || field.MapElements {
					member.ListElements, member.MapElements = field.ListElements, field.MapElements
					member.ReadRules = mutationGroupLiteral(field.Read)
					predicatePlan.HasListPageMembers = predicatePlan.HasListPageMembers || field.ListElements
					predicatePlan.HasMapPageMembers = predicatePlan.HasMapPageMembers || field.MapElements
				}
				switch {
				case field.JSONMap:
					member.Kind, member.Map = "object", true
					member.StorageType, member.ElementType = "map[string]*"+field.StorageType, field.StorageType
					predicatePlan.HasPageMaps = true
					predicatePlan.HasPlainSearchMaps = predicatePlan.HasPlainSearchMaps || !field.PublicInt
					predicatePlan.HasSearchIntMaps = predicatePlan.HasSearchIntMaps || field.PublicInt
				case field.JSONList:
					member.Kind = "array"
					member.StorageType, member.ElementType = "[]"+field.StorageType, field.StorageType
					predicatePlan.HasSearchIntLists = predicatePlan.HasSearchIntLists || field.PublicInt
				}
				predicatePlan.HasObjectPageMembers = predicatePlan.HasObjectPageMembers || (!member.ListElements && !member.MapElements)
				predicatePlan.HasPageCollections = predicatePlan.HasPageCollections || member.ElementType != ""
				if member.Kind == "" {
					return nil, fmt.Errorf("model %q has no PostgreSQL projection kind for %q", table.Model, field.Name)
				}
				predicatePlan.PageMembers = append(predicatePlan.PageMembers, member)
			}
		}
		predicatePlan.SearchDocumentImports = slices.Sorted(maps.Keys(documentImports))
		model, found := params.Registry.Get(table.Model)
		if !found {
			return nil, fmt.Errorf("missing PostgreSQL model %q", table.Model)
		}
		for _, field := range templates.ListAllIndexFields(model) {
			parent, child, _ := strings.Cut(field.Name, ".")
			if child != "at" {
				continue
			}
			audit := slices.IndexFunc(predicatePlan.AuditFields, func(audit postgresAuditField) bool { return audit.Name == parent })
			if audit == -1 {
				continue
			}
			if predicatePlan.EmbeddedSorts == nil {
				predicatePlan.EmbeddedSorts = make(map[string]string)
			}
			predicatePlan.EmbeddedSorts[field.Name] = postgresAuditTimeSort(predicatePlan.AuditFields[audit].SQL)
		}
		predicate, err := renderPostgresTemplate("postgres_predicate_model", postgresPredicateModelTemplate, predicatePlan)
		if err != nil {
			return nil, fmt.Errorf("model %q predicate: %w", table.Model, err)
		}
		mutationFields, err := renderPostgresMutationFields(predicatePlan)
		if err != nil {
			return nil, fmt.Errorf("model %q mutation fields: %w", table.Model, err)
		}
		files = append(files,
			templates.OutFile{Path: params.OutDir + "internal/postgres_record/" + record.Package + "/predicate.go", Data: predicate},
			templates.OutFile{Path: params.OutDir + "mutation/fields/" + record.Package + "/fields.go", Data: mutationFields},
		)
		read, err := renderPostgresTemplate("postgres_read_model", postgresReadModelTemplate, predicatePlan)
		if err != nil {
			return nil, fmt.Errorf("model %q read by ID: %w", table.Model, err)
		}
		files = append(files, templates.OutFile{Path: params.OutDir + "internal/postgres_record/" + record.Package + "/read.go", Data: read})
		deleteByID, err := renderPostgresTemplate("postgres_delete_model", postgresDeleteModelTemplate, predicatePlan)
		if err != nil {
			return nil, fmt.Errorf("model %q delete by ID: %w", table.Model, err)
		}
		files = append(files, templates.OutFile{Path: params.OutDir + "internal/postgres_record/" + record.Package + "/delete.go", Data: deleteByID})
		filter, err := renderPostgresSearchFilter(params, model, predicatePlan)
		if err != nil {
			return nil, fmt.Errorf("model %q search filter: %w", table.Model, err)
		}
		files = append(files, templates.OutFile{Path: params.OutDir + record.Package + "_api/postgres_search_filter.go", Data: filter})
		policy, err := genPostgresPatchPolicy(params, model, predicatePlan.HasLegacyUpdateCollections())
		if err != nil {
			return nil, fmt.Errorf("model %q patch policy: %w", table.Model, err)
		}
		files = append(files, templates.OutFile{Path: params.OutDir + "internal/postgres_record/" + record.Package + "/patch_policy.go", Data: policy})
		if createPlan != nil {
			create, err := renderPostgresTemplate("postgres_create", postgresCreateTemplate, *createPlan)
			if err != nil {
				return nil, fmt.Errorf("model %q authorized PostgreSQL create: %w", table.Model, err)
			}
			batch, err := renderPostgresTemplate("postgres_batch_create", postgresBatchCreateTemplate, predicatePlan)
			if err != nil {
				return nil, fmt.Errorf("model %q authorized PostgreSQL batch creation: %w", table.Model, err)
			}
			apiPath := params.OutDir + record.Package + "_api/"
			files = append(files,
				templates.OutFile{Path: apiPath + "postgres_create.go", Data: create},
				templates.OutFile{Path: apiPath + "batch_create.go", Data: batch},
			)
		}
		supportsLookup := record.SupportsInsert && !record.HasArrays && !record.HasMaps && !record.HasDocuments
		supportsSearch := record.SupportsInsert && len(model.ListRefFields()) == 0 &&
			supportsPostgresSearchDocuments(record, predicatePlan.PageMembers, embedded)
		if supportsSearch && record.HasDocuments {
			nested, err := renderPostgresNestedLookups(params, model, table, predicatePlan, utils.LCC(table.Model))
			if err != nil {
				return nil, fmt.Errorf("model %q PostgreSQL nested lookup: %w", table.Model, err)
			}
			if nested != nil {
				files = append(files, templates.OutFile{Path: params.OutDir + record.Package + "_api/nested_lookup.go", Data: nested})
			}
		}
		supportsSearchIDLookup := supportsSearch && !supportsLookup
		var uniqueLookups []postgresUniqueLookup
		supportsArrayLookups := record.HasArrays && !record.HasMaps && !record.HasDocuments
		if supportsSearch && (supportsLookup || supportsArrayLookups || len(predicatePlan.LegacyUpdateMaps) != 0) {
			uniqueLookups = planPostgresUniqueLookups(table.Indexes, predicatePlan.Fields)
		}
		if supportsLookup || supportsSearch {
			lookup, err := renderPostgresTemplate("postgres_lookup_client", postgresLookupClientTemplate, struct {
				postgresPredicatePlan
				Resource                                               string
				SupportsLookup, SupportsSearchIDLookup, SupportsSearch bool
				UniqueLookups                                          []postgresUniqueLookup
			}{
				postgresPredicatePlan:  predicatePlan,
				Resource:               utils.LCC(table.Model),
				SupportsLookup:         supportsLookup,
				SupportsSearchIDLookup: supportsSearchIDLookup,
				SupportsSearch:         supportsSearch,
				UniqueLookups:          uniqueLookups,
			})
			if err != nil {
				return nil, fmt.Errorf("model %q PostgreSQL read client: %w", table.Model, err)
			}
			name := "legacy_search.go"
			if supportsLookup {
				name = "legacy_lookup.go"
			}
			files = append(files, templates.OutFile{Path: params.OutDir + record.Package + "_api/" + name, Data: lookup})
		}
		supportsUpdate := predicatePlan.HasLegacyUpdateCollections() || supportsLookup && slices.ContainsFunc(predicatePlan.Fields, func(field postgresPredicateField) bool {
			return field.Writable
		})
		if supportsUpdate {
			update, err := renderPostgresTemplate("postgres_legacy_update", postgresLegacyUpdateTemplate, struct {
				postgresPredicatePlan
				Resource string
			}{postgresPredicatePlan: predicatePlan, Resource: utils.LCC(table.Model)})
			if err != nil {
				return nil, fmt.Errorf("model %q update client: %w", table.Model, err)
			}
			files = append(files, templates.OutFile{Path: params.OutDir + record.Package + "_api/legacy_update.go", Data: update})
		}
		supportsScalarCreate := supportsLookup && createPlan != nil
		supportsScalarUpdate := supportsLookup && supportsUpdate
		supportsHTTPCollectionWrite := len(predicatePlan.LegacyUpdateArrays) != 0 || len(predicatePlan.LegacyUpdateMaps) != 0
		supportsHTTPCreate := supportsScalarCreate || createPlan != nil && supportsHTTPCollectionWrite
		supportsHTTPUpdate := supportsScalarUpdate || supportsHTTPCollectionWrite
		supportsHTTPDelete := supportsLookup || supportsSearchIDLookup && supportsHTTPCollectionWrite
		hasUnsupportedHTTPMethods := slices.ContainsFunc(model.HTTP.Methods, func(method string) bool {
			return !strings.EqualFold(method, string(types.HttpGET)) &&
				!(supportsHTTPCreate && strings.EqualFold(method, string(types.HttpPOST))) &&
				!(supportsHTTPUpdate && strings.EqualFold(method, string(types.HttpPATCH))) &&
				!(supportsHTTPDelete && strings.EqualFold(method, string(types.HttpDELETE)))
		})
		hasUnsupportedMCPMethods := slices.ContainsFunc(model.MCP.Methods, func(method string) bool {
			return !strings.EqualFold(method, string(types.MCPGet)) &&
				!strings.EqualFold(method, string(types.MCPSearch)) &&
				!(supportsScalarCreate && strings.EqualFold(method, string(types.MCPCreate))) &&
				!(supportsScalarUpdate && strings.EqualFold(method, string(types.MCPUpdate))) &&
				!(supportsLookup && strings.EqualFold(method, string(types.MCPDelete)))
		})
		supportsRootLookup := supportsLookup ||
			supportsSearchIDLookup && (record.HasArrays || len(predicatePlan.LegacyUpdateMaps) != 0 ||
				len(predicatePlan.LegacyUpdateDocuments) != 0)
		if supportsRootLookup && supportsSearch && createPlan != nil && supportsUpdate &&
			!model.HasAggregation() && !hasUnsupportedHTTPMethods && !hasUnsupportedMCPMethods &&
			hasPostgresRootLookups(model, uniqueLookups) {
			rootModels = append(rootModels, postgresRootModel{
				Model: utils.UCC(table.Model), Package: record.Package, Store: table.Store,
			})
		}
		mutationClient, err := renderPostgresTemplate("postgres_mutation_client", postgresMutationClientTemplate, struct {
			Package, PkgRoot                                                                       string
			SupportsCreate, SupportsLookup, SupportsSearchIDLookup, SupportsSearch, SupportsUpdate bool
			UniqueLookups                                                                          []postgresUniqueLookup
		}{
			Package: record.Package, PkgRoot: params.PkgRoot,
			SupportsCreate: createPlan != nil, SupportsLookup: supportsLookup, SupportsSearchIDLookup: supportsSearchIDLookup,
			SupportsSearch: supportsSearch, SupportsUpdate: supportsUpdate, UniqueLookups: uniqueLookups,
		})
		if err != nil {
			return nil, fmt.Errorf("model %q mutation client: %w", table.Model, err)
		}
		deleteClient, err := renderPostgresTemplate("postgres_delete_client", postgresDeleteClientTemplate, struct {
			Package, PkgRoot, Resource string
		}{Package: record.Package, PkgRoot: params.PkgRoot, Resource: utils.LCC(table.Model)})
		if err != nil {
			return nil, fmt.Errorf("model %q delete client: %w", table.Model, err)
		}
		files = append(files,
			templates.OutFile{Path: params.OutDir + record.Package + "_api/mutation.go", Data: mutationClient},
			templates.OutFile{Path: params.OutDir + record.Package + "_api/legacy_delete.go", Data: deleteClient},
		)
		hasArrays = hasArrays || record.HasArrays
		hasMaps = hasMaps || record.HasMaps
	}
	if audit != nil {
		source, err := renderPostgresTemplate("postgres_audit", postgresAuditTemplate, audit)
		if err != nil {
			return nil, fmt.Errorf("render PostgreSQL audit columns: %w", err)
		}
		files = append(files, templates.OutFile{Path: params.OutDir + "internal/postgres_trace/audit.go", Data: source})
	}
	if hasArrays {
		source, err := format.Source([]byte(postgresArraySource))
		if err != nil {
			return nil, fmt.Errorf("format array codec: %w", err)
		}
		files = append(files, templates.OutFile{Path: params.OutDir + "internal/postgres_array/array.go", Data: source})
	}
	for _, document := range embedded {
		hasMaps = hasMaps || document.HasMaps
	}
	if hasMaps {
		source, err := renderPostgresTemplate("postgres_json_map", postgresJSONMapTemplate, params.PkgRoot)
		if err != nil {
			return nil, fmt.Errorf("format JSONB map codec: %w", err)
		}
		files = append(files, templates.OutFile{Path: params.OutDir + "internal/postgres_json_map/map.go", Data: source})
	}
	documents, err := renderPostgresDocuments(params.OutDir, embedded)
	if err != nil {
		return nil, err
	}
	files = append(files, documents...)
	hasMongo := slices.ContainsFunc(params.Registry.ListCollections(), func(collection types.Collection) bool {
		return collection.Type == string(types.CollectionTypeMongo)
	})
	if len(rootModels) != 0 && len(rootModels) == len(tables) && hasMongo == (len(params.MongoStores) != 0) {
		root, err := renderPostgresRootClient(params, rootModels, hasMongo)
		if err != nil {
			return nil, fmt.Errorf("generate PostgreSQL root client: %w", err)
		}
		files = append(files, root...)
	}
	return files, nil
}

func planPostgresRecord(params GenParams, table postgres.Table, embedded map[string]postgresDocumentPlan) (postgresRecordPlan, error) {
	obj, ok := params.Registry.Get(table.Model)
	if !ok {
		return postgresRecordPlan{}, fmt.Errorf("missing model in registry")
	}
	record := postgresRecordPlan{
		Package:      templates.GetGoPackageDirname(obj),
		ValuesImport: params.PkgRoot + "persistence/postgres_value",
		AuditImport:  params.PkgRoot + "internal/postgres_trace",
		Table:        table.Name.SQL(),
		TableName:    table.Name.String(),
		StoreName:    table.Store,
	}
	fieldTypes := make(map[string]string, len(obj.Fields))
	for _, field := range obj.Fields {
		fieldTypes[field.Name] = field.Type
	}
	imports := make(map[string]bool)
	var columns []string
	for _, column := range table.Columns {
		name := column.Name.String()
		field := postgresRecordField{Name: name, GoName: utils.UCC(name), Required: column.Required, Array: column.Array}
		switch column.Kind {
		case postgres.CanonicalID:
			columns = append(columns, column.Name.SQL())
			continue
		case postgres.Boolean:
			field.Type = "bool"
		case postgres.Text:
			field.Type, field.Codec = "string", "Text"
		case postgres.Int32:
			field.Type = "int32"
		case postgres.Int64:
			field.Type = "int64"
		case postgres.Timestamp:
			field.Type, field.Codec = "time.Time", "Timestamp"
		case postgres.TextEnum:
			enum, ok := params.Registry.GetEnum(fieldTypes[name])
			if !ok {
				return postgresRecordPlan{}, fmt.Errorf("column %q has no registered enum", name)
			}
			field.setEnum(enum)
		case postgres.JSONObject, postgres.JSONObjectList:
			if !field.setScalarMap(params.Registry, fieldTypes[name]) {
				shape := fieldTypes[name]
				spec := types.Field{Type: shape}
				if value, isMap := spec.ParseKeyVal(); isMap {
					shape, field.Map = value, true
				} else if element, isList := spec.ParseList(); isList {
					shape, field.DocumentList = element, true
				}
				document, err := planPostgresDocument(params, shape, embedded)
				if err != nil {
					return postgresRecordPlan{}, fmt.Errorf("column %q: %w", name, err)
				}
				if document.Package == "" {
					continue
				}
				field.DocumentPackage = document.Package
				field.Type = document.Package + ".Record"
				imports[params.PkgRoot+"internal/postgres_embedded/"+document.Directory] = true
				if field.DocumentList {
					imports[params.PkgRoot+"internal/postgres_document"] = true
				}
			}
		case postgres.ReferenceID:
			continue
		default:
			return postgresRecordPlan{}, fmt.Errorf("column %q has unrecognized PostgreSQL storage kind %d", name, column.Kind)
		}
		if field.EnumPackage != "" {
			imports[params.PkgRoot+field.EnumPackage] = true
		}
		if field.Type == "time.Time" {
			imports["time"] = true
		}
		switch {
		case field.Array:
			record.HasArrays = true
			imports["slices"] = true
			imports[params.PkgRoot+"internal/postgres_array"] = true
		case field.Map:
			record.HasMaps = true
			imports[params.PkgRoot+"internal/postgres_json_map"] = true
		case field.DocumentPackage != "":
			record.HasDocuments = true
		default:
			record.HasScalars = true
		}
		record.Fields = append(record.Fields, field)
		columns = append(columns, column.Name.SQL())
	}
	record.Columns = strings.Join(columns, ", ")
	record.Imports = slices.Sorted(maps.Keys(imports))
	return record, nil
}

func postgresPageMemberKind(sqlType string) string {
	switch sqlType {
	case "pg_catalog.text", "pg_catalog.timestamptz":
		return "string"
	case "pg_catalog.bool":
		return "boolean"
	case "pg_catalog.int4", "pg_catalog.int8":
		return "number"
	case "pg_catalog.jsonb":
		return "array"
	default:
		return ""
	}
}

type postgresUniqueLookup struct {
	Method    string
	Accessors []string
}

func planPostgresUniqueLookups(indexes []postgres.Index, fields []postgresPredicateField) []postgresUniqueLookup {
	byColumn := make(map[string]string, len(fields))
	for _, field := range fields {
		byColumn[field.Name] = field.Accessor
	}

	var lookups []postgresUniqueLookup
	for _, index := range indexes {
		if !index.Unique || len(index.Keys) == 0 || !index.EqualityOnKeysImpliesPredicate() || strings.EqualFold(index.DeclaredName, "id") {
			continue
		}
		accessors := make([]string, 0, len(index.Keys))
		for _, key := range index.Keys {
			accessor, supported := byColumn[key.Column.String()]
			if !supported || len(key.JSONPath) != 0 {
				break
			}
			accessors = append(accessors, accessor)
		}
		if len(accessors) == len(index.Keys) {
			lookups = append(lookups, postgresUniqueLookup{Method: "SelectBy" + utils.UCC(index.DeclaredName), Accessors: accessors})
		}
	}
	return lookups
}

// A generated Search adapter must be able to project every leaf of
// its embedded objects through the existing typed page reader.
func supportsPostgresSearchDocuments(record postgresRecordPlan, members []postgresPageMember, embedded map[string]postgresDocumentPlan) bool {
	byPackage := make(map[string]postgresDocumentPlan, len(embedded))
	for _, document := range embedded {
		byPackage[document.Package] = document
	}
	selectable := make(map[string]bool, len(members))
	for _, member := range members {
		selectable[member.Name] = true
	}
	for _, field := range record.Fields {
		if field.DocumentPackage == "" {
			continue
		}
		if !supportsPostgresSearchObject(field.Name, byPackage[field.DocumentPackage], byPackage, selectable) {
			return false
		}
	}
	return true
}

func supportsPostgresSearchObject(path string, document postgresDocumentPlan, byPackage map[string]postgresDocumentPlan, selectable map[string]bool) bool {
	if len(document.Fields) == 0 {
		return false
	}
	for _, field := range document.Fields {
		if field.Array || strings.ContainsAny(field.Name, ".$") {
			return false
		}
		name := path + "." + field.Name
		if field.DocumentPackage != "" {
			if field.Map || field.DocumentList || !supportsPostgresSearchObject(name, byPackage[field.DocumentPackage], byPackage, selectable) {
				return false
			}
		} else if !selectable[name] {
			return false
		}
	}
	return true
}

type postgresAuditField struct {
	Name, GoName, SQL string
}

type postgresAuditPlan struct {
	ModelImport, ValuesImport, Columns string
	Fields                             []postgresAuditField
}

func planPostgresAudit(params GenParams, table postgres.Table) (postgresAuditPlan, error) {
	available := make(map[string]postgres.Column)
	for _, column := range table.Columns {
		available[column.Name.String()] = column
	}
	plan := postgresAuditPlan{
		ModelImport:  params.PkgRoot + "actor_trace",
		ValuesImport: params.PkgRoot + "persistence/postgres_value",
	}
	var columns []string
	for _, field := range types.GeneratedAuditFields(params.Registry) {
		column, ok := available[field.Name]
		if !ok || column.Kind != postgres.JSONObject || column.Required {
			return postgresAuditPlan{}, fmt.Errorf("expected a nullable JSONB audit column %q", field.Name)
		}
		columns = append(columns, column.Name.SQL())
		plan.Fields = append(plan.Fields, postgresAuditField{Name: field.Name, GoName: utils.UCC(field.Name), SQL: column.Name.SQL()})
	}
	plan.Columns = strings.Join(columns, ", ")
	return plan, nil
}

func postgresAuditTimeSort(column string) string {
	// Shift four-digit wire years by 10,000 before casting. PostgreSQL
	// has no year zero, and this Gregorian cycle preserves leap dates
	// and ordering without changing the timestamp stored or returned.
	const canonical = "^[0-9]{4}-[0-9]{2}-[0-9]{2}T(?:[01][0-9]|2[0-3]):[0-5][0-9]:[0-5][0-9](?:[.][0-9]{1,3})?Z$"
	return fmt.Sprintf(
		"CASE WHEN %[1]s IS NULL THEN NULL ELSE ('1' OPERATOR(pg_catalog.||) "+
			"COALESCE(pg_catalog.substring(pg_catalog.jsonb_extract_path_text(%[1]s, 'at'), '%[2]s'), ''))::pg_catalog.timestamptz END",
		column, canonical,
	)
}

func (field *postgresRecordField) setEnum(enum types.Enum) {
	field.EnumPackage = templates.GetGoEnumPackageDirname(enum)
	field.Type = field.EnumPackage + ".Value"
}

func (field *postgresRecordField) setScalarMap(registry types.Registry, fieldType string) bool {
	value, isMap := (types.Field{Type: fieldType}).ParseKeyVal()
	if !isMap || !field.setScalarValue(registry, value) {
		return false
	}
	field.Map = true
	return true
}

func (field *postgresRecordField) setScalarValue(registry types.Registry, value string) bool {
	switch types.FieldType(value) {
	case types.FieldTypeString:
		field.Type, field.Codec = "string", "Text"
	case types.FieldTypeTimestamp:
		field.Type, field.Codec = "time.Time", "Timestamp"
	case types.FieldTypeBool:
		field.Type = "bool"
	case types.FieldTypeInt32:
		field.Type = "int32"
	case types.FieldTypeInt, types.FieldTypeInt64:
		field.Type = "int64"
	default:
		enum, ok := registry.GetEnum(value)
		if !ok {
			return false
		}
		field.setEnum(enum)
	}
	return true
}
