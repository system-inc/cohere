package settings_chain

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/testing/written_project"
)

// A library's own repository keeps no tsconfig reaching itself, and is recognized by its tree, or by the tsconfig of
// the project it is checked out in mapping its alias onto it (#c8hbhd2). The markers and directories, at the root of
// each repository, as nexus, Base and Structure hold them, and a project's tsconfig mounting its nexus-project where
// every project mounts it.
const (
	nexusMarkerPath         = "source/capabilities/Capability.ts"
	baseMarkerPath          = "source/foundation/module/BaseModule.ts"
	baseMarker              = "export class BaseModule {}\n"
	baseModulesPath         = "source/modules/Modules.ts"
	newerBaseMarkerPath     = "source/module/BaseModule.ts"
	newerBaseWorkerPath     = "source/worker/BaseWorkerRuntime.ts"
	structureMarkerPath     = "source/services/network/NetworkService.ts"
	structureComponentsPath = "source/components/Button.tsx"
	structureThemePath      = "source/theme/Theme.ts"
	nexusProjectDirectory   = "libraries/nexus-project"
	nexusProjectMount       = `{"compilerOptions": {"paths": {"@nexus-project/*": ["./libraries/nexus-project/*"]}}}`
)

// readAt reads the chain of the repository at nested below root, as a run at root loads it: with nested as the project
// and root as the project it is nested in. An empty nested reads root's own, as the run's own settings are read.
func readAt(test *testing.T, root string, nested string) []settings_file.Layer {
	test.Helper()
	if nested == "" {
		return readProject(test, root)
	}
	directory := filepath.Join(root, filepath.FromSlash(nested))
	layers, readLayersError := ReadLayers(settings_file.PathIn(directory), directory, root, nil)
	if readLayersError != nil {
		test.Fatal(readLayersError)
	}
	return layers
}

// detectionAt is the detection readAt's chain ends in, failing the test when the repository was not looked up.
func detectionAt(test *testing.T, root string, nested string) (*settings_file.Detection, []settings_file.Layer) {
	test.Helper()
	layers := readAt(test, root, nested)
	detection := layers[len(layers)-1].Detection
	if detection == nil {
		test.Fatalf("%s was not looked up: %v", nested, layerPaths(layers))
	}
	return detection, layers
}

// baseTree is Base's repository at its root: BaseModule and a file in its modules layer, which makes that directory,
// with whatever else the case adds.
func baseTree(extra map[string]string) map[string]string {
	files := map[string]string{
		baseMarkerPath:  baseMarker,
		baseModulesPath: "export const modules = 1;\n",
	}
	for name, contents := range extra {
		files[name] = contents
	}
	return files
}

// newerBaseTree is the repository of a Base with no foundation folder: BaseModule, a file in its modules layer and one
// in its worker folder, which makes each directory, with whatever else the case adds.
func newerBaseTree(extra map[string]string) map[string]string {
	files := map[string]string{
		newerBaseMarkerPath: baseMarker,
		baseModulesPath:     "export const modules = 1;\n",
		newerBaseWorkerPath: "export class BaseWorkerRuntime {}\n",
	}
	for name, contents := range extra {
		files[name] = contents
	}
	return files
}

// structureTree is Structure's repository at its root: NetworkService and a file in its components and its theme,
// which makes each directory, with whatever else the case adds.
func structureTree(extra map[string]string) map[string]string {
	files := map[string]string{
		structureMarkerPath:     structureModule,
		structureComponentsPath: "export const button = 1;\n",
		structureThemePath:      "export const theme = 1;\n",
	}
	for name, contents := range extra {
		files[name] = contents
	}
	return files
}

// ownDetection is the detection of the project at root's own settings file, failing the test when its chain can't be
// read or names its own sets.
func ownDetection(test *testing.T, root string) (*settings_file.Detection, []settings_file.Layer) {
	test.Helper()
	layers := readProject(test, root)
	detection := layers[len(layers)-1].Detection
	if detection == nil {
		test.Fatalf("the project was not looked up: %v", layerPaths(layers))
	}
	return detection, layers
}

