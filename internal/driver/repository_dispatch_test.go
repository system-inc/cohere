package driver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
	"github.com/system-inc/cohere/internal/testing/written_repository"
	"github.com/system-inc/cohere/internal/typescript_language/rules/tailwind/vendored"
)

// dispatchTsconfig is a program of every TypeScript file in the tree, a submodule's included, as a project's tsconfig
// holds the code of the libraries it checks out, and no settings file.
const dispatchTsconfig = `{"compilerOptions": {"strict": true, "noEmit": true}, "include": ["**/*.ts"], ` +
	`"exclude": ["**/Cohere.ts"]}`

// debuggedSource is a file holding one debugger statement, at line 2, column 5.
const debuggedSource = "export function value(): number {\n    debugger;\n    return 1;\n}\n"

// writeLibraryRepository writes a repository whose root's Cohere.ts says rootSettings, holding the submodule library/,
// whose own Cohere.ts says librarySettings, or none when it is empty. Each extends a local Nexus tier of its own, so
// no rule cohere carries judges a file unless the test names one. files are written over the rest.
func writeLibraryRepository(
	test *testing.T,
	rootSettings string,
	librarySettings string,
	files map[string]string,
) string {
	test.Helper()
	tree := map[string]string{
		"tsconfig.json":             dispatchTsconfig,
		".gitmodules":               "[submodule \"library\"]\n\tpath = library\n\turl = ../library\n",
		"library/.git":              "gitdir: ../.git/modules/library\n",
		"library/NexusCohere.jsonc": `{"format":{"ignore":[]}}`,
	}
	if librarySettings != "" {
		tree["library/Cohere.ts"] = settings_fixture.CohereTypeScript(librarySettings)
	}
	for name, contents := range files {
		tree[name] = contents
	}
	return writeSettingsRepository(test, rootSettings, tree)
}

// findingAt reports whether output holds a finding at line and column of the file at relative below root.
func findingAt(output string, root string, relative string, position string) bool {
	return strings.Contains(output, filepath.Join(root, filepath.FromSlash(relative))+":"+position+" ")
}

// A submodule's own Cohere.ts governs its files at a root run, both ways round (#r1wsj43): the library turning a rule
// off leaves the root's file judged by the root's, and the library turning one on judges its own files where the root
// has it off. Neither repository's settings reach the other's files.
func TestASubmodulesOwnCohereTsGovernsItsFilesAtARootRun(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name, rootSeverity, librarySeverity string
		wantRoot, wantLibrary               bool
	}{
		{"the library turns it off", "error", "off", true, false},
		{"the library turns it on", "off", "error", false, true},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			root := writeLibraryRepository(test,
				`{"extends":"./NexusCohere.jsonc","rules":{"no-debugger":"`+row.rootSeverity+`"}}`,
				`{"extends":"./NexusCohere.jsonc","rules":{"no-debugger":"`+row.librarySeverity+`"}}`,
				map[string]string{"Root.ts": debuggedSource, "library/Thing.ts": debuggedSource})
			output, _ := runCohereInProcess(test, root, "--lint")
			if findingAt(output, root, "Root.ts", "2:5") != row.wantRoot ||
				findingAt(output, root, "library/Thing.ts", "2:5") != row.wantLibrary {
				test.Errorf("Root.ts found %t, want %t; library/Thing.ts found %t, want %t:\n%s",
					findingAt(output, root, "Root.ts", "2:5"), row.wantRoot,
					findingAt(output, root, "library/Thing.ts", "2:5"), row.wantLibrary, output)
			}
		})
	}
}

