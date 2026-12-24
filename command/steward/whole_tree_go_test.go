//go:build unix

package main

import (
	"encoding/base64"
	"errors"
	"fmt"
	"go/build"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
	"github.com/system-inc/cohere/internal/testing/go_root"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
)

// goSaid is what a build of the readers says of its go (boxWholeTreeGoMarker): root, caches, settings as go env -json
// prints them, the `CGO_ENABLED` go answers, which is the variable's when one is set and else 0, and each variable.
func goSaid(root string, settings string, variables map[string]string) string {
	cgo := "0"
	if set, isSet := variables["CGO_ENABLED"]; isSet {
		cgo = set
	}
	lines := []string{
		boxWholeTreeGoMarker + "root " + root,
		boxWholeTreeGoMarker + "modules " + root + "/modules",
		boxWholeTreeGoMarker + "cache " + root + "/cache",
		boxWholeTreeGoMarker + "cgo " + cgo,
		boxWholeTreeGoMarker + "environment " + base64.StdEncoding.EncodeToString([]byte(settings)),
	}
	for name, value := range variables {
		lines = append(lines, boxWholeTreeGoMarker+"variable "+name+" "+base64.StdEncoding.EncodeToString([]byte(
			value+"\n")))
	}
	return "go: building\n" + strings.Join(lines, "\n") + "\n"
}

// The build's go is read from its lines (#a7n5308): its root and caches as said, each variable by its value, and its
// settings and variables as digests the pool's load never moves: two builds told other threads, -p in `GOFLAGS` or
// `GOMAXPROCS`, read alike, while another build tag moves both. A build that says no root, no cache, or settings that
// don't read names no go.
func TestTheBuildsGoIsReadWithThePoolTakenOut(test *testing.T) {
	test.Parallel()
	read := func(settings string, variables map[string]string) *wholeTreeGo {
		test.Helper()
		child, readError := readWholeTreeGo([]byte(goSaid("/go", settings, variables)))
		if readError != nil {
			test.Fatal(readError)
		}
		return child
	}
	// digests is the go's settings and variables as a key over a tree at /tree holds them.
	digests := func(child *wholeTreeGo) string {
		test.Helper()
		settings, settingsError := child.keyedSettings("/tree")
		variables, variablesError := child.keyedVariables("/tree")
		if settingsError != nil || variablesError != nil {
			test.Fatalf("the go's digests don't read: %v, %v", settingsError, variablesError)
		}
		return settings + " " + variables
	}
	keyedSettings := func(child *wholeTreeGo) string {
		test.Helper()
		settings, settingsError := child.keyedSettings("/tree")
		if settingsError != nil {
			test.Fatal(settingsError)
		}
		return settings
	}
	keyedVariables := func(child *wholeTreeGo) string {
		test.Helper()
		variables, variablesError := child.keyedVariables("/tree")
		if variablesError != nil {
			test.Fatal(variablesError)
		}
		return variables
	}
	base := read(`{"GOFLAGS":"-trimpath -p=4","GOOS":"darwin"}`, map[string]string{"GOFLAGS": "-trimpath -p=4",
		"GOMAXPROCS": "3", "CGO_ENABLED": "0", "WHOLE_TREE_DECLARED": "x"})
	if base.root != "/go" || base.modules != "/go/modules" || base.cache != "/go/cache" ||
		base.variables["WHOLE_TREE_DECLARED"] != "x" || base.variables["GOFLAGS"] != "-trimpath -p=4" {
		test.Errorf("the build's go read as %+v", base)
	}
	otherThreads := read(`{"GOFLAGS":"-trimpath -p 2","GOOS":"darwin"}`, map[string]string{"GOFLAGS": "-p=2 -trimpath",
		"GOMAXPROCS": "7", "CGO_ENABLED": "0"})
	if digests(otherThreads) != digests(base) {
		test.Errorf("other threads moved the go's digests: %s against %s", digests(otherThreads), digests(base))
	}
	tagged := read(`{"GOFLAGS":"-trimpath -tags=x -p=4","GOOS":"darwin"}`, map[string]string{"GOFLAGS": "-trimpath " +
		"-tags=x -p=4", "GOMAXPROCS": "3", "CGO_ENABLED": "0"})
	if keyedSettings(tagged) == keyedSettings(base) || keyedVariables(tagged) == keyedVariables(base) {
		test.Error("another build tag left the go's digests where they were")
	}
	// go env reports `GOGCCFLAGS` with a build directory of its own each run, so two runs of one toolchain differ
	// there.
	workDirectory := read(`{"GOFLAGS":"-trimpath -p=4","GOOS":"darwin",`+
		`"GOGCCFLAGS":"-ffile-prefix-map=/tmp/go-build2=/tmp/go-build"}`,
		map[string]string{"GOFLAGS": "-trimpath -p=4", "GOMAXPROCS": "3", "CGO_ENABLED": "0",
			"GOGCCFLAGS": "-ffile-prefix-map=/tmp/go-build9=/tmp/go-build"})
	if digests(workDirectory) != digests(base) {
		test.Error("a run's own GOGCCFLAGS work directory moved the go's digests")
	}
	cgo := read(`{"GOFLAGS":"-trimpath -p=4","GOOS":"darwin"}`, map[string]string{"GOFLAGS": "-trimpath -p=4",
		"GOMAXPROCS": "3", "CGO_ENABLED": "1"})
	if keyedVariables(cgo) == keyedVariables(base) {
		test.Error("CGO_ENABLED left the go's variables where they were")
	}
	for name, said := range map[string]string{
		"no root":             strings.Replace(goSaid("/go", `{}`, nil), boxWholeTreeGoMarker+"root /go\n", "", 1),
		"settings unreadable": goSaid("/go", `not json`, nil),
		"nothing said":        "go: building\n",
	} {
		if child, readError := readWholeTreeGo([]byte(said)); readError == nil {
			test.Errorf("%s read as %+v", name, child)
		}
	}
	for flags, want := range map[string]string{"-p=4": "", "-trimpath -p 4 -tags=x": "-trimpath -tags=x",
		"-pgo=auto": "-pgo=auto", "": ""} {
		if got := withoutPoolFlags(flags); got != want {
			test.Errorf("%q less the pool's flags is %q, want %q", flags, got, want)
		}
	}
}