// nexus's own repository, with no tsconfig, is recognized by the function its capabilities are declared through at its
// root, with a settings file naming no `extends` and with none at all, and takes nexus's own set.
func TestNexussOwnRepositoryIsRecognizedByItsMarker(test *testing.T) {
	test.Parallel()
	for why, settings := range map[string]string{
		"Cohere.ts names none":  typeScriptSettings("{}"),
		"there is no Cohere.ts": "",
	} {
		files := map[string]string{nexusMarkerPath: nexusModule}
		if settings != "" {
			files[settings_file.FileName] = settings
		}
		root := written_project.Files(test, files)
		detection, layers := ownDetection(test, root)
		if detection.Found == nil || detection.Found.Recognition.Marker != nexusMarkerPath {
			test.Fatalf("%s: nexus's own repository was not recognized by its marker: %+v", why, detection.Found)
		}
		if extended := layers[len(layers)-1].Extended; !slices.Equal(extended, []string{"cohere:system-inc/nexus"}) {
			test.Errorf("%s: the repository extends %v, want cohere:system-inc/nexus", why, extended)
		}
		want := "extends cohere:system-inc/nexus, since " + nexusMarkerPath + " exports defineCapability, and " + why
		if account := detection.Account(); account != want {
			test.Errorf("%s: the account reads %q, want %q", why, account, want)
		}
		if !settings_file.InOurTiers(settings_file.SourcesOfLayers(layers)) {
			test.Errorf("%s: nexus's own repository is not in our tiers", why)
		}
	}
}

// A Capability.ts at the root that declares defineCapability some other way, a class among them, is a look-alike, and
// recognizes nothing.
func TestALookAlikeCapabilityIsNotNexussRepository(test *testing.T) {
	test.Parallel()
	for _, module := range []string{
		"export class defineCapability {}\n",
		"export const defineCapability = (): void => {};\n",
		"function defineCapability(): void {}\n",
	} {
		root := written_project.Files(test, map[string]string{
			settings_file.FileName: typeScriptSettings("{}"),
			nexusMarkerPath:        module,
		})
		if detection, _ := ownDetection(test, root); detection.Found != nil {
			test.Errorf("a Capability.ts reading %q was recognized as %+v", module, detection.Found)
		}
	}
}

// Base's own repository is recognized by BaseModule at the root of its foundation layer with its modules layer beside
// it, and takes Base's own set. The account names the marker and the directory.
func TestBasesOwnRepositoryIsRecognizedByItsMarkerAndDirectory(test *testing.T) {
	test.Parallel()
	root := written_project.Files(test, baseTree(map[string]string{settings_file.FileName: typeScriptSettings("{}")}))
	detection, layers := ownDetection(test, root)
	if detection.Found == nil || detection.Found.Recognition.Library != "Base" {
		test.Fatalf("Base's own repository was not recognized: %+v", detection.Found)
	}
	if extended := layers[len(layers)-1].Extended; !slices.Equal(extended, []string{"cohere:system-inc/base-library"}) {
		test.Errorf("the repository extends %v, want cohere:system-inc/base-library", extended)
	}
	want := "extends cohere:system-inc/base-library, since " + baseMarkerPath + " exports BaseModule and " +
		"source/modules is a directory, and Cohere.ts names none"
	if account := detection.Account(); account != want {
		test.Errorf("the account reads %q, want %q", account, want)
	}
}

// A Base with no foundation folder is recognized by the same class in source/module, with its modules layer and its
// worker folder beside it, and takes the same set, with a Cohere.ts naming no `extends` and with none.
func TestABaseWithNoFoundationFolderIsRecognizedToo(test *testing.T) {
	test.Parallel()
	for why, settings := range map[string]string{
		"Cohere.ts names none":  typeScriptSettings("{}"),
		"there is no Cohere.ts": "",
	} {
		files := newerBaseTree(nil)
		if settings != "" {
			files[settings_file.FileName] = settings
		}
		detection, layers := ownDetection(test, written_project.Files(test, files))
		if detection.Found == nil || detection.Found.Recognition.Marker != newerBaseMarkerPath {
			test.Fatalf("%s: a Base with no foundation folder was not recognized: %+v", why, detection.Found)
		}
		want := []string{"cohere:system-inc/base-library"}
		if extended := layers[len(layers)-1].Extended; !slices.Equal(extended, want) {
			test.Errorf("%s: the repository extends %v, want %v", why, extended, want)
		}
		wantAccount := "extends cohere:system-inc/base-library, since " + newerBaseMarkerPath + " exports BaseModule " +
			"and source/modules and source/worker are directories, and " + why
		if account := detection.Account(); account != wantAccount {
			test.Errorf("%s: the account reads %q, want %q", why, account, wantAccount)
		}
	}
}

