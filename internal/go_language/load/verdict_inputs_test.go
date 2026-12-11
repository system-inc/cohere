package load

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	copiedbuild "github.com/system-inc/cohere/internal/go_language/load/build"
	"github.com/system-inc/cohere/internal/go_language/package_walk"
	"github.com/system-inc/cohere/internal/go_language/project"
	"github.com/system-inc/cohere/internal/testing/verdict_store"
)

// coveredDirectories are directories as a whole tree test of load hands them to the verdict store, each by its slash
// path and directoryDigest below root, cohere's, so a directory is judged again only when what go/build reads of it
// moves (#8036dsv).
func coveredDirectories(test *testing.T, root string, directories []string) []verdict_store.Covered {
	test.Helper()
	covered := make([]verdict_store.Covered, 0, len(directories))
	for _, directory := range directories {
		digest, digestError := directoryDigest(root, directory)
		if digestError != nil {
			test.Fatal(digestError)
		}
		covered = append(covered, verdict_store.Covered{Path: filepath.ToSlash(directory), Digest: digest})
	}
	return covered
}

// directoryDigest is the sha256, in lowercase hex, of what go/build's ImportDir reads of directory: each entry's name
// and type, since it matches files by name and passes over a directory, each Go file's keyed header
// (copiedbuild.HeaderKeyed), the bytes steward's whole tree key holds of it, since go/build reads only the header,
// which the header differential proves, and each file of copiedContents' other kinds whole, cgo's sources among them,
// each named by its place below root (copiedWhole). So an added, removed or edited file rejudges its directory, and an
// edit past a Go file's header does not.
func directoryDigest(root string, directory string) (string, error) {
	entries, readError := os.ReadDir(directory)
	if readError != nil {
		return "", readError
	}
	digest := sha256.New()
	for _, entry := range entries {
		name := entry.Name()
		writeParts(digest, []string{name, strconv.FormatUint(uint64(entry.Type()), 10)})
		isGo := strings.HasSuffix(name, ".go")
		if entry.IsDir() {
			continue
		}
		relative, relativeError := filepath.Rel(root, filepath.Join(directory, name))
		if relativeError != nil {
			return "", relativeError
		}
		if !isGo && !copiedWhole(filepath.ToSlash(relative)) {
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
// every file that decides which directories the workspace holds and under which module versions
// (package_walk.MembershipLines), so a module version moving judges every directory again, though the module cache's
// directories are covered by none.
func verdictContext(
	test *testing.T,
	goEnvironment *GoEnvironment,
	workspace project.Workspace,
	settings []string,
) []string {
	test.Helper()
	membership, membershipError := package_walk.MembershipLines(workspace.Root, workspace.ModuleDirectories())
	if membershipError != nil {
		test.Fatalf("the verdict store's context: %v", membershipError)
	}
	return slices.Concat(settings, []string{
		"GOVERSION=" + goEnvironment.value("GOVERSION"),
		"GOROOT=" + goEnvironment.value("GOROOT"),
		"GOPATH=" + goEnvironment.value("GOPATH"),
		"runtime " + runtime.Version(),
		"header span version " + strconv.Itoa(copiedbuild.HeaderSpanVersion),
	}, membership)
}

// keyedByDirectory is covered, Go files each by its slash path and the digest of its whole bytes, as the header
// differential hands them to the verdict store: each file's Digest the sha256 of its own digest and of its directory's
// in directories, which the copy's dry walk recorded of every entry it writes there (coveredGoFiles, recordCopied). The
// copy of go/build hands a whole directory to go/build when any file of it imports "C" (errorCgoFile), and go/build
// reads a `.s` or `.c` file's `//go:build` line and lists a `.syso` file by its name, so a file's verdict turns on its
// siblings of every kind: any entry the copy writes in a directory added, removed or edited judges that directory
// again, and only it (#8036dsv).
func keyedByDirectory(covered []verdict_store.Covered, directories map[string]string) []verdict_store.Covered {
	keyed := make([]verdict_store.Covered, len(covered))
	for index, each := range covered {
		digest := sha256.New()
		// The walk that covered each file recorded it in its directory, so every covered file's directory is there.
		writeParts(digest, []string{each.Digest, directories[path.Dir(each.Path)]})
		keyed[index] = verdict_store.Covered{Path: each.Path, Digest: hex.EncodeToString(digest.Sum(nil))}
	}
	return keyed
}

// copiedWhole reports whether the file at relative, its slash path below cohere's root, is of copiedContents' kinds: a
// name it lists, anywhere or, led by a slash, at the root alone, or an extension it lists.
func copiedWhole(relative string) bool {
	name := path.Base(relative)
	for _, kind := range copiedContents {
		if anchored, isAnchored := strings.CutPrefix(kind, "/"); isAnchored {
			if relative == anchored {
				return true
			}
			continue
		}
		if name == kind || strings.HasPrefix(kind, ".") && strings.HasSuffix(name, kind) {
			return true
		}
	}
	return false
}