// A reader that starts go may read the module cache only for the module versions a go.sum it judges pins (#a7n5308):
// a pinned version's source, or its download files; a go.mod-only pin its .mod alone; each name as the cache escapes
// it. A version no judged go.sum pins, a listing of versions, or a directory above them is refused.
func TestTheModuleCacheIsReadOnlyForPinnedVersions(test *testing.T) {
	test.Parallel()
	root, listing := committedTree(test, map[string]string{
		"go.mod": "module example.com/keyed\n\ngo 1.27\n",
		"go.sum": "golang.org/x/tools v0.50.0 h1:a=\ngolang.org/x/tools v0.50.0/go.mod h1:b=\n" +
			"github.com/BurntSushi/toml v1.4.1 h1:c=\nexample.com/modonly v1.0.0/go.mod h1:d=\n",
		"unjudged/go.sum":      "example.com/elsewhere v2.0.0 h1:e=\n",
		"internal/reader/a.go": "package reader\n",
	})
	reader := keyedReader
	reader.Judges = []string{"**/*.go", "go.sum", "go.mod"}
	pins, pinsError := judgedModulePins(root, listing, reader)
	if pinsError != nil {
		test.Fatal(pinsError)
	}
	for relative, vouched := range map[string]bool{
		".": true,
		"golang.org/x/tools@v0.50.0/go/packages/a.go":      true,
		"github.com/!burnt!sushi/toml@v1.4.1/decode.go":    true,
		"cache/download/golang.org/x/tools/@v/v0.50.0.zip": true,
		"cache/download/example.com/modonly/@v/v1.0.0.mod": true,
		"example.com/modonly@v1.0.0/modonly.go":            false,
		"cache/download/example.com/modonly/@v/v1.0.0.zip": false,
		"example.com/elsewhere@v2.0.0/elsewhere.go":        false,
		"golang.org/x/tools@v0.51.0/go/packages/a.go":      false,
		"cache/download/golang.org/x/tools/@v/list":        false,
		"golang.org/x":   false,
		"cache/vcs/0123": false,
		"github.com/BurntSushi/toml@v1.4.1/decode.go": false,
	} {
		if got := pins.vouched(relative) == ""; got != vouched {
			test.Errorf("%s vouched %t, want %t (%s)", relative, got, vouched, pins.vouched(relative))
		}
	}
}

// Outside the tree a test reads only under the roots its reader is given, by root and never by name (#a7n5308): its
// own temporary root, whatever it starts, and for a reader that starts go that go's root, its build caches, go env's
// and the tests' own (goBuildCaches, J-7xshaa7), and its pinned module versions. By name it reads only the null
// device, which holds nothing, and its own keyed binary, whose sha256 its key holds. A reader that starts nothing reads
// none of a go's, and every other path outside is refused, a file beside its binary and a folder beside the tests'
// cache among them.
func TestOutsideTheTreeOnlyTheGivenRootsAreRead(test *testing.T) {
	test.Parallel()
	base := resolvedTemporary(test)
	child := &wholeTreeGo{root: filepath.Join(base, "go"), modules: filepath.Join(base, "modules"),
		cache: filepath.Join(base, "cache"), variables: map[string]string{
			own_go_cache.TestsGoCacheVariable: filepath.Join(base, "tests-go-cache"),
		}}
	pins := modulePins{"golang.org/x/tools": {"v0.50.0": true}}
	binary := filepath.Join(base, "binaries", "0123.test")
	temporary := binary + wholeTreeTemporaryName
	startsGo := wholeTreeOutside{temporary: temporary, binary: binary, child: child, pins: pins}
	startsNothing := wholeTreeOutside{temporary: temporary, binary: binary}
	for _, read := range []struct {
		path               string
		goReads, otherRead bool
	}{
		{filepath.Join(temporary, "fixture", "a.go"), true, true},
		{os.DevNull, true, true},
		{binary, true, true},
		{filepath.Join(base, "binaries", "4567.test"), false, false},
		{binary + ".sum", false, false},
		{filepath.Join(child.root, "src", "fmt", "print.go"), true, false},
		{filepath.Join(child.cache, "00", "0011-d"), true, false},
		{filepath.Join(base, "tests-go-cache", "c6", "c6aa-d"), true, false},
		{filepath.Join(base, "tests-go-cache-beside", "c6", "c6aa-d"), false, false},
		{filepath.Join(child.modules, "golang.org", "x", "tools@v0.50.0", "a.go"), true, false},
		{filepath.Join(child.modules, "golang.org", "x", "tools@v0.49.0", "a.go"), false, false},
		{filepath.Join(base, "elsewhere", "secret"), false, false},
		{"/etc/hosts", false, false},
		{temporary + "x/a", false, false},
	} {
		if got := startsGo.vouched(read.path, false) == ""; got != read.goReads {
			test.Errorf("a reader that starts go reading %s: vouched %t, want %t", read.path, got, read.goReads)
		}
		if got := startsNothing.vouched(read.path, false) == ""; got != read.otherRead {
			test.Errorf("a reader that starts nothing reading %s: vouched %t, want %t", read.path, got,
				read.otherRead)
		}
	}
}

