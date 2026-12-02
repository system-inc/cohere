package load

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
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

// coveredDirectories are directories as a whole tree test of load hands them to the verdict store, each by its slash
// path and directoryDigest, so a directory is judged again only when what go/build reads of it moves (#8036dsv).
func coveredDirectories(test *testing.T, directories []string) []verdict_store.Covered {
	test.Helper()
	covered := make([]verdict_store.Covered, 0, len(directories))
	for _, directory := range directories {
		digest, digestError := directoryDigest(directory)
		if digestError != nil {
			test.Fatal(digestError)
		}
		covered = append(covered, verdict_store.Covered{Path: filepath.ToSlash(directory), Digest: digest})
	}
	return covered
}

// directoryDigest is the sha256, in lowercase hex, of what go/build's ImportDir reads of directory: each entry's name
// and type, since it matches files by name and passes over a directory, each Go file's keyed header
// (copiedbuild.HeaderKeyed), the bytes cohere-dev's whole tree key holds of it, since go/build reads only the header,
// which the header differential proves, and each file of laidContents' other kinds whole, cgo's sources among them.
// So an added, removed or edited file rejudges its directory, and an edit past a Go file's header does not.
func directoryDigest(directory string) (string, error) {
	entries, readError := os.ReadDir(directory)
	if readError != nil {
		return "", readError
	}
	digest := sha256.New()
	for _, entry := range entries {
		name := entry.Name()
		writeParts(digest, []string{name, strconv.FormatUint(uint64(entry.Type()), 10)})
		isGo := strings.HasSuffix(name, ".go")
		if entry.IsDir() || !isGo && !laidWhole(name) {
			continue
		}
		contents, fileError := os.ReadFile(filepath.Join(directory, name))
		if fileError != nil {
			return "", fileError
		}
		if isGo {
			contents = copiedbuild.HeaderKeyed(contents)
		}
		fileDigest := sha256.Sum256(contents)
		writeParts(digest, []string{string(fileDigest[:])})
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
}

// verdictContext is what a whole tree test of load hands the verdict store as its context: settings, its builds or
// targets by string, and every setting outside a directory that its read of the directory turns on. go env's
// `GOVERSION`, the toolchain go/build is compared with, and `GOROOT` and `GOPATH`, which ImportDir's Goroot, Root and
// ImportPath turn on; the release this binary was built with, which decides whether the copy of go/build reads at all
// (SharedReads.HeadersUnshared); the header rule's version, since a digest holds each Go file's keyed header; and
// every file that decides which directories the workspace holds and under which module versions (membershipLines), so
// a module version moving judges every directory again, though the module cache's directories are covered by none.
func verdictContext(
	test *testing.T,
	goEnvironment *GoEnvironment,
	workspace project.Workspace,
	settings []string,
) []string {
	test.Helper()
	return slices.Concat(settings, []string{
		"GOVERSION=" + goEnvironment.value("GOVERSION"),
		"GOROOT=" + goEnvironment.value("GOROOT"),
		"GOPATH=" + goEnvironment.value("GOPATH"),
		"runtime " + runtime.Version(),
		"header span version " + strconv.Itoa(copiedbuild.HeaderSpanVersion),
	}, membershipLines(test, workspace))
}

// membershipLines are a line for each file that decides which of workspace's Go files a reader reads, and under which
// module versions: go.work and go.work.sum at its root, the go.mod and go.sum of every module it holds, its own, those
// it uses in a submodule and those it replaces a module with, every other go.mod below its root that go's walk reaches
// (goModulesBelow), since a module of its own is where that walk stops, and CohereSettings.json at its root, whose
// targets the builds read. Each is `membership `, the file's slash path below the root, and the sha256 of its bytes in
// lowercase hex, or `absent`, so a verdict judged under one membership never replays under another: a go.work that
// comes to use a module, or a nested go.mod deleted, judges the files it brings in afresh, never replaying a pass from
// when no reader read them (#8036dsv). Named below the root, so a tree laid at another path keys alike.
func membershipLines(test *testing.T, workspace project.Workspace) []string {
	test.Helper()
	files := []string{"go.work", "go.work.sum", "CohereSettings.json"}
	moduleDirectories := []string{}
	for _, module := range workspace.Modules {
		moduleDirectories = append(moduleDirectories, module.Directory)
	}
	for _, directory := range slices.Concat(moduleDirectories, workspace.InSubmodule, workspace.Replaced) {
		files = append(files, path.Join(directory, "go.mod"), path.Join(directory, "go.sum"))
	}
	for _, file := range goModulesBelow(test, workspace.Root) {
		// A module the workspace holds is listed above already, by its go.mod and its go.sum.
		if !slices.Contains(files, file) {
			files = append(files, file)
		}
	}
	lines := make([]string, 0, len(files))
	for _, file := range files {
		fileDigest, absent, readable := moduleFileDigest(filepath.Join(workspace.Root, filepath.FromSlash(file)))
		switch {
		case !readable:
			test.Fatalf("%s could not be read for the verdict store's context", file)
		case absent:
			lines = append(lines, "membership "+file+" absent")
		default:
			lines = append(lines, "membership "+file+" "+hex.EncodeToString(fileDigest[:]))
		}
	}
	return lines
}

// goModulesBelow are the slash paths below root of every go.mod in a directory go's walk enters, sorted: it leaves out
// what that walk leaves out (walkSkips), a directory whose name starts with a dot or an underscore and testdata, and,
// as go does, never follows a symbolic link. Unlike go's walk it goes on below a nested module, whose own nested
// modules decide which of its files a reader reads once it is no module.
func goModulesBelow(test *testing.T, root string) []string {
	test.Helper()
	var modules []string
	walkError := filepath.WalkDir(root, func(walked string, entry fs.DirEntry, pathError error) error {
		if pathError != nil {
			return pathError
		}
		if entry.IsDir() && walked != root && walkSkips(entry.Name()) {
			return filepath.SkipDir
		}
		if entry.Name() == "go.mod" && entry.Type().IsRegular() {
			modules = append(modules, rootRelative(root, walked))
		}
		return nil
	})
	if walkError != nil {
		test.Fatalf("walking %s for its go.mod files: %v", root, walkError)
	}
	slices.Sort(modules)
	return modules
}

// keyedByDirectory is covered, Go files each by its slash path and the digest of its whole bytes, as the header
// differential hands them to the verdict store: each file's Digest the sha256 of its own digest and of its directory's,
// which holds every covered Go file in that directory by name and digest, sorted by name. The copy of go/build hands a
// whole directory to go/build when any file of it imports "C" (errorCgoFile), so a file's verdict turns on its
// siblings: any covered Go file of a directory added, removed or edited judges that directory again, and only it
// (#8036dsv).
func keyedByDirectory(covered []verdict_store.Covered) []verdict_store.Covered {
	siblings := map[string][]verdict_store.Covered{}
	for _, each := range covered {
		siblings[path.Dir(each.Path)] = append(siblings[path.Dir(each.Path)], each)
	}
	directoryDigests := make(map[string]string, len(siblings))
	for directory, files := range siblings {
		// By name, so the directory's digest is the same whatever order covered came in.
		slices.SortFunc(files, func(left verdict_store.Covered, right verdict_store.Covered) int {
			return strings.Compare(left.Path, right.Path)
		})
		digest := sha256.New()
		for _, each := range files {
			writeParts(digest, []string{path.Base(each.Path), each.Digest})
		}
		directoryDigests[directory] = hex.EncodeToString(digest.Sum(nil))
	}
	keyed := make([]verdict_store.Covered, len(covered))
	for index, each := range covered {
		digest := sha256.New()
		writeParts(digest, []string{each.Digest, directoryDigests[path.Dir(each.Path)]})
		keyed[index] = verdict_store.Covered{Path: each.Path, Digest: hex.EncodeToString(digest.Sum(nil))}
	}
	return keyed
}

// laidWhole reports whether a file named name is of laidContents' kinds, a name it lists or an extension it lists.
func laidWhole(name string) bool {
	for _, kind := range laidContents {
		if name == kind || strings.HasPrefix(kind, ".") && strings.HasSuffix(name, kind) {
			return true
		}
	}
	return false
}
