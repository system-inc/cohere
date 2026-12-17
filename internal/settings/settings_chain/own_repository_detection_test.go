package settings_chain

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/testing/written_project"
)

// A library's own repository keeps no tsconfig reaching itself, and is recognized by its tree, or by the tsconfig of
// the project it is checked out in mapping its alias onto it (#c8hbhd2). The markers and directories, at the root of
// each repository, as nexus and Base hold them, and a project's tsconfig mounting its nexus-project where every
// project mounts it.
const (
	nexusMarkerPath       = "source/capabilities/Capability.ts"
	baseMarkerPath        = "source/foundation/module/BaseModule.ts"
	baseMarker            = "export class BaseModule {}\n"
	baseApiPath           = "source/api/Api.ts"
	baseModulesPath       = "source/modules/Modules.ts"
	nexusProjectDirectory = "libraries/nexus-project"
	nexusProjectMount     = `{"compilerOptions": {"paths": {"@nexus-project/*": ["./libraries/nexus-project/*"]}}}`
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

// baseTree is Base's repository at its root: BaseModule and a file in each of its other two layers, which makes each
// directory, with whatever else the case adds.
func baseTree(extra map[string]string) map[string]string {
	files := map[string]string{
		baseMarkerPath:  baseMarker,
		baseApiPath:     "export const api = 1;\n",
		baseModulesPath: "export const modules = 1;\n",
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

// Base's own repository is recognized by BaseModule at the root of its foundation layer with its api and modules
// layers beside it, and takes Base's own set. The account names the marker and the directories.
func TestBasesOwnRepositoryIsRecognizedByItsMarkerAndDirectories(test *testing.T) {
	test.Parallel()
	root := written_project.Files(test, baseTree(map[string]string{settings_file.FileName: typeScriptSettings("{}")}))
	detection, layers := ownDetection(test, root)
	if detection.Found == nil || detection.Found.Recognition.Library != "Base" {
		test.Fatalf("Base's own repository was not recognized: %+v", detection.Found)
	}
	if extended := layers[len(layers)-1].Extended; !slices.Equal(extended, []string{"cohere:system-inc/base-library"}) {
		test.Errorf("the repository extends %v, want cohere:system-inc/base-library", extended)
	}
	want := "extends cohere:system-inc/base-library, since " + baseMarkerPath + " exports BaseModule and source/api " +
		"and source/modules are directories, and Cohere.ts names none"
	if account := detection.Account(); account != want {
		test.Errorf("the account reads %q, want %q", account, want)
	}
}

// A tree with BaseModule where Base keeps it, and source/modules missing, or a file where the directory would be, is
// not Base's repository.
func TestABaseModuleWithoutBasesDirectoriesIsNotBasesRepository(test *testing.T) {
	test.Parallel()
	for name, files := range map[string]map[string]string{
		"source/modules missing": {
			settings_file.FileName: typeScriptSettings("{}"),
			baseMarkerPath:         baseMarker,
			baseApiPath:            "export const api = 1;\n",
		},
		"source/modules a file": {
			settings_file.FileName: typeScriptSettings("{}"),
			baseMarkerPath:         baseMarker,
			baseApiPath:            "export const api = 1;\n",
			"source/modules":       "not a directory\n",
		},
	} {
		root := written_project.Files(test, files)
		if detection, _ := ownDetection(test, root); detection.Found != nil {
			test.Errorf("%s: the tree was recognized as %+v", name, detection.Found)
		}
	}
}

// A repository nested in a project whose own tsconfig maps @nexus-project onto it is the shared code the alias names,
// and takes nexus-project's set, with a Cohere.ts naming no `extends` and with none, as a nexus-project keeps. The
// mapping may come from a file the tsconfig extends, as api's comes from Base's TypeScript.jsonc. The enclosing
// tsconfig is no source of the nested chain: it is the run's own, an input of every run already.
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
// none of the library's sets is applied over it, for each of the three rows.
func TestAWrittenSetIsNeverOverriddenByTheLibrarysOwnRow(test *testing.T) {
	test.Parallel()
	settings := typeScriptSettings("{ extends: ['cohere:typescript'] }")
	for name, testCase := range map[string]struct {
		files  map[string]string
		nested string
	}{
		"nexus":         {files: map[string]string{nexusMarkerPath: nexusModule}},
		"Base":          {files: baseTree(nil)},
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
		settings_file.FileName: typeScriptSettings("{ overrides: [{ files: ['source/api/**'], reason: 'The api " +
			"layer is stepped through with the debugger.', rules: { 'no-debugger': 'off' } }] }"),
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
	if len(own.Raw.Overrides) != 1 || own.Raw.Overrides[0].Files[0] != "source/api/**" {
		test.Errorf("the file's overrides were not kept on the layer over the set: %+v", own.Raw.Overrides)
	}
}

// Every marker and directory a Marker row looked for is a tree input, present or absent, Base's directories among
// them, and none is a source: a source is read as a settings file is, and a library's code is never keyed by its
// bytes.
func TestTheMarkersAndDirectoriesAreTreeInputsAndNoneIsASource(test *testing.T) {
	test.Parallel()
	for name, files := range map[string]map[string]string{
		"Base":              baseTree(map[string]string{settings_file.FileName: typeScriptSettings("{}")}),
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
				filepath.Join(root, "source", "api"),
				filepath.Join(root, "source", "modules"),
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
// repository and a project reaching nexus through @nexus name one library and read apart.
func TestEachRowsOutcomeIsItsOwn(test *testing.T) {
	test.Parallel()
	stable := func(path string) string { return filepath.Base(filepath.Dir(path)) + "/" + filepath.Base(path) }
	outcomes := map[string]string{}
	for name, testCase := range map[string]struct {
		files  map[string]string
		nested string
	}{
		"nexus marker":  {files: map[string]string{nexusMarkerPath: nexusModule}},
		"Base marker":   {files: baseTree(nil)},
		"nexus-project": {files: map[string]string{"tsconfig.json": nexusProjectMount}, nested: nexusProjectDirectory},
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
		outcome := detection.Outcome(stable)
		for other, otherOutcome := range outcomes {
			if otherOutcome == outcome {
				test.Errorf("%s and %s read alike, %q", name, other, outcome)
			}
		}
		outcomes[name] = outcome
	}
	if !strings.HasPrefix(outcomes["nexus marker"], "nexus marker ") ||
		outcomes["nexus-project"] != "nexus-project alias @nexus-project/* libraries/nexus-project" ||
		outcomes["nexus paths"] != "nexus capabilities/Capability.ts" {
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