// filepath.EvalSymlinks stats each directory on the way down to a path it resolves, so a test that resolves its
// temporary root or its go's root stats each of their parents (#a7n5308). A stat of a directory strictly on the way
// from the file system's root to the temporary root, or for a reader that starts go to its go's root, is vouched; an
// open of one is refused, since it lists the directory, and so is a stat beside the way, or on the way to a root the
// reader isn't given.
func TestAStatOnTheWayToARootIsVouchedAndNothingBesideIt(test *testing.T) {
	test.Parallel()
	base := resolvedTemporary(test)
	temporary := filepath.Join(base, "binaries", "0123.test.tmp")
	child := &wholeTreeGo{root: filepath.Join(base, "toolchains", "go1", "libexec"),
		modules: filepath.Join(base, "caches", "modules"), cache: filepath.Join(base, "caches", "build")}
	startsGo := wholeTreeOutside{temporary: temporary, child: child}
	startsNothing := wholeTreeOutside{temporary: temporary}
	for _, read := range []struct {
		path               string
		stat               bool
		goReads, otherRead bool
	}{
		{"/", true, true, true},
		{base, true, true, true},
		{filepath.Join(base, "binaries"), true, true, true},
		{filepath.Join(base, "toolchains"), true, true, false},
		{filepath.Join(base, "toolchains", "go1"), true, true, false},
		{"/", false, false, false},
		{base, false, false, false},
		{filepath.Join(base, "binaries"), false, false, false},
		{filepath.Join(base, "toolchains", "go1"), false, false, false},
		{filepath.Join(base, "beside"), true, false, false},
		{filepath.Join(base, "binaries", "4567.test.tmp"), true, false, false},
		{filepath.Join(base, "toolchains", "go2"), true, false, false},
		{filepath.Join(base, "toolchains", "go1", "libexec2"), true, false, false},
		{filepath.Join(base, "caches"), true, false, false},
	} {
		if got := startsGo.vouched(read.path, read.stat) == ""; got != read.goReads {
			test.Errorf("a reader that starts go, a stat %t of %s: vouched %t, want %t", read.stat, read.path, got,
				read.goReads)
		}
		if got := startsNothing.vouched(read.path, read.stat) == ""; got != read.otherRead {
			test.Errorf("a reader that starts nothing, a stat %t of %s: vouched %t, want %t", read.stat, read.path,
				got, read.otherRead)
		}
	}
}

// A reader that starts go is keyed by that go (#a7n5308): its root's digest, its settings and its variables each move
// the key, and its root's path doesn't,
// while a reader that starts nothing is keyed without it, and one that starts go with no go said gets no key.
func TestAReaderThatStartsGoIsKeyedByItsGo(test *testing.T) {
	test.Parallel()
	root, listing := committedTree(test, keyedTree)
	startsGo := keyedReader
	startsGo.StartsGo = "a fixture that lists its packages"
	child := &wholeTreeGo{
		root:          "/go",
		modules:       "/modules",
		cache:         "/cache",
		toolchain:     "t1",
		settingValues: map[string]string{"GOEXPERIMENT": "s1"},
		variables:     map[string]string{"GOFLAGS": "-trimpath"},
	}
	key := func(reader whole_tree_readers.Reader, with *wholeTreeGo) string {
		test.Helper()
		key, _, keyError := wholeTreeKey(root, listing, reader, func(string) string { return "v" }, "b", "r", with, nil,
			nil, nil, func(string) bool { return false }, "26B131")
		if keyError != nil {
			test.Fatal(keyError)
		}
		return key
	}
	base := key(startsGo, child)
	// What go is, never where it lies (#zbaxvhs): the same toolchain, settings and variables at another root.
	if key(startsGo, &wholeTreeGo{root: "/another", toolchain: "t1", settingValues: child.settingValues,
		variables: child.variables}) != base {
		test.Error("the same go at another root moved the key of a reader that starts go")
	}
	for name, other := range map[string]*wholeTreeGo{
		"another toolchain": {root: "/go", toolchain: "t2", settingValues: map[string]string{"GOEXPERIMENT": "s1"},
			variables: child.variables},
		"another settings": {
			root:          "/go",
			toolchain:     "t1",
			settingValues: map[string]string{"GOEXPERIMENT": "s2"},
			variables:     child.variables,
		},
		"another variable": {
			root:          "/go",
			toolchain:     "t1",
			settingValues: map[string]string{"GOEXPERIMENT": "s1"},
			variables:     map[string]string{"GOFLAGS": "-race"},
		},
		"a CGO_ variable": {
			root:          "/go",
			toolchain:     "t1",
			settingValues: map[string]string{"GOEXPERIMENT": "s1"},
			variables: map[string]string{"GOFLAGS": "-trimpath",
				"CGO_ENABLED": "1"},
		},
	} {
		if key(startsGo, other) == base {
			test.Errorf("%s left the key of a reader that starts go where it was", name)
		}
	}
	if key(keyedReader, child) != key(keyedReader, &wholeTreeGo{root: "/another"}) {
		test.Error("the go moved the key of a reader that starts none")
	}
	if key, _, keyError := wholeTreeKey(root, listing, startsGo, func(string) string { return "v" }, "b", "r",
		nil, nil, nil, nil, func(string) bool { return false }, "26B131"); keyError == nil {
		test.Errorf("a reader that starts go with no go said keyed %s", key)
	}
}

