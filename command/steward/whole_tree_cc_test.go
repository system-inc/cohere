//go:build unix

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
)

// The build's go says the `CGO_ENABLED` it answers under the build's whole `PATH`, and that answer is the variable a
// reader's go child is held at, whether or not the environment set it (#tbhxvrw): a go that answers 1 with no
// variable set reads as 1. A build that says none, or neither 0 nor 1, names no go.
func TestCgoIsHeldAtWhatGoAnswered(test *testing.T) {
	test.Parallel()
	said := goSaid("/go", `{}`, nil)
	answered := strings.Replace(said, boxWholeTreeGoMarker+"cgo 0\n", boxWholeTreeGoMarker+"cgo 1\n", 1)
	child, readError := readWholeTreeGo([]byte(answered))
	if readError != nil {
		test.Fatal(readError)
	}
	if child.variables["CGO_ENABLED"] != "1" {
		test.Errorf("a go that answered CGO_ENABLED 1 read as %q", child.variables["CGO_ENABLED"])
	}
	for name, lines := range map[string]string{
		"no answer":       strings.Replace(said, boxWholeTreeGoMarker+"cgo 0\n", "", 1),
		"another answer":  strings.Replace(said, boxWholeTreeGoMarker+"cgo 0\n", boxWholeTreeGoMarker+"cgo yes\n", 1),
		"an empty answer": strings.Replace(said, boxWholeTreeGoMarker+"cgo 0\n", boxWholeTreeGoMarker+"cgo \n", 1),
	} {
		if child, readError := readWholeTreeGo([]byte(lines)); readError == nil {
			test.Errorf("%s read as %+v", name, child)
		}
	}
}

// standInCc is a stand-in cc's real file, which says the SDK and developer directory it runs with, with python3 beside
// it as the Command Line Tools' bin holds it, and the cc the build would say of it on darwin, named name.
func standInCc(test *testing.T, name string) (string, *wholeTreeCc) {
	test.Helper()
	tools := filepath.Join(resolvedTemporary(test), "tools")
	writeExecutableFixture(test, filepath.Join(tools, "clang"),
		"#!/bin/sh\necho \"compiled against ${SDKROOT:-} in ${DEVELOPER_DIR:-}\"\n")
	writeExecutableFixture(test, filepath.Join(tools, "python3"), "#!/bin/sh\necho interpreted\n")
	cc, readError := readWholeTreeCc([]byte(darwinCcSaid(name, filepath.Join(tools, "clang"), "/the/sdk", "26.1")),
		"/usr/bin")
	if readError != nil {
		test.Fatal(readError)
	}
	return filepath.Join(tools, "clang"), cc
}

// darwinCcSaid is what a darwin build says of a cc named name at path, against the SDK at sdkPath of sdkVersion and
// build 25A1, in the developer directory /the/developer, its linker, dsymutil and strip the cc's own file, which a
// fixture needs only to read.
func darwinCcSaid(name string, path string, sdkPath string, sdkVersion string) string {
	return boxWholeTreeCcMarker + "name " + name + "\n" + boxWholeTreeCcMarker + "path " + path + "\n" +
		boxWholeTreeCcMarker + "system darwin\n" + boxWholeTreeCcMarker + "developer /the/developer\n" +
		boxWholeTreeCcMarker + "sdk-path " + sdkPath + "\n" + boxWholeTreeCcMarker + "sdk-version " + sdkVersion +
		"\n" + boxWholeTreeCcMarker + "sdk-build 25A1\n" + boxWholeTreeCcMarker + "linker " + path + "\n" +
		boxWholeTreeCcMarker + "dsymutil " + path + "\n" + boxWholeTreeCcMarker + "strip " + path + "\n"
}

// fileDigest is the sha256 of the file at path, in hex.
func fileDigest(test *testing.T, path string) string {
	test.Helper()
	contents, readError := os.ReadFile(path)
	if readError != nil {
		test.Fatal(readError)
	}
	digest := sha256.Sum256(contents)
	return hex.EncodeToString(digest[:])
}

