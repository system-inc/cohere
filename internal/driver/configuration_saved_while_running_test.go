package driver

import (
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// savedConfiguration is one kind of config a program's options come from: the project holding it, and the file with the
// options its code is clean under and those it has an error under.
type savedConfiguration struct {
	files   map[string]string
	path    string
	clean   string
	erring  string
	program string
}

// savedConfigurations is every kind: the project's own tsconfig, one it extends, one of a project it references, what
// that one extends, and a runtime's own.
func savedConfigurations() map[string]savedConfiguration {
	const own = `{"compilerOptions":{"noEmit":true,"target":"es2022","module":"esnext",` +
		`"moduleResolution":"bundler"%s},"include":["*.ts"]%s}`
	const base = `{"compilerOptions":{%s}}`
	const strict = `"strict":true`
	const loose = `"strict":false`
	untyped := map[string]string{"Untyped.ts": "export function untyped(value) {\n    return value;\n}\n"}
	with := func(files ...map[string]string) map[string]string {
		all := map[string]string{"package.json": `{"name":"fixture","private":true}`}
		for _, each := range files {
			for name, contents := range each {
				all[name] = contents
			}
		}
		for index := range 6 {
			all[fmt.Sprintf("Other%d.ts", index)] = fmt.Sprintf("export const other%d = 1;\n", index)
		}
		return all
	}
	const library = `{%s"compilerOptions":{"target":"es2022","strict":true,"module":"esnext",` +
		`"moduleResolution":"bundler","composite":true,"outDir":"dist","rootDir":"."%s},"include":["*.ts"]}`
	const kept = `"preserveConstEnums":true`
	referencing := map[string]string{
		"tsconfig.json": fmt.Sprintf(own, `,"strict":true,"isolatedModules":true`,
			`,"references":[{"path":"./library/tsconfig.json"}]`),
		"library/index.ts":        "export const enum Level {\n    Low = 1,\n}\n",
		"library/dist/index.d.ts": "export declare const enum Level {\n    Low = 1\n}\n",
		"Consumer.ts":             "import { Level } from './library/index';\n\nexport const low = Level.Low;\n",
	}
	return map[string]savedConfiguration{
		"the tsconfig": {
			files: with(untyped), path: "tsconfig.json", program: "tsconfig.json",
			clean: fmt.Sprintf(own, ","+loose, ""), erring: fmt.Sprintf(own, ","+strict, ""),
		},
		"a file it extends": {
			files: with(untyped, map[string]string{"tsconfig.json": `{"extends":"./base.json","compilerOptions":` +
				`{"noEmit":true,"target":"es2022","module":"esnext","moduleResolution":"bundler"},` +
				`"include":["*.ts"]}`}),
			path: "base.json", program: "tsconfig.json",
			clean: fmt.Sprintf(base, loose), erring: fmt.Sprintf(base, strict),
		},
		"a project it references": {
			files: with(referencing), path: "library/tsconfig.json", program: "tsconfig.json",
			clean: fmt.Sprintf(library, "", ","+kept), erring: fmt.Sprintf(library, "", ""),
		},
		"a file a project it references extends": {
			files: with(referencing, map[string]string{
				"library/tsconfig.json": fmt.Sprintf(library, `"extends":"./base.json",`, ""),
			}),
			path: "library/base.json", program: "tsconfig.json",
			clean: fmt.Sprintf(base, kept), erring: fmt.Sprintf(base, ""),
		},
		"a runtime's own": {
			files: with(map[string]string{
				"tsconfig.json": runtimesTsconfig(`"types":[]`),
				"Cohere.ts": settings_fixture.CohereTypeScript(
					`{"runtimes":{"Node":{"configuration":"tsconfig.node.json","roots":["source/tools/**"]}}}`),
				"source/tools/Optional.ts": "export function lengthOf(text?: string): number {\n" +
					"    const held: { text?: string } = { text: text };\n    return Object.keys(held).length;\n}\n",
				"source/tools/Plain.ts": "export const plain = 1;\n",
				"source/tools/Other.ts": "export const other = 1;\n",
			}),
			path: "tsconfig.node.json", program: "tsconfig.node.json",
			clean:  runtimesTsconfig(`"types":[]`),
			erring: runtimesTsconfig(`"types":[],"exactOptionalPropertyTypes":true`),
		},
	}
}

// A config saved once a program is built and before its cache key is taken leaves nothing of the old options' answers
// for the runs under the new: the next cached run finds what a cold one does, whether the save brings errors or takes
// them away, and whether or not the run that was going writes. The save is made at that very moment, by the run itself.
func TestAConfigurationSavedWhileARunIsGoingLeavesNoOldAnswers(test *testing.T) {
	test.Parallel()
	for name, saved := range savedConfigurations() {
		for direction, texts := range map[string][2]string{
			"errors come": {saved.clean, saved.erring},
			"errors go":   {saved.erring, saved.clean},
		} {
			for going, first := range map[string][]string{"a run that checks": {"--no-fix"}, "a run that writes": nil} {
				test.Run(fmt.Sprintf("%s, %s, %s", name, direction, going), func(test *testing.T) {
					test.Parallel()
					root := test.TempDir()
					writeTree(test, root, saved.files)
					writeTree(test, root, map[string]string{saved.path: texts[0]})
					typeErrors := func(run inProcessRun, arguments ...string) int {
						test.Helper()
						// The project alone is named, so the one it references is no run of its own.
						output, _ := runInProcessAs(test, run, root, nil,
							append([]string{"--tsconfig", "tsconfig.json", "--json"}, arguments...)...)
						return len(typeErrorsIn(test, root, output))
					}
					isSaved := false
					typeErrors(inProcessRun{afterBuild: func(configurationFileName string) {
						if filepath.Base(configurationFileName) == filepath.Base(saved.program) && !isSaved {
							isSaved = true
							writeTree(test, root, map[string]string{saved.path: texts[1]})
						}
					}}, first...)
					if !isSaved {
						test.Fatal("the run built no such program, so nothing was saved while it was going")
					}
					warm := typeErrors(inProcessRun{}, "--no-fix")
					cold := typeErrors(inProcessRun{}, "--no-fix", "--no-cache")
					if isErring := texts[1] == saved.erring; cold > 0 != isErring {
						test.Fatalf("a cold run finds %d type errors, so the fixture proves nothing", cold)
					}
					if warm != cold {
						test.Errorf("a cached run finds %d type errors and a cold one %d", warm, cold)
					}
				})
			}
		}
	}
}

// A run that writes builds its program again over what it wrote. A config saved before that build and saved back after
// it gives the second program other options than the first's, so nothing of the second is kept under the first's key:
// the next cached run, under the first's options again, finds what a cold one does.
func TestAConfigurationSavedAndSavedBackAroundARebuildLeavesNoAnswers(test *testing.T) {
	test.Parallel()
	saved := savedConfigurations()["the tsconfig"]
	for direction, texts := range map[string][2]string{
		"errors come between": {saved.clean, saved.erring},
		"errors go between":   {saved.erring, saved.clean},
	} {
		for going, first := range map[string][]string{
			"a whole run": nil, "a run that only fixes": {"--fix", "--types"},
		} {
			test.Run(direction+", "+going, func(test *testing.T) {
				test.Parallel()
				root := test.TempDir()
				writeTree(test, root, saved.files)
				// Quotes the formatter changes, so the run writes the file and builds again.
				writeTree(test, root, map[string]string{
					saved.path: texts[0], "Quoted.ts": "export const quoted = \"quoted\";\n",
				})
				typeErrors := func(run inProcessRun, arguments ...string) int {
					test.Helper()
					output, _ := runInProcessAs(test, run, root, nil, append([]string{"--json"}, arguments...)...)
					return len(typeErrorsIn(test, root, output))
				}
				builds := 0
				typeErrors(inProcessRun{afterBuild: func(string) {
					builds++
					writeTree(test, root, map[string]string{saved.path: texts[builds%2]})
				}}, first...)
				if builds != 2 {
					test.Fatalf("the run built %d programs, want the second over what it wrote", builds)
				}
				warm := typeErrors(inProcessRun{}, "--no-fix")
				cold := typeErrors(inProcessRun{}, "--no-fix", "--no-cache")
				if isErring := texts[0] == saved.erring; cold > 0 != isErring {
					test.Fatalf("a cold run finds %d type errors, so the fixture proves nothing", cold)
				}
				if warm != cold {
					test.Errorf("a cached run finds %d type errors and a cold one %d", warm, cold)
				}
			})
		}
	}
}

// The types key and the findings key are of the options a program was built with: a config saved since moves neither,
// one saved before does, and a program built again tells the slot it is another's (programCaches.isKeyOf), so a rebuild
// after fixes never files its answers under the first program's options.
func TestTheKeysAreOfTheOptionsTheProgramRead(test *testing.T) {
	test.Parallel()
	for name, saved := range savedConfigurations() {
		if saved.program != "tsconfig.json" {
			continue
		}
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := test.TempDir()
			writeTree(test, root, saved.files)
			writeTree(test, root, map[string]string{saved.path: saved.clean})
			location := projectLocation{Root: root, ConfigurationFileName: filepath.Join(root, "tsconfig.json")}
			build := func() *program.Graph {
				test.Helper()
				graph, buildError := program.Build(program.Options{
					ConfigurationFileName: location.ConfigurationFileName, CurrentDirectory: root,
				})
				if buildError != nil {
					test.Fatal(buildError)
				}
				return graph
			}
			invocation := &cohereInvocation{executable: testExecutable()}
			keys := func(graph *program.Graph) [2]string {
				test.Helper()
				typesKey, typesError := typesCacheKey(invocation, graph, root, location.ConfigurationFileName)
				parts, findingsError := findingsCacheKey(invocation, graph, root, location.ConfigurationFileName)
				if typesError != nil || findingsError != nil {
					test.Fatal(typesError, findingsError)
				}
				return [2]string{fmt.Sprintf("%x", typesKey), parts.Key()}
			}
			first := build()
			before := keys(first)
			slot := &programCaches{}
			slot.keepOptionsOf(first, location)
			writeTree(test, root, map[string]string{saved.path: saved.erring})
			if keys(first) != before {
				test.Error("a config saved after the program was built moved its keys")
			}
			again := build()
			after := keys(again)
			if after[0] == before[0] || after[1] == before[1] {
				test.Error("a program built from the config as saved has the keys of the one before it")
			}
			if !slot.isKeyOf(first) || slot.isKeyOf(again) {
				test.Error("the slot takes a program of other options for its own, or its own for another's")
			}
		})
	}
}

