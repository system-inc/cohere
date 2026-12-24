package check

import (
	"fmt"
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/build_reads"
)

// changedPrefix is the path every package of the changed fixture is under, by its directory's name.
const changedPrefix = "example.com/changed/"

// changedFiles are the changed fixture's packages, each of which but s2 and h differs in one build alone: s1 on
// freebsd, where Inner's Value is an int64, x on linux, where Thing's Count is, and g on windows, where Named gains
// Apple, which sorts before every method of an interface that embeds it. s2 holds s1's Inner in Outer; h returns s2's
// Outer, x's Thing and an unnamed interface embedding g's Named.
var changedFiles = map[string]string{
	"s1/s1_other.go":   "//go:build !freebsd\n\npackage s1\n\ntype Inner struct{ Value int }\n",
	"s1/s1_freebsd.go": "package s1\n\ntype Inner struct{ Value int64 }\n",
	"s2/s2.go":         "package s2\n\nimport \"example.com/changed/s1\"\n\ntype Outer struct{ Held s1.Inner }\n",
	"x/x_other.go":     "//go:build !linux\n\npackage x\n\ntype Thing struct{ Count int }\n",
	"x/x_linux.go":     "package x\n\ntype Thing struct{ Count int64 }\n",
	"g/g_other.go":     "//go:build !windows\n\npackage g\n\ntype Named interface{ Name() string }\n",
	"g/g_windows.go":   "package g\n\ntype Named interface {\n\tName() string\n\tApple()\n}\n",
	"h/h.go": "package h\n\nimport (\n\t\"example.com/changed/g\"\n\t\"example.com/changed/s2\"\n" +
		"\t\"example.com/changed/x\"\n)\n\n" +
		"func Make() s2.Outer { return s2.Outer{} }\n\n" +
		"func Other() x.Thing { return x.Thing{} }\n\n" +
		"func Get() interface {\n\tg.Named\n\tDone()\n} {\n\treturn nil\n}\n",
}

// changedOrder is the fixture's packages by directory, each after every one it imports.
var changedOrder = []string{"s1", "s2", "x", "g", "h"}

// changedUsers are the user packages, each of which reads the fixture one way, by name.
var changedUsers = map[string]string{
	"copied": "import \"example.com/changed/h\"\n\n" +
		"func Copy() any {\n\tvalue := h.Make()\n\tcopied := value\n\treturn copied\n}\n",
	"interfaceMethod": "import \"example.com/changed/h\"\n\nfunc Use() { h.Get().Done() }\n",
	// A user that imports h and reads nothing of it, so a read added to it is all it reads.
	"blank": "import _ \"example.com/changed/h\"\n",
}

// changedPath is the path of the fixture's package in directory.
func changedPath(directory string) string {
	return changedPrefix + directory
}

// changedWorld is one build of the changed fixture: its packages by path, and a memo of them, measured by
// amd64Sizes as a build's memo is.
type changedWorld struct {
	packages map[string]*types.Package
	memo     *ReadsBuild
}

// changedBuild type-checks the fixture for goos, each package from the files goos's build context matches.
func changedBuild(test *testing.T, goos string) changedWorld {
	test.Helper()

	directory := test.TempDir()
	writeFiles(test, directory, changedFiles)
	context := build.Default
	context.GOOS, context.GOARCH, context.CgoEnabled = goos, "amd64", false
	fileSet := token.NewFileSet()
	checked := map[string]*types.Package{}
	configuration := types.Config{Importer: importerFunction(func(path string) (*types.Package, error) {
		if found, isFound := checked[path]; isFound {
			return found, nil
		}
		return nil, fmt.Errorf("no package %s", path)
	})}
	for _, name := range changedOrder {
		packageDirectory := filepath.Join(directory, name)
		entries, readError := os.ReadDir(packageDirectory)
		if readError != nil {
			test.Fatal(readError)
		}
		var files []*ast.File
		for _, entry := range entries {
			matched, matchError := context.MatchFile(packageDirectory, entry.Name())
			if matchError != nil {
				test.Fatal(matchError)
			}
			if !matched {
				continue
			}
			parsed, parseError := parser.ParseFile(fileSet, filepath.Join(packageDirectory, entry.Name()), nil,
				parser.SkipObjectResolution)
			if parseError != nil {
				test.Fatal(parseError)
			}
			files = append(files, parsed)
		}
		checkedPackage, checkError := configuration.Check(changedPath(name), fileSet, files, nil)
		if checkError != nil {
			test.Fatalf("type-checking %s for %s: %v", name, goos, checkError)
		}
		checked[changedPath(name)] = checkedPackage
	}
	return changedWorld{packages: checked, memo: measuredReadsBuild()}
}

