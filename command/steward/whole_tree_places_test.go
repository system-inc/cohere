//go:build unix

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// pathFreeLayout is one machine's layout of the same tree and tools (#zbaxvhs): a whole tree job fixture laid at a
// root of its own, a go root, a git, a cc and its linker each at a path of their own, every file's bytes the same in
// each layout unless a test changes one, and a developer directory and an SDK at paths of their own.
type pathFreeLayout struct {
	fixture *wholeTreeJobFixture
	base    string
	goRoot  string
	tools   map[string]string
	sdk     string
}

// pathFreeToolBytes are the bytes of each tool every layout lays, by name, which a test may change in one.
var pathFreeToolBytes = map[string]string{
	"bin/go":     "#!/bin/sh\necho go\n",
	"src/os.go":  "package os\n",
	"git":        "#!/bin/sh\necho git\n",
	"clang":      "#!/bin/sh\necho clang\n",
	"ld":         "#!/bin/sh\necho ld\n",
	"sdkVersion": "26.1",
	"sdkBuild":   "25A1",
}

// newPathFreeLayout lays a tree and its tools at paths of their own, with each of changed's bytes in place of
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
	for _, name := range []string{"git", "clang", "ld"} {
		layout.tools[name] = filepath.Join(base, "developer", "usr", "bin", name)
		writeExecutableFixture(test, layout.tools[name], bytes(name))
	}
	reader := &layout.fixture.readers[0]
	reader.startsGo, reader.startsGit, reader.startsCc = "a fixture that lists its packages",
		"a fixture that reads a workspace's gitlinks", "cgo fixtures that compile C"
	reader.gitArguments = gitlinkListing
	reader.verdictStore = "a fixture that keeps a verdict per file"
	reader.environment = []string{"PWD", "PATH", "TMPDIR", "GOTMPDIR", "GOFLAGS", "CGO_ENABLED"}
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
		boxWholeTreeGitMarker+"developer "+developer+"\n"), "/usr/bin")
	if gitError != nil {
		test.Fatal(gitError)
	}
	said := func(kind string, value string) string { return boxWholeTreeCcMarker + kind + " " + value + "\n" }
	sdkVersion, sdkBuild := layout.sdkSaid(test)
	cc, ccError := readWholeTreeCc([]byte(said("name", "clang")+said("path", layout.tools["clang"])+
		said("system", "darwin")+said("developer", developer)+said("sdk-path", layout.sdk)+
		said("sdk-version", sdkVersion)+said("sdk-build", sdkBuild)+said("linker", layout.tools["ld"])), "/usr/bin")
	if ccError != nil {
		test.Fatal(ccError)
	}
	job := layout.fixture.job(test)
	if makeError := os.MkdirAll(job.wholeTreeBinaries(), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	_, due, _, wholeTreeError := job.wholeTree(layout.fixture.readers, layout.fixture.packages(), nil,
		func(importPaths []string, raceImportPaths []string) (wholeTreeBuilt, error) {
			job.wholeTreeGo, job.wholeTreeGit, job.wholeTreeCc = child, git, cc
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
	places := wholeTreePlaces{tree: "/laid/tree", goRoot: "/tools/go"}
	for value, want := range map[string]string{
		"/laid/tree":                       keyedTreeRole,
		"/laid/tree/go.work":               keyedTreeRole + "/go.work",
		"/tools/go/pkg/tool/darwin_arm64":  keyedGoRootRole + "/pkg/tool/darwin_arm64",
		"-trimpath -modfile=/laid/tree/x":  "-trimpath -modfile=" + keyedTreeRole + "/x",
		"https://proxy.golang.org,direct":  "https://proxy.golang.org,direct",
		"-O2 -g":                           "-O2 -g",
		"-I/laid/tree/include -L/tools/go": "-I" + keyedTreeRole + "/include -L" + keyedGoRootRole,
		"/laid/tree/a:/tools/go/bin":       keyedTreeRole + "/a:" + keyedGoRootRole + "/bin",
		"/laid/treehouse is not the tree?": "/laid/treehouse is not the tree?",
	} {
		keyed, elsewhere := places.keyed(value)
		if value == "/laid/treehouse is not the tree?" {
			if !slices.Equal(elsewhere, []string{"/laid/treehouse"}) {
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
	}}).keyedSettings("/laid/tree"); settingsError == nil {
		test.Error("a go setting naming a path outside the tree and go's root was keyed")
	}
}

// A root whose path has a segment go or the house's walks treat apart gets no key, as given or by its real path, since
// code that reads the root's own path could answer otherwise at another place.
func TestARootOfAnotherShapeGetsNoKey(test *testing.T) {
	test.Parallel()
	for _, root := range []string{"/work/.hidden/tree", "/work/_build/tree", "/work/testdata/tree",
		"/work/vendor/tree", "/work/node_modules/tree"} {
		if rootShapeRefusal(root) == "" {
			test.Errorf("%s was keyed", root)
		}
	}
	if why := rootShapeRefusal("/var/lib/loom/jobs/integrate/home/scratch/integrate-job/tree"); why != "" {
		test.Errorf("Shackler's tree was refused: %s", why)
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
	if rootShapeRefusal(through) == "" {
		test.Error("a root whose real path has a dot segment was keyed")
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
