// Package deprecated_use is staticcheck's SA1019, a use of a deprecated function, variable, constant, type, field or
// package of another package, ported as a check on syntax that reports through the kit every port of staticcheck
// shares.
//
// It is translated, not copied, from honnef.co/go/tools@v0.8.1 staticcheck/sa1019/sa1019.go, whose logic it keeps and
// whose messages it reports word for word, where staticcheck's report puts them: over a selector, or over its name
// alone when it selects from a type, over a struct literal's key, and over an import's path. It reads what is
// deprecated from staticcheck's deprecated facts, which cross from every dependency, and which file a generator made
// from staticcheck's generated pass, keyed by the name a file was parsed from, both read through the context's
// ResultOf, since its listener requires both passes. It reads the standard library's deprecations, with the Go
// version each came in, from honnef.co/go/tools/knowledge, a table of data rather than framework, allowed in this
// wave and to be ported with the rest of knowledge later. It names a selector with staticcheck_code.SelectorName, asks
// staticcheck_report.StandardLibraryVersion where the original asks code.StdlibVersion, and reports through
// staticcheck_report.Report, each the port of the one the original calls, proven against it beside it.
//
// The original keeps state across its walk of every node of the package: the function declaration it is in, whose
// own deprecation lets it use deprecated objects, is cleared only at a file's start and replaced only at the next
// declaration, so a package-level variable after a deprecated function in its file is judged as if inside it, and its
// use of a deprecated object is missed. The port keeps no state: it reads the package-level declaration a node is in
// off the node's ancestors, so each declaration is judged by its own (#zvwfe26), and departs from the original there
// twice. A package-level declaration after a deprecated function or method is judged by its own, which the differences
// fixture's records hold in after_deprecated.go and shapes.go. And a deprecated constant, variable or type may use
// deprecated objects, as a deprecated function may, where the original exempts only a function and reports such a
// declaration's own use, as a deprecated re-export of another package's deprecated name makes (#cvbx8qq); the records
// hold it in deprecated_declarations.go. Like the original, it misses dot-imported objects, and leaves alone a
// deprecated object of the standard library its knowledge does not date. The registry runs the port in the original's
// place, under its name, and the original stays only as the oracle: the parity tests beside this file run both over
// the same modules, and the two differ nowhere else they hold.
package deprecated_use

import (
	"fmt"
	"go/ast"
	"go/types"
	"go/version"
	"strings"

	"golang.org/x/tools/go/analysis"
	"honnef.co/go/tools/analysis/facts/deprecated"
	"honnef.co/go/tools/analysis/facts/generated"
	"honnef.co/go/tools/knowledge"

	"github.com/system-inc/cohere/internal/go_language/build_reads"
	"github.com/system-inc/cohere/internal/go_language/rule"
	"github.com/system-inc/cohere/internal/go_language/rules/dispatch"
	"github.com/system-inc/cohere/internal/go_language/rules/staticcheck_code"
	"github.com/system-inc/cohere/internal/go_language/rules/staticcheck_report"
)

// protobufPath is the deprecated protobuf package that code protoc-gen-go generated may import, which is left alone
// there, since the code cannot choose.
const protobufPath = "github.com/golang/protobuf/proto"

// Listener is what the port hears of each package from the dispatcher: every selector, composite literal and import,
// in preorder, with its ancestors, each file on its own, since nothing is kept from one node to the next. It requires
// staticcheck's deprecated pass, whose facts say what is deprecated, and its generated pass, which says which
// generator made a file.
var Listener = rule.Listener{
	Requires:  []*analysis.Analyzer{deprecated.Analyzer, generated.Analyzer},
	FileLocal: true,
	Nodes:     []ast.Node{(*ast.SelectorExpr)(nil), (*ast.CompositeLit)(nil), (*ast.ImportSpec)(nil)},
	Node:      Check,
}

// Analyzer is the rule's own analyzer, reporting what the dispatcher's walk found for Listener under the original's
// name, so the rule, its settings and every `//cohere:ignore` naming it read the same once the port takes the
// original's place.
var Analyzer = dispatch.RuleAnalyzer(
	rule.Namespace+"SA1019",
	"SA1019",
	"Flags a use of a deprecated function, variable, constant, field or package: staticcheck's SA1019, ported "+
		"as a check on syntax.",
	&Listener,
)

// Check judges one node of the walk, stack its ancestors: a selector, struct literal or import that reaches a
// deprecated object or package of another package, but the package's own tests, is reported, unless the package-level
// declaration it is in is itself deprecated, or the standard library's deprecation came after the version the code
// targets.
func Check(context *rule.Context, node ast.Node, stack []ast.Node) {
	deprecations, isDeprecations := context.ResultOf(deprecated.Analyzer).(deprecated.Result)
	generators, isGenerators := context.ResultOf(generated.Analyzer).(map[string]generated.Generator)
	if !isDeprecations || !isGenerators {
		// Invariant: the dispatcher hands every check the results of what its listener requires, of the types they
		// declare.
		panic("deprecated_use: a required pass's result is missing")
	}
	switch node := node.(type) {
	case *ast.SelectorExpr:
		checkSelector(context, deprecations, node, enclosingDeclaration(context, stack))
	case *ast.CompositeLit:
		checkStructKeys(context, deprecations, node, enclosingDeclaration(context, stack))
	case *ast.ImportSpec:
		checkImport(context, deprecations, generators, node)
	default:
		// Invariant: the dispatcher hands Node only the kinds Listener lists.
		panic("deprecated_use: the dispatcher handed over a node of a kind the listener does not list")
	}
}

