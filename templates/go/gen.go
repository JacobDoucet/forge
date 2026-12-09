package model_template_go

import (
	"embed"
	"go/format"
	"slices"
	"strings"
	"errors"
	"fmt"

	"github.com/JacobDoucet/forge/templates"
	"github.com/JacobDoucet/forge/types"
	"github.com/JacobDoucet/forge/utils"
)

//go:embed mutation/*.go.tmpl
var mutationSources embed.FS

type GenParams struct {
	Registry types.Registry
	OutDir   string
	PkgRoot  string
	MongoStores []string
	RequirePostgresComposition bool
	postgresTestSupport bool
}

func Gen(params GenParams) ([]templates.OutFile, error) {
	objects := params.Registry.ListObjects()
	hasMongo := slices.ContainsFunc(objects, func(obj types.Object) bool {
		return obj.HasCollectionType(types.CollectionTypeMongo)
	})
	for _, collection := range params.Registry.ListCollections() {
		if collection.Type == string(types.CollectionTypeMongo) &&
			(collection.Store != "" || len(params.MongoStores) != 0) &&
			!slices.Contains(params.MongoStores, collection.Store) {
			return nil, fmt.Errorf("collection %q has no configured MongoDB store for %q", collection.Name, collection.Store)
		}
	}

	var outFiles []templates.OutFile
	schema, bindings, err := renderPostgresBootstrap(params.Registry, params.PkgRoot)
	if err != nil {
		return nil, fmt.Errorf("generate PostgreSQL schema bootstrap: %w", err)
	}
	if schema != nil {
		values, err := format.Source([]byte(postgresValueSource))
		if err != nil {
			return nil, fmt.Errorf("generate PostgreSQL value codecs: %w", err)
		}
		outFiles = append(outFiles,
			templates.OutFile{Path: params.OutDir + "persistence/postgres_schema/schema.go", Data: schema},
			templates.OutFile{Path: params.OutDir + "internal/postgres_binding/binding.go", Data: bindings},
			templates.OutFile{Path: params.OutDir + "persistence/postgres_value/value.go", Data: values},
		)
		records, err := renderPostgresRecords(params)
		if err != nil {
			return nil, fmt.Errorf("generate PostgreSQL records: %w", err)
		}
		outFiles = append(outFiles, records...)
		actorTrace, err := renderPostgresTemplate("postgres_trace", postgresTraceTemplate, params.PkgRoot)
		if err != nil {
			return nil, fmt.Errorf("generate PostgreSQL actor trace codec: %w", err)
		}
		outFiles = append(outFiles, templates.OutFile{Path: params.OutDir + "internal/postgres_trace/trace.go", Data: actorTrace})
	}
	if slices.ContainsFunc(objects, usesOriginalMCPArguments) {
		mcpTool, err := renderPostgresTemplate("mcp_tool", mcpToolTemplate, params.PkgRoot)
		if err != nil {
			return nil, fmt.Errorf("generate MCP tool argument decoder: %w", err)
		}
		outFiles = append(outFiles, templates.OutFile{Path: params.OutDir + "internal/mcp_tool/tool.go", Data: mcpTool})
	}

	genFile := func(relPath string, newGen func(registry types.Registry) (templates.GoGeneratorFunc, error), modelCtx templates.GoTemplateContext) {
		genFunc, genErr := newGen(params.Registry)
		if genErr != nil {
			err = errors.Join(err, fmt.Errorf("failed to create generator for %s", relPath), genErr)
			return
		}

		file, genErr := genFunc(modelCtx)
		if genErr != nil {
			err = errors.Join(err, fmt.Errorf("failed to generate %s", relPath), genErr)
			return
		}
		outFiles = append(outFiles, templates.OutFile{
			Path: params.OutDir + relPath,
			Data: file,
		})
	}

	for _, e := range params.Registry.ListEnums() {
		genFile(templates.GetGoEnumPackageDirname(e)+"/value.go", NewEnumNameValueGoGenerator, templates.GoTemplateContext{
			Name:   e.Name,
			Enum:   e,
			Object: types.Object{Name: "enum" + e.Name},
		})
	}

	for _, o := range objects {
		objCtx := templates.GoTemplateContext{
			Name:    o.Name,
			Object:  o,
			PkgRoot: params.PkgRoot,
		}
		genFile(templates.GetGoPackageDirname(o)+"/model.go", NewObjModelGoGenerator, objCtx)
		genFile(templates.GetGoPackageDirname(o)+"/projection.go", NewObjModelProjectionGoGenerator, objCtx)
		// Mongo codecs also cover embedded and custom objects used by Mongo models.
		if hasMongo {
			genFile(templates.GetGoPackageDirname(o)+"/search_permissions.go", NewObjModelSearchPermissionsGoGenerator, objCtx)
			genFile(templates.GetGoPackageDirname(o)+"/projection_mongo.go", NewObjModelMongoProjectionGoGenerator, objCtx)
			genFile(templates.GetGoPackageDirname(o)+"/mongo.go", NewObjModelMongoGoGenerator, objCtx)
		}
		genFile(templates.GetGoPackageDirname(o)+"/http.go", NewObjModelHTTPGoGenerator, objCtx)

		if o.HasCollection() {
			genFile(templates.GetGoPackageDirname(o)+"/permissions.go", NewObjModelPermissionsGoGenerator, objCtx)
			genFile(templates.GetGoPackageDirname(o)+"_api/with_permissions.go", NewObjModelApiWithPermissionsGoGenerator, objCtx)
			genFile(templates.GetGoPackageDirname(o)+"_api/model.go", NewObjModelApiModelGoGenerator, objCtx)
			genFile(templates.GetGoPackageDirname(o)+"_api/unimplemented.go", NewObjModelApiUnimplementedGoGenerator, objCtx)
			genFile(templates.GetGoPackageDirname(o)+"_api/http.go", NewObjModelApiHTTPGoGenerator, objCtx)
			if utils.LCC(o.Name) != "event" {
				genFile(templates.GetGoPackageDirname(o)+"/events.go", NewObjModelEventsGoGenerator, objCtx)
			}
		}
		if o.HasCollectionType(types.CollectionTypeMongo) {
			fields, fieldErr := genMutationFields(o, params.Registry)
			if fieldErr != nil {
				err = errors.Join(err, fmt.Errorf("mutation fields for %s: %w", o.Name, fieldErr))
			} else {
				outFiles = append(outFiles, templates.OutFile{Path: params.OutDir + "mutation/fields/" + templates.GetGoPackageDirname(o) + "/fields.go", Data: fields})
			}
			policy, policyErr := genMutationPermissions(o, params.Registry)
			if policyErr != nil {
				err = errors.Join(err, fmt.Errorf("mutation policy for %s: %w", o.Name, policyErr))
			} else {
				outFiles = append(outFiles, templates.OutFile{Path: params.OutDir + "mutation/fields/" + templates.GetGoPackageDirname(o) + "/permissions.go", Data: policy})
			}
			mutationClient, clientErr := genMutationClient(o, params.Registry)
			if clientErr != nil {
				err = errors.Join(err, fmt.Errorf("mutation client for %s: %w", o.Name, clientErr))
			} else {
				outFiles = append(outFiles, templates.OutFile{Path: params.OutDir + templates.GetGoPackageDirname(o) + "_api/mutation.go", Data: mutationClient})
			}
			nestedLookup, lookupErr := genNestedLookup(o, params.Registry)
			if lookupErr != nil {
				err = errors.Join(err, fmt.Errorf("nested lookup for %s: %w", o.Name, lookupErr))
			} else if nestedLookup != nil {
				outFiles = append(outFiles, templates.OutFile{Path: params.OutDir + templates.GetGoPackageDirname(o) + "_api/nested_lookup.go", Data: nestedLookup})
			}
			genFile(templates.GetGoPackageDirname(o)+"_mongo/collection.go", NewObjDBMongoCollectionGoGenerator, objCtx)
			genFile(templates.GetGoPackageDirname(o)+"_mongo/model.go", NewObjMongoModelGoGenerator, objCtx)
			genFile(templates.GetGoPackageDirname(o)+"_mongo/lookup.go", NewObjMongoLookupGoGenerator, objCtx)
			genFile(templates.GetGoPackageDirname(o)+"_mongo/search.go", NewObjMongoSearchGoGenerator, objCtx)
			genFile(templates.GetGoPackageDirname(o)+"_mongo/save.go", NewObjMongoSaveGoGenerator, objCtx)
			genFile(templates.GetGoPackageDirname(o)+"_mongo/delete.go", NewObjMongoDeleteGoGenerator, objCtx)
			genFile(templates.GetGoPackageDirname(o)+"_api/mongo.go", NewObjApiMongoGoGenerator, objCtx)
			if o.HasAggregation() {
				genFile(templates.GetGoPackageDirname(o)+"_mongo/aggregate.go", NewObjMongoAggregateGoGenerator, objCtx)
			}
		}

		if o.HasHTTPMethods() {
			genFile(templates.GetGoPackageDirname(o)+"_http/handlers.go", NewObjHTTPHandlersGoGenerator, objCtx)
			genFile(templates.GetGoPackageDirname(o)+"_http/routes.go", NewObjHTTPRoutesGoGenerator, objCtx)
		}

		if o.HasMCPMethods() {
			genFile(templates.GetGoPackageDirname(o)+"_mcp/tools.go", NewObjMCPToolsGoGenerator, objCtx)
		}
	}

	genFile("permissions/actor.go", NewPermissionsActorGenerator, templates.GoTemplateContext{
		Object: types.Object{Name: "permissions"},
	})
	genFile("permissions/super.go", NewPermissionsSuperGenerator, templates.GoTemplateContext{
		Object: types.Object{Name: "permissions"},
	})

	genFile("permissions_api/fetch_actor.go", NewPermissionsApiFetchActorGenerator, templates.GoTemplateContext{})

	genFile("http_server/routes.go", NewHTTPServerRoutesGoGenerator, templates.GoTemplateContext{})
	genFile("api/model.go", NewApiModelGoGenerator, templates.GoTemplateContext{})
	if hasMongo {
		if len(params.MongoStores) == 0 {
			genFile("api/mongo.go", NewApiMongoGoGenerator, templates.GoTemplateContext{})
		} else {
			genFile("api/mongo.go", newNamedMongoApiGenerator(params.MongoStores, schema != nil), templates.GoTemplateContext{})
		}
	}

	for _, o := range objects {
		if o.HasMCPMethods() {
			genFile("mcp_register/register.go", NewMCPRegisterGoGenerator, templates.GoTemplateContext{
				Object: types.Object{Name: "mcp_register"},
			})
			break
		}
	}

	genFile("coded_error/error.go", NewCodedErrorGoGenerator, templates.GoTemplateContext{})
	genFile("utils/conv.go", NewUtilsConvGoGenerator, templates.GoTemplateContext{})

	genFile("event/interface.go", NewEventInterfaceGoGenerator, templates.GoTemplateContext{})

	coreSources := []string{"contract", "result", "access", "policy"}
	var mongoCompilerSources []string
	if hasMongo {
		coreSources = append(coreSources, "projected")
		mongoCompilerSources = []string{"compiler", "execute", "authorize", "lookup"}
	}
	for _, name := range coreSources {
		source, readErr := mutationSources.ReadFile("mutation/" + name + ".go.tmpl")
		if readErr != nil { err = errors.Join(err, readErr); continue }
		formatted, formatErr := format.Source(source)
		if formatErr != nil { err = errors.Join(err, fmt.Errorf("mutation/%s: %w", name, formatErr)); continue }
		outFiles = append(outFiles, templates.OutFile{Path: params.OutDir + "mutation/core/" + name + ".go", Data: formatted})
	}

	for _, name := range mongoCompilerSources {
		source, sourceErr := mutationSources.ReadFile("mutation/" + name + ".go.tmpl")
		if sourceErr == nil {
			source, sourceErr = format.Source([]byte(strings.ReplaceAll(strings.ReplaceAll(string(source), "FORGE_PKG_ROOT/mutation\"", "FORGE_PKG_ROOT/mutation/core\""), "FORGE_PKG_ROOT/", strings.TrimSuffix(params.Registry.GetGoPkgRoot(), "/") + "/")))
		}
		if sourceErr != nil {
			err = errors.Join(err, fmt.Errorf("mutation compiler/%s: %w", name, sourceErr))
		} else {
			outFiles = append(outFiles, templates.OutFile{Path: params.OutDir + "mutation/mongocompiler/" + name + ".go", Data: source})
		}
	}

	typedSource, typedErr := mutationSources.ReadFile("mutation/typed.go.tmpl")
	if typedErr == nil {
		typedSource, typedErr = format.Source([]byte(strings.ReplaceAll(string(typedSource), "FORGE_PKG_ROOT/", strings.TrimSuffix(params.Registry.GetGoPkgRoot(), "/") + "/")))
	}
	if typedErr != nil {
		err = errors.Join(err, fmt.Errorf("typed mutation API: %w", typedErr))
	} else {
		outFiles = append(outFiles, templates.OutFile{Path: params.OutDir + "mutation/typed.go", Data: typedSource})
	}
	return outFiles, err
}