// A settings fingerprint is of what the configuration was loaded from: any of its sources saved since the load moves it
// no more than nothing does, and one saved before the load moves it.
func TestASettingsFingerprintIsOfWhatWasLoaded(test *testing.T) {
	test.Parallel()
	ignoring := func(folder string) string {
		return `{"ignorePatterns":[{"pattern":"` + folder + `/**","reason":"Kept."}]}`
	}
	files := map[string]string{
		"Cohere.ts":     settings_fixture.CohereTypeScript(`{"extends":["./Base.ts"]}`),
		"Base.ts":       settings_fixture.CohereTypeScript(ignoring("old")),
		"tsconfig.json": `{"compilerOptions":{"paths":{"@nexus/*":["./nexus/*"]}},"include":["*.ts"]}`,
		"package.json":  `{"name":"fixture","private":true}`,
		"nexus/source/capabilities/Capability.ts": "export function defineCapability(): void {}\n",
	}
	saves := map[string]string{
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends":["./Base.ts"],` +
			strings.TrimPrefix(ignoring("own"), "{")),
		"Base.ts":       settings_fixture.CohereTypeScript(ignoring("older")),
		"tsconfig.json": `{"compilerOptions":{"paths":{"@nexus/*":["./nexus/*"]},"strict":true},"include":["*.ts"]}`,
		"package.json":  `{"name":"fixture","private":true,"dependencies":{"react":"19.2.0"}}`,
	}
	for name, save := range saves {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := test.TempDir()
			writeTree(test, root, files)
			location := projectLocation{Root: root, LintConfigurationFileName: filepath.Join(root, "Cohere.ts")}
			load := func() *settings.Configuration {
				test.Helper()
				configuration, loadError := settings.LoadFor(location.LintConfigurationFileName, root, "", nil)
				if loadError != nil {
					test.Fatal(loadError)
				}
				return configuration
			}
			fingerprint := func(configuration *settings.Configuration) [sha256.Size]byte {
				test.Helper()
				digest, fingerprintError := settingsFingerprintOf(location, configuration, program.NewPathAnchor(root))
				if fingerprintError != nil {
					test.Fatal(fingerprintError)
				}
				return digest
			}
			loaded := load()
			before := fingerprint(loaded)
			writeTree(test, root, map[string]string{name: save})
			if fingerprint(loaded) != before {
				test.Error("a source saved after the load moved the fingerprint of what was loaded")
			}
			if fingerprint(load()) == before {
				test.Error("a load of the source as saved has the fingerprint of the one before it")
			}
		})
	}
}

