//go:build unix

package main

import (
	"errors"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"

	"github.com/system-inc/cohere/internal/testing/build_inputs"
	"github.com/system-inc/cohere/internal/testing/executable_testing"
	"github.com/system-inc/cohere/internal/testing/needs"
)

// gitlinkListing is the one git invocation project.gitOutput makes, as a reader that starts git for its gitlinks
// allows it.
var gitlinkListing = [][]string{{"ls-files", "--stage", "-z"}}

// The build's own lines say the git its PATH finds so that readWholeTreeGit reads it back (#tbhxvrw): run under sh with
// stand-in tools, a git found through a link comes back as the link's target with its version and the digest of its
// bytes, and its run line runs that real file sealed. On darwin a git that resolves into the stand-ins' directory, as
// /usr/bin/git does, comes back as the real git xcrun names, with that git's version, and a git found elsewhere is
// kept; either way its script holds `DEVELOPER_DIR` at the developer directory xcode-select answered. A PATH with no
// git says nothing, which reads as no git, and a path or value holding a single quote is refused rather than quoted.
func TestTheBuildSaysItsGitAsTheJobReadsIt(test *testing.T) {
	test.Parallel()
	shell, lookError := exec.LookPath("sh")
	if lookError != nil {
		test.Fatalf("the build's block runs under sh, which isn't on PATH: %v", lookError)
	}
	realGit := filepath.Join(resolvedTemporary(test), "libexec", "git")
	writeExecutableFixture(test, realGit, "#!/bin/sh\n[ \"$1\" = --version ] || exit 2\necho 'git version 9.9.9'\n")
	xcrunGit := filepath.Join(resolvedTemporary(test), "developer", "git")
	writeExecutableFixture(test, xcrunGit, "#!/bin/sh\n[ \"$1\" = --version ] || exit 2\necho 'git version 8.8.8'\n")
	standIns := resolvedTemporary(test)
	writeExecutableFixture(test, filepath.Join(standIns, "git"), "#!/bin/sh\necho 'git version stand-in'\n")
	tools := resolvedTemporary(test)
	writeExecutableFixture(test, filepath.Join(tools, "go"), "#!/bin/sh\n[ \"$1 $2\" = 'env GOHOSTOS' ] || exit 2\n"+
		"echo \"$STANDIN_SYSTEM\"\n")
	writeExecutableFixture(test, filepath.Join(tools, "xcode-select"), "#!/bin/sh\necho /the/developer\n")
	writeExecutableFixture(test, filepath.Join(tools, "xcrun"), "#!/bin/sh\n[ \"$1 $2\" = '--find git' ] || exit 2\n"+
		"echo '"+xcrunGit+"'\n")
	// found is a directory whose git is a link to target, put first on the block's PATH.
	found := func(target string) string {
		test.Helper()
		directory := resolvedTemporary(test)
		if linkError := os.Symlink(target, filepath.Join(directory, "git")); linkError != nil {
			test.Fatal(linkError)
		}
		return directory
	}
	run := func(first string, system string) []byte {
		test.Helper()
		block := exec.Command(shell, "-c", "set -eu\nwholeTreeGo="+filepath.Join(tools, "go")+"\n"+wholeTreeGitBlock)
		block.Env = []string{"PATH=" + first + string(os.PathListSeparator) + tools, "STANDIN_SYSTEM=" + system}
		output, runError := block.CombinedOutput()
		if runError != nil {
			test.Fatalf("the block failed: %v\n%s", runError, output)
		}
		return output
	}
	sealed := "GIT_CONFIG_NOSYSTEM='1' GIT_CONFIG_GLOBAL='/dev/null' "
	// What the key holds of the line: git's path and the developer directory as tokens (#zbaxvhs).
	keyedElsewhere := sealed + "exec '" + keyedGitTool + "' \"$@\"\n"
	keyedOnDarwin := sealed + "DEVELOPER_DIR='" + keyedDeveloperDirectory + "' exec '" + keyedGitTool + "' \"$@\"\n"
	for _, row := range []struct {
		name, first, system string
		want                wholeTreeGit
	}{
		{"elsewhere", found(realGit), "linux", wholeTreeGit{path: realGit, version: "git version 9.9.9",
			digest: fileDigest(test, realGit), run: sealed + "exec '" + realGit + "' \"$@\"\n",
			keyedRun: keyedElsewhere}},
		{"on darwin, xcrun's stand-in", found(filepath.Join(standIns, "git")), "darwin", wholeTreeGit{path: xcrunGit,
			version: "git version 8.8.8", digest: fileDigest(test, xcrunGit), run: sealed +
				"DEVELOPER_DIR='/the/developer' exec '" + xcrunGit + "' \"$@\"\n", keyedRun: keyedOnDarwin}},
		{"on darwin, a real git", found(realGit), "darwin", wholeTreeGit{path: realGit, version: "git version 9.9.9",
			digest: fileDigest(test, realGit), run: sealed + "DEVELOPER_DIR='/the/developer' exec '" + realGit +
				"' \"$@\"\n", keyedRun: keyedOnDarwin}},
	} {
		output := run(row.first, row.system)
		git, readError := readWholeTreeGit(output, standIns)
		if readError != nil {
			test.Errorf("%s: its lines don't read: %v\n%s", row.name, readError, output)
			continue
		}
		if *git != row.want {
			test.Errorf("%s: the block's git read as %+v, want %+v, from:\n%s", row.name, *git, row.want, output)
		}
	}
	if git, readError := readWholeTreeGit(run(resolvedTemporary(test), "linux"), standIns); readError == nil {
		test.Errorf("a PATH with no git read as %+v", git)
	}
	quoted := filepath.Join(resolvedTemporary(test), "it's", "git")
	writeExecutableFixture(test, quoted, "#!/bin/sh\n")
	said := func(path string, system string, developer string, xcrun string) string {
		return boxWholeTreeGitMarker + "path " + path + "\n" + boxWholeTreeGitMarker + "version git version 9\n" +
			boxWholeTreeGitMarker + "system " + system + "\n" + boxWholeTreeGitMarker + "developer " + developer +
			"\n" + boxWholeTreeGitMarker + "xcrun " + xcrun + "\n" + boxWholeTreeGitMarker + "xcrun-version git 8\n"
	}
	for name, lines := range map[string]string{
		"no version": boxWholeTreeGitMarker +
			"path " +
			realGit +
			"\n" +
			boxWholeTreeGitMarker +
			"system linux\n",
		"no system":                  said(realGit, "", "", ""),
		"a bare name":                said("git", "linux", "", ""),
		"a path absent":              said("/nowhere/git", "linux", "", ""),
		"a path holding a quote":     said(quoted, "linux", "", ""),
		"darwin with no developer":   said(realGit, "darwin", "", ""),
		"a developer holding quotes": said(realGit, "darwin", "/it's", ""),
		"xcrun naming a stand-in": said(
			filepath.Join(standIns, "git"),
			"darwin",
			"/d",
			filepath.Join(standIns, "git"),
		),
	} {
		if git, readError := readWholeTreeGit([]byte(lines), standIns); readError == nil {
			test.Errorf("%s read as %+v", name, git)
		}
	}
}