// The parent's ignore wins over a submodule's settings (#r1wsj43): the root's plain ignore of a path inside the
// library leaves it unlinted and its type errors dropped, and one naming `"check": "Types"` keeps its type check. The
// library's own ignores leave its files out of the lint too, and out of the root run's format of the library.
func TestAParentsIgnoreWinsAndALibrarysOwnIgnoresApply(test *testing.T) {
	test.Parallel()
	const vendored = "export function vendored(): number {\n    debugger;\n    const text: number = 'text';\n" +
		"    return text;\n}\n"
	const misformatted = "export const own   =   1\n"
	for _, row := range []struct {
		name, check   string
		wantTypeError bool
	}{
		{"a plain ignore", "", false},
		{"an ignore that keeps the type check", `,"check":"Types"`, true},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			root := writeLibraryRepository(test,
				`{"extends":"./NexusCohere.jsonc","ignorePatterns":[{"pattern":"library/vendored/**",`+
					`"reason":"Pinned upstream code.","kind":"ThirdParty"`+row.check+`}],`+
					`"rules":{"no-debugger":"error"}}`,
				`{"extends":"./NexusCohere.jsonc","ignorePatterns":[{"pattern":"own/**",`+
					`"reason":"Left out by the library alone.","kind":"Input"}],"rules":{"no-debugger":"error"}}`,
				map[string]string{
					"Root.ts":                      "export const root = 1;\n",
					"library/Thing.ts":             debuggedSource,
					"library/vendored/Vendored.ts": vendored,
					"library/own/Own.ts":           debuggedSource,
					"library/own/Misformatted.ts":  misformatted,
				})
			output, _ := runCohereInProcess(test, root, "--no-fix", "--lint")
			if !findingAt(output, root, "library/Thing.ts", "2:5") ||
				findingAt(output, root, "library/vendored/Vendored.ts", "2:5") ||
				findingAt(output, root, "library/own/Own.ts", "2:5") {
				test.Errorf("want the library's own file linted and neither ignored one:\n%s", output)
			}
			output, _ = runCohereInProcess(test, root, "--types")
			if typeError := findingAt(
				output,
				root,
				"library/vendored/Vendored.ts",
				"3:11",
			); typeError != row.wantTypeError {
				test.Errorf("the vendored file's type error reported %t, want %t:\n%s", typeError, row.wantTypeError,
					output)
			}
			output, _ = runCohereInProcess(test, root, "--format")
			if readForTest(test, filepath.Join(root, "library", "own", "Misformatted.ts")) != misformatted {
				test.Errorf("the root run formatted a file the library's own ignorePatterns leave out:\n%s", output)
			}
		})
	}
}

// A rule's options decode under the settings of the file's own repository (#r1wsj43): a relative path option in the
// library's Cohere.ts anchors at the library's root, where `source` is, never at the run's, where it is not.
func TestOptionsDecodeUnderTheFilesOwnSettings(test *testing.T) {
	test.Parallel()
	root := writeLibraryRepository(test,
		`{"extends":"./NexusCohere.jsonc","rules":{}}`,
		`{"extends":"./NexusCohere.jsonc","rules":{"nexus/import-require-path-alias":["error",`+
			`{"repositoryRoot":"source"}]}}`,
		map[string]string{
			"Root.ts":                   "export const root = 1;\n",
			"library/source/Thing.ts":   "export const thing = 1;\n",
			"library/source/Another.ts": "import { thing } from './Thing';\n\nexport const another = thing;\n",
		})
	output, code := runCohereInProcess(test, root, "--lint")
	if code != 0 || strings.Contains(output, `repositoryRoot "source"`) {
		test.Errorf("exit %d, want 0 with repositoryRoot read from library/:\n%s", code, output)
	}
}

// A repository root's swift block has a reader when discovery finds a Swift package below it in the same repository
// (#r1wsj43): the package is governed by the root's file and is handed it. A package in a nested repository is
// governed by that repository's own settings, so it gives the root's block no reader.
func TestDiscoveryFindsTheSwiftPackageARootsSwiftBlockGoverns(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name    string
		files   map[string]string
		governs bool
	}{
		{"a package below the root", map[string]string{"swift_language/Package.swift": discoveryPackage}, true},
		{"a package in a submodule", map[string]string{
			".gitmodules":           "[submodule \"library\"]\n\tpath = library\n\turl = ../library\n",
			"library/.git":          "gitdir: ../.git/modules/library\n",
			"library/Package.swift": discoveryPackage,
		}, false},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			root := writeSettingsRepository(test, `{"swift":{"rules":{}}}`, row.files)
			found, discoverProjectsError := discoverProjects(root, nil)
			if discoverProjectsError != nil {
				test.Fatal(discoverProjectsError)
			}
			governs, governsError := found.governsSwiftProject(root, filepath.Join(root, "Cohere.ts"))
			if governsError != nil || governs != row.governs {
				test.Errorf("governs %t (%v), want %t", governs, governsError, row.governs)
			}
		})
	}
}

