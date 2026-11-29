package test_log

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/testing/build_inputs"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
)

// keptLines drops an open or a stat of a path outside the module, by its spelling and by every symbolic link of it
// or of the root, and keeps every other line where it was: the header, a variable read, a directory change, a
// relative path, the root itself, a path in it spelled through a link, and a last line with no newline. A sibling
// whose name only begins with the root's is outside. The temporary directory is under /var on darwin, itself a link
// to /private/var, so the root is spelled through a link there too.
func TestTheKeptLinesAreTheOnesGoReadsBack(test *testing.T) {
	test.Parallel()
	root := filepath.Join(test.TempDir(), "module")
	outside := test.TempDir()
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
	log := strings.Join([]string{kept[0], kept[1], dropped[0], kept[2], kept[3], dropped[1], kept[4], kept[5],
		dropped[2], kept[6], kept[7], dropped[3], kept[8]}, "\n")
	want := strings.Join(kept, "\n")
	if got := string(keptLines([]byte(log), root)); got != want {
		test.Errorf("against %s the kept lines are\n%s\nwant\n%s", root, got, want)
	}
	// And the root spelled through a link reads the same, go's own root being either spelling, but for the missing
	// file: it can't be followed, and its spelling isn't under the link, so go skips it too (search.InDir).
	want = strings.Join(kept[:8], "\n") + "\n"
	if got := string(keptLines([]byte(log), linkToRoot)); got != want {
		test.Errorf("against %s, a link to the root, the kept lines are\n%s\nwant\n%s", linkToRoot, got, want)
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
			"func TestMain(tests *testing.M) { os.Exit(test_log.Trim(tests.Run(), os.Stderr)) }\n" + fixtureTest,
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
