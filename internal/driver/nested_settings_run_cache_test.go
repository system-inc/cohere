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
// .gitignore is rewritten, or until `git add -f` puts the file in the library's index, which moves no .gitignore,
// whether the clone kept an index already or writes its first.
func TestANestedRepositorysGitRulesThatStopLeavingOutAPlainFoldersSettingsFileMissTheRunCache(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name    string
		indexed bool
		change  func(fixture *runCacheFixture)
	}{
		{"the .gitignore no longer names it", true, func(fixture *runCacheFixture) {
			fixture.write("source/library/.gitignore", "other\n")
		}},
		{"git add -f tracks it", true, func(fixture *runCacheFixture) {
			fixture.writeLibraryIndex("scratch/Cohere.ts", "scratch/Scratch.ts")
		}},
		{"git add -f in a clone with no index yet", false, func(fixture *runCacheFixture) {
			fixture.writeLibraryIndex("scratch/Cohere.ts")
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
			// A clone that has never staged a file has no index until its first `git add`.
			if row.indexed {
				fixture.writeLibraryIndex("scratch/Scratch.ts")
			}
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

// A root of several projects, none of them at the root, run with `--no-format`, still scans its submodules for a plain
// folder's settings file (#r1wsj43): no format project stands for the root there, so the run above names one project's
// run to scan for every project. Its run records the scan's listings, so a Cohere.ts created in a submodule's folder of
// data after two green runs misses that run's cache and is refused, never replayed past.
func TestARootOfSeveralProjectsRunWithoutFormattingRefusesAPlainFoldersSettingsFileInASubmodule(test *testing.T) {
	test.Parallel()
	children := buildCohere(test)
	const projectTsconfig = `{"compilerOptions": {"strict": true, "noEmit": true}, "include": ["*.ts"]}`
	root := writeSettingsRepository(test, `{"extends":"./NexusCohere.jsonc","rules":{}}`, map[string]string{
		".gitignore":             ".cache/\n",
		"web/tsconfig.json":      projectTsconfig,
		"web/Web.ts":             "export const web = 1;\n",
		"app/tsconfig.json":      projectTsconfig,
		"app/App.ts":             "export const app = 1;\n",
		".gitmodules":            "[submodule \"library\"]\n\tpath = library\n\turl = ../library\n",
		"library/.git":           "gitdir: ../.git/modules/library\n",
		"library/docs/data.json": "{\"data\": 1}\n",
	})
	run := func() (string, int) {
		test.Helper()
		return runInProcessAs(test, inProcessRun{children: children}, root, nil, "--no-fix", "--no-format")
	}
	for _, attempt := range []string{"the first run", "the second run"} {
		if output, code := run(); code != 0 {
			test.Fatalf("%s: exit %d over a clean tree, so the refusal below proves nothing:\n%s", attempt, code,
				output)
		}
	}
	writeTree(test, root, map[string]string{
		"library/docs/Cohere.ts": settings_fixture.CohereTypeScript(`{"rules":{}}`),
	})
	if output, code := run(); code != 1 || !strings.Contains(output, "library/docs/Cohere.ts "+plainFolderRefusal) {
		test.Errorf("exit %d, want 1 and the refusal of library/docs/Cohere.ts:\n%s", code, output)
	}
}

// A swift block a Package.swift justified is refused by the next run once that Package.swift is deleted, rather than
// replayed past (#r1wsj43): the Swift block reader's walk declares every directory it listed. The run is a TypeScript
// project's run of a root that also holds a Swift package, as discovery starts it, which discovers nothing itself, so
// the walk is the only reader of the block on its side.
func TestASwiftBlockWhoseLastPackageIsDeletedMissesTheRunCache(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	fixture.write("Cohere.ts", settings_fixture.CohereTypeScript(`{"rules":{`+
		`"nexus/consistency-no-ambiguous-identifier":"off","@typescript-eslint/no-inferrable-types":"off",`+
		`"no-debugger":"error","no-var":"error"},"swift":{"rules":{}}}`))
	fixture.write("swift/Package.swift", "// swift-tools-version:6.0\n")
	fixture.commit()
	environment := []string{projectKindVariable + "=" + string(projectKindTypeScriptProgram)}
	run := func() (string, int) {
		test.Helper()
		return fixture.runAs(inProcessRun{}, fixture.root, environment,
			"--directory", fixture.root, "--no-fix", "--no-format", "--verbose")
	}
	run()
	if output, code := run(); code != 0 || !isRunCacheReplay(output) {
		test.Fatalf("exit %d, want an unchanged tree's run replayed, so nothing below can show a change was "+
			"noticed:\n%s", code, output)
	}

	fixture.remove("swift/Package.swift")
	if output, code := run(); code != 1 || isRunCacheReplay(output) || !strings.Contains(output, `declares "swift"`) {
		test.Errorf("exit %d, want 1 and the swift block refused, not a replay:\n%s", code, output)
	}
}

// A Package.swift under a folder the repository ignores never justifies a swift block, read from the run's own
// settings and git's rules alike (#r1wsj43): the TypeScript project's run of a root holding Swift refuses the block
// when the only package is under a folder its ignorePatterns or its .gitignore leave out, and reads it otherwise.
func TestAPackageUnderAnIgnoredFolderGivesASwiftBlockNoReader(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name, ignorePatterns, gitignore string
		refused                         bool
	}{
		{"a package in a plain folder", "", "", false},
		{"a package under a folder ignorePatterns leave out", `"ignorePatterns":["vendor/**"],`, "", true},
		{"a package under a folder .gitignore leaves out", "", "vendor/\n", true},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newRunCacheFixture(test)
			fixture.write("Cohere.ts", settings_fixture.CohereTypeScript(`{`+row.ignorePatterns+`"rules":{`+
				`"nexus/consistency-no-ambiguous-identifier":"off","@typescript-eslint/no-inferrable-types":"off"},`+
				`"swift":{"rules":{}}}`))
			fixture.write(".gitignore", ".cache/\nnode_modules/\n"+row.gitignore)
			fixture.commit()
			// After the commit, so the index does not track it, as `git add` would not under the .gitignore.
			fixture.write("vendor/Package.swift", "// swift-tools-version:6.0\n")
			output, code := fixture.runAs(inProcessRun{}, fixture.root,
				[]string{projectKindVariable + "=" + string(projectKindTypeScriptProgram)},
				"--directory", fixture.root, "--no-fix", "--no-format", "--no-cache", "--verbose")
			if refused := code == 1 && strings.Contains(output, `declares "swift"`); refused != row.refused {
				test.Errorf("exit %d, the swift block refused %t, want %t:\n%s", code, refused, row.refused, output)
			}
		})
	}
}
