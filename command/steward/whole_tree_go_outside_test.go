//go:build unix

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
)

// The witness a raced-apart reader's -race run finds as go (wholeTreeGoOutside, #8036dsv), run as its wrapper's `PATH`
// runs it, by /bin/sh with an empty `PATH`: a call outside the tree runs the real go, /bin/echo in its place, with its
// arguments; and a call in the tree, an argument reaching the tree through `..`, a `-C=` naming it, a `-modfile=`
// naming a file the tree doesn't hold, and a `GOWORK` in it are each refused, exit 97, before any go runs.
func TestTheGoWitnessHoldsGoOutOfTheTree(test *testing.T) {
	test.Parallel()
	needsTools(test, "sh")
	parent := resolvedTemporary(test)
	tree, outside, root := filepath.Join(parent, "tree"), filepath.Join(parent, "outside"), filepath.Join(parent, "go")
	for _, directory := range []string{filepath.Join(tree, "internal"), outside} {
		if makeError := os.MkdirAll(directory, 0o755); makeError != nil {
			test.Fatal(makeError)
		}
	}
	// The function's own script, its real go named once, as the stand-in root's go, and then made /bin/echo, which says
	// the arguments it was run with.
	script := wholeTreeGoOutside(tree, root)
	realGo := shellQuoted(filepath.Join(root, "bin", "go"))
	if strings.Count(script, realGo) != 1 {
		test.Fatalf("the witness names its go %d times, want once as %s:\n%s", strings.Count(script, realGo), realGo,
			script)
	}
	witness := filepath.Join(parent, "witness")
	writeFixtureFile(test, witness, strings.Replace(script, realGo, "/bin/echo", 1))
	for _, row := range []struct {
		name        string
		directory   string
		arguments   []string
		environment []string
		refused     bool
	}{
		{name: "a call outside the tree", directory: outside, arguments: []string{"list", "-json", "./..."}},
		// No argument, since any word is read against the working directory, and here that would be in the tree too.
		{name: "a run in the tree", directory: filepath.Join(tree, "internal"), refused: true},
		{name: "an argument into the tree through ..", directory: outside, arguments: []string{"list", "../tree/x"},
			refused: true},
		{name: "a -C= naming the tree", directory: outside, arguments: []string{"-C=" + tree, "list"},
			refused: true},
		{name: "a -modfile= the tree doesn't hold", directory: outside, arguments: []string{"list",
			"-modfile=" + filepath.Join(tree, "missing", "go.mod")}, refused: true},
		{name: "a GOWORK in the tree", directory: outside, arguments: []string{"list"},
			environment: []string{"GOWORK=" + filepath.Join(tree, "go.work")}, refused: true},
	} {
		run := exec.Command("/bin/sh", append([]string{witness}, row.arguments...)...)
		run.Dir = row.directory
		run.Env = append([]string{"PATH="}, row.environment...)
		output, runError := run.CombinedOutput()
		if row.refused {
			var exited *exec.ExitError
			if !errors.As(runError, &exited) || exited.ExitCode() != 97 {
				test.Errorf("%s ended %v, want exit 97:\n%s", row.name, runError, output)
			}
			continue
		}
		if want := strings.Join(row.arguments, " ") + "\n"; runError != nil || string(output) != want {
			test.Errorf("%s ended %v and said %q, want the real go run with %q", row.name, runError, output, want)
		}
	}
}

// A raced-apart reader, ForRace's for one whose -race run reads apart from the tree, keys the witness that holds its
// go out of the tree and finds go as that witness alone (#8036dsv): its key holds `go held out of the tree` and the
// template's digest where its plain reader's holds none, and its `PATH` is the witness's folder, holding the script
// made for the copied tree and the real go, and never the real go's bin, which its plain run's `PATH` is. Its proof
// allows what go_root.Find reads to ask that witness for go's root, and not the witness folder's parent, which is no
// root (#dfrzt8p).
func TestARacedApartReaderFindsGoAsItsWitness(test *testing.T) {
	test.Parallel()
	reader := whole_tree_readers.Reader{Directory: "consumer", Keyed: true, Judges: []string{"go.mod"},
		Environment: []string{"PWD"}, StartsGo: "a fixture that lists its packages",
		RaceTree: "a fixture whose -race run reads no file of the tree", Reason: "a fixture"}
	raced := reader.ForRace()
	child := &wholeTreeGo{
		root:          "/the/go",
		toolchain:     "t",
		settingValues: map[string]string{},
		variables:     map[string]string{},
	}
	// What the plain run's go child reads, every Go file, as goChildReads says of a tree of packages.
	childReads := func(entryPath string) bool { return strings.HasSuffix(entryPath, ".go") }
	root, listing := committedTree(test, headerTree)
	held := "go held out of the tree " + textDigest(wholeTreeGoOutsideTemplate)
	for _, row := range []struct {
		name   string
		reader whole_tree_readers.Reader
		reads  func(string) bool
		holds  bool
	}{
		{name: "its -race run", reader: raced, reads: raceChildReads(raced, childReads), holds: true},
		{name: "its plain run", reader: reader, reads: childReads},
	} {
		_, inputs, keyError := wholeTreeKey(root, listing, row.reader, func(string) string { return "v" }, "b", "r",
			child, nil, nil, nil, row.reads, "26B131")
		if keyError != nil {
			test.Fatalf("%s: %v", row.name, keyError)
		}
		if holds := slices.Contains(inputs, held); holds != row.holds {
			test.Errorf("%s's key holds %q %t, want %t: %q", row.name, held, holds, row.holds, inputs)
		}
	}
	job := &integrateJobRun{tree: root, scratch: resolvedTemporary(test), errorStream: discarded()}
	job.readers = job.newWholeTreeStage()
	job.readers.goTool = child
	witness := job.readers.keyedBinaryOf(raced, true) + wholeTreeGoOutsideName
	if racePath := job.readers.wholeTreePath(raced, true); racePath != witness {
		test.Errorf("its -race run's PATH is %q, want the witness's folder %s alone", racePath, witness)
	}
	if script := job.readers.wholeTreeTools(raced, true)[filepath.Join(witness, "go")]; script !=
		wholeTreeGoOutside(root, child.root) {
		test.Errorf("its witness reads\n%s\nwant the one made for the copied tree and its go", script)
	}
	if plainPath := job.readers.wholeTreePath(reader, false); plainPath != filepath.Join(child.root, "bin") {
		test.Errorf("its plain run's PATH is %q, want the real go's bin", plainPath)
	}
	keyed := job.readers.keyedBinaryOf(raced, true)
	outside := wholeTreeOutside{temporary: keyed + wholeTreeTemporaryName, binary: keyed, child: child,
		tools: []string{filepath.Join(witness, "go")}}
	for _, read := range []struct {
		path    string
		stat    bool
		refused bool
	}{
		{path: filepath.Join(witness, "go"), stat: true},
		{path: filepath.Join(witness, "go")},
		{path: "/", stat: true},
		{path: filepath.Join(child.root, "bin", "go"), stat: true},
		{path: filepath.Join(child.root, "src", "runtime"), stat: true},
		{path: filepath.Join(filepath.Dir(witness), "bin", "go"), stat: true, refused: true},
	} {
		if why := outside.vouched(read.path, read.stat); (why != "") != read.refused {
			test.Errorf("a read of %s, a stat %t, is refused as %q, want it refused %t", read.path, read.stat, why,
				read.refused)
		}
	}
}