// enclosingDeclaration is what the package-level declaration a node is in declares, read off stack, its ancestors: a
// function's or method's name, or the names of the constant, variable or type specification, or nil for a node of an
// import. The file's child is the declaration, and a group's child the specification, whose names share its doc and so
// its deprecation.
func enclosingDeclaration(context *rule.Context, stack []ast.Node) []types.Object {
	if len(stack) < 2 {
		return nil
	}
	switch declaration := stack[1].(type) {
	case *ast.FuncDecl:
		return []types.Object{context.TypeInformation.ObjectOf(declaration.Name)}
	case *ast.GenDecl:
		if len(stack) < 3 {
			return nil
		}
		switch specification := stack[2].(type) {
		case *ast.ValueSpec:
			objects := make([]types.Object, 0, len(specification.Names))
			for _, name := range specification.Names {
				objects = append(objects, context.TypeInformation.ObjectOf(name))
			}
			return objects
		case *ast.TypeSpec:
			return []types.Object{context.TypeInformation.ObjectOf(specification.Name)}
		}
	}
	return nil
}

// checkSelector judges what selector selects: a deprecated object of another package, one that is not the package's
// own tests', is reported over the selector, or over its name alone when it selects from a type.
func checkSelector(context *rule.Context, deprecations deprecated.Result, selector *ast.SelectorExpr,
	enclosing []types.Object) {
	object := context.TypeInformation.ObjectOf(selector.Sel)
	// A method of an instantiated generic type is deprecated as its generic origin is.
	if function, isFunction := object.(*types.Func); isFunction {
		object = function.Origin()
	}
	// A package may use its own deprecated objects, and the universe has none.
	if object.Pkg() == nil || object.Pkg() == context.Package {
		return
	}
	if isOwnTests(context.Package.Path(), object.Pkg().Path()) {
		return
	}
	reported := ast.Node(selector)
	if context.TypeInformation.Types[selector.X].IsType() {
		reported = selector.Sel
	}
	if deprecation, isDeprecated := deprecationOf(context, deprecations, object); isDeprecated {
		judge(context, deprecations, deprecation, reported, staticcheck_code.SelectorName(context, selector),
			object.Pkg().Path(), enclosing)
	}
}

// checkStructKeys judges each key of a struct literal as a selector of the literal's type, `T{Field: v}` as
// `T.Field`. A literal of any other type, a map's or a slice's, is left alone, and the keys stop at the first element
// that is not a key and value.
func checkStructKeys(context *rule.Context, deprecations deprecated.Result, literal *ast.CompositeLit,
	enclosing []types.Object) {
	literalType := context.TypeInformation.Types[literal.Type]
	if !literalType.IsType() {
		return
	}
	if _, isStruct := literalType.Type.Underlying().(*types.Struct); !isStruct {
		return
	}
	for _, element := range literal.Elts {
		pair, isPair := element.(*ast.KeyValueExpr)
		if !isPair {
			return
		}
		key, isName := pair.Key.(*ast.Ident)
		if !isName {
			return
		}
		checkSelector(context, deprecations, &ast.SelectorExpr{X: literal.Type, Sel: key}, enclosing)
	}
}

// checkImport judges one import: a deprecated package is reported over its path, unless it is the package's own
// under test, or protobuf's deprecated package imported by code protoc-gen-go generated.
func checkImport(
	context *rule.Context,
	deprecations deprecated.Result,
	generators map[string]generated.Generator,
	specification *ast.ImportSpec,
) {
	var name types.Object
	if specification.Name != nil {
		name = context.TypeInformation.ObjectOf(specification.Name)
	} else {
		name = context.TypeInformation.Implicits[specification]
	}
	packageName, isPackageName := name.(*types.PkgName)
	if !isPackageName {
		// Invariant: the type checker records every import of a package that type-checks as a package name, and
		// staticcheck's assertion panics on one it did not.
		panic(fmt.Sprintf("deprecated_use: the import of %s has no package name", specification.Path.Value))
	}
	quoted := specification.Path.Value
	path := quoted[1 : len(quoted)-1]
	deprecation, isDeprecated := packageDeprecationOf(context, deprecations, packageName.Imported())
	if !isDeprecated {
		return
	}
	if path == protobufPath {
		parsed := context.FileSet.PositionFor(specification.Path.Pos(), false)
		// A file no generator made reads as Unknown, which is not protoc-gen-go.
		if generators[parsed.Filename] == generated.ProtocGenGo {
			return
		}
	}
	if isOwnTests(context.Package.Path(), path) {
		return
	}
	judge(context, deprecations, deprecation, specification.Path, path, path, nil)
}

