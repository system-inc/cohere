package settings_file

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The modules that recognize our libraries, as the libraries hold them (#v0bpjbt), at the paths a project on
// Structure reaches them by.
const (
	structureModulePath = "libraries/structure/source/services/network/NetworkService.ts"
	structureModule     = "export class NetworkService {\n    read(): void {}\n}\n"
	nexusModulePath     = "libraries/structure/libraries/nexus/source/capabilities/Capability.ts"
	nexusModule         = "export function defineCapability(): void {}\n"
)

// projectWith writes files under a new project root, by slash path, and returns the root.
func projectWith(test *testing.T, files map[string]string) string {
	test.Helper()
	root := test.TempDir()
	for name, contents := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if createDirectoryError := os.MkdirAll(filepath.Dir(path), 0o755); createDirectoryError != nil {
			test.Fatal(createDirectoryError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	return root
}

// houseLayout is a project laid out as ours are: Structure under libraries/structure with nexus vendored inside it,
// and the tsconfig mapping both, with whatever else the case adds.
func houseLayout(extra map[string]string) map[string]string {
	files := map[string]string{
		"tsconfig.json": `{"compilerOptions": {"paths": {
			"@structure/*": ["./libraries/structure/*"],
			"@nexus/*": ["./libraries/structure/libraries/nexus/*"]
		}}}`,
	}
	for name, contents := range extra {
		files[name] = contents
	}
	return files
}

// layerPaths are a chain's layers by path, outermost first.
func layerPaths(layers []Layer) []string {
	paths := make([]string, 0, len(layers))
	for _, layer := range layers {
		paths = append(paths, layer.Path)
	}
	return paths
}

// readProject reads the chain of the project's own settings file, the one PathIn finds as every reader does, failing
// the test when it can't.
func readProject(test *testing.T, root string) []Layer {
	test.Helper()
	layers, readLayersError := ReadLayers(PathIn(root), nil)
	if readLayersError != nil {
		test.Fatal(readLayersError)
	}
	return layers
}

// A project on Structure, whose settings name no `extends`, takes Structure's sets, though nexus, which Structure
// vendors, is recognized too: Structure's row is tried first. The sets apply as a written `extends` would, and the
// tsconfig is a source of the chain, so a cache keyed on the sources re-judges when the paths move.
func TestAProjectOnStructureTakesStructuresSets(test *testing.T) {
	test.Parallel()
	root := projectWith(test, houseLayout(map[string]string{
		FileName:            typeScriptSettings("{ rules: { 'no-debugger': 'error' } }"),
		structureModulePath: structureModule,
		nexusModulePath:     nexusModule,
	}))
	layers := readProject(test, root)
	own := layers[len(layers)-1]
	if own.Detection == nil || own.Detection.Found == nil {
		test.Fatalf("no library was recognized: %+v", own.Detection)
	}
	if library := own.Detection.Found.Recognition.Library; library != "Structure" {
		test.Errorf("the sets came from %s, want Structure, which is tried before nexus", library)
	}
	want := []string{"cohere:react", "cohere:next", "cohere:tailwind", "cohere:system-inc/structure"}
	if !slices.Equal(own.Extended, want) {
		test.Errorf("the project extends %v, want %v", own.Extended, want)
	}
	if paths := layerPaths(layers); !slices.Contains(paths, "cohere:system-inc/structure") ||
		slices.Contains(paths, "cohere:system-inc/base") {
		test.Errorf("the chain reads %v, want Structure's sets and not nexus's", paths)
	}
	sources := SourcesOfLayers(layers)
	if !slices.Contains(sources, filepath.Join(root, "tsconfig.json")) {
		test.Errorf("the tsconfig is not a source of the chain: %v", sources)
	}
	if slices.Contains(sources, filepath.Join(root, filepath.FromSlash(structureModulePath))) {
		test.Errorf("the library's own module is a source, so every edit to it would judge every file again: %v",
			sources)
	}
	if !InOurTiers(sources) {
		test.Error("a project on Structure is not in our tiers")
	}
	account := own.Detection.Account()
	for _, part := range []string{
		"extends cohere:react, cohere:next, cohere:tailwind, cohere:system-inc/structure, since @structure resolves " +
			"NetworkService (" + structureModulePath + ") and Cohere.ts names none",
	} {
		if !strings.Contains(account, part) {
			test.Errorf("the account %q does not say %q", account, part)
		}
	}
	module := filepath.Join(root, filepath.FromSlash(structureModulePath))
	asWritten := func(path string) string { return path }
	if outcome := DetectionOf(filepath.Join(root, FileName)).Outcome(asWritten); outcome != "Structure "+module {
		test.Errorf("the outcome a cache keys on reads %q, want Structure and the module that recognized it", outcome)
	}
}

// A project whose @structure alias reaches no Structure module takes nexus's sets.
func TestAProjectOnNexusAloneTakesNexussSets(test *testing.T) {
	test.Parallel()
	root := projectWith(test, houseLayout(map[string]string{
		FileName:        typeScriptSettings("{}"),
		nexusModulePath: nexusModule,
	}))
	layers := readProject(test, root)
	detection := layers[len(layers)-1].Detection
	if detection == nil || detection.Found == nil || detection.Found.Recognition.Library != "nexus" {
		test.Fatalf("the project was not recognized as nexus's: %+v", detection)
	}
	if !slices.Contains(layerPaths(layers), "cohere:system-inc/base") {
		test.Errorf("the chain reads %v, want cohere:system-inc/base", layerPaths(layers))
	}
}

// A project whose tsconfig reaches neither library reads exactly as it did: its own file, nothing extended, so the
// house stack still applies to it.
func TestAProjectReachingNoLibraryReadsAsItsOwnFileAlone(test *testing.T) {
	test.Parallel()
	root := projectWith(test, houseLayout(map[string]string{
		FileName: typeScriptSettings("{ rules: { 'no-debugger': 'error' } }"),
	}))
	layers := readProject(test, root)
	if paths := layerPaths(layers); !slices.Equal(paths, []string{filepath.Join(root, FileName)}) {
		test.Errorf("the chain reads %v, want the project's own file alone", paths)
	}
	if layers[0].Detection == nil || layers[0].Detection.Found != nil || layers[0].Detection.Account() != "" {
		test.Errorf("detection reads %+v", layers[0].Detection)
	}
}

// A written `extends` is taken whole: nothing is looked up, though both libraries are there to find. Whichever name
// the settings file has, it is what it says that decides, never how it is written.
func TestAWrittenExtendsTurnsDetectionOff(test *testing.T) {
	test.Parallel()
	for _, written := range []string{`"cohere:typescript"`, `[]`} {
		for name, contents := range map[string]string{
			FileName:      typeScriptSettings("{ extends: " + written + " }"),
			JsoncFileName: `{"extends": ` + written + `}`,
		} {
			root := projectWith(test, houseLayout(map[string]string{
				name:                contents,
				structureModulePath: structureModule,
				nexusModulePath:     nexusModule,
			}))
			layers := readProject(test, root)
			if detection := layers[len(layers)-1].Detection; detection != nil {
				test.Errorf("%s extends %s: the project was looked up anyway: %+v", name, written, detection)
			}
			paths := layerPaths(layers)
			if slices.Contains(paths, "cohere:system-inc/structure") ||
				slices.Contains(paths, "cohere:system-inc/base") {
				test.Errorf("%s extends %s: a library's sets were applied over the written extends: %v", name, written,
					paths)
			}
			if sources := SourcesOfLayers(layers); slices.Contains(sources, filepath.Join(root, "tsconfig.json")) {
				test.Errorf("%s extends %s: the tsconfig is a source though nothing was looked up through it: %v",
					name, written, sources)
			}
		}
	}
}

// A Cohere.jsonc that names no `extends`, in a directory holding no Cohere.ts, is looked up as a Cohere.ts is, and its
// account names the file the project has.
func TestAJsoncSettingsFileNamingNoExtendsTakesTheLibrarysSets(test *testing.T) {
	test.Parallel()
	root := projectWith(test, houseLayout(map[string]string{JsoncFileName: `{}`, structureModulePath: structureModule}))
	layers := readProject(test, root)
	own := layers[len(layers)-1]
	if own.Path != filepath.Join(root, JsoncFileName) || own.Detection == nil || own.Detection.Found == nil {
		test.Fatalf("the project's Cohere.jsonc read as %v, %+v", layerPaths(layers), own.Detection)
	}
	if !slices.Contains(layerPaths(layers), "cohere:system-inc/structure") {
		test.Errorf("the chain reads %v, want Structure's sets", layerPaths(layers))
	}
	if account := own.Detection.Account(); !strings.HasSuffix(account, "and Cohere.jsonc names none") {
		test.Errorf("the account %q does not name the project's Cohere.jsonc", account)
	}
}

// A stranger whose @structure and @nexus aliases reach modules of the same names that export nothing of ours is never
// judged as one of ours: nothing is extended.
func TestAStrangersAliasReachingNoModuleOfOursIsNotOneOfOurs(test *testing.T) {
	test.Parallel()
	root := projectWith(test, map[string]string{
		"tsconfig.json": `{"compilerOptions": {"paths": {
			"@structure/*": ["./source/structure/*"],
			"@nexus/*": ["./source/nexus/*"]
		}}}`,
		"source/structure/source/services/network/NetworkService.ts": "export class Network {}\n",
		"source/nexus/source/capabilities/Capability.ts":             "export const capability = 1;\n",
		FileName: typeScriptSettings("{}"),
	})
	layers := readProject(test, root)
	if len(layers) != 1 || layers[0].Detection == nil || layers[0].Detection.Found != nil {
		test.Fatalf("the stranger was given sets: %v, %+v", layerPaths(layers), layers[len(layers)-1].Detection)
	}
	if InOurTiers(SourcesOfLayers(layers)) {
		test.Error("the stranger reads as one of ours")
	}
}

// A module recognizes its library only when it declares the row's name as the row's kind at its top level and
// exports it, where it is declared or by an export list. A stranger's look-alike, the file there with the name
// declared some other way, recognizes nothing.
func TestOnlyATopLevelExportOfTheRowsKindRecognizesTheLibrary(test *testing.T) {
	test.Parallel()
	cases := []struct {
		path       string
		module     string
		recognized bool
	}{
		{structureModulePath, "export class NetworkService {}\n", true},
		{structureModulePath, "export abstract class NetworkService {}\n", true},
		{structureModulePath, "class NetworkService {}\nexport { NetworkService };\n", true},
		{structureModulePath, "class Inner {}\nexport { Inner as NetworkService };\n", true},
		{structureModulePath, "class NetworkService {}\n", false},
		{structureModulePath, "export const NetworkService = class {};\n", false},
		{structureModulePath, "export function NetworkService(): void {}\n", false},
		{structureModulePath, "export default class NetworkService {}\n", false},
		{structureModulePath, "export { NetworkService } from './Elsewhere';\n", false},
		{structureModulePath, "export namespace Outer { export class NetworkService {} }\n", false},
		{structureModulePath, "export class Network {}\nexport const service = 1;\n", false},
		{nexusModulePath, "export function defineCapability(): void {}\n", true},
		{nexusModulePath, "export const defineCapability = (): void => {};\n", false},
		{nexusModulePath, "export class defineCapability {}\n", false},
	}
	for _, testCase := range cases {
		root := projectWith(test, houseLayout(map[string]string{
			FileName:      typeScriptSettings("{}"),
			testCase.path: testCase.module,
		}))
		layers := readProject(test, root)
		found := layers[len(layers)-1].Detection.Found != nil
		if found != testCase.recognized {
			test.Errorf("%s reading %q recognized a library: %v, want %v", testCase.path, testCase.module, found,
				testCase.recognized)
		}
	}
}

// A module reached as `.tsx`, as module resolution tries it after `.ts`, recognizes the library too, and a declaration
// file, which holds no class of its own, does not.
func TestAModuleIsFoundByEachExtensionResolutionTries(test *testing.T) {
	test.Parallel()
	for extension, recognized := range map[string]bool{".tsx": true, ".d.ts": false} {
		modulePath := strings.TrimSuffix(structureModulePath, ".ts") + extension
		root := projectWith(test, houseLayout(map[string]string{
			FileName:   typeScriptSettings("{}"),
			modulePath: structureModule,
		}))
		layers := readProject(test, root)
		found := layers[len(layers)-1].Detection.Found
		if (found != nil) != recognized ||
			(found != nil && found.Module != filepath.Join(root, filepath.FromSlash(modulePath))) {
			test.Errorf("a module at %s recognized %+v, want recognized %v", modulePath, found, recognized)
		}
	}
}

// A project with no settings file whose tsconfig reaches a library of ours reads as a file naming its sets, so
// discovery's ignores and every other reader see them. With no library recognized, a missing file is refused as it
// always was.
func TestAProjectWithNoSettingsFileTakesTheLibrarysSets(test *testing.T) {
	test.Parallel()
	root := projectWith(test, houseLayout(map[string]string{structureModulePath: structureModule}))
	layers := readProject(test, root)
	own := layers[len(layers)-1]
	if own.Path != filepath.Join(root, FileName) || own.Detection == nil || own.Detection.Found == nil {
		test.Fatalf("the project with no settings file read as %v, %+v", layerPaths(layers), own.Detection)
	}
	if !strings.Contains(own.Detection.Account(), "and there is no Cohere.ts") {
		test.Errorf("the account %q does not say there is no settings file", own.Detection.Account())
	}
	entries, ignoreEntriesOfError := IgnoreEntriesOf(filepath.Join(root, FileName))
	if ignoreEntriesOfError != nil {
		test.Fatal(ignoreEntriesOfError)
	}
	if !slices.ContainsFunc(entries, func(entry IgnoreEntry) bool { return entry.Pattern == "**/.next/**" }) {
		test.Errorf("the sets' ignores do not reach discovery: %v", IgnorePatternsFrom(entries))
	}

	bare := projectWith(test, houseLayout(nil))
	if _, readLayersError := ReadLayers(PathIn(bare), nil); !errors.Is(
		readLayersError,
		fs.ErrNotExist,
	) {
		test.Errorf("a missing settings file with no library read as %v, want it refused as missing",
			readLayersError)
	}
}

// `paths` reached through the tsconfig's own `extends` chain, as ahra's come from Structure's
// TypeScriptConfiguration.jsonc, lead to the library, and every tsconfig of the chain is a source.
func TestPathsFromATsconfigsExtendsChainReachTheLibrary(test *testing.T) {
	test.Parallel()
	root := projectWith(test, map[string]string{
		"tsconfig.json": `{"extends": "./libraries/structure/TypeScriptConfiguration.jsonc"}`,
		"libraries/structure/TypeScriptConfiguration.jsonc": `{
			// Relative to this file: ../../ walks up to the project root.
			"compilerOptions": {"paths": {
				"@structure/*": ["../../libraries/structure/*"],
				"@nexus/*": ["../../libraries/structure/libraries/nexus/*"],
			}},
		}`,
		structureModulePath: structureModule,
		FileName: typeScriptSettings(
			"{ ignorePatterns: [{ pattern: 'data/**', reason: 'Written as it runs.' }] }",
		),
	})
	layers := readProject(test, root)
	own := layers[len(layers)-1]
	if own.Detection == nil || own.Detection.Found == nil {
		test.Fatalf("no library was recognized through the chain: %+v", own.Detection)
	}
	if own.Detection.Found.Target != "../../libraries/structure/*" {
		test.Errorf("the entry that led there is %q", own.Detection.Found.Target)
	}
	sources := SourcesOfLayers(layers)
	if !slices.Contains(sources, filepath.Join(root, "libraries", "structure", "TypeScriptConfiguration.jsonc")) {
		test.Errorf("the extended tsconfig, which wrote the paths, is not a source: %v", sources)
	}
}

// Every set a row gives is one cohere carries, so a recognized project never fails to load for a set the table names.
func TestEverySetTheTableGivesIsCarried(test *testing.T) {
	test.Parallel()
	for _, recognition := range Recognitions {
		if len(recognition.Extends) == 0 {
			test.Errorf("%s gives no set", recognition.Library)
		}
		for _, name := range recognition.Extends {
			if _, sourceContentsError := SourceContents(name); sourceContentsError != nil {
				test.Errorf("%s gives %s: %v", recognition.Library, name, sourceContentsError)
			}
		}
	}
}
