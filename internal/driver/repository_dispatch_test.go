package driver

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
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

// A nested repository judged by the detected sets alone says so on a sets line of its own, prefixed by its directory,
// so a repository that loses its consumer's sets is never silent (#r1wsj43).
func TestANestedRepositoryOnTheDetectedSetsIsNamedOnItsOwnSetsLine(test *testing.T) {
	test.Parallel()
	root := writeLibraryRepository(test, `{"extends":"./NexusCohere.jsonc","rules":{}}`, "",
		map[string]string{"Root.ts": "export const root = 1;\n", "library/Thing.ts": "export const thing = 1;\n"})
	output, _ := runCohereInProcess(test, root, "--no-fix", "--lint")
	if want := "\nlibrary sets: cohere:typescript on every file;"; !strings.Contains(output, want) {
		test.Errorf("the run does not say %q:\n%s", want, output)
	}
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
