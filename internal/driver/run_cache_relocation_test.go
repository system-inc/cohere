package driver

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// A project copied to another path with its cache, as a commit gate's extract and a fresh lane are, replays its files'
// findings from what the original recorded (#cqzwpnc). These copy the fixture the way those copies are taken, a file
// at a time keeping each file's modification time, as clonefile does, and run the binary installed under the project,
// as a project's node_modules holds it: the binary's path and the root are where the copy differs.

// fixtureBinary is where the fixture keeps the binary its runs are handed, under its node_modules as an install puts
// one. The run stats it and never starts it.
const fixtureBinary = "node_modules/@system-inc/cohere/bin/cohere"

// runInstalled runs cohere in process in root with the binary installed under it, verbose, with no formatting and
// arguments added.
func (fixture *runCacheFixture) runInstalled(root string, arguments ...string) (string, int) {
	fixture.test.Helper()
	return fixture.runAs(inProcessRun{executable: filepath.Join(root, fixtureBinary)}, root, nil,
		verboseArguments(append(arguments, "--no-format"))...)
}

// copyTree copies source to destination, each file with its mode and modification time, as clonefile copies a tree.
// Every file is new, so each has its own inode and change time, which the whole-run record signs.
func copyTree(test *testing.T, source string, destination string) {
	test.Helper()
	walkError := filepath.WalkDir(source, func(path string, entry fs.DirEntry, walkError error) error {
		if walkError != nil {
			return walkError
		}
		relative, relativeError := filepath.Rel(source, path)
		if relativeError != nil {
			return relativeError
		}
		target := filepath.Join(destination, relative)
		information, informationError := entry.Info()
		if informationError != nil {
			return informationError
		}
		if entry.IsDir() {
			return os.MkdirAll(target, information.Mode().Perm())
		}
		contents, readError := os.ReadFile(path)
		if readError != nil {
			return readError
		}
		if writeError := os.WriteFile(target, contents, information.Mode().Perm()); writeError != nil {
			return writeError
		}
		return os.Chtimes(target, information.ModTime(), information.ModTime())
	})
	if walkError != nil {
		test.Fatalf("copying %s to %s: %v", source, destination, walkError)
	}
}

// newRelocationFixture is the run cache fixture with a binary installed under it and a file with a finding, recorded:
// its third run replays, so its findings are on record under the binary installed there.
func newRelocationFixture(test *testing.T) *runCacheFixture {
	test.Helper()
	fixture := newRunCacheFixture(test)
	fixture.write(fixtureBinary, "an installed build\n")
	fixture.write("source/debug.ts", "export function stop(): void {\n    debugger;\n}\n")
	fixture.commit()
	fixture.runInstalled(fixture.root, "--no-fix")
	fixture.runInstalled(fixture.root, "--no-fix")
	if replayed, _ := fixture.runInstalled(fixture.root, "--no-fix"); !isRunCacheReplay(replayed) {
		test.Fatalf("an unchanged tree did not replay, so its findings may not be on record:\n%s", replayed)
	}
	return fixture
}

// A copy of the project at another path, taken with its cache, replays every file's findings rather than walking
// them: nothing the findings depend on moved but where the project sits, which their key no longer holds. The run is
// still not replayed whole, since its record signs each input by inode, and it says what a run with no cache says,
// spelling paths from the copy. A bare run in the copy fixes the copy's file and leaves the original's alone.
func TestAProjectCopiedWithItsCacheReplaysItsFindings(test *testing.T) {
	test.Parallel()
	fixture := newRelocationFixture(test)
	fixture.write("source/fixable.ts", "export const fixable: number = 1;\ndebugger;\n")
	fixture.commit()
	fixture.runInstalled(fixture.root, "--no-fix")

	copied := filepath.Join(test.TempDir(), "elsewhere", "deeper")
	copyTree(test, fixture.root, copied)

	warm, warmExit := fixture.runInstalled(copied, "--no-fix")
	if isRunCacheReplay(warm) {
		test.Fatalf("a copy replayed the original's run whole, where its inputs are other files:\n%s", warm)
	}
	if !strings.Contains(warm, "files replayed from cache") {
		test.Fatalf("a copy taken with its cache replayed no file's findings:\n%s", warm)
	}
	if strings.Contains(warm, fixture.root) {
		test.Errorf("a copy's run names the original's root:\n%s", warm)
	}
	cold, coldExit := fixture.runInstalled(copied, "--no-fix", "--no-cache")
	if librarySetsFindings(warm) != librarySetsFindings(cold) || warmExit != coldExit {
		test.Fatalf("a copy's warm run disagrees with a run with no cache:\n--- warm\n%s\n--- cold\n%s", warm, cold)
	}
	if !strings.Contains(librarySetsFindings(warm), "debug.ts") {
		test.Errorf("a copy's run does not report debug.ts's finding, so the comparison above compared nothing:\n%s",
			warm)
	}

	fixture.runInstalled(copied)
	if fixed := readForTest(test, filepath.Join(copied, "source", "fixable.ts")); strings.Contains(fixed, "debugger") {
		test.Errorf("a bare run in the copy did not fix the copy's file:\n%s", fixed)
	}
	if original := readForTest(test, filepath.Join(fixture.root, "source", "fixable.ts")); !strings.Contains(
		original,
		"debugger",
	) {
		test.Errorf("a bare run in the copy changed the original's file:\n%s", original)
	}
}

