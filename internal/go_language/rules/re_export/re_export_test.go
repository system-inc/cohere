package re_export_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/rule"
	"github.com/system-inc/cohere/internal/go_language/rules/re_export"
)

// upstreamSource is the package every case re-exports from, another package than the one checked: a name spelled
// with an initialism and the same name spelled as words, of each kind, and the functions and values a conversion, a
// call or a longer chain reads through.
const upstreamSource = `package upstream

type JSONValue struct{}

type JsonValue struct{}

type Box[Item any] struct{ item Item }

type Entry[Key comparable, Value comparable] struct {
	key   Key
	value Value
}

const MaxID = 3

const MaxId = 4

const MinID = 1

var HomeURL = "home"

var HomeUrl = "home"

var Default = Record{}

type Record struct{ Field int }

func Identity(value string) string { return value }

func Parse() {}

func Load() {}

func Pair() (int, int) { return 1, 2 }
`

// declarationCases are each shape of the fact both ways: the source of a package that imports upstream, the name a
// declaration of it spells, and whether that declaration is a re-export.
var declarationCases = []struct {
	label  string
	source string
	name   string
	want   bool
}{
	{"an alias of the same name", "type JSONValue = upstream.JSONValue", "JSONValue", true},
	{"an alias of another name", "type JSONValue = upstream.JsonValue", "JSONValue", false},
	{"an alias in parentheses", "type JSONValue = (upstream.JSONValue)", "JSONValue", false},
	{"a generic alias passing its parameter through", "type Box[Item any] = upstream.Box[Item]", "Box", true},
	{"a generic alias passing its parameters through",
		"type Entry[Key comparable, Value comparable] = upstream.Entry[Key, Value]", "Entry", true},
	{"a generic alias of another name", "type Container[Item any] = upstream.Box[Item]", "Container", false},
	{"a generic alias of a fixed instance", "type Box[Item any] = upstream.Box[int]", "Box", false},
	{"a generic alias swapping its parameters",
		"type Entry[Key comparable, Value comparable] = upstream.Entry[Value, Key]", "Entry", false},
	{"a generic alias passing one parameter twice",
		"type Entry[Key comparable, Value comparable] = upstream.Entry[Key, Key]", "Entry", false},
	{"a generic alias fixing one argument", "type Entry[Key comparable] = upstream.Entry[Key, int]", "Entry", false},
	{"a generic alias with a parameter it passes no instance",
		"type Box[Item any, Extra any] = upstream.Box[Item]", "Box", false},
	{"a generic alias in parentheses", "type Box[Item any] = (upstream.Box[Item])", "Box", false},
	{"an alias of an instance", "type Box = upstream.Box[int]", "Box", false},
	{"a type definition", "type JSONValue upstream.JSONValue", "JSONValue", false},
	{"a constant of the same name", "const MaxID = upstream.MaxID", "MaxID", true},
	{"a constant of another name", "const MaxID = upstream.MaxId", "MaxID", false},
	{"a constant through a conversion", "const MaxID = int(upstream.MaxID)", "MaxID", false},
	{"a constant in parentheses", "const MaxID = (upstream.MaxID)", "MaxID", false},
	{"a constant with its type written", "const MaxID int = upstream.MaxID", "MaxID", false},
	{"a variable of the same name", "var HomeURL = upstream.HomeURL", "HomeURL", true},
	{"a variable of another name", "var HomeURL = upstream.HomeUrl", "HomeURL", false},
	{"a variable through a call", "var HomeURL = upstream.Identity(upstream.HomeURL)", "HomeURL", false},
	{"a variable with its type written", "var HomeURL string = upstream.HomeURL", "HomeURL", false},
	{"a variable holding a constant", "var MaxID = upstream.MaxID", "MaxID", false},
	{"a variable holding a function of the same name", "var Parse = upstream.Parse", "Parse", true},
	{"a variable holding a function of another name", "var Parse = upstream.Load", "Parse", false},
	{"a variable holding a function's result", "var Parse = upstream.Identity(\"\")", "Parse", false},
	{"a variable through a longer chain", "var Field = upstream.Default.Field", "Field", false},
	{"a variable among a call's results", "var MaxID, MinID = upstream.Pair()", "MinID", false},
	{"the second of two names, each its own", "const MinID, MaxID = upstream.MinID, upstream.MaxID", "MaxID", true},
	{"the first of two names, the second its own", "const MaxId, MaxID = upstream.MinID, upstream.MaxID", "MaxId",
		false},
	{"a constant repeating its group's values", "const (\n\tMaxID = upstream.MaxID\n\tMinID\n)", "MinID", false},
	{"a constant inside a function", "func local() int {\n\tconst MaxID = upstream.MaxID\n\treturn MaxID\n}", "MaxID",
		false},
}