// Somebody else's framework may keep a BaseModule in source/module beside a source/modules, so without Base's worker
// folder, or with a BaseModule that is no class, the tree is not Base's repository.
func TestSomebodyElsesBaseModuleIsNotBasesRepository(test *testing.T) {
	test.Parallel()
	for name, files := range map[string]map[string]string{
		"source/worker missing": {
			newerBaseMarkerPath: baseMarker,
			baseModulesPath:     "export const modules = 1;\n",
		},
		"source/modules missing": {
			newerBaseMarkerPath: baseMarker,
			newerBaseWorkerPath: "export class BaseWorkerRuntime {}\n",
		},
		"BaseModule an interface": newerBaseTree(map[string]string{
			newerBaseMarkerPath: "export interface BaseModule {\n    name: string;\n}\n",
		}),
	} {
		files[settings_file.FileName] = typeScriptSettings("{}")
		root := written_project.Files(test, files)
		if detection, _ := ownDetection(test, root); detection.Found != nil {
			test.Errorf("%s: the tree was recognized as %+v", name, detection.Found)
		}
	}
}

// A tree with Base's modules layer beside a source/foundation that is not Base's is not Base's repository, as a project
// on Base may have: one holding no BaseModule.ts, and one whose BaseModule.ts declares BaseModule as a function, as a
// value holding a class, or as an interface.
func TestALookAlikeFoundationIsNotBasesRepository(test *testing.T) {
	test.Parallel()
	for name, files := range map[string]map[string]string{
		"no BaseModule.ts": {
			"source/foundation/module/Module.ts": "export class Module {}\n",
		},
		"BaseModule a function": {
			baseMarkerPath: "export function BaseModule(): void {}\n",
		},
		"BaseModule a value holding a class": {
			baseMarkerPath: "export const BaseModule = class {};\n",
		},
		"BaseModule an interface": {
			baseMarkerPath: "export interface BaseModule {\n    name: string;\n}\n",
		},
	} {
		tree := baseTree(files)
		if _, replaced := files[baseMarkerPath]; !replaced {
			delete(tree, baseMarkerPath)
		}
		tree[settings_file.FileName] = typeScriptSettings("{}")
		root := written_project.Files(test, tree)
		if detection, _ := ownDetection(test, root); detection.Found != nil {
			test.Errorf("%s: the tree was recognized as %+v", name, detection.Found)
		}
	}
}

// Base's own repository maps @nexus onto the nexus it vendors, so nexus's `paths` row matches it too, and the tree row,
// tried first, is the one that recognizes it: it takes base-library, never the sets of a project on nexus.
func TestATreeRowWinsOverAPathsRowThatAlsoMatches(test *testing.T) {
	test.Parallel()
	root := written_project.Files(test, baseTree(map[string]string{
		settings_file.FileName:               typeScriptSettings("{}"),
		"tsconfig.json":                      `{"compilerOptions": {"paths": {"@nexus/*": ["./libraries/nexus/*"]}}}`,
		"libraries/nexus/" + nexusMarkerPath: nexusModule,
	}))
	detection, layers := ownDetection(test, root)
	if detection.Found == nil || detection.Found.Recognition.Library != "Base" ||
		detection.Found.Recognition.Marker != baseMarkerPath {
		test.Fatalf("Base's repository mapping @nexus was not recognized by Base's tree row: %+v", detection.Found)
	}
	if extended := layers[len(layers)-1].Extended; !slices.Equal(extended, []string{"cohere:system-inc/base-library"}) {
		test.Errorf("the repository extends %v, want cohere:system-inc/base-library", extended)
	}
}

// A marker that can't be looked at, its folder unreadable, refuses the load by the marker's path rather than reading
// as absent: absent would drop the repository to the detected sets, which hold fewer of the library's rules, and the
// run could pass where the library's set fails.
func TestAMarkerThatCannotBeLookedAtRefusesTheLoad(test *testing.T) {
	test.Parallel()
	root := written_project.Files(test, map[string]string{
		settings_file.FileName: typeScriptSettings("{}"),
		nexusMarkerPath:        nexusModule,
	})
	folder := filepath.Join(root, "source", "capabilities")
	if chmodError := os.Chmod(folder, 0o000); chmodError != nil {
		test.Fatal(chmodError)
	}
	// Registered after the temporary directory's own removal, so it runs first and the removal can reach the folder.
	test.Cleanup(func() {
		if chmodError := os.Chmod(folder, 0o755); chmodError != nil {
			test.Error(chmodError)
		}
	})
	marker := filepath.Join(root, filepath.FromSlash(nexusMarkerPath))
	if _, statError := os.Stat(marker); statError == nil {
		test.Fatalf("a folder at mode 000 still lets %s be looked at, so this machine can't make the stat fail", marker)
	}
	_, readLayersError := ReadLayers(settings_file.PathIn(root), "", "", nil)
	if readLayersError == nil || !strings.Contains(readLayersError.Error(), marker) {
		test.Fatalf("a marker that can't be looked at loads with %v, want a refusal naming %s", readLayersError, marker)
	}
}