// A copy whose tsconfig extends a file outside the project, which changed after the original recorded, replays none
// of the original's findings: a file outside the root is keyed by its whole path and its bytes, never by where it sits
// from the root, so the move carries no record across the change. Its bytes are held twice, by the key's fact for
// each file the tsconfig extends and by each file's settings fingerprint, whose sources end with the tsconfig chain,
// so only a run that hashed neither would replay here. A comment added changes the file's bytes and nothing it means;
// strict turned off changes what it means. Each warm run says what a run with no cache says.
func TestACopiedProjectWhoseOutsideTsconfigChangedMisses(test *testing.T) {
	test.Parallel()
	outside := filepath.Join(test.TempDir(), "tsconfig.base.json")
	if writeError := os.WriteFile(outside, []byte(`{"compilerOptions":{"strict":true}}`), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	fixture := newRunCacheFixture(test)
	fixture.write("tsconfig.json", `{"extends":"`+filepath.ToSlash(outside)+`","compilerOptions":{"noEmit":true,`+
		`"target":"es2022","module":"esnext","moduleResolution":"bundler","incremental":true,`+
		`"tsBuildInfoFile":".cache/ts/tsconfig.tsbuildinfo"},"include":["source"]}`)
	fixture.write(fixtureBinary, "an installed build\n")
	fixture.write("source/debug.ts", "export function stop(): void {\n    debugger;\n}\n")
	fixture.commit()
	fixture.runInstalled(fixture.root, "--no-fix")
	fixture.runInstalled(fixture.root, "--no-fix")
	if replayed, _ := fixture.runInstalled(fixture.root, "--no-fix"); !isRunCacheReplay(replayed) {
		test.Fatalf("an unchanged tree did not replay, so its findings may not be on record:\n%s", replayed)
	}

	copied := filepath.Join(test.TempDir(), "elsewhere")
	copyTree(test, fixture.root, copied)
	// Proven first: the copy replays the original's findings while the outside file is as it was, so each miss below is
	// the change's, not the move's.
	unchanged, _ := fixture.runInstalled(copied, "--no-fix")
	if !strings.Contains(unchanged, "files replayed from cache") {
		test.Fatalf("a copy whose outside tsconfig is unchanged replayed no file's findings:\n%s", unchanged)
	}

	for _, change := range []struct{ name, contents string }{
		{"a comment was added to it", "// shared by every project\n{\"compilerOptions\":{\"strict\":true}}"},
		{"it turned strict off", `{"compilerOptions":{"strict":false}}`},
	} {
		if writeError := os.WriteFile(outside, []byte(change.contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
		moved := filepath.Join(test.TempDir(), "elsewhere")
		copyTree(test, fixture.root, moved)
		warm, warmExit := fixture.runInstalled(moved, "--no-fix")
		if strings.Contains(warm, "files replayed from cache") {
			test.Fatalf("a copy replayed findings taken before its outside tsconfig changed, when %s:\n%s",
				change.name, warm)
		}
		cold, coldExit := fixture.runInstalled(moved, "--no-fix", "--no-cache")
		if librarySetsFindings(warm) != librarySetsFindings(cold) || warmExit != coldExit {
			test.Fatalf("after the outside tsconfig changed, when %s, the warm run disagrees with a run with no "+
				"cache:\n--- warm\n%s\n--- cold\n%s", change.name, warm, cold)
		}
	}
}

// A copy says what a run with no cache says even when the folders above its root decide a rule's verdict: a project
// recorded under a folder named tests and copied out of it has its bare throw reported, where
// base/consistency-no-bare-throw exempts a file whose path holds a test folder. A rule that read where the tree sits
// would replay the original's pass, since the findings key holds no root; rules match patterns against a file's path
// from the root, so the copy's verdict is the original's and both are true (#cqzwpnc).
func TestACopyMovedOutOfATestsFolderReportsWhatAColdRunDoes(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	fixture.write("Cohere.ts", settings_fixture.CohereTypeScript(
		`{"rules":{"nexus/consistency-no-ambiguous-identifier":"off","@typescript-eslint/no-inferrable-types":"off",`+
			`"no-debugger":"error","no-var":"error","base/consistency-no-bare-throw":"error"}}`))
	fixture.write(fixtureBinary, "an installed build\n")
	fixture.write("source/thrower.ts", "export function stop(): void {\n    throw new Error('x');\n}\n")
	fixture.commit()

	original := filepath.Join(test.TempDir(), "tests", "project")
	copyTree(test, fixture.root, original)
	fixture.runInstalled(original, "--no-fix")
	fixture.runInstalled(original, "--no-fix")
	if replayed, _ := fixture.runInstalled(original, "--no-fix"); !isRunCacheReplay(replayed) {
		test.Fatalf("an unchanged tree did not replay, so its findings may not be on record:\n%s", replayed)
	}

	copied := filepath.Join(test.TempDir(), "elsewhere", "project")
	copyTree(test, original, copied)
	warm, warmExit := fixture.runInstalled(copied, "--no-fix")
	cold, coldExit := fixture.runInstalled(copied, "--no-fix", "--no-cache")
	if !strings.Contains(cold, "consistency-no-bare-throw") {
		test.Fatalf("the copy's run with no cache reports no bare throw, so this compares nothing:\n%s", cold)
	}
	if librarySetsFindings(warm) != librarySetsFindings(cold) || warmExit != coldExit {
		test.Fatalf("a copy moved out of a tests folder disagrees with a run with no cache:\n--- warm\n%s\n"+
			"--- cold\n%s",
			warm, cold)
	}
}

// A copy says what a run with no cache says when a rule measures paths from a root above the project: with
// nexus/import-require-path-alias's repositoryRoot at `..`, its alias for tree/source/library matches only where the
// project's folder is named tree. The original, named project, is clean and recorded; its copy, named tree, imports
// that library two levels up and must be reported, though every byte the findings key holds is the original's. The
// rule's fingerprint names a root above the project with the project's whole path, so the copy walks it again
// (#cqzwpnc).
func TestACopyUnderARootAboveTheProjectReportsWhatAColdRunDoes(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	fixture.write("Cohere.ts", settings_fixture.CohereTypeScript(
		`{"rules":{"nexus/consistency-no-ambiguous-identifier":"off","@typescript-eslint/no-inferrable-types":"off",`+
			`"no-debugger":"error","no-var":"error","nexus/import-require-path-alias":["error",{"repositoryRoot":"..",`+
			`"aliases":[{"directory":"tree/source/library","alias":"@library"}]}]}}`))
	fixture.write(fixtureBinary, "an installed build\n")
	fixture.write("source/library/shelf.ts", "export const shelf = 1;\n")
	fixture.write("source/reading/room/user.ts",
		"import { shelf } from '../../library/shelf';\n\nexport const used = shelf;\n")
	fixture.commit()

	original := filepath.Join(test.TempDir(), "lane", "project")
	copyTree(test, fixture.root, original)
	fixture.runInstalled(original, "--no-fix")
	fixture.runInstalled(original, "--no-fix")
	if replayed, _ := fixture.runInstalled(original, "--no-fix"); !isRunCacheReplay(replayed) {
		test.Fatalf("an unchanged tree did not replay, so its findings may not be on record:\n%s", replayed)
	}

	copied := filepath.Join(test.TempDir(), "extract", "tree")
	copyTree(test, original, copied)
	warm, warmExit := fixture.runInstalled(copied, "--no-fix")
	cold, coldExit := fixture.runInstalled(copied, "--no-fix", "--no-cache")
	if !strings.Contains(cold, "import-require-path-alias") {
		test.Fatalf("the copy's run with no cache reports no alias, so this compares nothing:\n%s", cold)
	}
	if librarySetsFindings(warm) != librarySetsFindings(cold) || warmExit != coldExit {
		test.Fatalf("a copy under a root above the project disagrees with a run with no cache:\n--- warm\n%s\n"+
			"--- cold\n%s", warm, cold)
	}
}