// Every shape of a re-export is one, and every shape around it, renamed, wrapped, typed, local or reached through
// more than one selector, is not.
func TestDeclaresReadsTheWholeRightSide(test *testing.T) {
	test.Parallel()
	for _, each := range declarationCases {
		test.Run(each.label, func(test *testing.T) {
			test.Parallel()
			context := checkedContextOf(test, "package reexports\n\nimport \"upstream\"\n\n"+each.source+"\n")
			identifier := declaringIdentifier(test, context, each.name)
			if got := re_export.Declares(context, identifier); got != each.want {
				test.Errorf("Declares(%s) = %v, want %v, for %q", each.name, got, each.want, each.source)
			}
		})
	}
}

// A qualified identifier never names an object of the package it is written in when the package type-checks, so the
// test writes what a package importing itself would hold: the selector's object is the declaration's own. The
// object's package is the one checked, whose names are judged where they stand, so it is no re-export. A rule that
// accepted it would leave a name of ours unreported here and judged nowhere.
func TestAnObjectOfTheCheckedPackageIsNoReExport(test *testing.T) {
	test.Parallel()
	context := checkedContextOf(test, "package reexports\n\nimport \"upstream\"\n\nconst MaxID = upstream.MaxID\n")
	identifier := declaringIdentifier(test, context, "MaxID")
	if !re_export.Declares(context, identifier) {
		test.Fatal("the same declaration naming upstream's MaxID reads as no re-export, so the case proves nothing")
	}
	for used := range context.TypeInformation.Uses {
		if used.Name == "MaxID" {
			context.TypeInformation.Uses[used] = context.TypeInformation.Defs[identifier]
		}
	}
	if re_export.Declares(context, identifier) {
		test.Error("a declaration selecting an object of its own package reads as a re-export")
	}
}

// An identifier that uses a name declares nothing, so it re-exports nothing.
func TestAUseIsNoReExport(test *testing.T) {
	test.Parallel()
	context := checkedContextOf(test, "package reexports\n\nimport \"upstream\"\n\nconst MaxID = upstream.MaxID\n")
	for used := range context.TypeInformation.Uses {
		if re_export.Declares(context, used) {
			test.Errorf("the use %s reads as a re-export", used.Name)
		}
	}
}

// checkedContextOf is a context holding source parsed and type-checked as one package, which may import upstream.
func checkedContextOf(test *testing.T, source string) *rule.Context {
	test.Helper()
	fileSet := token.NewFileSet()
	upstreamFile := parse(test, fileSet, "upstream.go", upstreamSource)
	upstream, upstreamError := (&types.Config{}).Check("upstream", fileSet, []*ast.File{upstreamFile}, nil)
	if upstreamError != nil {
		test.Fatalf("checking upstream: %v", upstreamError)
	}
	file := parse(test, fileSet, "case.go", source)
	typeInformation := &types.Info{Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}}
	configuration := &types.Config{Importer: upstreamImporter{upstream: upstream}}
	checked, checkError := configuration.Check("reexports", fileSet, []*ast.File{file}, typeInformation)
	if checkError != nil {
		test.Fatalf("checking the case: %v", checkError)
	}
	return &rule.Context{Package: checked, TypeInformation: typeInformation, FileSet: fileSet, Files: []*ast.File{file}}
}

func parse(test *testing.T, fileSet *token.FileSet, name string, source string) *ast.File {
	test.Helper()
	file, parseError := parser.ParseFile(fileSet, name, source, parser.ParseComments)
	if parseError != nil {
		test.Fatalf("parsing %s: %v", name, parseError)
	}
	return file
}

// declaringIdentifier is the identifier that declares name in the context's file.
func declaringIdentifier(test *testing.T, context *rule.Context, name string) *ast.Ident {
	test.Helper()
	for identifier, object := range context.TypeInformation.Defs {
		if identifier.Name == name && object != nil {
			return identifier
		}
	}
	test.Fatalf("nothing declares %s", name)
	return nil
}

// upstreamImporter hands the case upstream, the one package it may import, and refuses any other, so the test reads
// no export data off the machine.
type upstreamImporter struct{ upstream *types.Package }

func (importer upstreamImporter) Import(path string) (*types.Package, error) {
	if path != importer.upstream.Path() {
		return nil, fmt.Errorf("the case may import only upstream, not %s", path)
	}
	return importer.upstream, nil
}