// A module a `paths` row resolves to that can't be looked at, its folder unreadable, refuses the load by its path, as a
// tree row's marker does, rather than reading as absent: absent would miss the row and drop the project to the
// detected sets, which hold fewer of the library's rules, and the run could pass where the library's set fails.
func TestAPathsRowsModuleThatCannotBeLookedAtRefusesTheLoad(test *testing.T) {
	test.Parallel()
	root := written_project.Files(test, ownLayout(map[string]string{
		settings_file.FileName: typeScriptSettings("{}"),
		structureModulePath:    structureModule,
	}))
	module := filepath.Join(root, filepath.FromSlash(structureModulePath))
	folder := filepath.Dir(module)
	if chmodError := os.Chmod(folder, 0o000); chmodError != nil {
		test.Fatal(chmodError)
	}
	// Registered after the temporary directory's own removal, so it runs first and the removal can reach the folder.
	test.Cleanup(func() {
		if chmodError := os.Chmod(folder, 0o755); chmodError != nil {
			test.Error(chmodError)
		}
	})
	if _, statError := os.Stat(module); statError == nil {
		test.Fatalf("a folder at mode 000 still lets %s be looked at, so this machine can't make the stat fail", module)
	}
	_, readLayersError := ReadLayers(settings_file.PathIn(root), "", "", nil)
	if readLayersError == nil || !strings.Contains(readLayersError.Error(), folder) ||
		!strings.Contains(readLayersError.Error(), "paths") {
		test.Fatalf("a paths row's module that can't be looked at loads with %v, want a refusal naming %s",
			readLayersError, folder)
	}
}

// The tsconfig of the project a repository is nested in, and every file it extends, which the nexus-project row read,
// are tree inputs of the nested repository, present or absent: a run under --tsconfig builds its program from another
// file, so nothing else declares where the alias maps.
func TestTheEnclosingTsconfigChainIsATreeInputOfTheNestedRepository(test *testing.T) {
	test.Parallel()
	for name, testCase := range map[string]struct {
		files map[string]string
		want  []string
	}{
		"extended": {
			files: map[string]string{
				"tsconfig.json": `{"extends": "./libraries/base/TypeScript.jsonc"}`,
				"libraries/base/TypeScript.jsonc": `{"compilerOptions": {"paths": ` +
					`{"@nexus-project/*": ["../../libraries/nexus-project/*"]}}}`,
			},
			want: []string{"tsconfig.json", "libraries/base/TypeScript.jsonc"},
		},
		"absent": {
			files: map[string]string{},
			want:  []string{"tsconfig.json"},
		},
	} {
		testCase.files[nexusProjectDirectory+"/"+settings_file.FileName] = typeScriptSettings("{}")
		root := written_project.Files(test, testCase.files)
		detection, _ := detectionAt(test, root, nexusProjectDirectory)
		inputs := detection.TreeInputs()
		for _, want := range testCase.want {
			if !slices.Contains(inputs, filepath.Join(root, filepath.FromSlash(want))) {
				test.Errorf("%s: %s is not a tree input of the nested repository: %v", name, want, inputs)
			}
		}
	}
}

// A tree with BaseModule where Base keeps it, and source/modules missing, or a file where the directory would be, is
// not Base's repository.
func TestABaseModuleWithoutBasesModulesIsNotBasesRepository(test *testing.T) {
	test.Parallel()
	for name, files := range map[string]map[string]string{
		"source/modules missing": {
			settings_file.FileName: typeScriptSettings("{}"),
			baseMarkerPath:         baseMarker,
		},
		"source/modules a file": {
			settings_file.FileName: typeScriptSettings("{}"),
			baseMarkerPath:         baseMarker,
			"source/modules":       "not a directory\n",
		},
	} {
		root := written_project.Files(test, files)
		if detection, _ := ownDetection(test, root); detection.Found != nil {
			test.Errorf("%s: the tree was recognized as %+v", name, detection.Found)
		}
	}
}