// A settings file in a plain folder is refused by name under every run that reads settings (#r1wsj43): a bare run,
// `--lint` and `--format-only` at the root, a Go module's run and a Swift package's started beside it, and, through
// the dispatch, one met on the way up from a program file inside a submodule, where discovery never walks. One the
// run leaves out, by the library's ignorePatterns or its .gitignore, is never refused.
func TestAPlainFoldersSettingsFileIsRefusedUnderEveryRun(test *testing.T) {
	test.Parallel()
	refusedSettings := settings_fixture.CohereTypeScript(`{"rules":{}}`)
	test.Run("at the root", func(test *testing.T) {
		test.Parallel()
		root := writeSettingsRepository(test, `{"extends":"./NexusCohere.jsonc","rules":{}}`, map[string]string{
			"tsconfig.json":   dispatchTsconfig,
			"Index.ts":        "export const index = 1;\n",
			"tools/Cohere.ts": refusedSettings,
			"tools/Tool.ts":   "export const tool = 1;\n",
		})
		for _, arguments := range [][]string{{"--no-cache"}, {"--lint"}, {"--format-only"}} {
			output, code := runCohereInProcess(test, root, arguments...)
			if code != 1 || !strings.Contains(output, "tools/Cohere.ts "+plainFolderRefusal) {
				test.Errorf("%v: exit %d, want 1 and the refusal of tools/Cohere.ts:\n%s", arguments, code, output)
			}
		}
	})
	test.Run("beside a Go module and a Swift package", func(test *testing.T) {
		test.Parallel()
		root := writeSettingsRepository(test, `{"extends":"./NexusCohere.jsonc","rules":{}}`, map[string]string{
			"service/go.mod":               "module example.com/service\n\ngo 1.27\n",
			"service/Service.go":           "package service\n",
			"service/Cohere.ts":            refusedSettings,
			"swift_language/Package.swift": discoveryPackage,
			"swift_language/Cohere.ts":     refusedSettings,
		})
		for _, directory := range []string{"service", "swift_language"} {
			output, code := runCohereInProcess(test, filepath.Join(root, directory), "--lint")
			if code != 1 || !strings.Contains(output, directory+"/Cohere.ts "+plainFolderRefusal) {
				test.Errorf("%s: exit %d, want 1 and the refusal of its Cohere.ts:\n%s", directory, code, output)
			}
		}
	})
	test.Run("inside a submodule", func(test *testing.T) {
		test.Parallel()
		root := writeLibraryRepository(test, `{"extends":"./NexusCohere.jsonc","rules":{}}`,
			`{"extends":"./NexusCohere.jsonc","ignorePatterns":["kept/Cohere.ts"],"rules":{}}`,
			map[string]string{
				"Root.ts":                    "export const root = 1;\n",
				"library/.gitignore":         "scratch/Cohere.ts\n",
				"library/tools/Cohere.ts":    refusedSettings,
				"library/tools/Tool.ts":      "export const tool = 1;\n",
				"library/kept/Cohere.ts":     refusedSettings,
				"library/kept/Kept.ts":       "export const kept = 1;\n",
				"library/scratch/Cohere.ts":  refusedSettings,
				"library/scratch/Scratch.ts": "export const scratch = 1;\n",
			})
		output, code := runCohereInProcess(test, root, "--lint")
		want := "library/tools/Cohere.ts " + plainFolderRefusal + ": each file is judged by the Cohere.ts at its " +
			`repository's root (library/Cohere.ts), so write its rules there as an override for "tools/**", or ` +
			"delete it"
		if code != 1 || !strings.Contains(output, want) ||
			strings.Contains(output, "kept/Cohere.ts "+plainFolderRefusal) ||
			strings.Contains(output, "scratch/Cohere.ts "+plainFolderRefusal) {
			test.Errorf("exit %d, want 1, %q, and neither left-out file refused:\n%s", code, want, output)
		}
	})
	// No program file sits below library/docs/, so no walk up from one meets its Cohere.ts: the run finds it in the
	// submodule's own tree, under a run that lints alone as under one that formats.
	test.Run("inside a submodule, in a folder holding no program file", func(test *testing.T) {
		test.Parallel()
		root := writeLibraryRepository(test, `{"extends":"./NexusCohere.jsonc","rules":{}}`,
			`{"extends":"./NexusCohere.jsonc","rules":{}}`,
			map[string]string{
				"Root.ts":                "export const root = 1;\n",
				"library/Thing.ts":       "export const thing = 1;\n",
				"library/docs/Cohere.ts": refusedSettings,
				"library/docs/data.json": "{\"data\": 1}\n",
			})
		for _, arguments := range [][]string{{"--no-cache", "--no-fix"}, {"--lint"}, {"--no-fix", "--no-format"},
			{"--format-only"}} {
			output, code := runCohereInProcess(test, root, arguments...)
			if code != 1 || !strings.Contains(output, "library/docs/Cohere.ts "+plainFolderRefusal) {
				test.Errorf("%v: exit %d, want 1 and the refusal of library/docs/Cohere.ts:\n%s", arguments, code,
					output)
			}
		}
	})
	// Two projects below the root and none at it: a run that does not format starts no format project there, so one
	// of the two project runs scans the submodules for both (submoduleScanner).
	test.Run("inside a submodule, at a root of several projects none of which is at the root", func(test *testing.T) {
		test.Parallel()
		children := buildCohere(test)
		const projectTsconfig = `{"compilerOptions": {"strict": true, "noEmit": true}, "include": ["*.ts"]}`
		root := writeSettingsRepository(test, `{"extends":"./NexusCohere.jsonc","rules":{}}`, map[string]string{
			".gitignore":             ".cache/\n",
			"apps/web/tsconfig.json": projectTsconfig,
			"apps/web/Web.ts":        "export const web = 1;\n",
			"apps/api/tsconfig.json": projectTsconfig,
			"apps/api/Api.ts":        "export const api = 1;\n",
			".gitmodules":            "[submodule \"library\"]\n\tpath = library\n\turl = ../library\n",
			"library/.git":           "gitdir: ../.git/modules/library\n",
			"library/docs/data.json": "{\"data\": 1}\n",
			"library/docs/Cohere.ts": refusedSettings,
		})
		for _, arguments := range [][]string{{"--no-cache", "--no-fix", "--no-format"}, {"--no-cache", "--lint"},
			{"--no-cache", "--types"}} {
			output, code := runInProcessAs(test, inProcessRun{children: children}, root, nil, arguments...)
			if code != 1 || !strings.Contains(output, "library/docs/Cohere.ts "+plainFolderRefusal) {
				test.Errorf("%v: exit %d, want 1 and the refusal of library/docs/Cohere.ts:\n%s", arguments, code,
					output)
			}
		}
	})
	// A run naming a file of a project below the root, from a root that is a project of its own, routes the file to
	// its project's run, the only child it starts, so that child scans the submodules for the run.
	test.Run("inside a submodule, at a run naming a file of a project below the root", func(test *testing.T) {
		test.Parallel()
		children := buildCohere(test)
		root := writeSettingsRepository(test, `{"extends":"./NexusCohere.jsonc","rules":{}}`, map[string]string{
			".gitignore":             ".cache/\n",
			"tsconfig.json":          `{"compilerOptions": {"strict": true, "noEmit": true}, "include": ["source"]}`,
			"source/Index.ts":        "export const index = 1;\n",
			"apps/web/tsconfig.json": `{"compilerOptions": {"strict": true, "noEmit": true}, "include": ["*.ts"]}`,
			"apps/web/Web.ts":        "export const web = 1;\n",
			".gitmodules":            "[submodule \"library\"]\n\tpath = library\n\turl = ../library\n",
			"library/.git":           "gitdir: ../.git/modules/library\n",
			"library/docs/data.json": "{\"data\": 1}\n",
			"library/docs/Cohere.ts": refusedSettings,
		})
		output, code := runInProcessAs(test, inProcessRun{children: children}, root, nil, "--no-cache", "--lint",
			"apps/web/Web.ts")
		if code != 1 || !strings.Contains(output, "library/docs/Cohere.ts "+plainFolderRefusal) {
			test.Errorf("exit %d, want 1 and the refusal of library/docs/Cohere.ts:\n%s", code, output)
		}
	})
}

