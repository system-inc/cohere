package load

import (
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	copiedbuild "github.com/system-inc/cohere/internal/go_language/load/build"
	"github.com/system-inc/cohere/internal/go_language/project"
	"github.com/system-inc/cohere/internal/testing/verdict_store"
)

// workUsingNested is the fixture's go.work once it comes to use the nested module, which no reader read before.
const workUsingNested = "go 1.27\n\nuse (\n\t.\n\t./nested\n)\n"

// assemblyFile is an assembly file of package b, whose leading comment go/build reads for a `//go:build` line.
const assemblyFile = "// Assembly that package b holds.\n\nTEXT nothing(SB), 0, $0-0\n\tRET\n"

// A go.work line moved, and nothing else, moves both contexts, the header differential's and the lister tests', so
// no verdict judged under the old membership replays: here the line that comes to use the nested module, whose file no
// reader read when it passed. Red with the membership lines left out of either context.
// The store judges any file whose digest or context moved (TestOnlyAChangedFileIsJudgedAgain,
// TestAChangedContextReplaysNothing), and this test pins that the key moves.
func TestAGoWorkLineMovedMovesEveryContext(test *testing.T) {
	test.Parallel()
	files := maps.Clone(headerVerdictFixtureFiles)
	files["go.work"] = "go 1.27\n\nuse .\n"
	root := writeHeaderVerdictFixture(test, files)
	headerBefore, listerBefore := fixtureContexts(test, root)
	if writeError := os.WriteFile(filepath.Join(root, "go.work"), []byte(workUsingNested), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	headerAfter, listerAfter := fixtureContexts(test, root)
	requireContextsMoved(test, "go.work came to use ./nested", headerBefore, headerAfter, listerBefore, listerAfter)
}

// Deleting the nested module's go.mod, which go.work doesn't use and no go.work line names, moves both contexts, so
// no verdict judged while go's walk stopped at it replays: its file, read by no reader then, is read by the root
// module's readers now. Red with the walk for every go.mod dropped, membership back to the workspace's modules alone.
// The store judges any file whose digest or context moved (TestOnlyAChangedFileIsJudgedAgain,
// TestAChangedContextReplaysNothing), and this test pins that the key moves.
func TestDeletingANestedGoModMovesEveryContext(test *testing.T) {
	test.Parallel()
	root := writeHeaderVerdictFixture(test, headerVerdictFixtureFiles)
	headerBefore, listerBefore := fixtureContexts(test, root)
	if removeError := os.Remove(filepath.Join(root, "nested", "go.mod")); removeError != nil {
		test.Fatal(removeError)
	}
	headerAfter, listerAfter := fixtureContexts(test, root)
	requireContextsMoved(test, "nested/go.mod was deleted", headerBefore, headerAfter, listerBefore, listerAfter)
}

// fixtureContexts are the header differential's context and the lister tests' context of root as it is now.
func fixtureContexts(test *testing.T, root string) ([]string, []string) {
	test.Helper()
	workspace, workspaceError := project.ReadWorkspace(root)
	if workspaceError != nil {
		test.Fatal(workspaceError)
	}
	goEnvironment := goEnvironmentOf(test, root, slices.Concat(workspace.Environment(), noGoEnvironmentFile))
	return headerDifferentialContext(test, root), verdictContext(test, goEnvironment, workspace, []string{"fixture"})
}

// requireContextsMoved fails unless after change the header differential's context and the lister tests' each differ
// from what they were before it.
func requireContextsMoved(
	test *testing.T,
	change string,
	headerBefore []string,
	headerAfter []string,
	listerBefore []string,
	listerAfter []string,
) {
	test.Helper()
	if slices.Equal(headerBefore, headerAfter) {
		test.Errorf("the header differential's context is %q before and after %s, so a file no reader read when it "+
			"passed would replay that pass", headerAfter, change)
	}
	if slices.Equal(listerBefore, listerAfter) {
		test.Errorf("the lister tests' context is %q before and after %s, so a directory would replay a pass read "+
			"under the old membership", listerAfter, change)
	}
}

// The header differential's context holds a line for each setting its verdict turns on, on the fixture, whose
// settings name a target so there is a second build: each build, the go command's version and this binary's
// toolchain's, the span's rule, the tail, the kinds copied whole, and each membership file by its digest or absent.
// Red with the builds' lines left out.
func TestTheHeaderDifferentialsContextHoldsWhatItsVerdictTurnsOn(test *testing.T) {
	test.Parallel()
	root := writeHeaderVerdictFixture(test, headerVerdictFixtureFiles)
	context := headerDifferentialContext(test, root)
	read := coheresBuildsAt(test, root)
	if len(read.builds) < 2 {
		test.Fatalf("the fixture reads builds %v, want the host's and at least one of its targets' (linux/amd64, "+
			"windows/amd64)", read.builds)
	}
	host := goEnvironmentOf(test, root, slices.Concat(read.workspace.Environment(), noGoEnvironmentFile))
	want := []string{"go command " + host.value("GOVERSION"), "built with " + runtime.Version(),
		"header span version " + strconv.Itoa(copiedbuild.HeaderSpanVersion),
		"header tail " + strconv.Quote(headerTail), "copied contents " + strings.Join(copiedContents, " "),
		"membership go.work absent", "membership go.work.sum absent", "membership go.sum absent"}
	for _, each := range read.builds {
		want = append(want, "build "+each.String())
	}
	for _, name := range []string{"go.mod", "Cohere.jsonc"} {
		digest := sha256.Sum256([]byte(headerVerdictFixtureFiles[name]))
		want = append(want, "membership "+name+" "+hex.EncodeToString(digest[:]))
	}
	for _, line := range want {
		if !slices.Contains(context, line) {
			test.Errorf("the header differential's context holds no %q: %q", line, context)
		}
	}
}

// Deleting the cgo file of a directory moves the key of every other file of it, the plain file's among them, and no
// file's of another directory, so the store judges the plain file again, which the copy of go/build read whole through
// go/build while the cgo file was there. Red with the directory's digest left out of a file's key.
// The store judges any file whose digest or context moved (TestOnlyAChangedFileIsJudgedAgain,
// TestAChangedContextReplaysNothing), and this test pins that the key moves.
func TestDeletingACgoFileJudgesItsDirectoryAgain(test *testing.T) {
	test.Parallel()
	root := writeHeaderVerdictFixture(test, headerVerdictFixtureFiles)
	before := fixtureKeys(test, root)
	if removeError := os.Remove(filepath.Join(root, "a", "cgo.go")); removeError != nil {
		test.Fatal(removeError)
	}
	requireDirectoryRekeyed(test, "a/cgo.go deleted", before, fixtureKeys(test, root), "a")
}

// Editing only one file's body moves the key of every file of its directory, so a reader that read a sibling's body
// to judge a file is caught whichever of the two moves, and no file's of another directory. Red with the directory's
// digest left out of a file's key.
// The store judges any file whose digest or context moved (TestOnlyAChangedFileIsJudgedAgain,
// TestAChangedContextReplaysNothing), and this test pins that the key moves.
func TestASiblingsBodyEditJudgesItsDirectoryAgain(test *testing.T) {
	test.Parallel()
	root := writeHeaderVerdictFixture(test, headerVerdictFixtureFiles)
	before := fixtureKeys(test, root)
	edited := headerVerdictFixtureFiles["b/whisper.go"] + "\n// Quiet is b quieter.\n" +
		"func Quiet() string { return strings.ToLower(\"Q\") }\n"
	if writeError := os.WriteFile(filepath.Join(root, "b", "whisper.go"), []byte(edited), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	requireDirectoryRekeyed(test, "b/whisper.go's body edited", before, fixtureKeys(test, root), "b")
}

// A `//go:build ignore` line added to an assembly file, which go/build reads and the copy holds whole, moves the key of
// every Go file of its directory, and no file's of another directory, so the store judges them again under the
// directory go/build now reads without it. Red with every entry but a Go file left out of a directory's digest.
// The store judges any file whose digest or context moved (TestOnlyAChangedFileIsJudgedAgain,
// TestAChangedContextReplaysNothing), and this test pins that the key moves.
func TestASiblingAssemblyFilesBuildLineJudgesItsDirectoryAgain(test *testing.T) {
	test.Parallel()
	files := maps.Clone(headerVerdictFixtureFiles)
	files["b/b_amd64.s"] = assemblyFile
	root := writeHeaderVerdictFixture(test, files)
	before := fixtureKeys(test, root)
	ignored := []byte("//go:build ignore\n\n" + assemblyFile)
	if writeError := os.WriteFile(filepath.Join(root, "b", "b_amd64.s"), ignored, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	requireDirectoryRekeyed(test, "b/b_amd64.s came to build under ignore", before, fixtureKeys(test, root), "b")
}

// A `//go:build ignore` line added to an `.S` file, assembly go/build reads the build line of as it reads an `.s`
// file's (copiedbuild.BuildLineExtensions), moves the key of every Go file of its directory, and no file's of another
// directory, so the store judges them again under the directory go/build now reads without it. Red with `.S` left out
// of BuildLineExtensions, which copies the file by its name alone.
// The store judges any file whose digest or context moved (TestOnlyAChangedFileIsJudgedAgain,
// TestAChangedContextReplaysNothing), and this test pins that the key moves.
func TestASiblingPreprocessedAssemblyFilesBuildLineJudgesItsDirectoryAgain(test *testing.T) {
	test.Parallel()
	files := maps.Clone(headerVerdictFixtureFiles)
	files["b/b_arm64.S"] = assemblyFile
	root := writeHeaderVerdictFixture(test, files)
	before := fixtureKeys(test, root)
	ignored := []byte("//go:build ignore\n\n" + assemblyFile)
	if writeError := os.WriteFile(filepath.Join(root, "b", "b_arm64.S"), ignored, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	requireDirectoryRekeyed(test, "b/b_arm64.S came to build under ignore", before, fixtureKeys(test, root), "b")
}

// A `.syso` file added to a directory, which go/build lists by its name and the copy holds empty, moves the key of
// every Go file of its directory, and no file's of another directory, so the store judges them again under the listing
// that holds it. Red with every entry but a Go file left out of a directory's digest.
// The store judges any file whose digest or context moved (TestOnlyAChangedFileIsJudgedAgain,
// TestAChangedContextReplaysNothing), and this test pins that the key moves.
func TestASiblingSysoFileAddedJudgesItsDirectoryAgain(test *testing.T) {
	test.Parallel()
	root := writeHeaderVerdictFixture(test, headerVerdictFixtureFiles)
	before := fixtureKeys(test, root)
	if writeError := os.WriteFile(filepath.Join(root, "b", "b.syso"), []byte("object\n"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	requireDirectoryRekeyed(test, "b/b.syso added", before, fixtureKeys(test, root), "b")
}

// fixtureKeys are root's Go files as the header differential keys them in the verdict store, each by its slash path
// and the digest of it and of its directory (keyedByDirectory).
func fixtureKeys(test *testing.T, root string) []verdict_store.Covered {
	test.Helper()
	covered, directories := coveredGoFiles(test, root)
	return keyedByDirectory(covered, directories)
}

// requireDirectoryRekeyed fails unless, after change, every file of after in directory, a slash path, is keyed unlike
// it was before, which the store judges again, and every file outside it is keyed as it was, which the store replays.
func requireDirectoryRekeyed(
	test *testing.T,
	change string,
	before []verdict_store.Covered,
	after []verdict_store.Covered,
	directory string,
) {
	test.Helper()
	keys := map[string]string{}
	for _, each := range before {
		keys[each.Path] = each.Digest
	}
	for _, each := range after {
		inDirectory := path.Dir(each.Path) == directory
		if moved := keys[each.Path] != each.Digest; moved != inDirectory {
			test.Errorf("after %s, %s's key moved %t, want %t: the store would judge it again only when it moved",
				change, each.Path, moved, inDirectory)
		}
	}
}