// Structure's own repository, with no tsconfig, is recognized by NetworkService at its root with its components and
// its theme beside it, with a settings file naming no `extends` and with none at all, and takes Structure's own set.
// The account names the marker and the directories.
func TestStructuresOwnRepositoryIsRecognizedByItsMarkerAndDirectories(test *testing.T) {
	test.Parallel()
	for why, settings := range map[string]string{
		"Cohere.ts names none":  typeScriptSettings("{}"),
		"there is no Cohere.ts": "",
	} {
		files := structureTree(nil)
		if settings != "" {
			files[settings_file.FileName] = settings
		}
		root := written_project.Files(test, files)
		detection, layers := ownDetection(test, root)
		if detection.Found == nil || detection.Found.Recognition.Library != "Structure" ||
			detection.Found.Recognition.Marker != structureMarkerPath {
			test.Fatalf("%s: Structure's own repository was not recognized by its marker: %+v", why, detection.Found)
		}
		if extended := layers[len(layers)-1].Extended; !slices.Equal(
			extended,
			[]string{"cohere:system-inc/structure-library"},
		) {
			test.Errorf("%s: the repository extends %v, want cohere:system-inc/structure-library", why, extended)
		}
		want := "extends cohere:system-inc/structure-library, since " + structureMarkerPath + " exports " +
			"NetworkService and source/components and source/theme are directories, and " + why
		if account := detection.Account(); account != want {
			test.Errorf("%s: the account reads %q, want %q", why, account, want)
		}
		if !settings_file.InOurTiers(settings_file.SourcesOfLayers(layers)) {
			test.Errorf("%s: Structure's own repository is not in our tiers", why)
		}
	}
}

// A NetworkService.ts at the root that declares NetworkService as a function, or a tree missing Structure's theme or
// holding a file where its components would be, is a look-alike, and recognizes nothing.
func TestALookAlikeNetworkServiceIsNotStructuresRepository(test *testing.T) {
	test.Parallel()
	for name, files := range map[string]map[string]string{
		"NetworkService a function": structureTree(map[string]string{
			structureMarkerPath: "export function NetworkService(): void {}\n",
		}),
		"source/theme missing": {
			structureMarkerPath:     structureModule,
			structureComponentsPath: "export const button = 1;\n",
		},
		"source/components a file": {
			structureMarkerPath: structureModule,
			"source/components": "not a directory\n",
			structureThemePath:  "export const theme = 1;\n",
		},
	} {
		files[settings_file.FileName] = typeScriptSettings("{}")
		root := written_project.Files(test, files)
		if detection, _ := ownDetection(test, root); detection.Found != nil {
			test.Errorf("%s: the tree was recognized as %+v", name, detection.Found)
		}
	}
}

// A project on Structure reaches NetworkService below libraries/structure, never at its own root, so Structure's tree
// row is tried on it, finds no marker, and the `paths` row takes it: the tree row's marker and directories are among
// the tree inputs, absent, and the project gets the Structure chain rather than Structure's own set.
func TestAProjectOnStructureMissesTheTreeRowAndTakesThePathsRow(test *testing.T) {
	test.Parallel()
	root := written_project.Files(test, ownLayout(map[string]string{
		settings_file.FileName:                           typeScriptSettings("{}"),
		structureModulePath:                              structureModule,
		"libraries/structure/" + structureComponentsPath: "export const button = 1;\n",
		"libraries/structure/" + structureThemePath:      "export const theme = 1;\n",
	}))
	detection, layers := ownDetection(test, root)
	if detection.Found == nil || detection.Found.Recognition.Specifier == "" ||
		detection.Found.Recognition.Library != "Structure" {
		test.Fatalf("the project on Structure was not recognized by Structure's paths row: %+v", detection.Found)
	}
	want := []string{"cohere:react", "cohere:next", "cohere:tailwind", "cohere:system-inc/structure"}
	if extended := layers[len(layers)-1].Extended; !slices.Equal(extended, want) {
		test.Errorf("the project extends %v, want %v", extended, want)
	}
	inputs := detection.TreeInputs()
	for _, tried := range []string{structureMarkerPath, "source/components", "source/theme"} {
		if !slices.Contains(inputs, filepath.Join(root, filepath.FromSlash(tried))) {
			test.Errorf("Structure's tree row was not tried on the project's root, %s missing from %v", tried, inputs)
		}
	}
}

