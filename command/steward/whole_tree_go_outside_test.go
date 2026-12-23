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
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
	"github.com/system-inc/cohere/internal/testing/temporary_links"
)

// The witness a raced-apart reader's -race run finds as go (wholeTreeGoOutside, #8036dsv), run as its wrapper's `PATH`
// runs it, by /bin/sh with an empty `PATH`: a call outside the tree runs the real go, /bin/echo in its place, with its
// arguments, and one that may read the tree is refused, exit 97, before any go runs (#btmw4fe): a call in the tree,
// any `-C`, and an argument or a variable that names the tree anywhere or holds a path leading there, by `..`, through
// a link, as one of a list or behind a flag. Each path is read as go reads it, joined to the working directory as
// `PWD` spells it and tidied as text, and as the kernel does, so a `..` after a folder that isn't there, or after a
// link, is no way past.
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
	through, workLink := filepath.Join(outside, "through"), filepath.Join(outside, "linked.work")
	temporary_links.Make(test, tree, through)
	writeFixtureFile(test, filepath.Join(tree, "go.work"), "go 1.27\n")
	temporary_links.Make(test, filepath.Join(tree, "go.work"), workLink)
	// A folder whose real path lies at another depth than the link that names it, so `..` leads two ways from there.
	away := filepath.Join(parent, "elsewhere", "deep", "deeper")
	for _, directory := range []string{away, filepath.Join(outside, "sub")} {
		if makeError := os.MkdirAll(directory, 0o755); makeError != nil {
			test.Fatal(makeError)
		}
	}
	_, upperError := os.Stat(filepath.Join(parent, "TREE"))
	ignoresCase := upperError == nil
	spelled := filepath.Join(outside, "spelled")
	temporary_links.Make(test, away, spelled)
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
		{name: "an argument up from a folder that isn't there", directory: outside,
			arguments: []string{"list", "./missing/../../tree/x"}, refused: true},
		{name: "an argument up from a link", directory: outside,
			arguments: []string{"list", "./spelled/../../tree/x"}, refused: true},
		{name: "an argument up from the folder as PWD spells it", directory: spelled,
			arguments: []string{"list", "../../tree/x"}, environment: []string{"PWD=" + spelled}, refused: true},
		{name: "a -C beside a path read from there", directory: outside,
			arguments: []string{"-C", "sub", "list", "../../tree/x"}, refused: true},
		{name: "a -C= beside a path read from there", directory: outside,
			arguments: []string{"-C=sub", "list", "../../tree/x"}, refused: true},
		{name: "the tree after a flag's second =", directory: outside,
			arguments: []string{"build", "-gcflags=all=-I=" + filepath.Join(tree, "x")}, refused: true},
		{name: "a link to the tree after a flag's second =", directory: outside,
			arguments: []string{"build", "-gcflags=all=-I=" + filepath.Join(through, "x")}, refused: true},
		{name: "a link to the tree run into a flag's letter", directory: outside,
			arguments: []string{"build", "-gcflags=-I" + filepath.Join(through, "x")}, refused: true},
		{name: "a second word that names the tree", directory: outside,
			arguments: []string{"build", "-toolexec=/bin/wrap " + filepath.Join(tree, "x")}, refused: true},
		{name: "a pattern walked from above the tree", directory: outside, arguments: []string{"list", "../..."},
			refused: true},
		{name: "a pattern that begins the tree's name", directory: outside,
			arguments: []string{"list", filepath.Join(parent, "tr...")}, refused: true},
		{name: "the tree by its name alone", directory: parent, arguments: []string{"work", "use", "tree"},
			refused: true},
		{name: "the tree in another case, where the disk ignores case", directory: outside,
			arguments: []string{"list", "../TREE/x"}, refused: ignoresCase},
		{name: "the tree in the middle of a word", directory: outside,
			arguments: []string{"build", "-ldflags=-X main.from=at/x@" + filepath.Join(tree, "x")}, refused: true},
		{name: "arguments that lead elsewhere", directory: outside, arguments: []string{"list", "-e", "-json=Dir,Name",
			"-f={{.Dir}} {{\"a b\"}}", "-gcflags=all=-N -l", "-tags=a,b", "-modfile=../elsewhere/go.mod", "./...",
			"./sub/...", "std", "example.com/...", "example.com/tree/x@v1.2.3"}},
		{name: "a GOFLAGS up from a folder that isn't there", directory: outside, arguments: []string{"list"},
			environment: []string{"GOFLAGS=-modfile=" + filepath.Join(parent, "none") + "/../tree/go.mod"},
			refused:     true},
		{name: "a GOWORK in the tree", directory: outside, arguments: []string{"list"},
			environment: []string{"GOWORK=" + filepath.Join(tree, "go.work")}, refused: true},
		{name: "a GOWORK given as a relative path", directory: outside, arguments: []string{"list"},
			environment: []string{"GOWORK=../tree/go.work"}, refused: true},
		{name: "a GOWORK through a link to the tree", directory: outside, arguments: []string{"list"},
			environment: []string{"GOWORK=" + filepath.Join(through, "go.work")}, refused: true},
		{name: "a GOWORK the tree doesn't hold, through a link", directory: outside, arguments: []string{"list"},
			environment: []string{"GOWORK=" + filepath.Join(through, "missing", "deeper", "go.work")}, refused: true},
		{name: "a GOWORK that is a link to the tree's", directory: outside, arguments: []string{"list"},
			environment: []string{"GOWORK=" + workLink}, refused: true},
		{name: "a GOPATH whose second folder is in the tree", directory: outside, arguments: []string{"list"},
			environment: []string{"GOPATH=" + outside + ":" + through}, refused: true},
		{name: "a GOFLAGS whose -modfile= is a relative path", directory: outside, arguments: []string{"list"},
			environment: []string{"GOFLAGS=-trimpath -modfile=../tree/go.mod"}, refused: true},
		{name: "a GOFLAGS holding a quote", directory: outside, arguments: []string{"list"},
			environment: []string{"GOFLAGS='-modfile=../a b/go.mod'"}, refused: true},
		{name: "variables that lead elsewhere", directory: outside, arguments: []string{"list"},
			environment: own_go_cache.Environment([]string{"GOWORK=off", "GOENV=off",
				"GOPATH=" + outside + ":" + root, "GOFLAGS=-trimpath -mod=mod -p=4",
				"GOMODCACHE=" + filepath.Join(root, "missing", "modules")}, filepath.Join(outside, "cache"))},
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
