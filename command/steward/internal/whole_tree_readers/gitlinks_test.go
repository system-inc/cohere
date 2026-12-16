//go:build unix

package whole_tree_readers

import (
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"

	"github.com/system-inc/cohere/internal/testing/build_inputs"
	"github.com/system-inc/cohere/internal/testing/needs"
)

// gitlinkPackage is the package whose Gitlink a whole tree reader that starts git may read only by path and mode
// (Reader.StartsGit).
const gitlinkPackage = "github.com/system-inc/cohere/internal/go_language/project"

// gitlinkPinReads is each read in files, typed by info, of the field Pin of gitlinkPackage's Gitlink, a gitlink's
// commit, each as its position. A read is any selection of that field, promoted through an embedding or through a
// pointer alike, but the target of a plain assignment, which writes it; a key of a composite literal is no selection
// and writes it too. What reads every field at once, a comparison, a conversion or a value handed to fmt, is not one
// it sees.
func gitlinkPinReads(fileSet *token.FileSet, files []*ast.File, typeInformation *types.Info) []string {
	written := map[*ast.SelectorExpr]bool{}
	for _, file := range files {
		ast.Inspect(file, func(node ast.Node) bool {
			// An op-assignment, `+=` among them, reads its target before it writes it, so only `=` writes alone.
			if assignment, isAssignment := node.(*ast.AssignStmt); isAssignment && assignment.Tok == token.ASSIGN {
				for _, target := range assignment.Lhs {
					if selector, isSelector := ast.Unparen(target).(*ast.SelectorExpr); isSelector {
						written[selector] = true
					}
				}
			}
			return true
		})
	}
	var reads []string
	for selector, selection := range typeInformation.Selections {
		if selection.Kind() != types.FieldVal || written[selector] || !isGitlinkPin(selection.Obj()) {
			continue
		}
		reads = append(reads, fmt.Sprintf("%s: %s", fileSet.Position(selector.Sel.Pos()), types.ExprString(selector)))
	}
	slices.Sort(reads)
	return reads
}

// isGitlinkPin reports whether object is the field Pin of gitlinkPackage's Gitlink, by identity with the field its
// package's own Gitlink declares, so a field named Pin of any other struct is not.
func isGitlinkPin(object types.Object) bool {
	if object.Pkg() == nil || object.Pkg().Path() != gitlinkPackage {
		return false
	}
	gitlink, isTypeName := object.Pkg().Scope().Lookup("Gitlink").(*types.TypeName)
	if !isTypeName {
		return false
	}
	fields, isStruct := gitlink.Type().Underlying().(*types.Struct)
	if !isStruct {
		return false
	}
	for index := range fields.NumFields() {
		if fields.Field(index) == object && fields.Field(index).Name() == "Pin" {
			return true
		}
	}
	return false
}

// A whole tree reader that starts git is keyed on its gitlinks' paths and modes and never their pins
// (Reader.StartsGit), so no keyed reader's test binary holds any code of ours that reads a Gitlink's Pin:
// each package of our module it links, and the reader's own test files, are typed, and every selection of that field
// that isn't a write refuses the list (gitlinkPinReads). The finder reads types, not text, so a Pin read through an
// embedding or a value another package returned is one, and another struct's Pin is not. Its known limit: it sees
// field selections only, so a Gitlink compared with ==, converted to a struct of the same fields, or handed to fmt or
// reflection reads Pin unseen.
func TestNoKeyedWholeTreeReaderReadsAGitlinksPin(test *testing.T) {
	test.Parallel()
	needs.NoRace(test, "its claim is about the reads typed code makes, which one goroutine of ours walks after the "+
		"load, so the detector has no access of ours to judge, while typing every keyed reader's package under it "+
		"took an integration 2m45s (#fk3108s)")
	root, absolutePathError := filepath.Abs(filepath.FromSlash(moduleRoot))
	if absolutePathError != nil {
		test.Fatal(absolutePathError)
	}
	patterns := []string{}
	for _, reader := range Readers {
		if reader.Keyed {
			patterns = append(patterns, "./"+reader.Directory)
			// The load types every file each reader's test binary is built from, which go list names in a process of
			// its own: recorded, so a file added to a package already linked reruns the guard (#tbhxvrw), as the
			// link check records its listing, with the link check's fields so the two share one listing.
			build_inputs.Listing(test, root, readerListedFields, "-test", "./"+reader.Directory)
		}
	}
	loaded, loadError := packages.Load(&packages.Config{
		Mode: packages.LoadAllSyntax | packages.NeedTypesInfo | packages.NeedModule, Dir: root, Tests: true,
		// A package outside the repository is typed by its declarations alone: a read of ours is in our own bodies,
		// and the rest's would only slow the load.
		ParseFile: func(fileSet *token.FileSet, name string, source []byte) (*ast.File, error) {
			file, parseError := parser.ParseFile(fileSet, name, source, parser.SkipObjectResolution|
				parser.ParseComments)
			if file != nil && !strings.HasPrefix(name, root+string(filepath.Separator)) {
				for _, declaration := range file.Decls {
					if function, isFunction := declaration.(*ast.FuncDecl); isFunction {
						function.Body = nil
					}
				}
			}
			return file, parseError
		},
	}, patterns...)
	if loadError != nil {
		test.Fatal(loadError)
	}
	read, seen := 0, map[string]bool{}
	var visit func(listed *packages.Package)
	visit = func(listed *packages.Package) {
		if seen[listed.ID] {
			return
		}
		seen[listed.ID] = true
		for _, imported := range listed.Imports {
			visit(imported)
		}
		// go's generated test main is no file of ours, and its bodies weren't typed.
		if listed.Module == nil || !strings.HasPrefix(listed.Module.Path, "github.com/system-inc/cohere") ||
			isTestMain(listed) {
			return
		}
		// A package of ours that didn't type would be one the guard can't read.
		for _, packageError := range listed.Errors {
			test.Errorf("%s doesn't type, so its reads can't be judged: %v", listed.ID, packageError)
		}
		read += len(listed.Syntax)
		for _, found := range gitlinkPinReads(listed.Fset, listed.Syntax, listed.TypesInfo) {
			test.Errorf("%s, linked by a keyed whole tree reader, reads a gitlink's pin, which its key doesn't hold: "+
				"%s", listed.ID, found)
		}
	}
	for _, listed := range loaded {
		// The test binary's main links each package the binary holds, the reader's own test files among them.
		if isTestMain(listed) {
			visit(listed)
		}
	}
	// A guard that read nothing would pass for the wrong reason.
	if read == 0 {
		test.Fatal("no keyed reader's files were read")
	}
}