// A repository nested in a project whose own tsconfig maps @nexus-project onto it is the shared code the alias names,
// and takes nexus-project's set, with a Cohere.ts naming no `extends` and with none, as a nexus-project keeps. The
// mapping may come from a file the tsconfig extends, as a Base project's comes from Base's TypeScript.jsonc. The
// enclosing tsconfig is no source of the nested chain: it is the run's own, an input of every run already.
func TestARepositoryTheRunsAliasMapsOntoIsTheNexusProject(test *testing.T) {
	test.Parallel()
	for name, files := range map[string]map[string]string{
		"Cohere.ts names none": {
			"tsconfig.json": nexusProjectMount,
			nexusProjectDirectory + "/" + settings_file.FileName: typeScriptSettings("{}"),
		},
		"there is no Cohere.ts": {
			"tsconfig.json": `{"extends": "./libraries/base/TypeScript.jsonc"}`,
			"libraries/base/TypeScript.jsonc": `{"compilerOptions": {"paths": ` +
				`{"@nexus-project/*": ["../../libraries/nexus-project/*"]}}}`,
			nexusProjectDirectory + "/source/Index.ts": "export const index = 1;\n",
		},
	} {
		root := written_project.Files(test, files)
		detection, layers := detectionAt(test, root, nexusProjectDirectory)
		if detection.Found == nil || detection.Found.Recognition.AliasRoot != "@nexus-project" {
			test.Fatalf("%s: the repository the alias maps onto was not recognized: %+v", name, detection.Found)
		}
		if extended := layers[len(layers)-1].Extended; !slices.Equal(
			extended,
			[]string{"cohere:system-inc/nexus-project"},
		) {
			test.Errorf("%s: the repository extends %v, want cohere:system-inc/nexus-project", name, extended)
		}
		want := "extends cohere:system-inc/nexus-project, since the enclosing project's tsconfig maps " +
			"@nexus-project/* here, and " + name
		if account := detection.Account(); account != want {
			test.Errorf("%s: the account reads %q, want %q", name, account, want)
		}
		relative := func(path string) string { return relativeTo(test, root, path) }
		if outcome := detection.Outcome(relative); outcome != "nexus-project alias @nexus-project/* "+
			nexusProjectDirectory {
			test.Errorf("%s: the outcome reads %q, want the alias and the root it resolved to", name, outcome)
		}
		for _, source := range settings_file.SourcesOfLayers(layers) {
			if filepath.Dir(source) == root || strings.HasSuffix(source, "TypeScript.jsonc") {
				test.Errorf("%s: the enclosing tsconfig chain is a source of the nested chain: %s", name, source)
			}
		}
	}
}

// The project mounting the shared code is never taken for it: its own alias resolves below its root, and its own
// detection names no enclosing project to ask. Nor is a project whose own tsconfig maps the alias onto itself, read as
// the run's own: only the project a repository is nested in names it.
func TestTheRunsOwnProjectIsNeverTheNexusProject(test *testing.T) {
	test.Parallel()
	for _, tsconfig := range []string{
		nexusProjectMount,
		`{"compilerOptions": {"paths": {"@nexus-project/*": ["./*"]}}}`,
	} {
		root := written_project.Files(test, map[string]string{
			"tsconfig.json":                            tsconfig,
			settings_file.FileName:                     typeScriptSettings("{}"),
			nexusProjectDirectory + "/source/Index.ts": "export const index = 1;\n",
		})
		if detection, _ := ownDetection(test, root); detection.Found != nil {
			test.Errorf("the run's own project, its tsconfig reading %s, was recognized as %+v", tsconfig,
				detection.Found)
		}
	}
}

// A nested repository the run's alias doesn't reach is not the nexus-project: one beside the mount, one the alias
// reaches only through a more particular pattern, and one an intermediate repository's tsconfig maps the alias onto
// while the run's own maps nothing there.
func TestANestedRepositoryTheAliasDoesNotReachIsNotTheNexusProject(test *testing.T) {
	test.Parallel()
	for name, testCase := range map[string]struct {
		files  map[string]string
		nested string
	}{
		"beside the mount": {
			files:  map[string]string{"tsconfig.json": nexusProjectMount},
			nested: "libraries/other",
		},
		"a more particular pattern": {
			files: map[string]string{
				"tsconfig.json": `{"compilerOptions": {"paths": ` +
					`{"@nexus-project/source/*": ["./libraries/nexus-project/source/*"]}}}`,
			},
			nested: nexusProjectDirectory,
		},
		"an intermediate repository's mapping": {
			files: map[string]string{
				"tsconfig.json": `{"compilerOptions": {"paths": {"@base/*": ["./libraries/base/*"]}}}`,
				"libraries/base/tsconfig.json": `{"compilerOptions": {"paths": ` +
					`{"@nexus-project/*": ["./libraries/nexus-project/*"]}}}`,
			},
			nested: "libraries/base/libraries/nexus-project",
		},
	} {
		testCase.files[testCase.nested+"/"+settings_file.FileName] = typeScriptSettings("{}")
		root := written_project.Files(test, testCase.files)
		if detection, _ := detectionAt(test, root, testCase.nested); detection.Found != nil {
			test.Errorf("%s: %s was recognized as %+v", name, testCase.nested, detection.Found)
		}
	}
}