// The wrapper runs a keyed binary with no inherited `GIT_` variable, so none steers a reader's git, and with exactly
// the `PATH` its reader is given, its go's bin or nothing, the `CGO_ENABLED` a reader that starts go is held at over
// the one the environment holds (#tbhxvrw), and a temporary root of its own in `TMPDIR` and `GOTMPDIR`, made fresh
// for the run and removed after, and hands back its exit (#a7n5308).
func TestTheWrapperGivesAReaderItsGoAndATemporaryRootOfItsOwn(test *testing.T) {
	test.Parallel()
	needsTools(test, "sh", "sha256sum")
	binaries, directory := resolvedTemporary(test), resolvedTemporary(test)
	keyed := keyedBinary(binaries, directory)
	report := filepath.Join(resolvedTemporary(test), "report")
	// The keyed binary stands in for a test: it says its `PATH`, its temporary root, its CGO_ENABLED, the git variables
	// it was handed, and whether that root exists, and leaves a file there, as a test's t.TempDir does.
	body := "#!/bin/sh\nprintf '%s\\n%s\\n%s\\n%s\\n' \"$PATH\" \"$TMPDIR\" \"$GOTMPDIR\" \"$CGO_ENABLED\" > '" +
		report + "'\nprintf '%s %s %s %s %s\\n' \"${GIT_DIR-unset}\" \"${GIT_INDEX_FILE-unset}\" " +
		"\"${GIT_CONFIG_COUNT-unset}\" \"${GIT_CONFIG_PARAMETERS-unset}\" \"${GITHUB_ACTIONS-unset}\" >> '" + report +
		"'\n" +
		"[ -d \"$TMPDIR\" ] && : > \"$TMPDIR/left\" || exit 9\nexit 3\n"
	writeExecutableFixture(test, keyed, body)
	sum, sumError := exec.Command("sha256sum", keyed).Output()
	if sumError != nil {
		test.Fatal(sumError)
	}
	writeFixtureFile(test, keyed+".sum", strings.Fields(string(sum))[0]+"\n")
	wrapper := filepath.Join(resolvedTemporary(test), "wrapper")
	writeExecutableFixture(test, wrapper, strings.ReplaceAll((&wholeTreeStage{}).wholeTreeWrapper(), "BINARIES",
		binaries))
	for _, row := range []struct {
		name, path, cgo string
	}{
		{"a reader that starts go", "/the/go/bin", "1"},
		{"a reader that starts nothing", "", ""},
	} {
		if row.path == "" {
			for _, name := range []string{wholeTreePathName, wholeTreeCgoName} {
				if removeError := os.Remove(keyed + name); removeError != nil &&
					!errors.Is(removeError, os.ErrNotExist) {
					test.Fatal(removeError)
				}
			}
		} else {
			writeFixtureFile(test, keyed+wholeTreePathName, row.path)
			writeFixtureFile(test, keyed+wholeTreeCgoName, row.cgo)
		}
		run := exec.Command(wrapper, filepath.Join(resolvedTemporary(test), "the.test"), "-test.v")
		run.Dir = directory
		// The environment's own CGO_ENABLED, which a reader held at another runs past, and git variables that would
		// steer a reader's git, which no reader is handed; a variable merely named like one is kept.
		run.Env = append(os.Environ(), "PWD="+directory, "TMPDIR=/somewhere/else", "CGO_ENABLED=0",
			"GIT_DIR=/elsewhere/.git", "GIT_INDEX_FILE=/elsewhere/index", "GIT_CONFIG_COUNT=1",
			"GIT_CONFIG_PARAMETERS='core.bare=true'", "GITHUB_ACTIONS=kept")
		output, runError := run.CombinedOutput()
		var exited *exec.ExitError
		if !errors.As(runError, &exited) || exited.ExitCode() != 3 {
			test.Fatalf("%s: the wrapper ended %v, want the binary's exit 3:\n%s", row.name, runError, output)
		}
		said, readError := os.ReadFile(report)
		if readError != nil {
			test.Fatal(readError)
		}
		temporary := keyed + wholeTreeTemporaryName
		cgo := row.cgo
		if cgo == "" {
			cgo = "0"
		}
		if want := row.path +
			"\n" +
			temporary +
			"\n" +
			temporary +
			"\n" +
			cgo +
			"\nunset unset unset unset kept\n"; string(
			said) != want {
			test.Errorf("%s ran with PATH, TMPDIR, GOTMPDIR, CGO_ENABLED and git variables\n%s\nwant\n%s", row.name,
				said, want)
		}
		if _, statError := os.Stat(temporary); !errors.Is(statError, os.ErrNotExist) {
			test.Errorf("%s: its temporary root %s was left after the run (%v)", row.name, temporary, statError)
		}
	}
}

