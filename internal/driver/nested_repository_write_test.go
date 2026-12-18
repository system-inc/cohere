package driver

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/edit/write_root"
	"github.com/system-inc/cohere/internal/format/format_files"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
	"github.com/system-inc/cohere/internal/testing/written_repository"
)

// TestARunThatWritesFormatsEveryNestedRepositoryTheRootDoesNotIgnore is Kirk's ruling of Dec 12 (#s1jv8bs): the
// nested pass of a run that writes formats every declared submodule, and every one those declare, inside the run's
// root; a submodule the root's ignorePatterns name, at any depth, is neither read nor written; and a file the
// submodule's own ignore rules leave out, and a clone nobody declared, are left alone.
func TestARunThatWritesFormatsEveryNestedRepositoryTheRootDoesNotIgnore(test *testing.T) {
	test.Parallel()
	// Each subtest builds its own, since the parallel subtests would otherwise share the fake's record of the root it
	// enumerated.
	walkingFormatter := func() *fakeFormatter {
		formatter := prettierLike()
		formatter.enumerate = func(walkRoot string) (format_files.Enumeration, error) {
			return format_files.Enumerate(walkRoot, formatter.Handles)
		}
		return formatter
	}
	write := func(test *testing.T, formatter *fakeFormatter, root string) nestedDriftCheck {
		test.Helper()
		writeRoot, writeRootError := write_root.New(root)
		if writeRootError != nil {
			test.Fatal(writeRootError)
		}
		check, checkNestedRepositoriesError := checkNestedRepositories(
			isolatedInvocation(),
			formatter,
			root,
			false,
			&writeRoot,
		)
		if checkNestedRepositoriesError != nil {
			test.Fatal(checkNestedRepositoriesError)
		}
		return check
	}
	const thingFormatted = "export const thing = 1\n"
	const deepFormatted = "export const deep = 1\n"

	test.Run("every nested repository is formatted", func(test *testing.T) {
		test.Parallel()
		formatter := walkingFormatter()
		root := nestedTree(test)
		check := write(test, formatter, root)
		if !check.Wrote || nestedWritten(check) != 2 {
			test.Fatalf("wrote %t, %d files, want 2: Thing.ts and Deep.ts", check.Wrote, nestedWritten(check))
		}
		for path, want := range map[string]string{
			"library/source/Thing.ts":  thingFormatted,
			"library/inner/Deep.ts":    deepFormatted,
			"library/ignored/Skip.ts":  "export const skip   =   1\n",
			"projects/clone/Clone.ts":  "export const clone   =   1\n",
			"modules/Host.ts":          "export const host   =   1\n",
			"library/source/Tidy.ts":   "export const tidy = 1\n",
			"library/inner/Settled.ts": "export const settled = 1\n",
		} {
			if got := readForTest(test, filepath.Join(root, path)); got != want {
				test.Errorf("%s holds %q, want %q", path, got, want)
			}
		}

		// Formatted, the next pass writes nothing and reports nothing.
		if again := write(test, formatter, root); nestedWritten(again) != 0 || len(again.Drift) != 0 {
			test.Errorf("a second pass wrote %d files and found %d drifted, want none", nestedWritten(again),
				len(again.Drift))
		}
	})

	test.Run("a nested repository the root ignores is left alone, with what it declares", func(test *testing.T) {
		test.Parallel()
		formatter := walkingFormatter()
		root := nestedTree(test)
		writeTree(test, root, map[string]string{
			"Cohere.ts": settings_fixture.CohereTypeScript(
				`{"ignorePatterns":[{"pattern":"library/inner/**","reason":"Somebody else's code.","kind":"ThirdParty"}]}`,
			),
		})
		before := treeSnapshot(test, filepath.Join(root, "library", "inner"))
		check := write(test, formatter, root)
		if got := readForTest(test, filepath.Join(root, "library/source/Thing.ts")); got != thingFormatted {
			test.Errorf("the library the root keeps was not formatted: %q", got)
		}
		assertTreeUnchanged(test, filepath.Join(root, "library", "inner"), before, "the nested pass")
		want := []string{
			"note: nested repository library/inner not read or written: the root's ignorePatterns match it",
		}
		if !slices.Equal(check.Notes, want) {
			test.Errorf("notes %q, want %q", check.Notes, want)
		}
		if check.Repositories != 1 {
			test.Errorf("read %d repositories, want the library alone", check.Repositories)
		}
	})
}