// Outside every repository a folder's Cohere.ts governs its own files, for lint as for format (#r1wsj43): there is no
// repository root to refuse it against, so the nearest settings file decides, and src/'s turns off what the root's
// turns on.
func TestOutsideEveryRepositoryAFoldersCohereTsGovernsItsFiles(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeTree(test, root, map[string]string{
		"tsconfig.json":     dispatchTsconfig,
		"NexusCohere.jsonc": `{"format":{"ignore":[]}}`,
		"Cohere.ts": settings_fixture.CohereTypeScript(
			`{"extends":"./NexusCohere.jsonc","rules":{"no-debugger":"error"}}`,
		),
		"Root.ts":               debuggedSource,
		"src/NexusCohere.jsonc": `{"format":{"ignore":[]}}`,
		"src/Cohere.ts": settings_fixture.CohereTypeScript(
			`{"extends":"./NexusCohere.jsonc","rules":{"no-debugger":"off"}}`,
		),
		"src/Thing.ts": debuggedSource,
	})
	output, _ := runCohereInProcess(test, root, "--no-fix", "--lint")
	if strings.Contains(output, plainFolderRefusal) || !findingAt(output, root, "Root.ts", "2:5") ||
		findingAt(output, root, "src/Thing.ts", "2:5") {
		test.Errorf("want Root.ts's finding alone, src/ judged by its own settings, and no refusal:\n%s", output)
	}
}