// goRootReportVariable makes this test binary a reader's: it writes the `GOROOT` it was handed and the root it finds to
// the file named.
const goRootReportVariable = "COHERE_DEV_GO_ROOT_REPORT"

// No reader is handed its job's `GOROOT`, and each finds go's root by the go on its `PATH` (#dfrzt8p): in a job with
// none and in one with a wrong one, its plain run, whose `PATH` is the go's bin, and its -race run, whose `PATH` is the
// witness that holds go out of the tree, both see no `GOROOT` and find the root of the go that built the binary,
// standing in the tree as every reader does. One that declares `GOROOT` is keyed as having none, though the build of
// the readers had one.
func TestAReaderFindsGosRootWhateverItsJobsGoRoot(test *testing.T) {
	test.Parallel()
	if report := os.Getenv(goRootReportVariable); report != "" {
		// As in a reader's binary, which is built with -trimpath and so holds no root but the one `GOROOT` names.
		build.Default.GOROOT = os.Getenv("GOROOT")
		root, findError := go_root.Find()
		writeFixtureFile(test, report, fmt.Sprintf("GOROOT %q\n%s\n%v", os.Getenv("GOROOT"), root, findError))
		return
	}
	needsTools(test, "sh", "sha256sum")
	executable, executableError := os.Executable()
	if executableError != nil {
		test.Fatal(executableError)
	}
	goRoot := go_root.GoRoot(test)
	jobs := slices.DeleteFunc(os.Environ(), func(variable string) bool {
		return strings.HasPrefix(variable, "GOROOT=")
	})
	ownName := test.Name()
	stage := &wholeTreeStage{goTool: &wholeTreeGo{root: goRoot, variables: map[string]string{"GOROOT": goRoot}}}
	declaring := whole_tree_readers.Reader{Directory: "consumer", Environment: []string{"GOROOT"},
		StartsGo: "a fixture that lists its packages"}
	if keyed := stage.wholeTreeValue(declaring, "GOROOT", false); keyed != "" {
		test.Errorf("a reader that declares GOROOT is keyed as handed %q, and its wrapper hands it none", keyed)
	}
	for _, job := range []struct {
		name string
		had  []string
	}{{name: "no GOROOT"}, {name: "a wrong GOROOT", had: []string{"GOROOT=/another/go"}}} {
		for _, race := range []bool{false, true} {
			test.Run(job.name+raceSaid(race), func(test *testing.T) {
				test.Parallel()
				binaries, tree := resolvedTemporary(test), resolvedTemporary(test)
				directory := filepath.Join(tree, "consumer")
				if makeError := os.Mkdir(directory, 0o755); makeError != nil {
					test.Fatal(makeError)
				}
				keyed, wrapping := keyedBinary(binaries, directory), stage.wholeTreeWrapper()
				path := filepath.Join(goRoot, "bin")
				if race {
					keyed, wrapping = keyedRaceBinary(binaries, directory), stage.wholeTreeRaceWrapper()
					path = keyed + wholeTreeGoOutsideName
					writeExecutableFixture(test, filepath.Join(path, "go"), wholeTreeGoOutside(tree, goRoot))
				}
				reader := "#!/bin/sh\nexec " + shellQuoted(executable) + " '-test.run=^" + ownName + "$'\n"
				writeExecutableFixture(test, keyed, reader)
				writeFixtureFile(test, keyed+".sum", textDigest(reader)+"\n")
				writeFixtureFile(test, keyed+wholeTreePathName, path)
				wrapper := filepath.Join(resolvedTemporary(test), "wrapper")
				writeExecutableFixture(test, wrapper, strings.ReplaceAll(wrapping, "BINARIES", binaries))
				report := filepath.Join(resolvedTemporary(test), "report")
				command := exec.Command(wrapper, filepath.Join(resolvedTemporary(test), "the.test"))
				command.Dir = directory
				command.Env = slices.Concat(jobs, job.had, []string{"PWD=" + directory,
					goRootReportVariable + "=" + report})
				if output, runError := command.CombinedOutput(); runError != nil {
					test.Fatalf("the wrapper ended %v:\n%s", runError, output)
				}
				said := strings.SplitN(string(readMaybeMissing(test, report)), "\n", 3)
				if len(said) != 3 || said[0] != `GOROOT ""` || resolvedPath(said[1]) != resolvedPath(goRoot) ||
					said[2] != "<nil>" {
					test.Errorf("the reader saw and found %q, want no GOROOT and the root %s", said, goRoot)
				}
			})
		}
	}
}

