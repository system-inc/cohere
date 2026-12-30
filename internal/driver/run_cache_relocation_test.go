package driver

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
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

// A copy of a project taken with its cache writes none of its files' contents again, though its first run reads them
// all, so a worktree whose cache is a clone goes on sharing its main checkout's (#zvyhsr5). A file edited in it adds
// its own text and no more.
func TestAProjectCopiedWithItsCacheWritesNoContentsAgain(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	fixture.write(fixtureBinary, "an installed build\n")
	fixture.write("source/typed.ts", "export const typed: number = 1;\n")
	fixture.commit()
	fixture.runInstalled(fixture.root, "--types", "--no-fix")
	kept := contentPacksBelow(test, fixture.root)
	if len(kept) != 1 {
		test.Fatalf("the original's run left %d content packs, want one, so this proves nothing", len(kept))
	}

	copied := filepath.Join(test.TempDir(), "elsewhere", "deeper")
	copyTree(test, fixture.root, copied)
	fixture.runInstalled(copied, "--types", "--no-fix")
	if now := contentPacksBelow(test, copied); !maps.Equal(now, kept) {
		test.Errorf("a copy's first run left other contents than it was taken with: %d packs, of %d bytes from %d",
			len(now), packBytes(now), packBytes(kept))
	}

	const edited = "export const typed: number = 2;\n"
	writeTree(test, copied, map[string]string{"source/typed.ts": edited})
	fixture.runInstalled(copied, "--types", "--no-fix")
	for path, contents := range contentPacksBelow(test, copied) {
		if contents != kept[path]+edited {
			test.Errorf("after an edit %s is %d bytes, want the %d it had and the edit's %d", path, len(contents),
				len(kept[path]), len(edited))
		}
	}
}

// contentPacksBelow is the bytes of every content pack below root, by its path from there.
func contentPacksBelow(test *testing.T, root string) map[string]string {
	test.Helper()
	packs := map[string]string{}
	walkError := filepath.WalkDir(root, func(path string, entry fs.DirEntry, pathError error) error {
		if pathError != nil || entry.IsDir() {
			return pathError
		}
		if !strings.HasPrefix(entry.Name(), "contents-") {
			return nil
		}
		contents, readError := os.ReadFile(path)
		relative, relativeError := filepath.Rel(root, path)
		packs[relative] = string(contents)
		return errors.Join(readError, relativeError)
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	return packs
}

// packBytes is how many bytes packs hold together.
func packBytes(packs map[string]string) int {
	total := 0
	for _, contents := range packs {
		total += len(contents)
	}
	return total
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
