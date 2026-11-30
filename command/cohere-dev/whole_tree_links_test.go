//go:build unix

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/build_inputs"
)

// linkPackages are the packages whose functions make a link on the file system, and linkFunctions those functions.
var (
	linkPackages  = []string{"os", "syscall", "golang.org/x/sys/unix"}
	linkFunctions = []string{"Symlink", "Link", "Symlinkat", "Linkat"}
)

// linkMakers is each reference in file to a function that makes a link on the file system (linkFunctions of
// linkPackages), through whatever name file imports its package as, a call or a value alike, each as its position. A
// dot import of a link package is one itself: its functions would be spelled bare, which reading syntax alone can't
// tell from a function of the file's own, so it's refused outright rather than resolved.
func linkMakers(fileSet *token.FileSet, file *ast.File) []string {
	names := map[string]bool{}
	var found []string
	for _, imported := range file.Imports {
		importPath, unquoteError := strconv.Unquote(imported.Path.Value)
		if unquoteError != nil || !slices.Contains(linkPackages, importPath) {
			continue
		}
		name := importPath[strings.LastIndex(importPath, "/")+1:]
		if imported.Name != nil {
			name = imported.Name.Name
		}
		if name == "." {
			found = append(found, fmt.Sprintf("%s: a dot import of %s", fileSet.Position(imported.Pos()), importPath))
			continue
		}
		names[name] = true
	}
	ast.Inspect(file, func(node ast.Node) bool {
		selector, isSelector := node.(*ast.SelectorExpr)
		if !isSelector {
			return true
		}
		if receiver, isName := selector.X.(*ast.Ident); isName && names[receiver.Name] &&
			slices.Contains(linkFunctions, selector.Sel.Name) {
			found = append(found, fmt.Sprintf("%s: %s.%s", fileSet.Position(selector.Pos()), receiver.Name,
				selector.Sel.Name))
		}
		return true
	})
	return found
}

// A link a keyed reader's test makes inside its temporary root and reads through would pass the proof wherever it
// points, the tree's unjudged files or an unpinned module among them, since a read is judged by the path its test log
// names and the testing package removes a test's t.TempDir before anything could walk it (#a7n5308). So no keyed
// reader's test binary holds any code of ours that makes one: each package of our module it links, and the reader's
// own test files, are read for a reference to a link-making function (linkMakers), and any refuses the list. Only our
// module's code is read: a third-party package a reader links could make a link unseen. None of the keyed readers
// links one that does today, and a reader that comes to needs its own reading here before it's keyed.
func TestNoKeyedWholeTreeReaderCanMakeALink(test *testing.T) {
	test.Parallel()
	root, absolutePathError := filepath.Abs(filepath.Join("..", ".."))
	if absolutePathError != nil {
		test.Fatal(absolutePathError)
	}
	read := 0
	for _, reader := range wholeTreeReaders {
		if !reader.keyed {
			continue
		}
		// The listing names every file the reader's test binary is built from, which the check below reads: recorded,
		// so an edit to one reruns it.
		build_inputs.Record(test, root, "-test", "./"+reader.directory)
		listing := exec.Command("go", "list", "-deps", "-test", "-json=Dir,Standard,Module,GoFiles,TestGoFiles,"+
			"XTestGoFiles", "./"+reader.directory)
		listing.Dir = root
		output, listError := listing.Output()
		if listError != nil {
			test.Fatalf("listing %s's test binary: %v", reader.directory, listError)
		}
		decoder := json.NewDecoder(bytes.NewReader(output))
		for {
			var listed struct {
				Directory                          string `json:"Dir"`
				Standard                           bool
				Module                             *struct{ Path string }
				GoFiles, TestGoFiles, XTestGoFiles []string
			}
			if decodeError := decoder.Decode(&listed); errors.Is(decodeError, io.EOF) {
				break
			} else if decodeError != nil {
				test.Fatal(decodeError)
			}
			if listed.Standard || listed.Module == nil || !strings.HasPrefix(listed.Module.Path,
				"github.com/system-inc/cohere") {
				continue
			}
			files := listed.GoFiles
			// Only the reader's own package links its tests; every other package go list names its test files of too.
			if listed.Directory == filepath.Join(root, filepath.FromSlash(reader.directory)) {
				files = slices.Concat(files, listed.TestGoFiles, listed.XTestGoFiles)
			}
			for _, name := range files {
				// A test main go generates is named by its path in the build cache: go's own, not ours.
				if filepath.IsAbs(name) {
					continue
				}
				fileSet := token.NewFileSet()
				file, parseError := parser.ParseFile(fileSet, filepath.Join(listed.Directory, name), nil,
					parser.SkipObjectResolution)
				if parseError != nil {
					test.Fatal(parseError)
				}
				read++
				for _, found := range linkMakers(fileSet, file) {
					test.Errorf("%s's test binary makes a link, which its proof can't follow: %s", reader.directory,
						found)
				}
			}
		}
	}
	// A guard that read nothing would pass for the wrong reason.
	if read == 0 {
		test.Fatal("no keyed reader's files were read")
	}
}

// The link finder sees each spelling of a link-making function and nothing else: a call through the package's own name
// or a name of the file's own, unix's, one taken as a value, and a dot import of a link package, while a function of
// the same name on another package, and a link-making name on a value that isn't the package, are not one.
func TestTheLinkFinderSeesEachSpelling(test *testing.T) {
	test.Parallel()
	source := `package planted

import (
	"os"
	files "os"
	"golang.org/x/sys/unix"
	other "example.com/other"
	. "syscall"
)

func plant(value interface{ Symlink(string, string) error }) {
	_ = os.Symlink("a", "b")
	_ = files.Link("a", "b")
	_ = unix.Linkat(0, "a", 0, "b", 0)
	makes := os.Symlink
	_ = makes
	_ = other.Symlink("a", "b")
	_ = value.Symlink("a", "b")
	_ = os.Readlink
	_ = Symlink
}
`
	fileSet := token.NewFileSet()
	file, parseError := parser.ParseFile(fileSet, "planted.go", source, parser.SkipObjectResolution)
	if parseError != nil {
		test.Fatal(parseError)
	}
	found := linkMakers(fileSet, file)
	want := []string{"planted.go:8:2: a dot import of syscall", "planted.go:12:6: os.Symlink",
		"planted.go:13:6: files.Link", "planted.go:14:6: unix.Linkat", "planted.go:15:11: os.Symlink"}
	if !slices.Equal(found, want) {
		test.Errorf("found %q, want %q", found, want)
	}
}
