package cmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"

	"github.com/JacobDoucet/forge/templates"
	model_template_go "github.com/JacobDoucet/forge/templates/go"
	model_template_kotlin "github.com/JacobDoucet/forge/templates/kotlin"
	model_template_ts "github.com/JacobDoucet/forge/templates/ts"
	"github.com/JacobDoucet/forge/types"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

var buildCmd = &cobra.Command{
	Use:   "build",
	Short: "Generate code from YAML model specifications",
	Long: `Build generates Go, TypeScript, and/or Kotlin code from YAML model specifications.

If a .forge.yml config file exists in the current directory (or parent directories),
it will be used for configuration. Command line flags override config file values.`,
	RunE: runBuild,
}

var (
	goOutDir      string
	goPkgRoot     string
	tsOutDir      string
	kotlinOutDir  string
	kotlinPkgRoot string
	specDir       string
	configFile    string
)

func init() {
	buildCmd.Flags().StringVarP(&configFile, "config", "c", "", "path to config file (default: .forge.yml)")
	buildCmd.Flags().StringVar(&goOutDir, "goOutDir", "", "output directory for generated Go files")
	buildCmd.Flags().StringVar(&goPkgRoot, "goPkgRoot", "", "root package for generated Go files")
	buildCmd.Flags().StringVar(&tsOutDir, "tsOutDir", "", "output directory for generated TypeScript files")
	buildCmd.Flags().StringVar(&kotlinOutDir, "kotlinOutDir", "", "output directory for generated Kotlin files")
	buildCmd.Flags().StringVar(&kotlinPkgRoot, "kotlinPkgRoot", "", "root package for generated Kotlin files")
	buildCmd.Flags().StringVar(&specDir, "specDir", "", "directory containing YAML spec files")
}

type ModelFile struct {
	Objects          []types.Object          `yaml:"objects"`
	Enums            []types.Enum            `yaml:"enums"`
	Permissions      types.PermissionsDef    `yaml:"permissions"`
	Errors           []types.CustomError     `yaml:"errors"`
	Events           []string                `yaml:"events"`
	EventPermissions types.ObjectPermissions `yaml:"eventPermissions"`
}

