//go:build unix

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
)

// pathFreeLayout is one machine's layout of the same tree and tools (#zbaxvhs): a whole tree job fixture written at a
// root of its own, a go root, a git, a cc and its linker each at a path of their own, every file's bytes the same in
// each layout unless a test changes one, and a developer directory and an SDK at paths of their own.
type pathFreeLayout struct {
	fixture *wholeTreeJobFixture
	base    string
	goRoot  string
	tools   map[string]string
	sdk     string
}

// pathFreeToolBytes are the bytes of each tool every layout writes, by name, which a test may change in one.
var pathFreeToolBytes = map[string]string{
	"bin/go":     "#!/bin/sh\necho go\n",
	"src/os.go":  "package os\n",
	"git":        "#!/bin/sh\necho git\n",
	"clang":      "#!/bin/sh\necho clang\n",
	"ld":         "#!/bin/sh\necho ld\n",
	"dsymutil":   "#!/bin/sh\necho dsymutil\n",
	"strip":      "#!/bin/sh\necho strip\n",
	"sdkVersion": "26.1",
	"sdkBuild":   "25A1",
}

// newPathFreeLayout writes a tree and its tools at paths of their own, with each of changed's bytes in place of
// pathFreeToolBytes'.
func newPathFreeLayout(test *testing.T, changed map[string]string) pathFreeLayout {
	test.Helper()
	bytes := func(name string) string {
		if value, isChanged := changed[name]; isChanged {
			return value
		}
		return pathFreeToolBytes[name]
	}
	base := resolvedTemporary(test)
	layout := pathFreeLayout{fixture: newWholeTreeJobFixture(test), base: base,
		goRoot: filepath.Join(base, "toolchains", "go"), tools: map[string]string{},
		sdk: filepath.Join(base, "developer", "SDKs", "MacOSX.sdk")}
	for _, name := range []string{"bin/go", "src/os.go"} {
		writeExecutableFixture(test, filepath.Join(layout.goRoot, filepath.FromSlash(name)), bytes(name))
	}
	for _, name := range []string{"git", "clang", "ld", "dsymutil", "strip"} {
		layout.tools[name] = filepath.Join(base, "developer", "usr", "bin", name)
		writeExecutableFixture(test, layout.tools[name], bytes(name))
	}
	reader := &layout.fixture.readers[0]
	reader.StartsGo, reader.StartsGit, reader.StartsCc = "a fixture that lists its packages",
		"a fixture that reads a workspace's gitlinks", "cgo fixtures that compile C"
	reader.GitArguments = gitlinkListing
	reader.VerdictStore = "a fixture that keeps a verdict per file"
	reader.Environment = []string{"PWD", "PATH", "TMPDIR", "GOTMPDIR", "GOFLAGS", "CGO_ENABLED"}
	return layout
}