// relativeTo is path from root, slash-separated, failing the test when it lies outside root.
func relativeTo(test *testing.T, root string, path string) string {
	test.Helper()
	relative, relativeError := filepath.Rel(root, path)
	if relativeError != nil || strings.HasPrefix(relative, "..") {
		test.Fatalf("%s is not below %s", path, root)
	}
	return filepath.ToSlash(relative)
}

// A library's own repository whose Cohere.ts names a set in `extends` keeps what it wrote: nothing is looked up, and
// none of the library's sets is applied over it, for each of the four rows.
func TestAWrittenSetIsNeverOverriddenByTheLibrarysOwnRow(test *testing.T) {
	test.Parallel()
	settings := typeScriptSettings("{ extends: ['cohere:typescript'] }")
	for name, testCase := range map[string]struct {
		files  map[string]string
		nested string
	}{
		"nexus":         {files: map[string]string{nexusMarkerPath: nexusModule}},
		"Base":          {files: baseTree(nil)},
		"newer Base":    {files: newerBaseTree(nil)},
		"Structure":     {files: structureTree(nil)},
		"nexus-project": {files: map[string]string{"tsconfig.json": nexusProjectMount}, nested: nexusProjectDirectory},
	} {
		testCase.files[filepath.ToSlash(filepath.Join(testCase.nested, settings_file.FileName))] = settings
		root := written_project.Files(test, testCase.files)
		layers := readAt(test, root, testCase.nested)
		if detection := layers[len(layers)-1].Detection; detection != nil {
			test.Errorf("%s: the repository was looked up though its Cohere.ts names a set: %+v", name, detection)
		}
		if paths := layerPaths(layers); slices.ContainsFunc(paths, func(path string) bool {
			return strings.HasPrefix(path, settings_file.OurTierPrefix)
		}) {
			test.Errorf("%s: a library's set was applied over the written extends: %v", name, paths)
		}
	}
}

// Base's Cohere.ts holding only overrides names no `extends`, so Base's repository takes its set, and the file reads
// after it, overrides and all, so the overrides apply on top.
func TestBasesOverridesOnlyCohereTsReadsOverItsSet(test *testing.T) {
	test.Parallel()
	root := written_project.Files(test, baseTree(map[string]string{
		settings_file.FileName: typeScriptSettings("{ overrides: [{ files: ['source/modules/**'], reason: 'The " +
			"modules layer is stepped through with the debugger.', rules: { 'no-debugger': 'off' } }] }"),
	}))
	detection, layers := ownDetection(test, root)
	if detection.Found == nil || detection.Found.Recognition.Library != "Base" {
		test.Fatalf("Base's overrides-only Cohere.ts was not given Base's set: %+v", detection.Found)
	}
	own := layers[len(layers)-1]
	if own.Path != filepath.Join(root, settings_file.FileName) ||
		!slices.Equal(own.Extended, []string{"cohere:system-inc/base-library"}) {
		test.Fatalf("the chain reads %v, own layer extending %v, want Base's Cohere.ts last over its set",
			layerPaths(layers), own.Extended)
	}
	if len(own.Raw.Overrides) != 1 || own.Raw.Overrides[0].Files[0] != "source/modules/**" {
		test.Errorf("the file's overrides were not kept on the layer over the set: %+v", own.Raw.Overrides)
	}
}

// Every marker and directory a Marker row looked for is a tree input, present or absent, Base's directory and
// Structure's among them, up to the row that matched, and none is a source: a source is read as a settings file is,
// and a library's code is never keyed by its bytes.
func TestTheMarkersAndDirectoriesAreTreeInputsAndNoneIsASource(test *testing.T) {
	test.Parallel()
	for name, files := range map[string]map[string]string{
		"Base":              baseTree(map[string]string{settings_file.FileName: typeScriptSettings("{}")}),
		"newer Base":        newerBaseTree(map[string]string{settings_file.FileName: typeScriptSettings("{}")}),
		"Structure":         structureTree(map[string]string{settings_file.FileName: typeScriptSettings("{}")}),
		"no library":        {settings_file.FileName: typeScriptSettings("{}")},
		"no settings":       baseTree(nil),
		"nexus":             {settings_file.FileName: typeScriptSettings("{}"), nexusMarkerPath: nexusModule},
		"look-alike":        {settings_file.FileName: typeScriptSettings("{}"), baseMarkerPath: baseMarker},
		"an empty tsconfig": {settings_file.FileName: typeScriptSettings("{}"), "tsconfig.json": `{}`},
	} {
		root := written_project.Files(test, files)
		detection, layers := ownDetection(test, root)
		want := []string{filepath.Join(root, filepath.FromSlash(nexusMarkerPath))}
		if name != "nexus" {
			want = append(want,
				filepath.Join(root, filepath.FromSlash(baseMarkerPath)),
				filepath.Join(root, "source", "modules"),
			)
		}
		if name != "nexus" && name != "Base" && name != "no settings" {
			want = append(want,
				filepath.Join(root, filepath.FromSlash(newerBaseMarkerPath)),
				filepath.Join(root, "source", "worker"),
			)
		}
		if name != "nexus" && name != "Base" && name != "no settings" && name != "newer Base" {
			want = append(want,
				filepath.Join(root, filepath.FromSlash(structureMarkerPath)),
				filepath.Join(root, "source", "components"),
				filepath.Join(root, "source", "theme"),
			)
		}
		if inputs := detection.TreeInputs(); !slices.Equal(inputs, want) {
			test.Errorf("%s: the tree inputs read %v, want %v", name, inputs, want)
		}
		sources := settings_file.SourcesOfLayers(layers)
		for _, input := range want {
			if slices.Contains(sources, input) {
				test.Errorf("%s: %s is a source, so a cache would read it as a settings file: %v", name, input, sources)
			}
		}
	}
}

