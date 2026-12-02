package load

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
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
// (SharedReads.HeadersUnshared); the header rule's version, since a digest holds each Go file's keyed header; and the
// sha256 of every go.sum and go.work.sum workspace holds, so a module version moving judges every directory again,
// though the module cache's directories are covered by none.
func verdictContext(
	test *testing.T,
	goEnvironment *GoEnvironment,
	workspace project.Workspace,
	settings []string,
) []string {
	test.Helper()
	context := slices.Concat(settings, []string{
		"GOVERSION=" + goEnvironment.value("GOVERSION"),
		"GOROOT=" + goEnvironment.value("GOROOT"),
		"GOPATH=" + goEnvironment.value("GOPATH"),
		"runtime " + runtime.Version(),
		"header span version " + strconv.Itoa(copiedbuild.HeaderSpanVersion),
	})
	sums := []string{filepath.Join(workspace.Root, "go.work.sum")}
	for _, module := range workspace.Modules {
		sums = append(sums, filepath.Join(workspace.Root, filepath.FromSlash(module.Directory), "go.sum"))
	}
	for _, directory := range slices.Concat(workspace.InSubmodule, workspace.Replaced) {
		sums = append(sums, filepath.Join(workspace.Root, filepath.FromSlash(directory), "go.sum"))
	}
	for _, file := range sums {
		fileDigest, absent, readable := moduleFileDigest(file)
		switch {
		case !readable:
			test.Fatalf("%s could not be read for the verdict store's context", file)
		case absent:
			context = append(context, file+" absent")
		default:
			context = append(context, file+" "+hex.EncodeToString(fileDigest[:]))
		}
	}
	return context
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