// The build's own lines say the cc its go runs so that readWholeTreeCc reads it back (#tbhxvrw): run under sh with a
// stand-in go whose CC the `PATH` finds as a link to one stand-in cc, and a stand-in xcrun that finds another. On
// darwin it is the real cc xcrun names, never what the `PATH` finds, which is /usr/bin's stand-in there, with that
// file's digest, the developer directory and the SDK's path, version and build as xcode-select and xcrun answered,
// which its script holds cc to, and the digests of the linker, dsymutil and strip xcrun finds. Elsewhere it names no cc
// (#zbaxvhs). A CC holding flags, one not found, a darwin build saying no SDK, one naming a stand-in, or a path holding
// a quote names no cc.
func TestTheBuildSaysItsCcAsTheJobReadsIt(test *testing.T) {
	test.Parallel()
	shell, lookError := exec.LookPath("sh")
	if lookError != nil {
		test.Fatalf("the build's block runs under sh, which isn't on PATH: %v", lookError)
	}
	pathCompiler := filepath.Join(resolvedTemporary(test), "libexec", "clang")
	writeExecutableFixture(test, pathCompiler, "#!/bin/sh\necho compiled by what the PATH finds\n")
	xcrunCompiler := filepath.Join(resolvedTemporary(test), "developer", "clang")
	writeExecutableFixture(test, xcrunCompiler, "#!/bin/sh\necho compiled by what xcrun finds\n")
	linker := filepath.Join(filepath.Dir(xcrunCompiler), "ld")
	writeExecutableFixture(test, linker, "#!/bin/sh\necho linked\n")
	dsymutil := filepath.Join(filepath.Dir(xcrunCompiler), "dsymutil")
	writeExecutableFixture(test, dsymutil, "#!/bin/sh\necho debugged\n")
	strip := filepath.Join(filepath.Dir(xcrunCompiler), "strip")
	writeExecutableFixture(test, strip, "#!/bin/sh\necho stripped\n")
	tools := resolvedTemporary(test)
	if linkError := os.Symlink(pathCompiler, filepath.Join(tools, "standin-cc")); linkError != nil {
		test.Fatal(linkError)
	}
	writeExecutableFixture(test, filepath.Join(tools, "go"), "#!/bin/sh\n[ \"$1\" = env ] || exit 2\n"+
		"case \"$2\" in\nCC) echo standin-cc ;; GOHOSTOS) echo \"$STANDIN_SYSTEM\" ;; *) exit 2 ;;\nesac\n")
	writeExecutableFixture(test, filepath.Join(tools, "xcode-select"), "#!/bin/sh\necho /the/developer\n")
	writeExecutableFixture(test, filepath.Join(tools, "xcrun"), "#!/bin/sh\ncase \"$1 ${2:-}\" in\n"+
		"'--find standin-cc') echo '"+xcrunCompiler+"' ;;\n'--show-sdk-path ') echo /the/sdk ;;\n"+
		"'--show-sdk-version ') echo 26.1 ;;\n'--show-sdk-build-version ') echo 25A1 ;;\n"+
		"'--find ld') echo '"+linker+"' ;;\n'--find dsymutil') echo '"+dsymutil+"' ;;\n"+
		"'--find strip') echo '"+strip+"' ;;\n*) exit 2 ;;\nesac\n")
	run := func(system string) []byte {
		test.Helper()
		block := exec.Command(shell, "-c", "set -eu\nwholeTreeGo="+filepath.Join(tools, "go")+"\n"+wholeTreeCcBlock)
		block.Env = []string{"PATH=" + tools, "STANDIN_SYSTEM=" + system}
		output, runError := block.CombinedOutput()
		if runError != nil {
			test.Fatalf("the block failed: %v\n%s", runError, output)
		}
		return output
	}
	for system, want := range map[string]wholeTreeCc{
		"darwin": {name: "standin-cc", path: xcrunCompiler, digest: fileDigest(test, xcrunCompiler),
			developer: "/the/developer", sdkPath: "/the/sdk", sdkVersion: "26.1", sdkBuild: "25A1",
			linker: fileDigest(test, linker), dsymutil: fileDigest(test, dsymutil), strip: fileDigest(test, strip),
			script: "#!/bin/sh\n" +
				"DEVELOPER_DIR='/the/developer' SDKROOT='/the/sdk' exec '" + xcrunCompiler + "' \"$@\"\n",
			keyedScript: "#!/bin/sh\nDEVELOPER_DIR='" + keyedDeveloperDirectory + "' SDKROOT='" + keyedSdk +
				"' exec '" + keyedCcTool + "' \"$@\"\n"},
	} {
		output := run(system)
		cc, readError := readWholeTreeCc(output, "/usr/bin")
		if readError != nil {
			test.Fatalf("on %s its lines don't read: %v\n%s", system, readError, output)
		}
		if *cc != want {
			test.Errorf("on %s the block's cc read as %+v, want %+v, from:\n%s", system, *cc, want, output)
		}
	}
	// Off darwin no cc is read, so no reader that runs one is keyed (#zbaxvhs): the driver's bytes alone leave libc's
	// headers, cc1 and binutils unkeyed.
	if cc, readError := readWholeTreeCc(run("linux"), "/usr/bin"); readError == nil {
		test.Errorf("a cc on linux read as %+v, want none until what it reads beside it has an identity", cc)
	}
	quoted := filepath.Join(resolvedTemporary(test), "it's", "clang")
	writeExecutableFixture(test, quoted, "#!/bin/sh\n")
	standIns := filepath.Dir(pathCompiler)
	for name, said := range map[string]string{
		"a CC holding flags": darwinCcSaid("clang -m64", xcrunCompiler, "/the/sdk", "26.1"),
		"a CC not found": strings.Replace(
			darwinCcSaid("clang", xcrunCompiler, "/s", "26.1"),
			"path "+xcrunCompiler,
			"path ",
			1,
		),
		"no SDK version": darwinCcSaid("clang", xcrunCompiler, "/the/sdk", ""),
		"no SDK build": strings.Replace(darwinCcSaid("clang", xcrunCompiler, "/the/sdk", "26.1"), "sdk-build 25A1",
			"sdk-build ", 1),
		"no linker": strings.Replace(darwinCcSaid("clang", xcrunCompiler, "/the/sdk", "26.1"),
			"linker "+xcrunCompiler, "linker ", 1),
		"no SDK path": darwinCcSaid("clang", xcrunCompiler, "", "26.1"),
		"no system": strings.Replace(
			darwinCcSaid("clang", xcrunCompiler, "/s", "26.1"),
			"system darwin",
			"system ",
			1,
		),
		"a path holding a quote": darwinCcSaid("clang", quoted, "/the/sdk", "26.1"),
		"an SDK holding a quote": darwinCcSaid("clang", xcrunCompiler, "/it's", "26.1"),
		"a stand-in on darwin":   darwinCcSaid("clang", pathCompiler, "/the/sdk", "26.1"),
	} {
		if cc, readError := readWholeTreeCc([]byte(said), standIns); readError == nil {
			test.Errorf("%s read as %+v", name, cc)
		}
	}
}