// isTestMain reports whether listed is the main go test generates for a package's test binary.
func isTestMain(listed *packages.Package) bool {
	return listed.Name == "main" && strings.HasSuffix(listed.ID, ".test")
}

// checkedPackages imports each package it holds by its path, and no other.
type checkedPackages map[string]*types.Package

func (checked checkedPackages) Import(path string) (*types.Package, error) {
	if found, isChecked := checked[path]; isChecked {
		return found, nil
	}
	return nil, fmt.Errorf("no package %s", path)
}

// The pin finder sees each read of a Gitlink's Pin and nothing else: a read through a value, a pointer, an embedding
// and an op-assignment, and an address taken, while a plain assignment, a composite literal's key and another
// struct's Pin, of the same package or another, are not one.
func TestThePinFinderSeesEachRead(test *testing.T) {
	test.Parallel()
	fileSet := token.NewFileSet()
	check := func(path string, source string, imports types.Importer) (*types.Package, *ast.File, *types.Info) {
		test.Helper()
		file, parseError := parser.ParseFile(fileSet, filepath.Base(path)+".go", source, parser.SkipObjectResolution)
		if parseError != nil {
			test.Fatal(parseError)
		}
		typeInformation := &types.Info{Selections: map[*ast.SelectorExpr]*types.Selection{}}
		checked, checkError := (&types.Config{Importer: imports}).Check(
			path,
			fileSet,
			[]*ast.File{file},
			typeInformation,
		)
		if checkError != nil {
			test.Fatal(checkError)
		}
		return checked, file, typeInformation
	}
	project, _, _ := check(gitlinkPackage, `package project

type Gitlink struct {
	Path string
	Pin  string
}

type Elsewhere struct{ Pin string }
`, importer.Default())
	_, file, typeInformation := check("example.com/planted", `package planted

import "github.com/system-inc/cohere/internal/go_language/project"

type wrapped struct{ project.Gitlink }

type other struct{ Pin string }

func plant(link project.Gitlink, pointer *project.Gitlink, outer wrapped, mine other, there project.Elsewhere) {
	link.Pin = "written"
	(pointer.Pin) = "written"
	_ = project.Gitlink{Pin: "written"}
	mine.Pin = mine.Pin + there.Pin
	link.Pin += "appended"
	address := &pointer.Pin
	_ = []string{link.Path, outer.Pin, *address, link.Pin}
}
`, checkedPackages{gitlinkPackage: project})
	found := gitlinkPinReads(fileSet, []*ast.File{file}, typeInformation)
	want := []string{"planted.go:14:7: link.Pin", "planted.go:15:22: pointer.Pin", "planted.go:16:32: outer.Pin",
		"planted.go:16:52: link.Pin"}
	if !slices.Equal(found, want) {
		test.Errorf("found %q, want %q", found, want)
	}
}