// deprecationOf is the deprecation of object, another package's, in deprecations, and whether it is deprecated. The
// question and its answer, the deprecation's message or none, are recorded in the context's reads: the deprecated
// facts' result gathers every fact of the import closure, which no fact read of the package records (#b2t9xmf).
func deprecationOf(
	context *rule.Context,
	deprecations deprecated.Result,
	object types.Object,
) (*deprecated.IsDeprecated, bool) {
	deprecation, isDeprecated := deprecations.Objects[object]
	recordDeprecation(context, object, object.Pkg(), deprecation, isDeprecated)
	return deprecation, isDeprecated
}

// packageDeprecationOf is deprecationOf for an imported package itself.
func packageDeprecationOf(
	context *rule.Context,
	deprecations deprecated.Result,
	imported *types.Package,
) (*deprecated.IsDeprecated, bool) {
	deprecation, isDeprecated := deprecations.Packages[imported]
	recordDeprecation(context, nil, imported, deprecation, isDeprecated)
	return deprecation, isDeprecated
}

// recordDeprecation records in the context's reads whether subject, an object of owner, or owner itself when subject
// is nil, is deprecated, and with what message.
func recordDeprecation(
	context *rule.Context,
	subject types.Object,
	owner *types.Package,
	deprecation *deprecated.IsDeprecated,
	isDeprecated bool,
) {
	lookup := build_reads.Lookup{Query: build_reads.QueryDeprecated, Path: owner.Path(), Subject: subject,
		Found: isDeprecated}
	if isDeprecated {
		lookup.Text = deprecation.Msg
	}
	context.Reads().AddLookup(lookup)
}

// isOwnTests is whether the package at packagePath may use what the package at usedPath declares as its own: foo's
// external tests, foo_test, use foo, and foo.test, the main package `go test` generates, uses foo and foo_test.
func isOwnTests(packagePath string, usedPath string) bool {
	return strings.TrimSuffix(packagePath, "_test") == usedPath ||
		strings.TrimSuffix(packagePath, ".test") == usedPath ||
		strings.TrimSuffix(packagePath, ".test") == strings.TrimSuffix(usedPath, "_test")
}

// judge reports the use at node of name, deprecated as deprecation, of the package at packagePath, unless enclosing,
// what the package-level declaration it is in declares, is deprecated itself, or the standard library deprecated it
// after the version the code targets, or deprecated it without knowledge to date it.
func judge(
	context *rule.Context,
	deprecations deprecated.Result,
	deprecation *deprecated.IsDeprecated,
	node ast.Node,
	name string,
	packagePath string,
	enclosing []types.Object,
) {
	standard, isKnown := knowledge.StdlibDeprecations[name]
	// The standard library has no dot in its paths, the best guess there is, since nothing names its packages. An
	// undated deprecation there may have come after the version the code targets, so it is left alone.
	if !isKnown && !strings.Contains(packagePath, ".") {
		return
	}
	// Only the version that deprecated the object is compared, not when its alternative came, so a finding does not
	// hang on the Go the check runs under.
	if isKnown &&
		version.Compare(staticcheck_report.StandardLibraryVersion(context, node), standard.DeprecatedSince) == -1 {
		return
	}
	// A deprecated function, constant, variable or type may use deprecated objects. Whether enclosing, the package's
	// own, is deprecated is read off the package's own syntax, so it is no read of another package.
	for _, declared := range enclosing {
		if _, isDeprecated := deprecations.Objects[declared]; isDeprecated {
			return
		}
	}
	if !isKnown {
		staticcheck_report.Report(context, node, fmt.Sprintf("%s is deprecated: %s", name, deprecation.Msg))
		return
	}
	switch standard.AlternativeAvailableSince {
	case knowledge.DeprecatedNeverUse:
		staticcheck_report.Report(context, node, fmt.Sprintf(
			"%s has been deprecated since %s because it shouldn't be used: %s",
			name, goVersion(standard.DeprecatedSince), deprecation.Msg))
	case standard.DeprecatedSince, knowledge.DeprecatedUseNoLonger:
		staticcheck_report.Report(context, node, fmt.Sprintf("%s has been deprecated since %s: %s",
			name, goVersion(standard.DeprecatedSince), deprecation.Msg))
	default:
		staticcheck_report.Report(context, node, fmt.Sprintf(
			"%s has been deprecated since %s and an alternative has been available since %s: %s",
			name, goVersion(standard.DeprecatedSince), goVersion(standard.AlternativeAvailableSince), deprecation.Msg))
	}
}

// goVersion is version, such as "go1.6", as the messages write it, "Go 1.6".
func goVersion(version string) string {
	return "Go " + strings.TrimPrefix(version, "go")
}