// changedRestoring is the user package named user checked over host, the darwin build, its reads recorded from its
// type information and syntax, as the run records them.
func changedRestoring(test *testing.T, host changedWorld, user string) Restoring {
	test.Helper()

	fileSet := token.NewFileSet()
	file, parseError := parser.ParseFile(fileSet, "user.go", "package user\n\n"+changedUsers[user],
		parser.SkipObjectResolution|parser.ParseComments)
	if parseError != nil {
		test.Fatal(parseError)
	}
	typeInformation := &types.Info{
		Types:      map[ast.Expr]types.TypeAndValue{},
		Uses:       map[*ast.Ident]types.Object{},
		Defs:       map[*ast.Ident]types.Object{},
		Selections: map[*ast.SelectorExpr]*types.Selection{},
		Implicits:  map[ast.Node]types.Object{},
		Instances:  map[*ast.Ident]types.Instance{},
	}
	configuration := types.Config{Importer: importerFunction(func(path string) (*types.Package, error) {
		if found, isFound := host.packages[path]; isFound {
			return found, nil
		}
		return nil, fmt.Errorf("no package %s", path)
	})}
	checked, checkError := configuration.Check(changedPath("user"), fileSet, []*ast.File{file}, typeInformation)
	if checkError != nil {
		test.Fatalf("type-checking the %s user on the host: %v", user, checkError)
	}
	reads := &build_reads.Reads{}
	reads.RecordTypes(checked, typeInformation, []*ast.File{file})
	imports := make([]string, 0, len(checked.Imports()))
	for _, imported := range checked.Imports() {
		imports = append(imports, imported.Path())
	}
	return Restoring{Path: checked.Path(), Imports: imports, Reads: reads}
}

// methodOfGet is the method named name of the unnamed interface h's Get returns in world.
func methodOfGet(test *testing.T, world changedWorld, name string) types.Object {
	test.Helper()

	get, isFunction := world.packages[changedPath("h")].Scope().Lookup("Get").(*types.Func)
	if !isFunction {
		test.Fatal("h declares no function Get")
	}
	method, _, _ := types.LookupFieldOrMethod(get.Signature().Results().At(0).Type(), false, get.Pkg(), name)
	if method == nil {
		test.Fatalf("what Get returns has no method %s", name)
	}
	return method
}

// A verdict holds over a build that changes a package its user never reads and fails over one that changes what it
// does: x on linux leaves copied, which copies the Outer h's Make returns, holding, and s1 on freebsd, whose Inner
// Outer holds, fails it though copied imports h alone. An interface method's user reads g, whose Named gains a method
// on windows, by the interface's own type. It moves Done's objectpath too, so a use of Done alone fails there with
// nothing else of the fixture changed: the counterpart reads g, which its owner h does not declare.
func TestAVerdictFailsOnlyOverAChangeItsUserReads(test *testing.T) {
	test.Parallel()

	host := changedBuild(test, "darwin")
	for _, step := range []struct {
		user    string
		goos    string
		changed string
		want    string
		read    func(reads *build_reads.Reads)
	}{
		{"copied", "linux", "x", "", nil},
		{"copied", "freebsd", "s1", "T object " + changedPath("s2") + ".Outer renders differently", nil},
		{"interfaceMethod", "linux", "x", "", nil},
		{"interfaceMethod", "windows", "g", "T object " + changedPath("g") +
			".Named: what it declares differs", nil},
		{"blank", "windows", "g", "T object " + changedPath("h") + ".Done: the build's " +
			changedPath("h") + " has no Get.RA0.M0", func(reads *build_reads.Reads) {
			reads.AddUse(methodOfGet(test, host, "Done"), build_reads.UseMember)
		}},
	} {
		restoring := changedRestoring(test, host, step.user)
		if step.read != nil {
			step.read(restoring.Reads)
		}
		built := changedBuild(test, step.goos)
		changed := changedPath(step.changed)
		if slices.Equal(exportRendering(host.packages[changed]), exportRendering(built.packages[changed])) {
			test.Fatalf("%s renders alike on %s, so the build changes nothing", step.changed, step.goos)
		}
		holds, why := TypesHold(restoring, maps.Clone(built.packages), nil, host.memo, built.memo)
		if holds != (step.want == "") || why != step.want {
			test.Errorf("%s on %s: want %t, %q, got %t, %q", step.user, step.goos, step.want == "", step.want, holds,
				why)
		}
	}
}