// Each source of a run's settings is an input as its reader found it, there or absent, whatever is on disk by now, a
// set cohere carries is none, and a settings file that is no source wasn't there. A project with no files has no other
// input that says so: every folder above a file it checks is one.
func TestSettingsAreInputsAsTheirReaderFoundThem(test *testing.T) {
	test.Parallel()
	invocation := isolatedInvocation()
	invocation.runCache = &runCacheSession{}
	declareSettingsInputs(invocation, &settings.Configuration{SourceDigests: []settings_file.SourceDigest{
		{Path: "/project/Base.ts", Digest: sha256.Sum256([]byte("{}"))},
		{Path: "/project/tsconfig.json"},
		{Path: "/project/generated.json", IsAbsent: true},
		{Path: settings_file.SetPrefix + "typescript"},
	}}, "/project/Cohere.ts", "/project/Base.ts")
	if files := invocation.runCache.extraFiles; !slices.Equal(files,
		[]string{"/project/Base.ts", "/project/tsconfig.json"}) {
		test.Errorf("the files are %v, want the two the reader found, one it can't answer for among them", files)
	}
	if absent := invocation.runCache.extraAbsent; !slices.Equal(absent,
		[]string{"/project/generated.json", "/project/Cohere.ts"}) {
		test.Errorf("absent are %v, want the one the reader looked for and the settings nobody has written", absent)
	}
}

// A runtime keeps no findings when the project's own program keeps none: its settings' fingerprints may be what could
// not be had, and a finding kept with none would replay under other settings.
func TestARuntimeKeepsNoFindingsWhenTheProjectKeepsNone(test *testing.T) {
	test.Parallel()
	root := writeRuntimesProject(test, `{}`, map[string]string{"source/tools/Script.ts": "export const script = 1;\n"})
	location := projectLocation{Root: root, ConfigurationFileName: filepath.Join(root, "tsconfig.node.json")}
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: location.ConfigurationFileName, CurrentDirectory: root,
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	node := projectRuntime{runtime: settings.Runtime{Name: "Node", Configuration: location.ConfigurationFileName}}
	for name, caches := range map[string]*programCaches{"none": nil, "its own": {}} {
		invocation := isolatedInvocation()
		invocation.runCache = &runCacheSession{recorder: program.NewInputRecorder(), caches: caches}
		slot := &programCaches{table: program.NewCacheTable()}
		attachRuntimeFindingsCache(invocation, graph, location, node, slot)
		if isKept := slot.findings != nil; isKept != (caches != nil) {
			test.Errorf("the project keeps %s, and the runtime keeping findings is %t", name, isKept)
		}
	}
}