// A guard a nested repository turns off withdraws the trust it gives in every file of the program, the parent's
// included, and the run names the file that withdrew it (#r1wsj43): the library's top level turns
// adamic/no-hidden-key-write off, so adamic/single-spread, on at the root, no longer trusts an exact const.
func TestAGuardOffInANestedRepositoryWithdrawsTheTrustInTheParentsFiles(test *testing.T) {
	test.Parallel()
	root := writeLibraryRepository(test,
		`{"extends":"./NexusCohere.jsonc","rules":{"adamic/single-spread":"error",`+
			`"adamic/no-optional-widening":"error","adamic/no-hidden-key-write":"error"}}`,
		`{"extends":"./NexusCohere.jsonc","rules":{"adamic/no-optional-widening":"error",`+
			`"adamic/no-hidden-key-write":"off"}}`,
		map[string]string{"Root.ts": "export const root = 1;\n", "library/Thing.ts": "export const thing = 1;\n"})
	output, _ := runCohereInProcess(test, root, "--no-fix", "--lint")
	want := "trust withdrawn: adamic/single-spread trusts adamic/no-hidden-key-write to be on for every linted file, " +
		"and the settings turn it off for `library/Thing.ts` by the top-level settings of `library/Cohere.ts`"
	if !strings.Contains(output, want) {
		test.Errorf("the run does not say %q:\n%s", want, output)
	}
}

// A run started inside the library judges the library's files as a run at the root does (#r1wsj43): both find the
// project above, and each file is judged by its own repository's settings, whatever the starting directory.
func TestARunStartedInsideTheLibraryGivesTheSameVerdictForItsFiles(test *testing.T) {
	test.Parallel()
	root := writeLibraryRepository(test,
		`{"extends":"./NexusCohere.jsonc","rules":{"no-debugger":"off"}}`,
		`{"extends":"./NexusCohere.jsonc","rules":{"no-debugger":"error"}}`,
		map[string]string{"Root.ts": debuggedSource, "library/Thing.ts": debuggedSource})
	atRoot, _ := runCohereInProcess(test, root, "--no-fix", "--lint")
	inside, _ := runCohereInProcess(test, filepath.Join(root, "library"), "--no-fix", "--lint")
	for name, output := range map[string]string{"at the root": atRoot, "inside the library": inside} {
		if !findingAt(output, root, "library/Thing.ts", "2:5") || findingAt(output, root, "Root.ts", "2:5") {
			test.Errorf("%s: want library/Thing.ts's finding alone, by the library's settings:\n%s", name, output)
		}
	}
}