// Each row's outcome is its own, so a cache keyed on it never replays one row's verdict for another's: nexus's own
// repository and a project reaching nexus through @nexus name one library and read apart, and so do the two places a
// Base keeps its BaseModule.
func TestEachRowsOutcomeIsItsOwn(test *testing.T) {
	test.Parallel()
	outcomes := map[string]string{}
	for name, testCase := range map[string]struct {
		files  map[string]string
		nested string
	}{
		"nexus marker":     {files: map[string]string{nexusMarkerPath: nexusModule}},
		"Base marker":      {files: baseTree(nil)},
		"newer Base":       {files: newerBaseTree(nil)},
		"Structure marker": {files: structureTree(nil)},
		"nexus-project": {
			files:  map[string]string{"tsconfig.json": nexusProjectMount},
			nested: nexusProjectDirectory,
		},
		"Structure paths": {files: ownLayout(map[string]string{structureModulePath: structureModule})},
		"nexus paths": {files: map[string]string{
			"tsconfig.json": `{"compilerOptions": {"paths": {"@nexus/*": ["./nexus/*"]}}}`,
			"nexus/source/capabilities/Capability.ts": nexusModule,
		}},
		"none": {files: map[string]string{}},
	} {
		testCase.files[filepath.ToSlash(filepath.Join(testCase.nested, settings_file.FileName))] =
			typeScriptSettings("{}")
		root := written_project.Files(test, testCase.files)
		detection, _ := detectionAt(test, root, testCase.nested)
		outcome := detection.Outcome(func(path string) string { return relativeTo(test, root, path) })
		for other, otherOutcome := range outcomes {
			if otherOutcome == outcome {
				test.Errorf("%s and %s read alike, %q", name, other, outcome)
			}
		}
		outcomes[name] = outcome
	}
	if !strings.HasPrefix(outcomes["nexus marker"], "nexus marker ") ||
		outcomes["nexus-project"] != "nexus-project alias @nexus-project/* libraries/nexus-project" ||
		outcomes["nexus paths"] != "nexus nexus/source/capabilities/Capability.ts" ||
		outcomes["Structure marker"] != "Structure marker "+structureMarkerPath ||
		outcomes["Structure paths"] != "Structure "+structureModulePath {
		test.Errorf("the outcomes read %v", outcomes)
	}
}

// Every row names exactly one way it is looked for, and what that way reads: a module's export and kind for a
// Specifier or Marker row, nothing for an AliasRoot row, and directories only beside a marker.
func TestEveryRowNamesOneWayItIsLookedFor(test *testing.T) {
	test.Parallel()
	for _, recognition := range settings_file.Recognitions {
		ways := 0
		for _, way := range []string{recognition.Specifier, recognition.Marker, recognition.AliasRoot} {
			if way != "" {
				ways++
			}
		}
		if ways != 1 {
			test.Errorf("%s names %d ways it is looked for, want 1", recognition.Library, ways)
		}
		readsModule := recognition.AliasRoot == ""
		if (recognition.Export != "") != readsModule || (recognition.Kind != "") != readsModule {
			test.Errorf("%s names export %q of kind %q", recognition.Library, recognition.Export, recognition.Kind)
		}
		if len(recognition.Directories) > 0 && recognition.Marker == "" {
			test.Errorf("%s names directories and no marker", recognition.Library)
		}
	}
}