// writeExecutableFixture writes contents at path as an executable, its directories made: a stand-in tool. It writes
// through executable_testing.WriteFile, since a file written and then made executable can be held open by a parallel
// test's fork when it is run, and Linux refuses to start it (`text file busy`, J-m5bfdva).
func writeExecutableFixture(test *testing.T, path string, contents string) {
	test.Helper()
	if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if writeError := executable_testing.WriteFile(path, []byte(contents), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
}

// A reader that starts git is keyed by that git (#tbhxvrw): its version, its bytes' digest, the line its script runs it
// by with its path as a token and the invocations the script allows each move the key, and its path doesn't, while a
// reader that starts none is keyed without it. One that starts git with no git said, or allowing it no invocation, gets
// no key.
func TestAReaderThatStartsGitIsKeyedByItsGit(test *testing.T) {
	test.Parallel()
	root, listing := committedTree(test, keyedTree)
	startsGit := keyedReader
	startsGit.startsGit = "a fixture that reads a workspace's gitlinks"
	startsGit.gitArguments = gitlinkListing
	git := &wholeTreeGit{path: "/git/bin/git", version: "git version 2.50.0", digest: "d1", run: "sealed",
		keyedRun: "keyed"}
	key := func(reader wholeTreeReader, with *wholeTreeGit) string {
		test.Helper()
		key, _, keyError := wholeTreeKey(
			root,
			listing,
			reader,
			func(string) string { return "v" },
			"b",
			"r",
			nil,
			with,
			nil,
			nil,
			nil, "26B131",
		)
		if keyError != nil {
			test.Fatal(keyError)
		}
		return key
	}
	base := key(startsGit, git)
	// What git is, never where it lies (#zbaxvhs): the same git at another path, its script's real line another.
	if key(startsGit, &wholeTreeGit{path: "/another/bin/git", version: git.version, digest: git.digest,
		run: "sealed at another path", keyedRun: git.keyedRun}) != base {
		test.Error("the same git at another path moved the key of a reader that starts git")
	}
	for name, other := range map[string]*wholeTreeGit{
		"another version":   {path: git.path, version: "git version 2.51.0", digest: git.digest, keyedRun: "keyed"},
		"another digest":    {path: git.path, version: git.version, digest: "d2", keyedRun: "keyed"},
		"another keyed run": {path: git.path, version: git.version, digest: git.digest, keyedRun: "unsealed"},
	} {
		if key(startsGit, other) == base {
			test.Errorf("%s left the key of a reader that starts git where it was", name)
		}
	}
	allowingMore := startsGit
	allowingMore.gitArguments = append(slices.Clone(gitlinkListing), []string{"rev-parse", "HEAD"})
	if key(allowingMore, git) == base {
		test.Error("another invocation allowed left the key of a reader that starts git where it was")
	}
	allowingNone := startsGit
	allowingNone.gitArguments = nil
	if key, _, keyError := wholeTreeKey(root, listing, allowingNone, func(string) string { return "v" }, "b", "r", nil,
		git, nil, nil, nil, "26B131"); keyError == nil {
		test.Errorf("a reader that starts git and allows it nothing keyed %s", key)
	}
	if key(keyedReader, git) != key(keyedReader, &wholeTreeGit{path: "/another/bin/git", version: "git version 1"}) {
		test.Error("the git moved the key of a reader that starts none")
	}
	if key, _, keyError := wholeTreeKey(root, listing, startsGit, func(string) string { return "v" }, "b", "r", nil,
		nil, nil, nil, nil, "26B131"); keyError == nil {
		test.Errorf("a reader that starts git with no git said keyed %s", key)
	}
}

// standInTools is a directory holding a stand-in git, which says the configuration variables it runs with and its
// arguments, and a stand-in cc and python3 beside it, as the Command Line Tools' bin holds them, and the git the build
// would say of it.
func standInTools(test *testing.T) (string, *wholeTreeGit) {
	test.Helper()
	tools := filepath.Join(resolvedTemporary(test), "tools")
	writeExecutableFixture(test, filepath.Join(tools, "git"),
		"#!/bin/sh\nprintf '%s %s %s\\n' \"${GIT_CONFIG_NOSYSTEM:-}\" \"${GIT_CONFIG_GLOBAL:-}\" \"$*\"\n")
	writeExecutableFixture(test, filepath.Join(tools, "cc"), "#!/bin/sh\necho compiled\n")
	writeExecutableFixture(test, filepath.Join(tools, "python3"), "#!/bin/sh\necho interpreted\n")
	git, readError := readWholeTreeGit([]byte(boxWholeTreeGitMarker+"path "+filepath.Join(tools, "git")+"\n"+
		boxWholeTreeGitMarker+"version git version 2.50.0\n"+boxWholeTreeGitMarker+"system linux\n"), "/usr/bin")
	if readError != nil {
		test.Fatal(readError)
	}
	return tools, git
}

// onPath is what sh finds and runs of command under path alone: its output, and whether it ran.
func onPath(test *testing.T, path string, command string) (string, bool) {
	test.Helper()
	shell, lookError := exec.LookPath("sh")
	if lookError != nil {
		test.Fatalf("sh isn't on PATH: %v", lookError)
	}
	run := exec.Command(shell, "-c", command)
	run.Env = []string{"PATH=" + path}
	output, runError := run.CombinedOutput()
	return strings.TrimSpace(string(output)), runError == nil
}

// A reader that starts git runs apart only with the git the build said (#tbhxvrw): with one, it is keyed by it, and
// its wrapper's PATH names a directory of the job's own holding one script, git, after go's bin when it starts go too.
// That PATH runs the real git with its system and user configuration sealed, for the invocation the reader allows and
// no other, `rev-parse HEAD` among them, and finds nothing beside it, a cc among them. With no git said it stays in
// the module's go test. Proven, it may stat that script, as finding it on PATH
// does, and not the real git nor what is beside it.
func TestAReaderThatStartsGitRunsApartWithItsGit(test *testing.T) {
	test.Parallel()
	fixture := newWholeTreeJobFixture(test)
	fixture.readers[0].startsGit = "a fixture that reads a workspace's gitlinks"
	fixture.readers[0].gitArguments = gitlinkListing
	fixture.readers[0].environment = []string{"PWD", "PATH"}
	tools, git := standInTools(test)
	child := &wholeTreeGo{root: filepath.Join(resolvedTemporary(test), "go"), modules: "/modules", cache: "/cache",
		toolchain: "t", settingValues: map[string]string{}, variables: map[string]string{"CGO_ENABLED": "0"}}
	withChildren := func(job *integrateJobRun, goChild *wholeTreeGo) func([]string, []string) (wholeTreeBuilt, error) {
		return func(importPaths []string, raceImportPaths []string) (wholeTreeBuilt, error) {
			job.wholeTreeGo, job.wholeTreeGit = goChild, git
			return fixture.build(importPaths, raceImportPaths)
		}
	}
	keyed := func(job *integrateJobRun) string {
		return keyedBinary(job.wholeTreeBinaries(), job.readerDirectory(fixture.readers[0]))
	}
	pathFile := func(job *integrateJobRun) string {
		test.Helper()
		said, readError := os.ReadFile(keyed(job) + wholeTreePathName)
		if readError != nil {
			test.Fatalf("its wrapper's PATH file: %v", readError)
		}
		return string(said)
	}
	job := fixture.job(test)
	if makeError := os.MkdirAll(job.wholeTreeBinaries(), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	kept, due, _, wholeTreeError := job.wholeTree(fixture.readers, fixture.packages(), nil, withChildren(job, nil))
	if wholeTreeError != nil || len(due) != 1 || slices.Contains(kept, fixture.corpus) {
		test.Fatalf("with its git, the reader was kept %v, due %v (%v)", kept, due, wholeTreeError)
	}
	script := filepath.Join(keyed(job)+wholeTreeGitName, "git")
	for _, input := range []string{"git version " + git.version, "git digest " + git.digest,
		"git script " + textDigest(git.keyedScript(gitlinkListing)), "environment PATH=" + keyedGitScript} {
		if !slices.Contains(due[0].inputs, input) {
			test.Errorf("the reader's key read %q, want %q among it", due[0].inputs, input)
		}
	}
	path := pathFile(job)
	if path != filepath.Dir(script) {
		test.Errorf("its wrapper's PATH file reads %q, want %s", path, filepath.Dir(script))
	}
	if said, ran := onPath(test, path, "git ls-files --stage -z"); !ran || said != "1 /dev/null ls-files --stage -z" {
		test.Errorf("its PATH's git ran %t, with its configuration %q, want the real git sealed, `1 /dev/null`", ran,
			said)
	}
	if said, ran := onPath(
		test,
		path,
		"git rev-parse HEAD",
	); ran || !strings.Contains(said, "allows no git rev-parse HEAD") {
		test.Errorf("its PATH's git answered rev-parse HEAD, which its key doesn't stand on (ran %t): %q", ran, said)
	}
	if found, ran := onPath(test, path, "command -v cc"); ran {
		test.Errorf("its PATH finds a cc beside its git, at %s", found)
	}
	walked := fixture.walked()
	walked[fixture.corpus] = append(walked[fixture.corpus], "getenv PATH", "stat "+script)
	if proveError := job.proveWholeTree(fixture.readers, due, walked, nil,
		func(string) bool { return false }); proveError != nil {
		test.Errorf("the stat that finds its git was refused: %v", proveError)
	}
	for _, read := range []string{"stat " + git.path, "stat " + filepath.Join(tools, "cc")} {
		beside := fixture.walked()
		beside[fixture.corpus] = append(beside[fixture.corpus], read)
		if proveError := job.proveWholeTree(fixture.readers, due, beside, nil,
			func(string) bool { return false }); proveError == nil {
			test.Errorf("a %s was proven", read)
		}
	}

	both := slices.Clone(fixture.readers)
	both[0].startsGo = "a fixture that lists its packages"
	bothJob := fixture.job(test)
	if makeError := os.MkdirAll(bothJob.wholeTreeBinaries(), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if _, bothDue, _, bothError := bothJob.wholeTree(both, fixture.packages(), nil, withChildren(bothJob,
		child)); bothError != nil || len(bothDue) != 1 {
		test.Fatalf("starting go and git, the reader ran %v apart (%v)", bothDue, bothError)
	}
	if said, want := pathFile(bothJob), filepath.Join(child.root, "bin")+string(os.PathListSeparator)+
		keyed(bothJob)+wholeTreeGitName; said != want {
		test.Errorf("starting go and git, its wrapper's PATH file reads %q, want %q", said, want)
	}

	noGit := fixture.job(test)
	kept, due, _, noGitError := noGit.wholeTree(fixture.readers, fixture.packages(), nil, fixture.build)
	if noGitError != nil || len(due) != 0 || !slices.Contains(kept, fixture.corpus) {
		test.Errorf("with no git said, the reader was kept %v, due %v (%v), want it in the module's go test", kept,
			due, noGitError)
	}
}

// A reader's git script runs git for exactly the invocations its reader allows and refuses every other loudly
// (#tbhxvrw): the allowed arguments run, each allowed invocation of several does, and one with an argument missing,
// added, joined with the next, reordered, a -C before it or another command, `rev-parse HEAD` among them, exits 97
// saying its arguments, without starting git. A script allowing nothing runs nothing.
func TestTheGitScriptRunsOnlyWhatItsReaderAllows(test *testing.T) {
	test.Parallel()
	shell, lookError := exec.LookPath("sh")
	if lookError != nil {
		test.Fatalf("the script runs under sh, which isn't on PATH: %v", lookError)
	}
	_, git := standInTools(test)
	run := func(invocations [][]string, arguments ...string) (string, int) {
		test.Helper()
		script := filepath.Join(resolvedTemporary(test), "git")
		writeExecutableFixture(test, script, git.script(invocations))
		output, runError := exec.Command(shell, append([]string{script}, arguments...)...).CombinedOutput()
		var exited *exec.ExitError
		if errors.As(runError, &exited) {
			return strings.TrimSpace(string(output)), exited.ExitCode()
		} else if runError != nil {
			test.Fatal(runError)
		}
		return strings.TrimSpace(string(output)), 0
	}
	twice := append(slices.Clone(gitlinkListing), []string{"status", "--porcelain"})
	for _, row := range []struct {
		name        string
		invocations [][]string
		arguments   []string
		runs        bool
	}{
		{"the allowed invocation", gitlinkListing, []string{"ls-files", "--stage", "-z"}, true},
		{"one of two allowed", twice, []string{"status", "--porcelain"}, true},
		{"the other of two allowed", twice, []string{"ls-files", "--stage", "-z"}, true},
		{"an argument missing", gitlinkListing, []string{"ls-files", "--stage"}, false},
		{"an argument added", gitlinkListing, []string{"ls-files", "--stage", "-z", "TypeScript"}, false},
		{"two arguments joined", gitlinkListing, []string{"ls-files", "--stage -z"}, false},
		{"arguments reordered", gitlinkListing, []string{"ls-files", "-z", "--stage"}, false},
		{"a -C before it", gitlinkListing, []string{"-C", "/elsewhere", "ls-files", "--stage", "-z"}, false},
		{"rev-parse HEAD", gitlinkListing, []string{"rev-parse", "HEAD"}, false},
		{"no arguments", gitlinkListing, nil, false},
		{"nothing allowed", nil, []string{"ls-files", "--stage", "-z"}, false},
	} {
		said, exit := run(row.invocations, row.arguments...)
		want := "1 /dev/null " + strings.Join(row.arguments, " ")
		switch {
		case row.runs && (exit != 0 || said != want):
			test.Errorf("%s: the script exited %d saying %q, want git run, %q", row.name, exit, said, want)
		case !row.runs && (exit != 97 ||
			!strings.Contains(said, strings.TrimSpace("allows no git "+strings.Join(row.arguments, " "))) ||
			strings.Contains(said, "/dev/null")):
			test.Errorf("%s: the script exited %d saying %q, want 97 and its arguments said, git never started",
				row.name, exit, said)
		}
	}
}

// gitlinkPackage is the package whose Gitlink a whole tree reader that starts git may read only by path and mode
// (wholeTreeReader.startsGit).
const gitlinkPackage = "github.com/system-inc/cohere/internal/go_language/project"

// gitlinkPinReads is each read in files, typed by info, of the field Pin of gitlinkPackage's Gitlink, a gitlink's
// commit, each as its position. A read is any selection of that field, promoted through an embedding or through a
// pointer alike, but the target of a plain assignment, which writes it; a key of a composite literal is no selection
// and writes it too. What reads every field at once, a comparison, a conversion or a value handed to fmt, is not one
// it sees.
func gitlinkPinReads(fileSet *token.FileSet, files []*ast.File, info *types.Info) []string {
	written := map[*ast.SelectorExpr]bool{}
	for _, file := range files {
		ast.Inspect(file, func(node ast.Node) bool {
			// An op-assignment, `+=` among them, reads its target before it writes it, so only `=` writes alone.
			if assignment, isAssignment := node.(*ast.AssignStmt); isAssignment && assignment.Tok == token.ASSIGN {
				for _, target := range assignment.Lhs {
					if selector, isSelector := ast.Unparen(target).(*ast.SelectorExpr); isSelector {
						written[selector] = true
					}
				}
			}
			return true
		})
	}
	var reads []string
	for selector, selection := range info.Selections {
		if selection.Kind() != types.FieldVal || written[selector] || !isGitlinkPin(selection.Obj()) {
			continue
		}
		reads = append(reads, fmt.Sprintf("%s: %s", fileSet.Position(selector.Sel.Pos()), types.ExprString(selector)))
	}
	slices.Sort(reads)
	return reads
}

// isGitlinkPin reports whether object is the field Pin of gitlinkPackage's Gitlink, by identity with the field its
// package's own Gitlink declares, so a field named Pin of any other struct is not.
func isGitlinkPin(object types.Object) bool {
	if object.Pkg() == nil || object.Pkg().Path() != gitlinkPackage {
		return false
	}
	gitlink, isTypeName := object.Pkg().Scope().Lookup("Gitlink").(*types.TypeName)
	if !isTypeName {
		return false
	}
	fields, isStruct := gitlink.Type().Underlying().(*types.Struct)
	if !isStruct {
		return false
	}
	for index := range fields.NumFields() {
		if fields.Field(index) == object && fields.Field(index).Name() == "Pin" {
			return true
		}
	}
	return false
}

// A whole tree reader that starts git is keyed on its gitlinks' paths and modes and never their pins
// (wholeTreeReader.startsGit), so no keyed reader's test binary holds any code of ours that reads a Gitlink's Pin:
// each package of our module it links, and the reader's own test files, are typed, and every selection of that field
// that isn't a write refuses the list (gitlinkPinReads). The finder reads types, not text, so a Pin read through an
// embedding or a value another package returned is one, and another struct's Pin is not. Its known limit: it sees
// field selections only, so a Gitlink compared with ==, converted to a struct of the same fields, or handed to fmt or
// reflection reads Pin unseen.
func TestNoKeyedWholeTreeReaderReadsAGitlinksPin(test *testing.T) {
	test.Parallel()
	needs.NoRace(test, "its claim is about the reads typed code makes, which one goroutine of ours walks after the "+
		"load, so the detector has no access of ours to judge, while typing every keyed reader's package under it "+
		"took an integration 2m45s (#fk3108s)")
	root, absolutePathError := filepath.Abs(filepath.Join("..", ".."))
	if absolutePathError != nil {
		test.Fatal(absolutePathError)
	}
	patterns := []string{}
	for _, reader := range wholeTreeReaders {
		if reader.keyed {
			patterns = append(patterns, "./"+reader.directory)
			// The load types every file each reader's test binary is built from, which go list names in a process of
			// its own: recorded, so a file added to a package already linked reruns the guard (#tbhxvrw), as the
			// link check records its listing, with the link check's fields so the two share one listing.
			build_inputs.Listing(test, root, wholeTreeReaderListedFields, "-test", "./"+reader.directory)
		}
	}
	loaded, loadError := packages.Load(&packages.Config{
		Mode: packages.LoadAllSyntax | packages.NeedTypesInfo | packages.NeedModule, Dir: root, Tests: true,
		// A package outside the repository is typed by its declarations alone: a read of ours is in our own bodies,
		// and the rest's would only slow the load.
		ParseFile: func(fileSet *token.FileSet, name string, source []byte) (*ast.File, error) {
			file, parseError := parser.ParseFile(fileSet, name, source, parser.SkipObjectResolution|
				parser.ParseComments)
			if file != nil && !strings.HasPrefix(name, root+string(filepath.Separator)) {
				for _, declaration := range file.Decls {
					if function, isFunction := declaration.(*ast.FuncDecl); isFunction {
						function.Body = nil
					}
				}
			}
			return file, parseError
		},
	}, patterns...)
	if loadError != nil {
		test.Fatal(loadError)
	}
	read, seen := 0, map[string]bool{}
	var visit func(listed *packages.Package)
	visit = func(listed *packages.Package) {
		if seen[listed.ID] {
			return
		}
		seen[listed.ID] = true
		for _, imported := range listed.Imports {
			visit(imported)
		}
		// go's generated test main is no file of ours, and its bodies weren't typed.
		if listed.Module == nil || !strings.HasPrefix(listed.Module.Path, "github.com/system-inc/cohere") ||
			isTestMain(listed) {
			return
		}
		// A package of ours that didn't type would be one the guard can't read.
		for _, packageError := range listed.Errors {
			test.Errorf("%s doesn't type, so its reads can't be judged: %v", listed.ID, packageError)
		}
		read += len(listed.Syntax)
		for _, found := range gitlinkPinReads(listed.Fset, listed.Syntax, listed.TypesInfo) {
			test.Errorf("%s, linked by a keyed whole tree reader, reads a gitlink's pin, which its key doesn't hold: "+
				"%s", listed.ID, found)
		}
	}
	for _, listed := range loaded {
		// The test binary's main links each package the binary holds, the reader's own test files among them.
		if isTestMain(listed) {
			visit(listed)
		}
	}
	// A guard that read nothing would pass for the wrong reason.
	if read == 0 {
		test.Fatal("no keyed reader's files were read")
	}
}

// isTestMain reports whether listed is the main go test generates for a package's test binary.
func isTestMain(listed *packages.Package) bool {
	return listed.Name == "main" && strings.HasSuffix(listed.ID, ".test")
}

// checkedPackages imports each package it holds by its path, and no other.
type checkedPackages map[string]*types.Package

func (checked checkedPackages) Import(path string) (*types.Package, error) {
	if found, isChecked := checked[path]; isChecked {
		return found, nil
	}
	return nil, fmt.Errorf("no package %s", path)
}

// The pin finder sees each read of a Gitlink's Pin and nothing else: a read through a value, a pointer, an embedding
// and an op-assignment, and an address taken, while a plain assignment, a composite literal's key and another
// struct's Pin, of the same package or another, are not one.
func TestThePinFinderSeesEachRead(test *testing.T) {
	test.Parallel()
	fileSet := token.NewFileSet()
	check := func(path string, source string, imports types.Importer) (*types.Package, *ast.File, *types.Info) {
		test.Helper()
		file, parseError := parser.ParseFile(fileSet, filepath.Base(path)+".go", source, parser.SkipObjectResolution)
		if parseError != nil {
			test.Fatal(parseError)
		}
		info := &types.Info{Selections: map[*ast.SelectorExpr]*types.Selection{}}
		checked, checkError := (&types.Config{Importer: imports}).Check(path, fileSet, []*ast.File{file}, info)
		if checkError != nil {
			test.Fatal(checkError)
		}
		return checked, file, info
	}
	project, _, _ := check(gitlinkPackage, `package project

type Gitlink struct {
	Path string
	Pin  string
}

type Elsewhere struct{ Pin string }
`, importer.Default())
	_, file, info := check("example.com/planted", `package planted

import "github.com/system-inc/cohere/internal/go_language/project"

type wrapped struct{ project.Gitlink }

type other struct{ Pin string }

func plant(link project.Gitlink, pointer *project.Gitlink, outer wrapped, mine other, there project.Elsewhere) {
	link.Pin = "written"
	(pointer.Pin) = "written"
	_ = project.Gitlink{Pin: "written"}
	mine.Pin = mine.Pin + there.Pin
	link.Pin += "appended"
	address := &pointer.Pin
	_ = []string{link.Path, outer.Pin, *address, link.Pin}
}
`, checkedPackages{gitlinkPackage: project})
	found := gitlinkPinReads(fileSet, []*ast.File{file}, info)
	want := []string{"planted.go:14:7: link.Pin", "planted.go:15:22: pointer.Pin", "planted.go:16:32: outer.Pin",
		"planted.go:16:52: link.Pin"}
	if !slices.Equal(found, want) {
		test.Errorf("found %q, want %q", found, want)
	}
}
