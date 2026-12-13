package driver

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/edit/write_root"
	"github.com/system-inc/cohere/internal/format/format_files"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// TestARunThatWritesFormatsEveryNestedRepositoryTheRootDoesNotIgnore is Kirk's ruling of Dec 12 (#s1jv8bs): the
// nested pass of a run that writes formats every declared submodule, and every one those declare, inside the run's
// root; a submodule the root's ignorePatterns name, at any depth, is neither read nor written; and a file the
// submodule's own ignore rules leave out, and a clone nobody declared, are left alone.
func TestARunThatWritesFormatsEveryNestedRepositoryTheRootDoesNotIgnore(test *testing.T) {
	test.Parallel()
	formatter := prettierLike()
	formatter.enumerate = func(walkRoot string) (format_files.Enumeration, error) {
		return format_files.Enumerate(walkRoot, formatter.Handles)
	}
	write := func(root string) nestedDriftCheck {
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
		root := nestedTree(test)
		check := write(root)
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
		if again := write(root); nestedWritten(again) != 0 || len(again.Drift) != 0 {
			test.Errorf("a second pass wrote %d files and found %d drifted, want none", nestedWritten(again),
				len(again.Drift))
		}
	})

	test.Run("a nested repository the root ignores is left alone, with what it declares", func(test *testing.T) {
		test.Parallel()
		root := nestedTree(test)
		writeTree(test, root, map[string]string{
			"Cohere.ts": settings_fixture.CohereTypeScript(
				`{"ignorePatterns":[{"pattern":"library/inner/**","reason":"Somebody else's code.","kind":"ThirdParty"}]}`,
			),
		})
		before := treeSnapshot(test, filepath.Join(root, "library", "inner"))
		check := write(root)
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