// TestASubmodulesOwnCohereTsStandsWhereAPlainFoldersIsRefused is the rule of #r1wsj43 through the binary: the same
// tree in a repository, its library once a plain folder and once a submodule. As a plain folder the library's
// Cohere.ts is refused by name, and the run writes nothing. As a submodule it is the library's own, and the root run
// formats the library, the root's ignorePatterns still reaching inside it: the parent decided not to check what they
// name. The library's own ignorePatterns leave out what they name too, since the library's files are judged by its
// own settings.
func TestASubmodulesOwnCohereTsStandsWhereAPlainFoldersIsRefused(test *testing.T) {
	test.Parallel()
	const misformatted = "export const value   =   1\n"
	rootSettings := `import type { CohereConfigurationInterface } from "@system-inc/cohere/CohereConfiguration";

export default {
  extends: "./NexusCohere.jsonc",
  ignorePatterns: [{ pattern: "library/generated/**", reason: "Written by a tool.", kind: "Generated" }],
} satisfies CohereConfigurationInterface;
`
	librarySettings := `import type { CohereConfigurationInterface } from "@system-inc/cohere/CohereConfiguration";

export default {
  extends: "./NexusCohere.jsonc",
  ignorePatterns: [{ pattern: "own/**", reason: "Left out by the library alone.", kind: "Input" }],
} satisfies CohereConfigurationInterface;
`
	files := []string{"library/Plain.ts", "library/own/Own.ts", "library/generated/Generated.ts"}
	rootRun := func(submodule bool) (string, int, []string) {
		test.Helper()
		root := test.TempDir()
		if writeError := written_repository.Write(root); writeError != nil {
			test.Fatal(writeError)
		}
		tree := map[string]string{
			"tsconfig.json": "{ \"compilerOptions\": { \"strict\": true, \"noEmit\": true }, " +
				"\"files\": [\"Root.ts\"] }\n",
			"Cohere.ts":                 rootSettings,
			"NexusCohere.jsonc":         "{ \"format\": { \"ignore\": [] } }\n",
			".gitignore":                ".cache/\n",
			"Root.ts":                   "export const root = 1;\n",
			"library/Cohere.ts":         librarySettings,
			"library/NexusCohere.jsonc": "{ \"format\": { \"ignore\": [] } }\n",
		}
		for _, file := range files {
			tree[file] = misformatted
		}
		if submodule {
			tree[".gitmodules"] = "[submodule \"library\"]\n\tpath = library\n\turl = ../library\n"
			tree["library/.git"] = "gitdir: ../.git/modules/library\n"
		}
		writeTree(test, root, tree)
		output, code := runCohereInProcess(test, root, "--no-cache")
		formatted := []string{}
		for _, file := range files {
			if readForTest(test, filepath.Join(root, file)) != misformatted {
				formatted = append(formatted, file)
			}
		}
		return output, code, formatted
	}

	output, code, formatted := rootRun(false)
	if code != 1 || !strings.Contains(output, "library/Cohere.ts "+plainFolderRefusal) || len(formatted) != 0 {
		test.Errorf("as a plain folder: exit %d, formatted %v, want 1, the refusal of library/Cohere.ts and nothing "+
			"written:\n%s", code, formatted, output)
	}
	output, code, formatted = rootRun(true)
	if want := []string{"library/Plain.ts"}; code != 0 || !slices.Equal(formatted, want) {
		test.Errorf("as a submodule: exit %d, formatted %v, want 0 and %v:\n%s", code, formatted, want, output)
	}
}
