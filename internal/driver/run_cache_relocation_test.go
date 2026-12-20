package driver

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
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
		if diagnosticBlocks(warm) != diagnosticBlocks(cold) || warmExit != coldExit {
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
	if diagnosticBlocks(warm) != diagnosticBlocks(cold) || warmExit != coldExit {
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
	if diagnosticBlocks(warm) != diagnosticBlocks(cold) || warmExit != coldExit {
		test.Fatalf("a copy under a root above the project disagrees with a run with no cache:\n--- warm\n%s\n"+
			"--- cold\n%s", warm, cold)
	}
}

// diagnosticBlock is a finding's line and every indented line under it, where a type diagnostic prints its chain.
var diagnosticBlock = regexp.MustCompile(`(?m)^\S+:\d+:\d+ - .*(?:\n[ \t]+\S.*)*`)

// diagnosticBlocks are the run's findings, each whole, in the order printed, so a copy's run is held to all a run with
// no cache says (#w3e7ns3). A type diagnostic prints on one line today, its chain's head alone, so a block is its line;
// an indented line under one, if the report grows any, is held too.
func diagnosticBlocks(output string) string {
	return strings.Join(diagnosticBlock.FindAllString(output, -1), "\n")
}

// typesReplayed is the types line's count of files whose semantic diagnostics replayed, and of all of them.
var typesReplayed = regexp.MustCompile(`(\d+) of (\d+) files' semantic diagnostics replayed from cache`)

// A copy of a project taken with its cache replays its type checks (#8c76y6j): every file's semantic diagnostics are
// taken from the record its original wrote, and the copy reports the type error a run with no cache reports.
func TestAProjectCopiedWithItsCacheReplaysItsTypeChecks(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	fixture.write(fixtureBinary, "an installed build\n")
	fixture.write("source/typed.ts", "export const wrong: number = 'text';\n\n"+
		"export const takes: (value: number) => void = (value: string): void => {\n    void value;\n};\n")
	fixture.commit()
	fixture.runInstalled(fixture.root, "--types", "--no-fix")

	copied := filepath.Join(test.TempDir(), "elsewhere", "deeper")
	copyTree(test, fixture.root, copied)
	warm, warmExit := fixture.runInstalled(copied, "--types", "--no-fix")
	counts := typesReplayed.FindStringSubmatch(warm)
	if counts == nil || counts[1] != counts[2] {
		test.Fatalf("a copy taken with its cache did not replay every file's type check:\n%s", warm)
	}
	cold, coldExit := fixture.runInstalled(copied, "--types", "--no-fix", "--no-cache")
	if strings.Count(diagnosticBlocks(cold), "TS2322") != 2 {
		test.Fatalf("the copy's run with no cache does not report both type errors, so this compares less:\n%s", cold)
	}
	if diagnosticBlocks(warm) != diagnosticBlocks(cold) || warmExit != coldExit {
		test.Fatalf("a copy's warm run disagrees with a run with no cache:\n--- warm\n%s\n--- cold\n%s", warm, cold)
	}
}

// A copy whose tsconfig's paths reach a library outside the project, which differs where the copy sits, reports what
// a run with no cache reports: the library's file is named by its whole path, so the copy's file is another file and
// every type check that sees it runs again (#8c76y6j). Here the original's library exports a string, the copy's a
// number, and the copy's assignment of it to a string fails.
func TestACopyWhosePathsReachAnotherLibraryChecksItsTypesAgain(test *testing.T) {
	test.Parallel()
	library := func(base string, declared string) {
		test.Helper()
		path := filepath.Join(base, "shared", "Value.ts")
		if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		if writeError := os.WriteFile(path, []byte("export const value: "+declared+" = "+map[string]string{
			"string": "'text'", "number": "1"}[declared]+";\n"), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	fixture := newRunCacheFixture(test)
	fixture.write("tsconfig.json", `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022",`+
		`"module":"esnext","moduleResolution":"bundler","incremental":true,`+
		`"tsBuildInfoFile":".cache/ts/tsconfig.tsbuildinfo",`+
		`"paths":{"@shared/*":["../shared/*"]}},"include":["source"]}`)
	fixture.write(fixtureBinary, "an installed build\n")
	fixture.write("source/uses.ts", "import { value } from '@shared/Value';\n\nexport const used: string = value;\n")
	fixture.commit()

	originalBase := test.TempDir()
	library(originalBase, "string")
	original := filepath.Join(originalBase, "project")
	copyTree(test, fixture.root, original)
	fixture.runInstalled(original, "--no-fix")
	fixture.runInstalled(original, "--no-fix")
	if replayed, _ := fixture.runInstalled(original, "--no-fix"); !isRunCacheReplay(replayed) {
		test.Fatalf("an unchanged tree did not replay, so its type checks may not be on record:\n%s", replayed)
	}

	copiedBase := filepath.Join(test.TempDir(), "deeper")
	library(copiedBase, "number")
	copied := filepath.Join(copiedBase, "project")
	copyTree(test, original, copied)
	warm, warmExit := fixture.runInstalled(copied, "--no-fix")
	cold, coldExit := fixture.runInstalled(copied, "--no-fix", "--no-cache")
	if !strings.Contains(cold, "TS2322") {
		test.Fatalf("the copy's run with no cache reports no type error, so this compares nothing:\n%s", cold)
	}
	if diagnosticBlocks(warm) != diagnosticBlocks(cold) || warmExit != coldExit {
		test.Fatalf("a copy whose library differs disagrees with a run with no cache:\n--- warm\n%s\n--- cold\n%s",
			warm, cold)
	}
}

// A file whose type diagnostic names the project root keeps no types entry, so it is checked on every run while every
// other file replays (#8c76y6j). Here the root is in the diagnostic's arguments: an import written by the root's
// resolved path, the spelling the run's anchor holds, that resolves to nothing.
func TestAFileWhoseTypeDiagnosticNamesTheRootIsCheckedEveryRun(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	resolved, resolveError := filepath.EvalSymlinks(fixture.root)
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	fixture.write("source/absolute.ts", "import { gone } from '"+filepath.ToSlash(filepath.Join(resolved,
		"source", "missing"))+"';\n\nexport const kept = gone;\n")
	fixture.commit()
	types := func() string {
		test.Helper()
		output, _ := fixture.runAs(inProcessRun{}, fixture.root, nil,
			verboseArguments([]string{"--types", "--no-fix"})...)
		return output
	}
	types()
	second := types()
	counts := typesReplayed.FindStringSubmatch(second)
	if counts == nil || !strings.Contains(second, "TS2307") {
		test.Fatalf("the second run neither replayed type checks nor reported the import:\n%s", second)
	}
	replayed, total := counts[1], counts[2]
	if want := fmt.Sprint(atoiForTest(test, total) - 1); replayed != want {
		test.Fatalf("%s of %s files replayed, want %s: the file naming the root was recorded:\n%s", replayed, total,
			want, second)
	}
}

// atoiForTest is text as a number, failing the test when it is none.
func atoiForTest(test *testing.T, text string) int {
	test.Helper()
	number, parseError := strconv.Atoi(text)
	if parseError != nil {
		test.Fatal(parseError)
	}
	return number
}
