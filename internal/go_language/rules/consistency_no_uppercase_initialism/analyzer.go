// Package consistency_no_uppercase_initialism is cohere-go's rule that an initialism in a name is spelled as a
// word.
//
// We write an initialism the way we write any other word in a name, capitalized at its first letter only:
// `Url`, `Id`, `Json`, `Http`. A run of capitals hides where one word ends and the next begins (`JSONEncoder`), and a
// name spelled one way here and the other way there (`userID`, `userId`) is two names to search for. Go's convention,
// and staticcheck's ST1003, ask for the opposite, so ST1003's initialism check is off and this rule speaks for
// ours instead.
//
// What is someone else's keeps its spelling: a name the code only uses, a package name, a method whose name an
// interface of another package fixes, a name a //go:linkname or cgo //export directive fixes, an Example function,
// whose name is go doc's reference to what it documents, a screaming snake case name, which
// consistency-no-screaming-snake-case judges, and a package-level alias, constant or variable that re-exports another
// package's object under its own name (internal/go_language/rules/re_export), which is judged where that object is
// declared. An interface is seen when its package is in this package's import
// graph, so a method fixed by an interface of a package nothing here imports, such as a MarshalJSON in a package that
// never imports encoding/json, is judged as ours.
package consistency_no_uppercase_initialism

import (
	"go/ast"
	"go/types"
	"strings"
	"unicode"

	"golang.org/x/tools/go/analysis"

	"github.com/system-inc/cohere/internal/go_language/rule"
	"github.com/system-inc/cohere/internal/go_language/rules/declared_ownership"
	"github.com/system-inc/cohere/internal/go_language/rules/dispatch"
	"github.com/system-inc/cohere/internal/go_language/rules/re_export"
	"github.com/system-inc/cohere/internal/text_rules/word_casing"
	"github.com/system-inc/cohere/policy"
)

// Name is what a finding of this rule prints.
const Name = "cohere-go/consistency-no-uppercase-initialism"

// listener reads the package's directed names as the syntax dispatcher's walk enters its first file, and whether each
// file is a test, and hears every identifier and type switch of the walk.
var listener = rule.Listener{
	FileEnter: enterFile,
	Nodes:     []ast.Node{(*ast.Ident)(nil), (*ast.TypeSwitchStmt)(nil)},
	Node:      judgeNode,
}

// analyzerName and doc are the rule's analyzer's name and documentation, the same on every analyzer built for it.
const (
	analyzerName = "consistency_no_uppercase_initialism"
	doc          = "Flags a declared name holding an initialism of two or more capitals, userID, ParseURL, " +
		"JSONEncoder or ID, and suggests it spelled as a word, userId, ParseUrl, JsonEncoder, Id, since we " +
		"capitalize only an initialism's first letter. Where the name's words split is a guess, ABCart's Cart or " +
		"art, no spelling is suggested. Uses, package names, methods an interface of another " +
		"package fixes, //go:linkname and cgo //export names, Example functions, screaming snake case, and a " +
		"package-level alias, constant or variable re-exporting another package's object of the same name, " +
		"judged where that object is declared, are left. " +
		"A finding with a suggested name offers it as a rename, which cohere-go applies at every reference. The " +
		"renameExports option lets that rename reach an exported name of an importable package, and never changes " +
		"a finding."
)

// NewAnalyzer builds the rule's analyzer on a syntax dispatcher of its own, with a flag set of its own, so a test can
// run it with renameExports set without setting the flag another test's analyzer reads. The shared dispatcher holds
// each rule's name once, so a second analyzer for the rule is registered on a dispatcher of its own.
func NewAnalyzer() *analysis.Analyzer {
	return newAnalyzer(dispatch.NewSyntax())
}

// newAnalyzer registers the rule's listener on dispatcher and gives the analyzer it returns its renameExports flag,
// which cohere-go sets from the rule's settings and the context's Option reads off this analyzer.
func newAnalyzer(dispatcher *dispatch.Syntax) *analysis.Analyzer {
	analyzer := dispatcher.RuleAnalyzer(Name, analyzerName, doc, &listener)
	rule.AddRenameExportsOption(analyzer)
	return analyzer
}

// Analyzer runs the rule over one package, reporting what the shared syntax dispatcher's walk found for it.
var Analyzer = newAnalyzer(dispatch.SharedSyntax())

// Rule is this rule's entry in cohere-go's registry. It reads the types to tell a method an interface fixes.
var Rule = rule.Rule{Name: Name, Origin: rule.OriginOwn, TypeAware: true, Analyzer: Analyzer, Listener: &listener}

var uppercaseInitialismMessage = policy.MessageOf(Name, "uppercaseInitialism")

// uppercaseInitialismUnspelledMessage reports a name whose word-cased spelling is a guess (word_casing.SuggestedName),
// naming no spelling and offering no rename.
var uppercaseInitialismUnspelledMessage = policy.MessageOf(Name, "uppercaseInitialismUnspelled")

// wordCasedRenameMessage is the rename a finding offers, to the name its message suggests.
var wordCasedRenameMessage = policy.MessageOf(Name, "wordCasedRename")