// An override in the run's Cohere.ts that reaches only a submodule's files is refused, naming the file it belongs in
// (#r1wsj43): the submodule's files are judged by its own settings, so the override would apply to nothing. When the
// submodule keeps no Cohere.ts, the words name the one to create.
func TestAParentOverrideIntoASubmoduleIsRefused(test *testing.T) {
	test.Parallel()
	rootSettings := `{"extends":"./NexusCohere.jsonc","rules":{"no-debugger":"error"},` +
		`"overrides":[{"files":["library/**"],"rules":{"no-debugger":"off"}}]}`
	for _, row := range []struct {
		name, librarySettings, want string
	}{
		{"the submodule keeps a Cohere.ts", `{"extends":"./NexusCohere.jsonc","rules":{}}`,
			`override pattern "library/**" in Cohere.ts reaches only files library/Cohere.ts governs, a repository ` +
				"of its own: write the override there"},
		{"the submodule keeps none", "",
			`override pattern "library/**" in Cohere.ts reaches only files of library, a repository of its own that ` +
				"keeps no Cohere.ts: create library/Cohere.ts and write the override there"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			root := writeLibraryRepository(test, rootSettings, row.librarySettings,
				map[string]string{"Root.ts": "export const root = 1;\n", "library/Thing.ts": debuggedSource})
			output, code := runCohereInProcess(test, root, "--no-fix", "--lint")
			if code != 1 || !strings.Contains(output, row.want) {
				test.Errorf("exit %d, want 1 and %q:\n%s", code, row.want, output)
			}
		})
	}
}

// A nested repository judged by the house stack alone says so on a sets line of its own, prefixed by its directory,
// so a repository that loses its consumer's sets is never silent (#r1wsj43).
func TestANestedRepositoryOnTheHouseStackIsNamedOnItsOwnSetsLine(test *testing.T) {
	test.Parallel()
	root := writeLibraryRepository(test, `{"extends":"./NexusCohere.jsonc","rules":{}}`, "",
		map[string]string{"Root.ts": "export const root = 1;\n", "library/Thing.ts": "export const thing = 1;\n"})
	output, _ := runCohereInProcess(test, root, "--no-fix", "--lint")
	if want := "\nlibrary sets: cohere:typescript on every file;"; !strings.Contains(output, want) {
		test.Errorf("the run does not say %q:\n%s", want, output)
	}
}

// An edit to a nested repository's Cohere.ts that changes only a rule's options changes the finding a warm run
// reports (#r1wsj43): every configuration's chain is in the findings key, so the library's file is judged again
// rather than replayed under its old options.
func TestAnOptionsOnlyEditToANestedCohereTsChangesTheFinding(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	librarySettings := func(maximum string) string {
		return settings_fixture.CohereTypeScript(`{"rules":{"max-lines":["error",{"max":` + maximum + `}]}}`)
	}
	fixture.write(".gitmodules", "[submodule \"source/library\"]\n\tpath = source/library\n\turl = ../library\n")
	fixture.write("source/library/.git", "gitdir: ../../.git/modules/library\n")
	fixture.write("source/library/Cohere.ts", librarySettings("1"))
	fixture.write("source/library/Long.ts", "export const first = 1;\nexport const second = 2;\n")
	fixture.commit()
	ruleSettingsCacheRecord(fixture)

	fixture.write("source/library/Cohere.ts", librarySettings("50"))
	ruleSettingsCacheHoldWarmToCold(fixture, "the library's max-lines option changed")
}