// keyed is the key and the store folder's name the layout's reader is due under, read through the job: its go, git
// and cc as a build of the readers at this layout says them, `-p` and `GOGCCFLAGS`' build directory each the pool's
// own for this machine, so they differ between layouts too.
func (layout pathFreeLayout) keyed(test *testing.T, threads string) (string, string) {
	test.Helper()
	toolchain, _, digestError := goRootDigest(layout.goRoot)
	if digestError != nil {
		test.Fatal(digestError)
	}
	child := &wholeTreeGo{root: layout.goRoot, modules: filepath.Join(layout.base, "modules"),
		cache: filepath.Join(layout.base, "cache"), toolchain: toolchain,
		settingValues: map[string]string{
			"GOROOT":     layout.goRoot,
			"GOTOOLDIR":  filepath.Join(layout.goRoot, "pkg", "tool", "darwin_arm64"),
			"GOMOD":      filepath.Join(layout.fixture.root, "go.mod"),
			"GOWORK":     "",
			"GOCACHE":    filepath.Join(layout.base, "cache"),
			"GOMODCACHE": filepath.Join(layout.base, "modules"),
			"GOENV":      filepath.Join(layout.base, "Application Support", "go", "env"),
			"GOFLAGS":    "-trimpath -p=" + threads,
			"GOGCCFLAGS": "-ffile-prefix-map=" + filepath.Join(layout.base, "go-build") + "=/tmp/go-build",
			"GOPROXY":    "https://proxy.golang.org,direct",
			"CC":         "clang",
			"GOOS":       "darwin",
		},
		variables: map[string]string{"GOROOT": layout.goRoot, "GOCACHE": filepath.Join(layout.base, "cache"),
			"GOFLAGS": "-trimpath -p=" + threads, "CGO_ENABLED": "1"}}
	developer := filepath.Join(layout.base, "developer")
	git, gitError := readWholeTreeGit([]byte(boxWholeTreeGitMarker+"path "+layout.tools["git"]+"\n"+
		boxWholeTreeGitMarker+"version git version 2.50.0\n"+boxWholeTreeGitMarker+"system darwin\n"+
		boxWholeTreeGitMarker+"developer "+developer+"\n"), "/usr/bin", layout.fixture.root)
	if gitError != nil {
		test.Fatal(gitError)
	}
	said := func(kind string, value string) string { return boxWholeTreeCcMarker + kind + " " + value + "\n" }
	sdkVersion, sdkBuild := layout.sdkSaid(test)
	cc, ccError := readWholeTreeCc([]byte(said("name", "clang")+said("path", layout.tools["clang"])+
		said("system", "darwin")+said("developer", developer)+said("sdk-path", layout.sdk)+
		said("sdk-version", sdkVersion)+said("sdk-build", sdkBuild)+said("linker", layout.tools["ld"])+
		said("dsymutil", layout.tools["dsymutil"])+said("strip", layout.tools["strip"])), "/usr/bin")
	if ccError != nil {
		test.Fatal(ccError)
	}
	job := layout.fixture.job(test)
	if makeError := os.MkdirAll(job.readers.wholeTreeBinaries(), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	_, due, _, wholeTreeError := job.readers.plan(layout.fixture.readers, layout.fixture.packages(), nil,
		func(importPaths []string, raceImportPaths []string) (wholeTreeBuilt, error) {
			job.readers.goTool, job.readers.git, job.readers.cc = child, git, cc
			return layout.fixture.build(importPaths, raceImportPaths)
		})
	if wholeTreeError != nil || len(due) != 1 || due[0].verdicts == "" {
		test.Fatalf("the layout's reader was due %v (%v), want it due once with a store folder", due,
			wholeTreeError)
	}
	return due[0].key, filepath.Base(due[0].verdicts)
}

// sdkSaid is the SDK's version and build number as the layout's xcrun would say them, which a test may change.
func (layout pathFreeLayout) sdkSaid(test *testing.T) (string, string) {
	test.Helper()
	version, versionError := os.ReadFile(filepath.Join(layout.base, "sdk-version"))
	build, buildError := os.ReadFile(filepath.Join(layout.base, "sdk-build"))
	if versionError != nil || buildError != nil {
		return pathFreeToolBytes["sdkVersion"], pathFreeToolBytes["sdkBuild"]
	}
	return string(version), string(build)
}

// A keyed reader's key and its verdict store folder hold what its tree and tools are, never where they lie (#zbaxvhs):
// one reader that starts go, git and cc, over two layouts whose tree, go root, git, cc, linker, developer directory,
// SDK, caches, go env file, scratch and temporary roots all lie at other paths, and whose pool gave other threads,
// names one key and one folder, so a Mac's proof matches on Shackler. Each tool changed in one layout, a file of the go
// root, git's bytes, cc's, the linker's, the SDK's version or build, names another.
func TestAKeyIsTheSameWhereverTheTreeAndItsToolsLie(test *testing.T) {
	test.Parallel()
	first := newPathFreeLayout(test, nil)
	second := newPathFreeLayout(test, nil)
	if first.fixture.root == second.fixture.root || first.goRoot == second.goRoot {
		test.Fatal("the two layouts share a path, so they prove nothing")
	}
	firstKey, firstFolder := first.keyed(test, "4")
	secondKey, secondFolder := second.keyed(test, "2")
	if firstKey != secondKey || firstFolder != secondFolder {
		test.Errorf("one tree and its tools at two paths keyed %s and %s, store folders %s and %s", firstKey,
			secondKey, firstFolder, secondFolder)
	}
	for _, change := range []struct {
		name    string
		changed map[string]string
		sdk     [2]string
	}{
		{name: "a file of the go root", changed: map[string]string{"src/os.go": "package os // another\n"}},
		{name: "the go command", changed: map[string]string{"bin/go": "#!/bin/sh\necho another go\n"}},
		{name: "git's bytes", changed: map[string]string{"git": "#!/bin/sh\necho another git\n"}},
		{name: "cc's bytes", changed: map[string]string{"clang": "#!/bin/sh\necho another clang\n"}},
		{name: "the linker's bytes", changed: map[string]string{"ld": "#!/bin/sh\necho another ld\n"}},
		{name: "dsymutil's bytes", changed: map[string]string{"dsymutil": "#!/bin/sh\necho another dsymutil\n"}},
		{name: "strip's bytes", changed: map[string]string{"strip": "#!/bin/sh\necho another strip\n"}},
		{name: "the SDK's version", sdk: [2]string{"26.2", "25A1"}},
		{name: "the SDK's build", sdk: [2]string{"26.1", "25A2"}},
	} {
		test.Run(change.name, func(test *testing.T) {
			test.Parallel()
			changed := newPathFreeLayout(test, change.changed)
			if change.sdk[0] != "" {
				writeFixtureFile(test, filepath.Join(changed.base, "sdk-version"), change.sdk[0])
				writeFixtureFile(test, filepath.Join(changed.base, "sdk-build"), change.sdk[1])
			}
			if key, folder := changed.keyed(test, "4"); key == firstKey || folder == firstFolder {
				test.Errorf("%s changed left the key at %s and the store folder at %s", change.name, key, folder)
			}
		})
	}
}

// A key names a path from the tree's root or go's root (wholeTreePlaces.keyed), leaves a value that holds none as it
// is, a proxy's URL among them, and lists each path elsewhere, which gives its reader no key; and a reader whose go
// settings name a path elsewhere gets none.
func TestAKeyNamesAPathFromTheTreeOrGosRoot(test *testing.T) {
	test.Parallel()
	places := wholeTreePlaces{tree: "/copied/tree", goRoot: "/tools/go"}
	for value, want := range map[string]string{
		"/copied/tree":                       keyedTreeRole,
		"/copied/tree/go.work":               keyedTreeRole + "/go.work",
		"/tools/go/pkg/tool/darwin_arm64":    keyedGoRootRole + "/pkg/tool/darwin_arm64",
		"-trimpath -modfile=/copied/tree/x":  "-trimpath -modfile=" + keyedTreeRole + "/x",
		"https://proxy.golang.org,direct":    "https://proxy.golang.org,direct",
		"-O2 -g":                             "-O2 -g",
		"-I/copied/tree/include -L/tools/go": "-I" + keyedTreeRole + "/include -L" + keyedGoRootRole,
		"/copied/tree/a:/tools/go/bin":       keyedTreeRole + "/a:" + keyedGoRootRole + "/bin",
		"/copied/treehouse is not the tree?": "/copied/treehouse is not the tree?",
	} {
		keyed, elsewhere := places.keyed(value)
		if value == "/copied/treehouse is not the tree?" {
			if !slices.Equal(elsewhere, []string{"/copied/treehouse"}) {
				test.Errorf("a sibling of the tree read as %q, elsewhere %q", keyed, elsewhere)
			}
			continue
		}
		if keyed != want || len(elsewhere) != 0 {
			test.Errorf("%q keyed as %q, elsewhere %q, want %q", value, keyed, elsewhere, want)
		}
	}
	if _, settingsError := (&wholeTreeGo{root: "/tools/go", settingValues: map[string]string{
		"CGO_CFLAGS": "-I/opt/homebrew/include",
	}}).keyedSettings("/copied/tree"); settingsError == nil {
		test.Error("a go setting naming a path outside the tree and go's root was keyed")
	}
}

// A root a key can't name gets no key, and one reached through a link is keyed as such (#zbaxvhs): a segment go or the
// house's walks treat apart, a space, a quote or a byte outside ASCII refuse it, as given or by its real path, since
// code that reads the root's own path could answer otherwise at another place; Shackler's tree is keyed; and a root
// behind a link, as /var and /tmp are on macOS, names its shape apart from one reached directly, so a reader comparing
// a path with its real path or with git's never shares a key across the two.
func TestARootOfAnotherShapeGetsNoKey(test *testing.T) {
	test.Parallel()
	for _, root := range []string{"/work/.hidden/tree", "/work/_build/tree", "/work/testdata/tree",
		"/work/vendor/tree", "/work/node_modules/tree", "/work/my tree", "/work/it's", "/work/caf\u00e9"} {
		if shape, refusal := wholeTreeRootShape(root); refusal == "" {
			test.Errorf("%s was keyed, %s", root, shape)
		}
	}
	if shape, refusal := wholeTreeRootShape("/opt/integrate-job/system_cohere_tools/tree"); refusal != "" ||
		shape != "reached directly" {
		test.Errorf("a plain root read as %q, %q", shape, refusal)
	}
	base := resolvedTemporary(test)
	hidden := filepath.Join(base, ".hidden")
	if makeError := os.MkdirAll(hidden, 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	through := filepath.Join(base, "through")
	if linkError := os.Symlink(hidden, through); linkError != nil {
		test.Fatal(linkError)
	}
	if shape, refusal := wholeTreeRootShape(through); refusal == "" {
		test.Errorf("a root whose real path has a dot segment was keyed, %s", shape)
	}
	root, listing := committedTree(test, keyedTree)
	linked := filepath.Join(resolvedTemporary(test), "linked")
	if linkError := os.Symlink(root, linked); linkError != nil {
		test.Fatal(linkError)
	}
	key := func(at string) (string, []string) {
		test.Helper()
		key, inputs, keyError := wholeTreeKey(at, listing, keyedReader, func(string) string { return "v" }, "b", "r",
			nil, nil, nil, nil, nil, "26B131")
		if keyError != nil {
			test.Fatal(keyError)
		}
		return key, inputs
	}
	direct, directInputs := key(root)
	behind, behindInputs := key(linked)
	if direct == behind || !slices.Contains(directInputs, "root shape reached directly") ||
		!slices.Contains(behindInputs, "root shape reached through a link") {
		test.Errorf("one tree reached directly and through a link keyed %s and %s, from %q and %q", direct, behind,
			directInputs, behindInputs)
	}
	spaced := filepath.Join(resolvedTemporary(test), "a tree")
	if linkError := os.Symlink(root, spaced); linkError != nil {
		test.Fatal(linkError)
	}
	if key, _, keyError := wholeTreeKey(spaced, listing, keyedReader, func(string) string { return "v" }, "b", "r",
		nil, nil, nil, nil, nil, "26B131"); keyError == nil {
		test.Errorf("a root holding a space keyed %s", key)
	}
}

// Each reader's temporary root lies in the binaries folder, which a test reads the whole path of through t.TempDir, so
// a folder no key can name keys no reader that reads `TMPDIR` or `GOTMPDIR` and leaves the others keyed, and one
// reached through a link names its shape in what the key holds of `TMPDIR` (#zbaxvhs).
func TestATemporaryRootAKeyCantNameKeysNoReaderThatReadsIt(test *testing.T) {
	test.Parallel()
	fixture := newWholeTreeJobFixture(test)
	fixture.readers = append(fixture.readers, whole_tree_readers.Reader{Directory: "internal/other", Keyed: true,
		Judges: []string{"**/*.go"}, Environment: []string{"PWD", "TMPDIR"}, Reason: "a fixture that reads TMPDIR"})
	job := fixture.job(test)
	job.readers.scratch = filepath.Join(resolvedTemporary(test), "a scratch")
	if makeError := os.MkdirAll(job.readers.wholeTreeBinaries(), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	kept, due, _, wholeTreeError := job.readers.plan(fixture.readers, fixture.packages(), nil, func(
		importPaths []string,
		raceImportPaths []string,
	) (wholeTreeBuilt, error) {
		built := wholeTreeBuilt{plain: map[string]string{}}
		for _, importPath := range importPaths {
			built.plain[importPath] = strings.Repeat("b", 64)
		}
		return built, nil
	})
	if wholeTreeError != nil || !slices.Contains(kept, fixture.other) || len(due) != 1 ||
		due[0].importPath != fixture.corpus {
		test.Fatalf("under a scratch holding a space, the job kept %q and ran %v apart (%v), want the reader of "+
			"TMPDIR kept and the other run apart", kept, due, wholeTreeError)
	}
	linkedScratch := filepath.Join(resolvedTemporary(test), "linked")
	if linkError := os.Symlink(resolvedTemporary(test), linkedScratch); linkError != nil {
		test.Fatal(linkError)
	}
	temporaryValue := func(scratch string) string {
		test.Helper()
		reading := fixture.job(test)
		reading.readers.scratch = scratch
		_, refusal := wholeTreeRootShape(reading.readers.wholeTreeBinaries())
		if refusal != "" {
			test.Fatal(refusal)
		}
		reading.readers.temporaryShape, _ = wholeTreeRootShape(reading.readers.wholeTreeBinaries())
		return reading.readers.wholeTreeValue(fixture.readers[1], "TMPDIR", false)
	}
	if direct, behind := temporaryValue(resolvedTemporary(test)), temporaryValue(linkedScratch); direct == behind {
		test.Errorf("a temporary root reached directly and through a link both read %q", direct)
	}
}

// A role names a value only when it is one absolute path (#zbaxvhs): `GOENV=off` keys apart from an env file, two env
// files at other paths key alike, and a command line or a list is keyed as any value is, its paths named or refused.
// The runner's own verdict-cache program takes its role, so it keys alike wherever the job keeps its folders, and any
// other program at a whole path gives no key. A reader that starts no go names nothing from go's root, so its value
// there is refused, and a value the naming pattern can't see a path in, after a quote, `@`, `;` or `(`, or in a
// `file://` URL, or one with a `..` segment, which names a place outside the tree, gives no key either.
func TestARoleNamesOnlyOneAbsolutePath(test *testing.T) {
	test.Parallel()
	places := wholeTreePlaces{tree: "/copied/tree", goRoot: "/tools/go"}
	digest := func(values map[string]string) (string, error) { return places.keyedDigest(values) }
	off, offError := digest(map[string]string{"GOENV": "off"})
	file, fileError := digest(map[string]string{"GOENV": "/a/go/env"})
	another, anotherError := digest(map[string]string{"GOENV": "/b/go/env"})
	if offError != nil || fileError != nil || anotherError != nil || off == file || file != another {
		test.Errorf("GOENV off keyed %s, a file %s and another file %s (%v, %v, %v), want off apart and the files "+
			"alike", off, file, another, offError, fileError, anotherError)
	}
	// The runner's own verdict-cache program names its role wherever the job keeps its snapshot and folders, and the
	// same command line from no runner that recognised it gives no key.
	runnerProgram := func(place string) (string, error) {
		program := "/usr/local/sbin/loom-job-runner verdict-cache /" + place + "/snapshot --owned /" + place +
			"/cache /" + place + "/notes"
		recognised := places
		recognised.verdictCacheProgram = program
		return recognised.keyedDigest(map[string]string{"GOCACHEPROG": program, "GOCACHE": "/" + place + "/cache"})
	}
	onShackler, shacklerError := runnerProgram("shackler")
	onAMac, macError := runnerProgram("mac")
	if shacklerError != nil || macError != nil || onShackler != onAMac {
		test.Errorf("the runner's verdict-cache program at two places keyed %s and %s (%v, %v), want one", onShackler,
			onAMac, shacklerError, macError)
	}
	if unrecognised, unrecognisedError := digest(map[string]string{"GOCACHEPROG": "/usr/local/sbin/loom-job-runner " +
		"verdict-cache /a/snapshot --owned /a/cache /a/notes"}); unrecognisedError == nil {
		test.Errorf("the runner's program that no runner recognised keyed %s", unrecognised)
	}
	first, firstError := digest(map[string]string{"GOCACHEPROG": "loom-job-runner gocacheprog"})
	second, secondError := digest(map[string]string{"GOCACHEPROG": "loom-job-runner verdict-cache"})
	if firstError != nil || secondError != nil || first == second {
		test.Errorf("two GOCACHEPROG command lines keyed %s and %s (%v, %v)", first, second, firstError,
			secondError)
	}
	for _, values := range []map[string]string{
		{"GOPATH": "/a:/b"},
		{"GOCACHEPROG": "/usr/local/sbin/loom-job-runner verdict-cache"},
		{"CGO_CFLAGS": `-I"/opt/include"`},
		{"CGO_LDFLAGS": "-Wl,@/x/arguments"},
		{"GOFLAGS": "-x;/x"},
		{"CGO_CFLAGS": "(/x)"},
		{"GOPROXY": "file:///x/proxy"},
		{"GOFLAGS": "-overlay=../../shared/overlay.json"},
	} {
		if digest, digestError := digest(values); digestError == nil {
			test.Errorf("%q keyed %s, want no key for the path it holds", values, digest)
		}
	}
	if _, proxyError := digest(map[string]string{"GOPROXY": "https://proxy.golang.org,direct"}); proxyError != nil {
		test.Errorf("a proxy's URL was refused: %v", proxyError)
	}
	root, listing := committedTree(test, keyedTree)
	child := &wholeTreeGo{root: "/tools/go", toolchain: "t", settingValues: map[string]string{},
		variables: map[string]string{}}
	goRootReader := keyedReader
	goRootReader.Environment = []string{"PWD", "GOROOT"}
	if key, _, keyError := wholeTreeKey(root, listing, goRootReader, func(name string) string {
		return map[string]string{"PWD": "v", "GOROOT": "/tools/go"}[name]
	}, "b", "r", child, nil, nil, nil, nil, "26B131"); keyError == nil {
		test.Errorf("a reader that starts no go keyed a value under go's root, %s", key)
	}
	for _, value := range []string{`-I"/opt/include"`, "-Wl,@/x/arguments", "a;/x", "(/x)", "file:///x/proxy",
		"-overlay=../../shared/overlay.json"} {
		if key, _, keyError := wholeTreeKey(root, listing, keyedReader, func(string) string { return value }, "b",
			"r", nil, nil, nil, nil, nil, "26B131"); keyError == nil {
			test.Errorf("a variable holding %s keyed %s", value, key)
		}
	}
}

// What the machine is beyond its tools is its operating system's build, which every key holds (#zbaxvhs): another
// build moves the key, and a build that said none keys no reader. And a reader that starts go whose go's root wasn't
// digested gets no key.
func TestAKeyHoldsTheOperatingSystemsBuild(test *testing.T) {
	test.Parallel()
	root, listing := committedTree(test, keyedTree)
	key := func(host string) (string, error) {
		key, _, keyError := wholeTreeKey(root, listing, keyedReader, func(string) string { return "v" }, "b", "r",
			nil, nil, nil, nil, nil, host)
		return key, keyError
	}
	first, firstError := key("26B131")
	second, secondError := key("26C5")
	if firstError != nil || secondError != nil || first == second {
		test.Errorf("two operating system builds keyed %s and %s (%v, %v)", first, second, firstError, secondError)
	}
	if key, keyError := key(""); keyError == nil {
		test.Errorf("no operating system build keyed %s", key)
	}
	startsGo := keyedReader
	startsGo.StartsGo = "a fixture that lists its packages"
	if key, _, keyError := wholeTreeKey(root, listing, startsGo, func(string) string { return "v" }, "b", "r",
		&wholeTreeGo{root: "/go", settingValues: map[string]string{}, variables: map[string]string{}}, nil, nil, nil,
		func(string) bool { return false }, "26B131"); keyError == nil ||
		!strings.Contains(keyError.Error(), "toolchain wasn't digested") {
		test.Errorf("a reader whose go's root wasn't digested keyed %s (%v)", key, keyError)
	}
}

// A go the build didn't say a pinned digest of is digested by the job, as the gate's rule takes a root, once, and a
// pinned digest is read as said; a root that can't be digested leaves the go with no toolchain, which keys no reader
// that starts it (#zbaxvhs).
func TestTheJobDigestsAGoThatIsntPinned(test *testing.T) {
	test.Parallel()
	root := resolvedTemporary(test)
	writeFixtureFile(test, filepath.Join(root, "bin", "go"), "go\n")
	writeFixtureFile(test, filepath.Join(root, "VERSION"), "go1.27.4\n")
	want, _, wantError := goRootDigest(root)
	if wantError != nil {
		test.Fatal(wantError)
	}
	job := newWholeTreeJobFixture(test).job(test)
	unpinned := job.readers.wholeTreeToolchain(&wholeTreeGo{root: root})
	pinned := job.readers.wholeTreeToolchain(&wholeTreeGo{root: root, toolchain: "pinned"})
	if unpinned != want || pinned != "pinned" {
		test.Errorf("an unpinned go read as %q, want %q, and a pinned one as %q", unpinned, want, pinned)
	}
	if linkError := os.Symlink(filepath.Join(root, "VERSION"), filepath.Join(root, "bin", "VERSION")); linkError !=
		nil {
		test.Fatal(linkError)
	}
	if linked := job.readers.wholeTreeToolchain(&wholeTreeGo{root: root}); linked != "" {
		test.Errorf("a go root holding a link read as toolchain %q", linked)
	}
}

// The go root's digest is the gate's own (sharedBoxToolchainCheck): the check's shell line over a root gives the same
// digest goRootDigest reads, so one toolchain names one digest whether the build said it or the job read it, and a
// root holding a link has none.
func TestAGoRootDigestsAsTheGateChecksIt(test *testing.T) {
	test.Parallel()
	needsTools(test, "sh", "find", "sort", "xargs", "sha256sum", "cut")
	root := resolvedTemporary(test)
	for name, contents := range map[string]string{"bin/go": "go\n", "src/os/file.go": "package os\n",
		"src/os/zz.go": "package os\n", "src/os-a.go": "package os\n", "VERSION": "go1.27.4\n"} {
		writeFixtureFile(test, filepath.Join(root, filepath.FromSlash(name)), contents)
	}
	check := exec.Command("sh", "-c", `cd "$1" && find . -type f -print0 | LC_ALL=C sort -z | xargs -0 sha256sum | `+
		`sha256sum | cut -d' ' -f1`, "check", root)
	said, checkError := check.Output()
	if checkError != nil {
		test.Fatal(checkError)
	}
	digest, files, digestError := goRootDigest(root)
	if digestError != nil || files != 5 || digest != strings.TrimSpace(string(said)) {
		test.Errorf("the go root digested to %s over %d files (%v), want the gate's %s over 5", digest, files,
			digestError, strings.TrimSpace(string(said)))
	}
	if linkError := os.Symlink(filepath.Join(root, "VERSION"), filepath.Join(root, "src", "VERSION")); linkError !=
		nil {
		test.Fatal(linkError)
	}
	if digest, _, digestError := goRootDigest(root); digestError == nil {
		test.Errorf("a go root holding a link digested to %s", digest)
	}
}

// The build says the pinned digest its script checked when its go's root is the pinned toolchain's, which the job
// reads as the go's toolchain and hashes nothing, and says none when its go is another, which the job then digests.
func TestTheBuildSaysThePinnedToolchainsDigest(test *testing.T) {
	test.Parallel()
	needsTools(test, "sh", "base64", "grep", "cut", "printenv", "tr", "sha256sum")
	root := resolvedTemporary(test)
	writeExecutableFixture(test, filepath.Join(root, "bin", "go"), "#!/bin/sh\n[ \"$1\" = env ] || exit 2\n"+
		"case \"$2\" in\nGOROOT) echo '"+root+"' ;; GOMODCACHE) echo /the/modules ;; GOCACHE) echo /the/cache ;;\n"+
		"CGO_ENABLED) echo 0 ;;\n-json) echo '{}' ;;\n*) exit 2 ;;\nesac\n")
	run := func(pinned string) *wholeTreeGo {
		test.Helper()
		// The pinned root is the shell's first argument, never text of its script.
		block := exec.Command("sh", "-c", "set -eu\nrefuse() { echo \"refused: $*\"; exit 1; }\ngoroot=\"$1\"; "+
			"digest=pinned-digest\n"+wholeTreeGoFound+"\n"+wholeTreeGoBlock, "block", pinned)
		block.Env = append(slices.DeleteFunc(os.Environ(), func(variable string) bool {
			return strings.HasPrefix(variable, "GO") || strings.HasPrefix(variable, "CGO_")
		}), "PATH="+filepath.Join(root, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"))
		output, runError := block.CombinedOutput()
		if runError != nil {
			test.Fatalf("the block failed: %v\n%s", runError, output)
		}
		child, readError := readWholeTreeGo(output)
		if readError != nil {
			test.Fatalf("its lines don't read: %v\n%s", readError, output)
		}
		return child
	}
	if child := run(root); child.toolchain != "pinned-digest" {
		test.Errorf("the pinned toolchain's go read with toolchain %q, want the digest its build checked",
			child.toolchain)
	}
	if child := run(filepath.Join(root, "another")); child.toolchain != "" {
		test.Errorf("another go read with toolchain %q, want none said", child.toolchain)
	}
}