// packageState is what the rule reads once for its package and once for each file, held in its context's state.
type packageState struct {
	// directed is declared_ownership.DirectedObjects of the package, read as the walk enters its first file, since a
	// //go:linkname in any file names a declaration in any other.
	directed map[types.Object]bool
	// interfaces is the package's index of foreign interfaces, built the first time a method's name could be a
	// finding.
	interfaces *declared_ownership.ForeignInterfaces
	// isTestFile is whether the file being walked is a _test.go file.
	isTestFile bool
}

// enterFile reads the package's directed names the first time, and whether file is a test file.
func enterFile(context *rule.Context, file *ast.File) {
	state := rule.State[packageState](context)
	if state.directed == nil {
		state.directed = declared_ownership.DirectedObjects(context, lookupIn)
		state.interfaces = declared_ownership.NewForeignInterfaces(context, lookupIn)
	}
	// The file's own name, not one a //line directive gives it, since only a _test.go file holds examples.
	state.isTestFile = strings.HasSuffix(context.FileSet.PositionFor(file.Package, false).Filename, "_test.go")
}

// lookupIn is the rule's own question of a package's scope, which declared_ownership asks through it: of the judged
// package for a //go:linkname's local name, and of each package its imports reach for the interfaces that may fix a
// method's name, each answer of which Fixes records.
func lookupIn(declaring *types.Package, name string) types.Object {
	return declaring.Scope().Lookup(name)
}

// judgeNode judges a declaring identifier, or the name a type switch binds.
func judgeNode(context *rule.Context, node ast.Node, _ []ast.Node) {
	switch declaring := node.(type) {
	case *ast.Ident:
		// The spelling is read first: a name spelled as words is never a finding, and that answers nearly every
		// identifier from its own bytes, before the lookup in Defs, and builds the interface index only for a package
		// where a method's name could be a finding.
		if word_casing.WordCased(declaring.Name) == declaring.Name {
			return
		}
		// Defs holds an identifier only where it declares, so a use of a name declared elsewhere, another package's
		// included, is never judged here.
		object := context.TypeInformation.Defs[declaring]
		if object == nil {
			return
		}
		state := rule.State[packageState](context)
		if state.directed[object] {
			return
		}
		// A re-export spells another package's name, and that name is judged where it is declared.
		if re_export.Declares(context, declaring) {
			return
		}
		if isOurs(object, state.isTestFile, state.interfaces) {
			judge(context, declaring)
		}
	case *ast.TypeSwitchStmt:
		// go/types gives the name a type switch binds no object of its own, only one per clause, so it is judged here
		// by its spelling alone.
		assignment, isAssignment := declaring.Assign.(*ast.AssignStmt)
		if !isAssignment || len(assignment.Lhs) != 1 {
			return
		}
		if guard, isIdentifier := assignment.Lhs[0].(*ast.Ident); isIdentifier {
			judge(context, guard)
		}
	}
}

// isOurs is whether object's name is ours to spell. A package name is the imported package's, an embedded field is
// named by its type, which is judged where that type is declared, and a method may be named by an interface.
func isOurs(object types.Object, isTestFile bool, interfaces *declared_ownership.ForeignInterfaces) bool {
	switch declared := object.(type) {
	case *types.Var:
		return !declared.Embedded()
	case *types.Const, *types.TypeName, *types.Label:
		return true
	case *types.Func:
		if declared.Signature().Recv() != nil {
			return !interfaces.Fixes(declared)
		}
		// An example's name is go doc's grammar for what it documents, ExampleRecord_MarshalJSON, so it spells
		// whatever that is spelled, and that name is judged where it is declared.
		return !isTestFile || !declared_ownership.IsExampleName(declared.Name())
	}
	return false
}

// judge reports identifier when its name holds an initialism spelled in capitals, with the name it suggests where its
// words are certain and with none where they are a guess.
func judge(context *rule.Context, identifier *ast.Ident) {
	// The blank identifier is Go's grammar for no name, and a screaming snake case name, MAX_RETRIES, is
	// consistency-no-screaming-snake-case's to report with its MixedCaps form, which this rule then reads.
	if identifier.Name == "_" || isScreamingSnakeCase(identifier.Name) {
		return
	}
	suggestedName, isCertain := word_casing.SuggestedName(identifier.Name)
	if suggestedName == identifier.Name {
		return
	}
	if !isCertain {
		// Where the name's words split is a guess, so a suggestion could be a wrong rename made everywhere.
		context.Report(analysis.Diagnostic{
			Pos:      identifier.Pos(),
			End:      identifier.End(),
			Category: uppercaseInitialismUnspelledMessage.Id,
			Message:  uppercaseInitialismUnspelledMessage.Render(map[string]string{"name": identifier.Name}),
		})
		return
	}
	values := map[string]string{"name": identifier.Name, "suggestedName": suggestedName}
	context.Report(analysis.Diagnostic{
		Pos:      identifier.Pos(),
		End:      identifier.End(),
		Category: uppercaseInitialismMessage.Id,
		Message:  uppercaseInitialismMessage.Render(values),
		// The name the message suggests is the rename, so the fix and the finding can't name two spellings.
		SuggestedFixes: rule.RenameFixes(identifier, suggestedName, wordCasedRenameMessage.Render(values)),
	})
}

// isScreamingSnakeCase is whether name is capitals, digits and underscores, with at least one underscore.
func isScreamingSnakeCase(name string) bool {
	if !strings.Contains(name, "_") {
		return false
	}
	for _, character := range name {
		if unicode.IsLower(character) {
			return false
		}
	}
	return true
}
