package test_log

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/testing/build_inputs"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
)

// keptLines drops an open or a stat of a path outside the module, by its spelling and by every symbolic link of it
// or of the root, and keeps every other line where it was: the header, a variable read, a directory change, a
// relative path, the root itself, a path in it spelled through a link, a missing file in it, and a last line with no
// newline. A sibling whose name only begins with the root's is outside. The temporary directory is resolved first,
// darwin's being under /var, itself a link, so every link here is one the test made and it reads alike on Linux.
func TestTheKeptLinesAreTheOnesGoReadsBack(test *testing.T) {
	test.Parallel()
	temporary := resolvedTemporaryDirectory(test)
	root := filepath.Join(temporary, "module")
	outside := filepath.Join(temporary, "outside")
	for _, directory := range []string{root, outside} {
		if makeError := os.MkdirAll(directory, 0o755); makeError != nil {
			test.Fatal(makeError)
		}
	}
	inside := filepath.Join(root, "inside.txt")
	if writeError := os.WriteFile(inside, []byte("inside\n"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	linkToInside := filepath.Join(outside, "link-to-inside.txt")
	linkToRoot := filepath.Join(outside, "link-to-module")
	for link, target := range map[string]string{linkToInside: inside, linkToRoot: root} {
		if linkError := os.Symlink(target, link); linkError != nil {
			test.Fatal(linkError)
		}
	}
	kept := []string{
		"# test log",
		"getenv HOME",
		"chdir " + outside,
		"open inside.txt",
		"open " + inside,
		"stat " + root,
		"open " + linkToInside,
		"open " + filepath.Join(linkToRoot, "inside.txt"),
		"open " + filepath.Join(root, "missing.txt"),
	}
	dropped := []string{
		"open " + filepath.Join(outside, "outside.txt"),
		"stat " + outside,
		"open " + root + "-sibling/file.go",
		"open " + filepath.Join(outside, "missing.txt"),
	}
	// The last line has no newline, and stays as written though it names a path outside.
	unterminated := "open " + filepath.Join(outside, "cut")
	log := strings.Join([]string{kept[0], kept[1], dropped[0], kept[2], kept[3], dropped[1], kept[4], kept[5],
		dropped[2], kept[6], kept[7], dropped[3], kept[8], unterminated}, "\n")
	want := strings.Join(append(kept, unterminated), "\n")
	// The root read either way, go's own being either spelling.
	for _, spelled := range []string{root, linkToRoot} {
		if got := string(keptLines([]byte(log), spelled, false)); got != want {
			test.Errorf("against %s the kept lines are\n%s\nwant\n%s", spelled, got, want)
		}
	}
}

// KeptLines keeps of a failed run's lines what Trim keeps of a passed run's log, against the module of the package's
// directory: it drops an open and a stat outside the module, and keeps the header, a variable read, a relative path and
// a path in the module. A package in no module keeps every line, as Trim leaves its log whole.
func TestAFailedRunsKeptLinesAreTheOnesATrimLeaves(test *testing.T) {
	test.Parallel()
	temporary := resolvedTemporaryDirectory(test)
	root := filepath.Join(temporary, "module")
	directory := filepath.Join(root, "package")
	if makeError := os.MkdirAll(directory, 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	lines := []string{
		"# test log",
		"getenv HOME",
		"stat " + filepath.Join(temporary, "home", "go"),
		"open ../data.txt",
		"open " + filepath.Join(root, "data.txt"),
		"open " + filepath.Join(temporary, "outside.txt"),
	}
	if kept := KeptLines(lines, directory); strings.Join(kept, "\n") != strings.Join(lines, "\n") {
		test.Errorf("in no module the kept lines are %q, want every one of %q", kept, lines)
	}
	if writeError := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/module\n"),
		0o644); writeError != nil {
		test.Fatal(writeError)
	}
	log := strings.Join(lines, "\n") + "\n"
	trimmed := string(keptLines([]byte(log), root, false))
	kept := KeptLines(lines, directory)
	if strings.Join(kept, "\n")+"\n" != trimmed || len(kept) != 4 {
		test.Errorf("the kept lines are %q, want the 4 a trim of the log leaves:\n%s", kept, trimmed)
	}
}

// In a log go never reads back, each open and each stat outside the module is kept where it was first made and dropped
// after, so the proof that reads the log sees every path (#btmw4fe). An open and a stat of one path are two reads, a
// line go reads is kept each time, and a log of go's own name drops them all.
func TestALogGoNeverReadsKeepsEachOutsideReadOnce(test *testing.T) {
	test.Parallel()
	temporary := resolvedTemporaryDirectory(test)
	root := filepath.Join(temporary, "module")
	if makeError := os.MkdirAll(root, 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if writeError := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/module\n"),
		0o644); writeError != nil {
		test.Fatal(writeError)
	}
	home := filepath.Join(temporary, "home")
	inside := []string{"getenv HOME", "open data.txt", "getenv HOME", "open data.txt"}
	log := strings.Join([]string{"# test log", inside[0], "stat " + home, inside[1], "open " + home, "stat " + home,
		inside[2], "open " + home, inside[3], ""}, "\n")
	for name, want := range map[string][]string{
		"testlog.txt": {"# test log", inside[0], inside[1], inside[2], inside[3], ""},
		"whole-tree-testlog.txt": {"# test log", inside[0], "stat " + home, inside[1], "open " + home, inside[2],
			inside[3], ""},
	} {
		path := filepath.Join(test.TempDir(), name)
		if writeError := os.WriteFile(path, []byte(log), 0o600); writeError != nil {
			test.Fatal(writeError)
		}
		if trimError := trimFile(path, root); trimError != nil {
			test.Fatal(trimError)
		}
		kept, readError := os.ReadFile(path)
		if readError != nil {
			test.Fatal(readError)
		}
		if string(kept) != strings.Join(want, "\n") {
			test.Errorf("%s was left as\n%s\nwant\n%s", name, kept, strings.Join(want, "\n"))
		}
	}
}

// resolvedTemporaryDirectory is a temporary directory of the test's own with its symbolic links followed, so the only
// links under it are the ones the test makes.
func resolvedTemporaryDirectory(test *testing.T) string {
	test.Helper()
	temporary, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	return temporary
}

// goInDirectory is cmd/go's search.InDir as go1.27.4 writes it (search.go:549), renamed to our words, with
// str.TrimFilePathPrefix's test for a match folded into hasFilePathPrefix and Windows' volume names left out: whether
// go reads path as under directory, which is the only line it hashes.
func goInDirectory(path string, directory string) bool {
	lexicallyUnder := func(path string, directory string) bool {
		return directory == "" || hasFilePathPrefix(path, directory)
	}
	if lexicallyUnder(path, directory) {
		return true
	}
	resolvedPath, pathError := filepath.EvalSymlinks(path)
	if pathError != nil || resolvedPath == path {
		resolvedPath = ""
	} else if lexicallyUnder(resolvedPath, directory) {
		return true
	}
	resolvedDirectory, directoryError := filepath.EvalSymlinks(directory)
	if directoryError == nil && resolvedDirectory != directory {
		if lexicallyUnder(path, resolvedDirectory) {
			return true
		}
		if resolvedPath != "" && lexicallyUnder(resolvedPath, resolvedDirectory) {
			return true
		}
	}
	return false
}

// hasFilePathPrefix is cmd/go's str.HasFilePathPrefix (path.go) for paths with no volume name.
func hasFilePathPrefix(path string, prefix string) bool {
	switch {
	case len(path) == len(prefix):
		return path == prefix
	case prefix == "":
		return true
	case len(path) > len(prefix):
		if prefix[len(prefix)-1] == filepath.Separator {
			return strings.HasPrefix(path, prefix)
		}
		return path[len(prefix)] == filepath.Separator && path[:len(prefix)] == prefix
	}
	return false
}

// keptLines keeps exactly the opens and stats go's own reading hashes, against a copy of go's search.InDir: over
// links into the module and out of it, a chain of links to the root, dangling links, missing files, a sibling whose
// name begins with the root's and paths through `..`, each spelled through the root, its links and the outside,
// against every spelling of the root. A line go hashes and the trim drops would let a result replay after that file
// changed, so this is the test the trim's safety rests on (the Go Square's oracle on #pp8rm6e).
func TestTheKeptLinesAreExactlyTheOnesGoHashes(test *testing.T) {
	test.Parallel()
	if runtime.GOOS == "windows" {
		test.Skip("the copy of search.InDir leaves out Windows' volume names, and these links need a privilege there")
	}
	temporary := resolvedTemporaryDirectory(test)
	root := filepath.Join(temporary, "module")
	outside := filepath.Join(temporary, "outside")
	for _, directory := range []string{filepath.Join(root, "sub"), outside, root + "-sibling"} {
		if makeError := os.MkdirAll(directory, 0o755); makeError != nil {
			test.Fatal(makeError)
		}
	}
	for _, file := range []string{filepath.Join(root, "inside.txt"), filepath.Join(root, "sub", "x.txt"),
		filepath.Join(outside, "target.txt"), filepath.Join(root+"-sibling", "file.go")} {
		if writeError := os.WriteFile(file, []byte("file\n"), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	linkToRoot := filepath.Join(temporary, "link-to-module")
	linkToLink := filepath.Join(temporary, "link-to-link")
	links := [][2]string{
		{linkToRoot, root},
		{linkToLink, linkToRoot},
		{filepath.Join(root, "link-out.txt"), filepath.Join(outside, "target.txt")},
		{filepath.Join(root, "link-out-directory"), outside},
		{filepath.Join(root, "link-in-directory"), filepath.Join(root, "sub")},
		{filepath.Join(root, "dangling"), filepath.Join(temporary, "nowhere")},
		{filepath.Join(outside, "link-in.txt"), filepath.Join(root, "inside.txt")},
		{filepath.Join(outside, "link-to-root"), root},
		{filepath.Join(outside, "dangling-in"), filepath.Join(root, "nowhere")},
	}
	for _, link := range links {
		if linkError := os.Symlink(link[1], link[0]); linkError != nil {
			test.Fatal(linkError)
		}
	}
	names := []string{"", "inside.txt", "sub", "sub/x.txt", "link-out.txt", "link-out-directory/target.txt",
		"link-in-directory/x.txt", "dangling", "missing.txt", "sub/../inside.txt", "../outside/target.txt"}
	paths := []string{
		root + "-sibling/file.go",
		filepath.Join(outside, "target.txt"),
		filepath.Join(outside, "link-in.txt"),
		filepath.Join(outside, "link-to-root", "inside.txt"),
		filepath.Join(outside, "dangling-in"),
		filepath.Join(outside, "missing.txt"),
		outside + "/../module/inside.txt",
		temporary,
	}
	for _, base := range []string{root, linkToRoot, linkToLink} {
		for _, name := range names {
			paths = append(paths, base+"/"+name)
		}
	}
	for _, spelledRoot := range []string{root, linkToRoot, linkToLink} {
		log := []string{"# test log"}
		want := []string{"# test log"}
		for _, path := range paths {
			for _, operation := range []string{"open", "stat"} {
				line := operation + " " + path
				log = append(log, line)
				if goInDirectory(path, spelledRoot) {
					want = append(want, line)
				}
			}
		}
		got := strings.Split(strings.TrimSuffix(string(keptLines([]byte(strings.Join(log, "\n")+"\n"), spelledRoot,
			false)),
			"\n"), "\n")
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			test.Errorf("against %s the trim kept\n%s\nand go hashes\n%s", spelledRoot, strings.Join(got, "\n"),
				strings.Join(want, "\n"))
		}
	}
}

// fixtureTest is the one test both fixture packages run: it reads a file in the module, by its absolute path, and
// a file outside it, named by a variable both runs set alike.
const fixtureTest = `
func TestItReadsBoth(test *testing.T) {
	directory, directoryError := os.Getwd()
	if directoryError != nil {
		test.Fatal(directoryError)
	}
	for _, path := range []string{filepath.Join(directory, "..", "data.txt"), os.Getenv("TRIMMING_OUTSIDE")} {
		if _, readError := os.ReadFile(path); readError != nil {
			test.Fatal(readError)
		}
	}
}
`

// leavingTest is a test that reads a file by a path of its own and then does as the variable `LEAVING` says: leaves the
// process with 0 before its tests end, as a syscall.Exit does where os.Exit(0) would panic, fails, or passes.
const leavingTest = `package leaving

import (
	"os"
	"syscall"
	"testing"

	"example.com/ending/internal/testing/test_log"
)

func TestMain(tests *testing.M) { os.Exit(test_log.End(tests.Run(), os.Stderr)) }

func TestLeaving(test *testing.T) {
	if _, readError := os.ReadFile("leaving_test.go"); readError != nil {
		test.Fatal(readError)
	}
	switch os.Getenv("LEAVING") {
	case "early":
		syscall.Exit(0)
	case "failed":
		test.Fatal("asked to")
	}
}
`

// End closes the log of a run that passed with EndLine, after every read the run logged, and closes no other: not the
// log of a run that failed, nor go's own, by its name, nor one of a process that left with 0 before its tests ended,
// whose log is an empty file, what it had read still in go's buffer. The fixture is a module of its own, as
// TestATrimmedLogKeepsGosKey's is, and each row runs its one binary.
func TestOnlyAWholeLogHasItsEnd(test *testing.T) {
	test.Parallel()
	module := test.TempDir()
	source, readError := os.ReadFile("test_log.go")
	if readError != nil {
		test.Fatal(readError)
	}
	for name, contents := range map[string]string{
		"go.mod":                                "module example.com/ending\n\ngo 1.27\n",
		"internal/testing/test_log/test_log.go": string(source),
		"leaving/leaving_test.go":               leavingTest,
	} {
		path := filepath.Join(module, name)
		if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	environment := own_go_cache.Environment(append(os.Environ(), "GOFLAGS=", "GOWORK=off", "GOENV=off"),
		test.TempDir())
	binary := filepath.Join(test.TempDir(), "leaving.test")
	build := exec.Command("go", "test", "-c", "-o", binary, "./leaving")
	build.Dir = build_inputs.OutsideModule(test, module)
	build.Env = environment
	if output, buildError := build.CombinedOutput(); buildError != nil {
		test.Fatalf("go test -c: %v\n%s", buildError, output)
	}
	const read = "open leaving_test.go\n"
	for _, row := range []struct {
		name, log, leaving string
		fails, reads, ends bool
	}{
		{name: "passed", log: "whole-tree-testlog.txt", reads: true, ends: true},
		{name: "passed, go's own log", log: goLogName, reads: true},
		{name: "failed", log: "whole-tree-testlog.txt", leaving: "failed", fails: true, reads: true},
		{name: "left early", log: "whole-tree-testlog.txt", leaving: "early"},
	} {
		log := filepath.Join(test.TempDir(), row.log)
		run := exec.Command(binary, "-test.testlogfile="+log)
		run.Dir = filepath.Join(module, "leaving")
		run.Env = append(environment, "LEAVING="+row.leaving)
		if output, runError := run.CombinedOutput(); (runError != nil) != row.fails {
			test.Fatalf("%s: the binary ended %v:\n%s", row.name, runError, output)
		}
		contents, logError := os.ReadFile(log)
		if logError != nil {
			test.Fatal(logError)
		}
		if strings.Contains(string(contents), read) != row.reads ||
			strings.HasSuffix(string(contents), "\n"+EndLine+"\n") != row.ends ||
			strings.Count(string(contents), "\n"+EndLine+"\n") > 1 {
			test.Errorf("%s: the log is\n%s\nwant its read in it: %t, and its end last: %t", row.name, contents,
				row.reads, row.ends)
		}
	}
}

// A log End can't write to is said to the writer it was handed, and is not made anew, since a file holding the end
// alone would read as a whole log.
func TestALogThatIsNotThereIsNeverMade(test *testing.T) {
	test.Parallel()
	log := filepath.Join(test.TempDir(), "whole-tree-testlog.txt")
	if endError := appendLine(log, EndLine); !errors.Is(endError, os.ErrNotExist) {
		test.Errorf("the end of a log that isn't there was written with %v, want it refused as missing", endError)
	}
	if _, statError := os.Stat(log); !errors.Is(statError, os.ErrNotExist) {
		test.Errorf("the log that wasn't there is there now (%v)", statError)
	}
}

// inputIdentifier is cmd/go's account under `GODEBUG=gocachetest=1` of a result it saves: the package, then the input
// ID it computed from the test log.
var inputIdentifier = regexp.MustCompile(`testcache: (\S+): save test ID [0-9a-f]+ => input ID ([0-9a-f]+)`)

// A package whose TestMain trims its log gets the very input ID from go that the same test gets with its log whole,
// so trimming moves no key; its kept log holds the file in the module and not the one outside; its result replays;
// and an edit to the file in the module still reruns it. The fixture is a module of its own outside this one, holding
// a copy of this package's source at the same path, so its packages may import it.
func TestATrimmedLogKeepsGosKey(test *testing.T) {
	test.Parallel()
	module := test.TempDir()
	source, readError := os.ReadFile("test_log.go")
	if readError != nil {
		test.Fatal(readError)
	}
	outsideFile := filepath.Join(test.TempDir(), "outside.txt")
	data := filepath.Join(module, "data.txt")
	files := map[string]string{
		"go.mod":                                "module example.com/trimming\n\ngo 1.27\n",
		"data.txt":                              "data\n",
		"internal/testing/test_log/test_log.go": string(source),
		"whole/whole_test.go": "package whole\n\nimport (\n\t\"os\"\n\t\"path/filepath\"\n\t\"testing\"\n)\n" +
			fixtureTest,
		"trimmed/trimmed_test.go": "package trimmed\n\nimport (\n\t\"os\"\n\t\"path/filepath\"\n\t\"testing\"\n\n" +
			"\t\"example.com/trimming/internal/testing/test_log\"\n)\n\n" +
			"func TestMain(tests *testing.M) {\n\tos.Exit(test_log.End(test_log.Trim(tests.Run(), os.Stderr), " +
			"os.Stderr))\n}\n" + fixtureTest,
	}
	for name, contents := range files {
		path := filepath.Join(module, name)
		if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	if writeError := os.WriteFile(outsideFile, []byte("outside\n"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	// go caches no result whose inputs changed in the last 2 seconds, so the data file is an hour old.
	anHourAgo := time.Now().Add(-time.Hour)
	if timeError := os.Chtimes(data, anHourAgo, anHourAgo); timeError != nil {
		test.Fatal(timeError)
	}
	environment := []string{}
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, "GODEBUG=") && !strings.HasPrefix(entry, "GOFLAGS=") {
			environment = append(environment, entry)
		}
	}
	environment = own_go_cache.Environment(append(environment, "GODEBUG=gocachetest=1", "GOFLAGS=", "GOWORK=off",
		"GOENV=off", "TRIMMING_OUTSIDE="+outsideFile), test.TempDir())
	goTest := func(packages ...string) string {
		test.Helper()
		run := exec.Command("go", append([]string{"test"}, packages...)...)
		run.Dir = build_inputs.OutsideModule(test, module)
		run.Env = environment
		output, runError := run.CombinedOutput()
		if runError != nil {
			test.Fatalf("go test %s: %v\n%s", strings.Join(packages, " "), runError, output)
		}
		return string(output)
	}

	saved := map[string]string{}
	for _, match := range inputIdentifier.FindAllStringSubmatch(goTest("./whole", "./trimmed"), -1) {
		saved[match[1]] = match[2]
	}
	whole, trimmed := saved["example.com/trimming/whole"], saved["example.com/trimming/trimmed"]
	if whole == "" || trimmed == "" {
		test.Fatalf("go saved input IDs %v, want one for each package", saved)
	}
	if whole != trimmed {
		test.Errorf("the trimmed log's input ID is %s and the whole log's %s, so trimming moved go's key", trimmed,
			whole)
	}

	binary := filepath.Join(test.TempDir(), "trimmed.test")
	build := exec.Command("go", "test", "-c", "-o", binary, "./trimmed")
	build.Dir = build_inputs.OutsideModule(test, module)
	build.Env = environment
	if output, buildError := build.CombinedOutput(); buildError != nil {
		test.Fatalf("go test -c: %v\n%s", buildError, output)
	}
	logPath := filepath.Join(test.TempDir(), "testlog.txt")
	packageDirectory := filepath.Join(module, "trimmed")
	run := exec.Command(binary, "-test.testlogfile="+logPath)
	run.Dir = packageDirectory
	run.Env = append(environment, "PWD="+packageDirectory)
	if output, runError := run.CombinedOutput(); runError != nil {
		test.Fatalf("the trimmed fixture's binary: %v\n%s", runError, output)
	}
	log, logError := os.ReadFile(logPath)
	if logError != nil {
		test.Fatal(logError)
	}
	if !bytes.HasPrefix(log, []byte(logHeader)) || !bytes.Contains(log, []byte("data.txt\n")) ||
		bytes.Contains(log, []byte(outsideFile)) {
		test.Errorf("the trimmed log is\n%s\nwant its header and the data file, and not %s", log, outsideFile)
	}

	// The same binary, handed a log of another name, keeps the read outside its module.
	proofLog := filepath.Join(test.TempDir(), "whole-tree-testlog.txt")
	proven := exec.Command(binary, "-test.testlogfile="+proofLog)
	proven.Dir, proven.Env = run.Dir, run.Env
	if output, runError := proven.CombinedOutput(); runError != nil {
		test.Fatalf("the trimmed fixture's binary under another log: %v\n%s", runError, output)
	}
	if shown, shownError := os.ReadFile(proofLog); shownError != nil ||
		bytes.Count(shown, []byte(outsideFile+"\n")) != 1 {
		test.Errorf("a log go never reads is\n%s\n(%v), want %s in it once", shown, shownError, outsideFile)
	}

	if replayed := goTest("./trimmed"); !strings.Contains(replayed, "(cached)") {
		test.Errorf("the trimmed package's second run didn't replay:\n%s", replayed)
	}
	if writeError := os.WriteFile(data, []byte("data, edited\n"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	if timeError := os.Chtimes(data, anHourAgo.Add(time.Minute), anHourAgo.Add(time.Minute)); timeError != nil {
		test.Fatal(timeError)
	}
	if edited := goTest("./trimmed"); strings.Contains(edited, "(cached)") {
		test.Errorf("the trimmed package replayed across an edit of the file it reads in its module:\n%s", edited)
	}
}