// A settings file created in a plain folder inside a nested repository is refused by the next run rather than
// replayed past (#r1wsj43): every directory between a program file and its repository's root is an input of the run,
// so creating one there misses the record. The tsconfig names its files, so the compiler lists no directory, the
// file is created in inner/, above the one the program reads from, so no read file's directory sees it, and the
// fixture's runs never format, so no format walk lists inner/ either: only the walked directories the settings
// declare see the new file. The library is a clone no .gitmodules declares, so no walk of the declared submodules
// finds it either.
func TestAPlainFoldersSettingsFileCreatedInASubmoduleMissesTheRunCache(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	fixture.write("tsconfig.json", `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022",`+
		`"module":"esnext","moduleResolution":"bundler"},"files":["source/a.ts","source/library/inner/deep/Inner.ts"]}`)
	fixture.write("source/library/.git/HEAD", "ref: refs/heads/main\n")
	fixture.write("source/library/inner/deep/Inner.ts", "export const inner = 1;\n")
	fixture.commit()
	fixture.establishHit("--no-fix")

	fixture.write("source/library/inner/Cohere.ts", settings_fixture.CohereTypeScript(`{"rules":{}}`))
	output, code := fixture.run(true, "--no-fix")
	if code != 1 || !strings.Contains(output, "source/library/inner/Cohere.ts "+plainFolderRefusal) {
		test.Errorf("exit %d, want 1 and the refusal, not a replay:\n%s", code, output)
	}
}

// A submodule's own Cohere.ts may carry `settings`, as Structure's does for better-tailwindcss's entryPoint
// (#r1wsj43): it is its repository's own file, so the settings are read for the submodule's files, never for the
// root's, and nothing refuses them. The library names its stylesheet and a callee, mergeClassNames, which replaces
// the default ones; the root writes no settings and keeps the defaults, cn among them.
func TestASubmodulesOwnSettingsAreReadForItsFilesAlone(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	if writeError := written_repository.Write(root); writeError != nil {
		test.Fatal(writeError)
	}
	const calls = "declare function mergeClassNames(...classes: string[]): string;\n" +
		"declare function cn(...classes: string[]): string;\n" +
		"export const ours = mergeClassNames('flex flex');\n" +
		"export const theirs = cn('p-2 p-2');\n"
	writeTree(test, root, map[string]string{
		"tsconfig.json":   tailwindProjectConfiguration,
		".gitignore":      "node_modules/\n",
		"Cohere.ts":       settings_fixture.CohereTypeScript(`{"rules": {}}`),
		"app/globals.css": `@import "tailwindcss";`,
		"Root.ts":         calls,
		".gitmodules":     "[submodule \"library\"]\n\tpath = library\n\turl = ../library\n",
		"library/.git":    "gitdir: ../.git/modules/library\n",
		"library/Cohere.ts": settings_fixture.CohereTypeScript(
			`{"rules": {}, "settings": {"better-tailwindcss": {"entryPoint": "./design/brand.css", ` +
				`"callees": ["mergeClassNames"]}}}`,
		),
		"library/design/brand.css": `@import "tailwindcss";`,
		"library/Thing.ts":         calls,
	})
	if createDirectoryError := os.MkdirAll(filepath.Join(root, "node_modules"), 0o755); createDirectoryError != nil {
		test.Fatal(createDirectoryError)
	}
	if symlinkError := os.Symlink(
		vendored.TailwindPackageRootForTest(test),
		filepath.Join(root, "node_modules", "tailwindcss"),
	); symlinkError != nil {
		test.Fatal(symlinkError)
	}
	output, _ := runCohereInProcess(test, root, "--no-fix", "--lint", "--no-cache")
	if strings.Contains(output, `writes settings["better-tailwindcss"]`) ||
		!strings.Contains(output, "library sets: ") ||
		!strings.Contains(output, "design/brand.css is a Tailwind stylesheet") {
		test.Fatalf("the library's settings were refused, or its stylesheet not read from them:\n%s", output)
	}
	for _, row := range []struct {
		file, position string
		want           bool
	}{
		{"library/Thing.ts", "3:38", true},
		{"library/Thing.ts", "4:27", false},
		{"Root.ts", "3:38", false},
		{"Root.ts", "4:27", true},
	} {
		if found := findingAt(output, root, row.file, row.position); found != row.want {
			test.Errorf("%s:%s found %t, want %t: the library's callees for its own files, the defaults for the "+
				"root's:\n%s", row.file, row.position, found, row.want, output)
		}
	}
}