func runBuild(cmd *cobra.Command, args []string) error {
	// Load config file if it exists
	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("failed to get current directory: %w", err)
	}

	var config *Config
	var configPath string

	if configFile != "" {
		// Explicit config file specified
		config, err = loadConfigFile(configFile)
		if err != nil {
			return fmt.Errorf("failed to load config file: %w", err)
		}
		configPath = configFile
	} else {
		// Look for config file in current or parent directories
		config, configPath, err = LoadConfig(cwd)
		if err != nil {
			return fmt.Errorf("failed to load config file: %w", err)
		}
	}

	// Apply config file values (command line flags take precedence)
	if config != nil {
		configDir := filepath.Dir(configPath)
		fmt.Printf("Using config file: %s\n", configPath)

		// Check version requirement
		if config.ForgeVersion != "" {
			shouldContinue, err := CheckAndUpdateVersion(config.ForgeVersion)
			if err != nil {
				return err
			}
			if !shouldContinue {
				return nil
			}
		}

		// Resolve relative paths from config file location
		if specDir == "" && config.SpecDir != "" {
			specDir = resolvePath(configDir, config.SpecDir)
		}
		if config.Go != nil {
			if goOutDir == "" && config.Go.OutDir != "" {
				goOutDir = resolvePath(configDir, config.Go.OutDir)
			}
			if goPkgRoot == "" && config.Go.PkgRoot != "" {
				goPkgRoot = config.Go.PkgRoot
			}
		}
		if config.TypeScript != nil {
			if tsOutDir == "" && config.TypeScript.OutDir != "" {
				tsOutDir = resolvePath(configDir, config.TypeScript.OutDir)
			}
		}
		if config.Kotlin != nil {
			if kotlinOutDir == "" && config.Kotlin.OutDir != "" {
				kotlinOutDir = resolvePath(configDir, config.Kotlin.OutDir)
			}
			if kotlinPkgRoot == "" && config.Kotlin.PkgRoot != "" {
				kotlinPkgRoot = config.Kotlin.PkgRoot
			}
		}
	}

	// Validate required fields
	if specDir == "" {
		return fmt.Errorf("specDir is required (set via --specDir flag or in .forge.yml)")
	}

	shouldGenGo := goOutDir != "" || goPkgRoot != ""
	shouldGenTS := tsOutDir != ""
	shouldGenKotlin := kotlinOutDir != "" || kotlinPkgRoot != ""

	if !shouldGenGo && !shouldGenTS && !shouldGenKotlin {
		return fmt.Errorf("at least one output must be specified (--goOutDir, --tsOutDir, or --kotlinOutDir, or in .forge.yml)")
	}

	goOutDir = sanitizePath(goOutDir)
	goPkgRoot = sanitizePath(goPkgRoot)
	tsOutDir = sanitizePath(tsOutDir)
	kotlinOutDir = sanitizePath(kotlinOutDir)

	// ensure out dir
	if goOutDir != "" {
		if err := os.MkdirAll(goOutDir, 0755); err != nil {
			return fmt.Errorf("failed to create Go output directory: %w", err)
		}
	}

	// Check if spec directory exists
	if _, err := os.Stat(specDir); os.IsNotExist(err) {
		return fmt.Errorf("spec directory %s does not exist", specDir)
	}

	// Read files from the spec directory
	files, err := os.ReadDir(specDir)
	if err != nil {
		return fmt.Errorf("failed to read spec directory: %w", err)
	}

	var topology *types.PersistenceTopology
	if config != nil {
		topology = config.Persistence
	}
	var topologyObjects []types.Object

	modelRegistry := types.NewRegistry(goPkgRoot, kotlinPkgRoot)
	if topology != nil {
		modelRegistry = types.NewRegistryWithStores(goPkgRoot, kotlinPkgRoot, topology.Stores)
	}

	actorRoleObj := types.Object{
		Name: "ActorRole",
		Fields: []types.Field{
			{
				Name: "role",
				Type: "Role",
			},
		},
	}

	for _, file := range files {
		if file.IsDir() {
			continue
		}

		filename := file.Name()
		if !isYAMLFile(filename) {
			continue
		}

		fmt.Println("Reading file for actor check", filename)
		data, err := os.ReadFile(filepath.Join(specDir, filename))
		if err != nil {
			return fmt.Errorf("failed to read file %s: %w", filename, err)
		}

		var objDef ModelFile
		if err = yaml.Unmarshal(data, &objDef); err != nil {
			return fmt.Errorf("failed to parse YAML file %s: %w", filename, err)
		}

		if topology != nil {
			topologyObjects = append(topologyObjects, objDef.Objects...)
		}
		for _, o := range objDef.Objects {
			if err = modelRegistry.RegisterIfActor(o); err != nil {
				return fmt.Errorf("failed to register actor from %s: %w", filename, err)
			}
		}
	}

	boundCollections := make(map[string]types.Collection)
	var mongoStores []string
	var hasPostgres bool
	if topology != nil {
		bindings, err := topology.ResolveBindings(topologyObjects)
		if err != nil {
			return fmt.Errorf("invalid persistence topology: %w", err)
		}
		for store, engine := range topology.Stores {
			if engine == types.StorePostgres {
				hasPostgres = true
				continue
			}
			mongoStores = append(mongoStores, store)
		}
		sort.Strings(mongoStores)
		if hasPostgres && !shouldGenGo {
			return fmt.Errorf("PostgreSQL named stores require Go generation")
		}
		if hasPostgres && shouldGenKotlin {
			return fmt.Errorf("PostgreSQL named stores currently support Go and TypeScript output")
		}
		for _, binding := range bindings {
			if hasPostgres && binding.Model == "Event" && binding.Collection.Type != string(types.StoreMongo) {
				return fmt.Errorf("PostgreSQL named stores currently require Event in a MongoDB store")
			}
			boundCollections[binding.Model] = binding.Collection
		}
	}

	modelTypes := make(map[string]struct{})
	var eventPermissions *types.ObjectPermissions

	for _, file := range files {
		if file.IsDir() {
			continue
		}

		filename := file.Name()
		if !isYAMLFile(filename) {
			continue
		}

		fmt.Println("Reading file", filename)
		data, err := os.ReadFile(filepath.Join(specDir, filename))
		if err != nil {
			return fmt.Errorf("failed to read file %s: %w", filename, err)
		}

		var objDef ModelFile
		if err = yaml.Unmarshal(data, &objDef); err != nil {
			return fmt.Errorf("failed to parse YAML file %s: %w", filename, err)
		}

		if err = modelRegistry.RegisterPermissions(&actorRoleObj, objDef.Permissions); err != nil {
			return fmt.Errorf("failed to register permissions from %s: %w", filename, err)
		}

		for _, e := range objDef.Enums {
			if err := modelRegistry.RegisterEnum(e); err != nil {
				return fmt.Errorf("failed to register enum %s from %s: %w", e.Name, filename, err)
			}
		}

		for _, o := range objDef.Objects {
			if collection, ok := boundCollections[o.Name]; ok {
				o.Collection = []types.Collection{collection}
			}
			if err := modelRegistry.RegisterObject(o); err != nil {
				return fmt.Errorf("failed to register object %s from %s: %w", o.Name, filename, err)
			}
			if o.HasCollection() {
				modelTypes[o.Name] = struct{}{}
			}
		}

		for _, e := range objDef.Errors {
			if err := modelRegistry.RegisterError(e); err != nil {
				return fmt.Errorf("failed to register error %s from %s: %w", e.Name, filename, err)
			}
		}

		for _, e := range objDef.Events {
			if err := modelRegistry.RegisterEvent(e); err != nil {
				return fmt.Errorf("failed to register event %s from %s: %w", e, filename, err)
			}
		}

		if len(objDef.EventPermissions.Read) != 0 {
			if eventPermissions != nil {
				return fmt.Errorf("multiple event permissions found")
			}
			eventPermissions = &objDef.EventPermissions
		}
	}

	// Register an enum for the model types
	enum := types.Enum{
		Name:   "Model",
		Type:   types.FieldTypeString,
		Values: make([]string, 0, len(modelTypes)),
	}
	for modelType := range modelTypes {
		enum.Values = append(enum.Values, modelType)
		sort.Strings(enum.Values)
	}
	if err = modelRegistry.RegisterEnum(enum); err != nil {
		return errors.Join(err, fmt.Errorf("failed to register enum %s", enum.Name))
	}

	// Register the event enums
	for _, eventEnum := range modelRegistry.GetEventEnums() {
		if err := modelRegistry.RegisterEnum(eventEnum); err != nil {
			return errors.Join(err, fmt.Errorf("failed to register event enum %s", eventEnum.Name))
		}
	}

	// Register the event objects
	for _, eventObj := range modelRegistry.GetEventObjects(eventPermissions) {
		if collection, ok := boundCollections[eventObj.Name]; ok {
			eventObj.Collection = []types.Collection{collection}
		}
		if err := modelRegistry.RegisterObject(eventObj); err != nil {
			return errors.Join(err, fmt.Errorf("failed to register event object %s", eventObj.Name))
		}
	}

	// Register the actorRole object
	if err := modelRegistry.RegisterObject(actorRoleObj); err != nil {
		return fmt.Errorf("failed to register ActorRole object: %w", err)
	}

	if err = modelRegistry.BuildRefs(); err != nil {
		return errors.Join(err, fmt.Errorf("failed to build refs"))
	}

	if err = modelRegistry.ApplyExtendedRolePermissions(); err != nil {
		return errors.Join(err, fmt.Errorf("failed to apply extended role permissions"))
	}

	fmt.Println("Validating spec...")
	if err = modelRegistry.Validate(); err != nil {
		return fmt.Errorf("validation failed: %w", err)
	}
	if topology != nil {
		if err := validateNamedMongoReferences(modelRegistry); err != nil {
			return err
		}
	}
	fmt.Println("Successfully validated spec")

	fmt.Println("Generating models...")

	var outFiles []templates.OutFile

	if shouldGenGo {
		if goOutDir == "" {
			return fmt.Errorf("goOutDir is required when generating Go code")
		}
		if goPkgRoot == "" {
			return fmt.Errorf("goPkgRoot is required when generating Go code")
		}
		goFiles, err := model_template_go.Gen(model_template_go.GenParams{
			Registry:    modelRegistry,
			OutDir:      goOutDir,
			MongoStores: mongoStores,
			PkgRoot:     goPkgRoot,
		})
		if err != nil {
			return errors.Join(err, fmt.Errorf("failed to generate Go files"))
		}
		if hasPostgres {
			rootClient := filepath.Join(goOutDir, "api", "postgres.go")
			if !slices.ContainsFunc(goFiles, func(file templates.OutFile) bool {
				return filepath.Clean(file.Path) == rootClient
			}) {
				return fmt.Errorf("PostgreSQL named stores require supported scalar Go models without PostgreSQL HTTP or MCP write methods")
			}
		}
		outFiles = append(outFiles, goFiles...)
	}

	if shouldGenTS {
		muiTier := "community"
		if config != nil && config.TypeScript != nil {
			muiTier = string(config.TypeScript.GetMuiTier())
		}
		tsFiles, err := model_template_ts.Gen(model_template_ts.GenParams{
			Registry: modelRegistry,
			OutDir:   tsOutDir,
			MuiTier:  muiTier,
		})
		if err != nil {
			return errors.Join(err, fmt.Errorf("failed to generate TypeScript files"))
		}
		outFiles = append(outFiles, tsFiles...)
	}

	if shouldGenKotlin {
		kotlinFiles, err := model_template_kotlin.Gen(model_template_kotlin.GenParams{
			Registry: modelRegistry,
			OutDir:   kotlinOutDir,
			PkgRoot:  kotlinPkgRoot,
		})
		if err != nil {
			return errors.Join(err, fmt.Errorf("failed to generate Kotlin files"))
		}
		outFiles = append(outFiles, kotlinFiles...)
	}

	for _, f := range outFiles {
		fileDir := filepath.Dir(f.Path)
		if err := os.MkdirAll(fileDir, 0755); err != nil {
			return errors.Join(err, fmt.Errorf("failed to create directory %s", fileDir))
		}
		if err := os.WriteFile(f.Path, f.Data, 0644); err != nil {
			return errors.Join(err, fmt.Errorf("failed to write file %s", f.Path))
		}
	}

	fmt.Printf("✓ Generated %d files\n", len(outFiles))
	return nil
}

func sanitizePath(path string) string {
	if path != "" && path[len(path)-1] != '/' {
		path += "/"
	}
	return path
}

func isYAMLFile(filename string) bool {
	ext := filepath.Ext(filename)
	return ext == ".yaml" || ext == ".yml"
}