// A reader whose go child runs cc is keyed by that cc (#tbhxvrw): its name, the digest of its bytes, its script with
// its paths as tokens, its linker's digest and the SDK's version and build each move the key, and where any of them
// lies doesn't (#zbaxvhs), while a reader that runs none is keyed without it. One that runs cc with no cc said, or that
// says it runs cc and starts no go, gets no key.
func TestAReaderThatRunsCcIsKeyedByItsCc(test *testing.T) {
	test.Parallel()
	root, listing := committedTree(test, keyedTree)
	runsCc := keyedReader
	runsCc.StartsGo, runsCc.StartsCc = "a fixture that builds its packages", "cgo fixtures that compile C"
	child := &wholeTreeGo{
		root:          "/go",
		toolchain:     "t",
		settingValues: map[string]string{},
		variables:     map[string]string{},
	}
	cc := wholeTreeCc{name: "clang", path: "/tools/clang", digest: "d1", developer: "/developer", sdkPath: "/sdk",
		sdkVersion: "26.1", sdkBuild: "25A1", linker: "l1", script: "s1", keyedScript: "k1"}
	key := func(reader whole_tree_readers.Reader, with *wholeTreeCc) (string, error) {
		test.Helper()
		key, _, keyError := wholeTreeKey(root, listing, reader, func(string) string { return "v" }, "b", "r", child,
			nil, with, nil, func(string) bool { return false }, "26B131")
		return key, keyError
	}
	base, baseError := key(runsCc, &cc)
	if baseError != nil {
		test.Fatal(baseError)
	}
	elsewhere := cc
	elsewhere.path, elsewhere.developer, elsewhere.sdkPath, elsewhere.script = "/elsewhere/clang",
		"/another/developer", "/another/sdk", "s2"
	if moved, keyError := key(runsCc, &elsewhere); keyError != nil || moved != base {
		test.Errorf("the same cc, developer directory and SDK at other paths moved the key (%v)", keyError)
	}
	for name, change := range map[string]func(*wholeTreeCc){
		"another name":         func(other *wholeTreeCc) { other.name = "gcc" },
		"another digest":       func(other *wholeTreeCc) { other.digest = "d2" },
		"another keyed script": func(other *wholeTreeCc) { other.keyedScript = "k2" },
		"another linker":       func(other *wholeTreeCc) { other.linker = "l2" },
		"another SDK version":  func(other *wholeTreeCc) { other.sdkVersion = "26.2" },
		"another SDK build":    func(other *wholeTreeCc) { other.sdkBuild = "25A2" },
	} {
		other := cc
		change(&other)
		if moved, keyError := key(runsCc, &other); keyError != nil || moved == base {
			test.Errorf("%s left the key of a reader that runs cc where it was (%v)", name, keyError)
		}
	}
	startsGo := runsCc
	startsGo.StartsCc = ""
	withCc, withError := key(startsGo, &cc)
	without, withoutError := key(startsGo, &wholeTreeCc{name: "gcc"})
	if withError != nil || withoutError != nil || withCc != without {
		test.Errorf("the cc moved the key of a reader that runs none (%v, %v)", withError, withoutError)
	}
	noGo := runsCc
	noGo.StartsGo = ""
	for name, keyed := range map[string]struct {
		reader whole_tree_readers.Reader
		cc     *wholeTreeCc
	}{
		"no cc said":        {runsCc, nil},
		"cc without its go": {noGo, &cc},
	} {
		if key, keyError := key(keyed.reader, keyed.cc); keyError == nil {
			test.Errorf("%s keyed %s", name, key)
		}
	}
}