// needsTools fails the test unless each tool is on `PATH`, since the wrapper is a script and runs them.
func needsTools(test *testing.T, tools ...string) {
	test.Helper()
	for _, tool := range tools {
		if _, lookError := exec.LookPath(tool); lookError != nil {
			test.Fatalf("the wrapper runs %s, which isn't on PATH: %v", tool, lookError)
		}
	}
}

// A reader that starts go runs apart only with the go the build said (#a7n5308): with one, it is keyed by it, its
// variables are read from what the build saw, and its wrapper's `PATH` file names that go's bin; with none it stays in
// the module's go test. Proven, it may read under its go and its pinned modules, and nowhere else outside.
func TestAReaderThatStartsGoRunsApartWithItsGo(test *testing.T) {
	test.Parallel()
	fixture := newWholeTreeJobFixture(test)
	fixture.readers[0].StartsGo = "a fixture that lists its packages"
	fixture.readers[0].Environment = []string{"PWD", "PATH", "TMPDIR", "GOFLAGS"}
	child := &wholeTreeGo{root: filepath.Join(fixture.root, "..", "go"), modules: "/modules", cache: "/cache",
		toolchain: "t", settingValues: map[string]string{}, variables: map[string]string{"GOFLAGS": "-trimpath"}}
	withGo := func(job *integrateJobRun) func([]string, []string) (wholeTreeBuilt, error) {
		return func(importPaths []string, raceImportPaths []string) (wholeTreeBuilt, error) {
			job.readers.goTool = child
			return fixture.build(importPaths, raceImportPaths)
		}
	}
	job := fixture.job(test)
	if makeError := os.MkdirAll(job.readers.wholeTreeBinaries(), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	kept, due, _, wholeTreeError := job.readers.plan(fixture.readers, fixture.packages(), nil, withGo(job))
	if wholeTreeError != nil || len(due) != 1 || slices.Contains(kept, fixture.corpus) {
		test.Fatalf("with its go, the reader was kept %v, due %v (%v)", kept, due, wholeTreeError)
	}
	if !slices.Contains(due[0].inputs, "environment GOFLAGS=-trimpath") || !slices.Contains(due[0].inputs,
		"environment PATH="+keyedGoBin) || !slices.Contains(due[0].inputs, "go toolchain t") {
		test.Errorf("the reader's key read %q", due[0].inputs)
	}
	pathFile, readError := os.ReadFile(
		keyedBinary(job.readers.wholeTreeBinaries(), job.readers.readerDirectory(fixture.readers[0])) +
			wholeTreePathName,
	)
	if readError != nil || string(pathFile) != filepath.Join(child.root, "bin") {
		test.Errorf("its wrapper's PATH file reads %q (%v), want %s", pathFile, readError,
			filepath.Join(child.root, "bin"))
	}
	walked := fixture.walked()
	walked[fixture.corpus] = append(walked[fixture.corpus], "open "+filepath.Join(child.root, "src", "fmt",
		"print.go"), "getenv PATH", "getenv GOFLAGS")
	if proveError := job.proveWholeTree(fixture.readers, due,
		wholeTreeRunsRead{reads: walked, ends: passedEnds(due)}); proveError != nil {
		test.Errorf("reads under its go were refused: %v", proveError)
	}
	// Each refusal with the go set, so the job's own root checks are what refuse it.
	for name, read := range map[string]string{
		"outside its go and its temporary root": "open /etc/hosts",
		"a module no go.sum it judges pins": "open " + filepath.Join(child.modules, "example.com", "unpinned@v1.0.0",
			"a.go"),
	} {
		elsewhere := fixture.walked()
		elsewhere[fixture.corpus] = append(elsewhere[fixture.corpus], read)
		refusing := fixture.job(test)
		refusing.readers.goTool = child
		if proveError := refusing.proveWholeTree(fixture.readers, due,
			wholeTreeRunsRead{reads: elsewhere, ends: passedEnds(due)}); proveError == nil {
			test.Errorf("a read %s was proven", name)
		}
	}
	noGo := fixture.job(test)
	kept, due, _, noGoError := noGo.readers.plan(fixture.readers, fixture.packages(), nil, fixture.build)
	if noGoError != nil ||
		len(due) != 0 || !slices.Contains(kept, fixture.corpus) {
		test.Errorf("with no go said, the reader was kept %v, due %v (%v), want it in the module's go test", kept, due,
			noGoError)
	}
}

// The build's own lines find its go and say it so that readWholeTreeGo reads it back whole (#a7n5308): run under sh
// against a stand-in go whose root's bin holds that very go, each part and each variable, a declared one and one
// holding a space, comes back as the environment held it, its root the one that go said. A go its root's bin doesn't
// hold, one found first on `PATH` beside another root's, refuses the build, so the bin a reader's `PATH` names alone
// holds the go that built it.
func TestTheBuildSaysItsGoAsTheJobReadsIt(test *testing.T) {
	test.Parallel()
	needsTools(test, "sh", "base64", "grep", "cut", "printenv", "tr", "sha256sum")
	root := resolvedTemporary(test)
	stand := "#!/bin/sh\n[ \"$1\" = env ] || exit 2\ncase \"$2\" in\n" +
		"GOROOT) echo '" + root + "' ;; GOMODCACHE) echo /the/modules ;; GOCACHE) echo /the/cache ;;\n" +
		"CGO_ENABLED) echo 0 ;;\n" +
		"-json) printf '{\\n\\t\"GOOS\": \"darwin\",\\n\\t\"GOFLAGS\": \"-trimpath -p=4\"\\n}\\n' ;;\n" +
		"*) exit 2 ;;\nesac\n"
	writeExecutableFixture(test, filepath.Join(root, "bin", "go"), stand)
	run := func(pathFirst string) ([]byte, error) {
		block := exec.Command("sh", "-c", "set -eu\nrefuse() { echo \"refused: $*\"; exit 1; }\n"+wholeTreeGoFound+
			"\n"+wholeTreeGoBlock)
		block.Env = append(slices.DeleteFunc(os.Environ(), func(variable string) bool {
			return strings.HasPrefix(variable, "GO") || strings.HasPrefix(variable, "CGO_")
		}), "PATH="+pathFirst+string(os.PathListSeparator)+os.Getenv("PATH"), "GOFLAGS=-trimpath -p=4",
			"CGO_ENABLED=0", "WHOLE_TREE_DECLARED=a value with spaces",
			"wholeTreeVariables=WHOLE_TREE_DECLARED WHOLE_TREE_UNSET")
		return block.CombinedOutput()
	}
	output, runError := run(filepath.Join(root, "bin"))
	if runError != nil {
		test.Fatalf("the block failed: %v\n%s", runError, output)
	}
	child, readError := readWholeTreeGo(output)
	if readError != nil {
		test.Fatalf("its lines don't read: %v\n%s", readError, output)
	}
	if child.root != root || child.modules != "/the/modules" || child.cache != "/the/cache" ||
		!maps.Equal(child.settingValues, map[string]string{"GOOS": "darwin", "GOFLAGS": "-trimpath -p=4"}) ||
		child.variables["GOFLAGS"] != "-trimpath -p=4" ||
		child.variables["CGO_ENABLED"] != "0" || child.variables["WHOLE_TREE_DECLARED"] != "a value with spaces" ||
		child.variables["WHOLE_TREE_UNSET"] != "" {
		test.Errorf("the block's go read as %+v from:\n%s", child, output)
	}
	// Another go found first, whose root's bin holds a different one.
	other := resolvedTemporary(test)
	writeExecutableFixture(test, filepath.Join(other, "go"), stand+"# another go\n")
	if output, runError := run(other); runError == nil || !strings.Contains(string(output), "isn't its root's own") {
		test.Errorf("a go its root's bin doesn't hold built the readers (%v):\n%s", runError, output)
	}
}

// A reader that starts go is keyed on what its go child reads in the tree, by construction (#a7n5308): every file
// go/build matches to a package, each module file, vendor/modules.txt, and every file below a package whose files or
// test files embed, whatever its own patterns say; a document outside those moves nothing. A reader that starts none is
// keyed by its patterns alone.
func TestAReaderThatStartsGoIsKeyedOnWhatItsGoReads(test *testing.T) {
	test.Parallel()
	files := map[string]string{
		"go.mod":                          "module example.com/keyed\n\ngo 1.27\n",
		"go.sum":                          "",
		"go.work":                         "go 1.27\n\nuse .\n",
		"top.go":                          "package top\n",
		"native/native.c":                 "int x;\n",
		"native/native.go":                "package native\n",
		"native/blob.syso":                "syso\n",
		"vendor/modules.txt":              "# vendored\n",
		"embedding/embedding.go":          "package embedding\n\nimport _ \"embed\"\n\n//go:embed data\nvar data string\n",
		"embedding/data":                  "data\n",
		"testembedding/t.go":              "package testembedding\n",
		"testembedding/t_test.go":         "package testembedding\n\n//go:embed testdata/case.txt\nvar c string\n",
		"testembedding/testdata/case.txt": "case\n",
		"internal/reader/reader_test.go":  "package reader\n",
		"documentation/guide.md":          "# guide\n",
		"native/README.md":                "# native\n",
	}
	reader := whole_tree_readers.Reader{
		Directory:   "internal/reader",
		Keyed:       true,
		Judges:      []string{"internal/reader/*.go"},
		Environment: []string{"PWD"},
		StartsGo:    "a fixture that lists its packages",
		Reason:      "a fixture",
	}
	child := &wholeTreeGo{
		root:          "/go",
		toolchain:     "t",
		settingValues: map[string]string{},
		variables:     map[string]string{},
	}
	key := func(files map[string]string, reader whole_tree_readers.Reader) string {
		test.Helper()
		root, listing := committedTree(test, files)
		graph, graphError := readImportGraph(listing, root)
		if graphError != nil {
			test.Fatal(graphError)
		}
		key, _, keyError := wholeTreeKey(root, listing, reader, func(string) string { return "v" }, "b", "r", child,
			nil, nil, nil, goChildReads(graph), "26B131")
		if keyError != nil {
			test.Fatal(keyError)
		}
		return key
	}
	base := key(files, reader)
	startsNothing := reader
	startsNothing.StartsGo = ""
	nothingBase := key(files, startsNothing)
	for name, moves := range map[string]bool{
		"native/native.c": true, "native/blob.syso": true, "go.sum": true, "go.work": true,
		"vendor/modules.txt": true, "embedding/data": true, "testembedding/testdata/case.txt": true, "top.go": true,
		"documentation/guide.md": false, "native/README.md": false,
	} {
		edited := map[string]string{}
		for path, contents := range files {
			edited[path] = contents
		}
		// A comment each kind of file reads as one, so the tree still lists.
		edited[name] += "// edited\n"
		if moved := key(edited, reader) != base; moved != moves {
			test.Errorf("an edit to %s moved the key of a reader that starts go: %t, want %t", name, moved, moves)
		}
		if name == "native/native.c" && key(edited, startsNothing) != nothingBase {
			test.Error("an edit to a C file moved the key of a reader that starts no go and judges none")
		}
	}
}

// A reader that starts go is keyed on every gitlink's commit, since its go child reads a submodule's go.mod and
// sources through go.work, which no test log shows (#a7n5308): a submodule pinned at another commit moves its key,
// whatever its patterns judge, while a reader that starts none and judges no gitlink keys only that the gitlink is
// there.
func TestAReaderThatStartsGoIsKeyedOnEveryGitlink(test *testing.T) {
	test.Parallel()
	startsGo := keyedReader
	startsGo.StartsGo = "a fixture that lists its packages"
	child := &wholeTreeGo{
		root:          "/go",
		toolchain:     "t",
		settingValues: map[string]string{},
		variables:     map[string]string{},
	}
	key := func(reader whole_tree_readers.Reader, commit string) string {
		test.Helper()
		root, listing := committedTreeWith(test, keyedTree, nil, map[string]string{"vendor/library": commit}, nil)
		key, _, keyError := wholeTreeKey(root, listing, reader, func(string) string { return "v" }, "b", "r", child,
			nil, nil, nil, func(string) bool { return false }, "26B131")
		if keyError != nil {
			test.Fatal(keyError)
		}
		return key
	}
	pinned, moved := strings.Repeat("5", 40), strings.Repeat("6", 40)
	if key(startsGo, pinned) == key(startsGo, moved) {
		test.Error("a submodule pinned at another commit left the key of a reader that starts go where it was")
	}
	if key(keyedReader, pinned) != key(keyedReader, moved) {
		test.Error("a submodule pinned at another commit moved the key of a reader that starts none and judges none")
	}
}

// A submodule whose gitlink a reader judges is judged whole, so its go.sum files pin module versions as the tree's
// own do (#a7n5308), read at the commit its gitlink pins; one the reader doesn't judge pins nothing.
func TestAJudgedSubmodulesGoSumPinsItsModules(test *testing.T) {
	test.Parallel()
	repository, git := gitlinkRepository(test)
	library := test.TempDir()
	git(library, "init", "-q", "-b", "main")
	writeFixtureFile(test, filepath.Join(library, "tsc", "go.sum"), "github.com/zeebo/xxh3 v1.1.0 h1:a=\n")
	writeFixtureFile(test, filepath.Join(library, "go.work.sum"), "example.com/worked v1.0.0/go.mod h1:b=\n")
	git(library, "add", "-A")
	git(library, "commit", "-q", "-m", "the library")
	git(repository, "-c", "protocol.file.allow=always", "submodule", "add", "-q", library, "library")
	git(repository, "commit", "-q", "-m", "pin library")
	// After the pin, so the pinned commit's go.sum is what's read, not the one on disk.
	writeFixtureFile(test, filepath.Join(repository, "library", "tsc", "go.sum"),
		"example.com/unpinned v9.0.0 h1:c=\n")
	listing, listError := readTreeListing(repository, "HEAD")
	if listError != nil {
		test.Fatal(listError)
	}
	judging := keyedReader
	judging.Judges = []string{"**/*.go", "library"}
	pins, pinsError := judgedModulePins(repository, listing, judging)
	if pinsError != nil {
		test.Fatal(pinsError)
	}
	if !pins["github.com/zeebo/xxh3"]["v1.1.0"] || pins["example.com/worked"] == nil ||
		pins["example.com/unpinned"] != nil {
		test.Errorf("the judged submodule pinned %v", pins)
	}
	unjudged, unjudgedError := judgedModulePins(repository, listing, keyedReader)
	if unjudgedError != nil || len(unjudged) != 0 {
		test.Errorf("a submodule the reader doesn't judge pinned %v (%v)", unjudged, unjudgedError)
	}
}

// A path below a symlinked directory reads below the link's target, whether or not it still exists, so a temporary
// root the wrapper removed reads where it was (resolvedPath).
func TestARemovedPathReadsBelowItsLinksTarget(test *testing.T) {
	test.Parallel()
	target := resolvedTemporary(test)
	link := filepath.Join(resolvedTemporary(test), "link")
	if linkError := os.Symlink(target, link); linkError != nil {
		test.Fatal(linkError)
	}
	for name, want := range map[string]string{
		filepath.Join(link, "gone", "deeper"): filepath.Join(target, "gone", "deeper"),
		link:                                  target,
		"/nowhere/at/all":                     "/nowhere/at/all",
	} {
		if got := resolvedPath(name); got != want {
			test.Errorf("%s resolved to %s, want %s", name, got, want)
		}
	}
}
