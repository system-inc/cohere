package driver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/git_index_testing"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// A plain folder's settings file a nested repository's git rules leave out is refused by the next run once they stop
// leaving it out, rather than replayed past (#r1wsj43): the .gitignore files, the exclude file and the index the run
// asked are its inputs. The library is a clone of its own, and its .gitignore leaves scratch/Cohere.ts out until the
// .gitignore is rewritten, or until `git add -f` puts the file in the library's index, which moves no .gitignore.
func TestANestedRepositorysGitRulesThatStopLeavingOutAPlainFoldersSettingsFileMissTheRunCache(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name   string
		change func(fixture *runCacheFixture)
	}{
		{"the .gitignore no longer names it", func(fixture *runCacheFixture) {
			fixture.write("source/library/.gitignore", "other\n")
		}},
		{"git add -f tracks it", func(fixture *runCacheFixture) {
			fixture.writeLibraryIndex("scratch/Cohere.ts", "scratch/Scratch.ts")
		}},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newRunCacheFixture(test)
			fixture.write("tsconfig.json", `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022",`+
				`"module":"esnext","moduleResolution":"bundler"},"files":["source/a.ts",`+
				`"source/library/scratch/Scratch.ts"]}`)
			fixture.write("source/library/.git/HEAD", "ref: refs/heads/main\n")
			fixture.write("source/library/.gitignore", "scratch/Cohere.ts\n")
			fixture.write("source/library/scratch/Cohere.ts", settings_fixture.CohereTypeScript(`{"rules":{}}`))
			fixture.write("source/library/scratch/Scratch.ts", "export const scratch = 1;\n")
			fixture.commit()
			fixture.writeLibraryIndex("scratch/Scratch.ts")
			fixture.establishHit("--no-fix")

			row.change(fixture)
			output, code := fixture.run(true, "--no-fix")
			if code != 1 || !strings.Contains(output, "source/library/scratch/Cohere.ts "+plainFolderRefusal) {
				test.Errorf("exit %d, want 1 and the refusal, not a replay:\n%s", code, output)
			}
		})
	}
}

// writeLibraryIndex writes the index of the fixture's clone at source/library, tracking paths, each relative to it.
func (fixture *runCacheFixture) writeLibraryIndex(paths ...string) {
	fixture.test.Helper()
	if writeError := git_index_testing.Write(
		filepath.Join(fixture.root, "source", "library", ".git"),
		paths...,
	); writeError != nil {
		fixture.test.Fatalf("writing the library's index: %v", writeError)
	}
}

// A program file outside the run's repository, which takes the run's settings and whose directories no settings
// reader reads, puts none of the directories above it among the run's inputs (#r1wsj43): a directory created beside
// it, in the folder that holds both trees, leaves the warm run a replay.
func TestAProgramFileOutsideTheRunsRepositoryDeclaresNoDirectoryAboveIt(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	shared := test.TempDir()
	relative, relativeError := filepath.Rel(fixture.root, shared)
	if relativeError != nil {
		test.Fatal(relativeError)
	}
	if writeError := os.WriteFile(
		filepath.Join(shared, "Shared.ts"),
		[]byte("export const shared = 1;\n"),
		0o644,
	); writeError != nil {
		test.Fatal(writeError)
	}
	fixture.write("tsconfig.json", `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022",`+
		`"module":"esnext","moduleResolution":"bundler"},"include":["source","`+filepath.ToSlash(relative)+`/*.ts"]}`)
	fixture.commit()
	fixture.establishHit("--no-fix")

	if createDirectoryError := os.Mkdir(
		filepath.Join(filepath.Dir(shared), "beside"),
		0o755,
	); createDirectoryError != nil {
		test.Fatal(createDirectoryError)
	}
	if output, _ := fixture.run(true, "--no-fix"); !isRunCacheReplay(output) {
		test.Errorf("a directory created beside the outside tree missed the run cache:\n%s", output)
	}
}

// A settings file created in a submodule's folder of data after a recorded run is refused by the next run rather than
// replayed past (#r1wsj43): the scan of the submodules runs only on a run that misses, and every directory it listed
// is an input, so the new file moves docs/'s listing. The submodule sits outside the tsconfig's `source`, so no
// program file, the new one included, is below it, and only the scan sees it. The refused run is not recorded, so the
// one after it is refused too, never a replay.
func TestAPlainFoldersSettingsFileCreatedInASubmodulesFolderOfDataMissesTheRunCache(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	fixture.write(".gitmodules", "[submodule \"library\"]\n\tpath = library\n\turl = ../library\n")
	fixture.write("library/.git", "gitdir: ../.git/modules/library\n")
	fixture.write("library/docs/data.json", "{\"data\": 1}\n")
	fixture.commit()
	fixture.establishHit("--no-fix")

	fixture.write("library/docs/Cohere.ts", settings_fixture.CohereTypeScript(`{"rules":{}}`))
	for _, attempt := range []string{"the run after the file was created", "the run after that"} {
		output, code := fixture.run(true, "--no-fix")
		if code != 1 || isRunCacheReplay(output) ||
			!strings.Contains(output, "library/docs/Cohere.ts "+plainFolderRefusal) {
			test.Errorf("%s: exit %d, want 1 and the refusal, not a replay:\n%s", attempt, code, output)
		}
	}
}