// A reader whose go child runs cc runs apart with its go and its cc (#tbhxvrw): its wrapper's `PATH` is its go's bin
// and a directory of the job's own holding one script, named as go env CC answers, which runs the real cc held to the
// SDK and developer directory its key names, and finds nothing beside it, a python3 among them. Its go is held at the
// CGO_ENABLED its go answered, which its wrapper reads, and its key holds that and the cc. Proven, it may stat that
// script and not the real cc. With no cc said, it stays in the module's go test.
func TestAReaderThatRunsCcRunsApartWithItsCc(test *testing.T) {
	test.Parallel()
	fixture := newWholeTreeJobFixture(test)
	fixture.readers[0].StartsGo = "a fixture that builds its packages"
	fixture.readers[0].StartsCc = "cgo fixtures that compile C"
	fixture.readers[0].Environment = []string{"PWD", "PATH", "CGO_ENABLED"}
	compiler, cc := standInCc(test, "clang")
	child := &wholeTreeGo{root: filepath.Join(resolvedTemporary(test), "go"), modules: "/modules", cache: "/cache",
		toolchain: "t", settingValues: map[string]string{}, variables: map[string]string{"CGO_ENABLED": "1"}}
	job := fixture.job(test)
	if makeError := os.MkdirAll(job.readers.wholeTreeBinaries(), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	kept, due, _, wholeTreeError := job.readers.plan(fixture.readers, fixture.packages(), nil,
		func(importPaths []string, raceImportPaths []string) (wholeTreeBuilt, error) {
			job.readers.goTool, job.readers.cc = child, cc
			return fixture.build(importPaths, raceImportPaths)
		})
	if wholeTreeError != nil || len(due) != 1 || slices.Contains(kept, fixture.corpus) {
		test.Fatalf("with its cc, the reader was kept %v, due %v (%v)", kept, due, wholeTreeError)
	}
	keyed := keyedBinary(job.readers.wholeTreeBinaries(), job.readers.readerDirectory(fixture.readers[0]))
	script := filepath.Join(keyed+wholeTreeCcName, "clang")
	want := filepath.Join(child.root, "bin") + string(os.PathListSeparator) + filepath.Dir(script)
	for _, input := range []string{
		"cc digest " + cc.digest,
		"cc sdk version 26.1",
		"cc sdk build 25A1",
		"cc linker " + cc.linker,
		"cc script " + textDigest(cc.keyedScript),
		"environment PATH=" + keyedGoBin + string(os.PathListSeparator) + keyedCcScript,
		"environment CGO_ENABLED=1",
	} {
		if !slices.Contains(due[0].inputs, input) {
			test.Errorf("the reader's key read %q, want %q among it", due[0].inputs, input)
		}
	}
	for name, wantFile := range map[string]string{wholeTreePathName: want, wholeTreeCgoName: "1"} {
		said, readError := os.ReadFile(keyed + name)
		if readError != nil || string(said) != wantFile {
			test.Errorf("its wrapper's %s file reads %q (%v), want %q", name, said, readError, wantFile)
		}
	}
	if said, ran := onPath(test, want, "clang"); !ran || said != "compiled against /the/sdk in /the/developer" {
		test.Errorf("its PATH's clang ran %t and said %q, want the real cc held to the keyed SDK and developer "+
			"directory", ran, said)
	}
	if found, ran := onPath(test, want, "command -v python3"); ran {
		test.Errorf("its PATH finds a python3 beside its cc, at %s", found)
	}
	walked := fixture.walked()
	walked[fixture.corpus] = append(walked[fixture.corpus], "stat "+script)
	if proveError := job.proveWholeTree(fixture.readers, due,
		wholeTreeRunsRead{reads: walked, ends: passedEnds(due)}); proveError != nil {
		test.Errorf("the stat that finds its cc was refused: %v", proveError)
	}
	realCc := fixture.walked()
	realCc[fixture.corpus] = append(realCc[fixture.corpus], "stat "+compiler)
	if proveError := job.proveWholeTree(fixture.readers, due,
		wholeTreeRunsRead{reads: realCc, ends: passedEnds(due)}); proveError == nil {
		test.Error("a stat of the real cc was proven")
	}

	noCc := fixture.job(test)
	kept, due, _, noCcError := noCc.readers.plan(fixture.readers, fixture.packages(), nil,
		func(importPaths []string, raceImportPaths []string) (wholeTreeBuilt, error) {
			noCc.readers.goTool = child
			return fixture.build(importPaths, raceImportPaths)
		})
	if noCcError != nil || len(due) != 0 || !slices.Contains(kept, fixture.corpus) {
		test.Errorf("with no cc said, the reader was kept %v, due %v (%v), want it in the module's go test", kept,
			due, noCcError)
	}
}

// A reader that starts go, git and cc at once runs apart and is proven (#tbhxvrw): its `PATH` is its go's bin and then
// each tool's directory, which finds both scripts and nothing beside them, and finding either on `PATH`, which stats
// the name in every directory in turn, `<keyed>.cc/git` among them, is vouched for. A stat of a name in a directory the
// job made says only that it is or isn't that script, while opening one that isn't the script, or a stat in a directory
// beside them, is refused.
func TestAReaderThatStartsGoGitAndCcIsProvenWithAllThree(test *testing.T) {
	test.Parallel()
	fixture := newWholeTreeJobFixture(test)
	fixture.readers[0].StartsGo = "a fixture that builds its packages"
	fixture.readers[0].StartsCc = "cgo fixtures that compile C"
	fixture.readers[0].StartsGit = "a fixture that reads a workspace's gitlinks"
	fixture.readers[0].GitArguments = gitlinkListing
	fixture.readers[0].Environment = []string{"PWD", "PATH"}
	_, cc := standInCc(test, "clang")
	_, git := standInTools(test)
	child := &wholeTreeGo{root: filepath.Join(resolvedTemporary(test), "go"), modules: "/modules", cache: "/cache",
		toolchain: "t", settingValues: map[string]string{}, variables: map[string]string{"CGO_ENABLED": "1"}}
	job := fixture.job(test)
	if makeError := os.MkdirAll(job.readers.wholeTreeBinaries(), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	kept, due, _, wholeTreeError := job.readers.plan(fixture.readers, fixture.packages(), nil,
		func(importPaths []string, raceImportPaths []string) (wholeTreeBuilt, error) {
			job.readers.goTool, job.readers.git, job.readers.cc = child, git, cc
			return fixture.build(importPaths, raceImportPaths)
		})
	if wholeTreeError != nil || len(due) != 1 || slices.Contains(kept, fixture.corpus) {
		test.Fatalf("with its go, git and cc, the reader was kept %v, due %v (%v)", kept, due, wholeTreeError)
	}
	keyed := keyedBinary(job.readers.wholeTreeBinaries(), job.readers.readerDirectory(fixture.readers[0]))
	ccDirectory, gitDirectory := keyed+wholeTreeCcName, keyed+wholeTreeGitName
	path := strings.Join([]string{filepath.Join(child.root, "bin"), ccDirectory, gitDirectory},
		string(os.PathListSeparator))
	said, readError := os.ReadFile(keyed + wholeTreePathName)
	if readError != nil || string(said) != path {
		test.Fatalf("its wrapper's PATH file reads %q (%v), want %q", said, readError, path)
	}
	if said, ran := onPath(test, path, "git ls-files --stage -z"); !ran || !strings.HasPrefix(said, "1 /dev/null") {
		test.Errorf("its PATH's git ran %t and said %q, want the real git sealed", ran, said)
	}
	if said, ran := onPath(test, path, "clang"); !ran || !strings.HasPrefix(said, "compiled against /the/sdk") {
		test.Errorf("its PATH's clang ran %t and said %q, want the real cc held to the keyed SDK", ran, said)
	}
	for _, name := range []string{"python3", "cc", "make"} {
		if found, ran := onPath(test, path, "command -v "+name); ran {
			test.Errorf("its PATH finds %s at %s", name, found)
		}
	}
	// LookPath's walk for each tool, as os.Stat logs it: go's bin, then each tool's directory.
	walk := []string{"getenv PATH"}
	for _, tool := range []string{"git", "clang"} {
		for _, directory := range []string{filepath.Join(child.root, "bin"), ccDirectory, gitDirectory} {
			walk = append(walk, "stat "+filepath.Join(directory, tool))
		}
	}
	walked := fixture.walked()
	walked[fixture.corpus] = append(walked[fixture.corpus], walk...)
	if proveError := job.proveWholeTree(fixture.readers, due,
		wholeTreeRunsRead{reads: walked, ends: passedEnds(due)}); proveError != nil {
		test.Errorf("finding its git and its cc on PATH was refused: %v", proveError)
	}
	for _, read := range []string{"open " + filepath.Join(ccDirectory, "git"), "stat " + filepath.Join(keyed+".other",
		"git"), "stat " + filepath.Join(filepath.Dir(keyed), "git")} {
		refused := fixture.walked()
		refused[fixture.corpus] = append(refused[fixture.corpus], read)
		if proveError := job.proveWholeTree(fixture.readers, due,
			wholeTreeRunsRead{reads: refused, ends: passedEnds(due)}); proveError == nil {
			test.Errorf("a %s was proven", read)
		}
	}
}
