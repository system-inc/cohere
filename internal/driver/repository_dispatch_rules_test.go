//go:build cohere_rules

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
