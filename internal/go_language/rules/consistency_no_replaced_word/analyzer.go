// Package consistency_no_replaced_word is cohere-go's rule that a name we declare, a package's name and a file's name
// say no word we have replaced: the Go form of nexus/consistency-no-replaced-word and cohere-swift's rule of the
// same name, reading the entries of policy/ReplacedWords.json that name Go through internal/text_rules/replaced_words,
// the reading the TypeScript rule calls too, so the three engines judge one name alike (#qxtp574, the text rules
// family `replaced-word`).
//
// `door` is the word Go reads (#02havrw). It is read where it opens a word of the name, whole or as the start of a
// longer one, so `doorName`, `DoorOpener`, `doorway` and `door_count.go` say `door`, and `indoor`, `outdoor` and
// `backdoor` never do. DoorDash is another system's name, read whole through the entry's allowed segments, so
// `DoorDashClient` says nothing. The finding says what we write instead, a capability or an adapter.
//
// Only names this package declares are judged, as cohere-go/consistency-no-uppercase-initialism judges them, through
// the reading of whose a name is the two rules share (internal/go_language/rules/declared_ownership): a use, an
// import's name, an embedded field named for its type, a method whose name an interface of another package fixes, a
// name a //go:linkname or cgo //export directive fixes, an Example function, whose name is go doc's reference to what
// it documents, and a package-level alias, constant or variable re-exporting another package's object under that
// object's own name (internal/go_language/rules/re_export), judged where that object is declared, are someone else's.
//
// A package's name is judged once, at the package clause of the package's first file, since every file repeats it.
// A file's name is read as cohere-go/consistency-no-abbreviated-file-name reads it (file_name_words.Words), with a
// registered rule's name set aside, and is not judged in a generated file, nor under a folder whose files are someone
// else's. No fix: a replaced word has no one spelling to rename it to.
package consistency_no_replaced_word

import (
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"strings"
	"sync"

	"golang.org/x/tools/go/analysis"

	"github.com/system-inc/cohere/internal/go_language/rule"
	"github.com/system-inc/cohere/internal/go_language/rules/comment_text"
	"github.com/system-inc/cohere/internal/go_language/rules/declared_ownership"
	"github.com/system-inc/cohere/internal/go_language/rules/dispatch"
	"github.com/system-inc/cohere/internal/go_language/rules/re_export"
	"github.com/system-inc/cohere/internal/rule_names"
	"github.com/system-inc/cohere/internal/text_rules/file_name_words"
	"github.com/system-inc/cohere/internal/text_rules/replaced_words"
	"github.com/system-inc/cohere/internal/text_rules/shouting"
	"github.com/system-inc/cohere/policy"
)

// Name is what a finding of this rule prints.
const Name = "cohere-go/consistency-no-replaced-word"

// listener reads whose the package's names are as the syntax dispatcher's walk enters its first file, judges each
// file's name and the package's as it enters a file, and hears every identifier and type switch of the walk.
var listener = rule.Listener{
	FileEnter: enterFile,
	Nodes:     []ast.Node{(*ast.Ident)(nil), (*ast.TypeSwitchStmt)(nil)},
	Node:      judgeNode,
}

// Analyzer runs the rule over one package, reporting what the shared syntax dispatcher's walk found for it.
var Analyzer = dispatch.RuleAnalyzer(Name, "consistency_no_replaced_word", "Flags a name this package declares, the "+
	"package's own name and a file's name that say a word we have replaced, the entries of "+
	"policy/ReplacedWords.json naming Go, door among them, read where it opens a word, so doorName and door_count.go "+
	"say door, indoor and backdoor never do, and DoorDash is read whole as another system's name. Uses, import "+
	"names, embedded fields, methods an interface of another package fixes, //go:linkname and cgo //export names, "+
	"Example functions, and a package-level re-export of another package's object of the same name are left, since "+
	"those names are someone else's. A generated file's name and one under a vendor, third_party or testdata folder "+
	"are not judged. No fix: the message says what we write instead.", &listener)

// Rule is this rule's entry in cohere-go's registry. It reads the types to tell a method an interface fixes.
var Rule = rule.Rule{Name: Name, Origin: rule.OriginOwn, TypeAware: true, Analyzer: Analyzer, Listener: &listener}

// The rule's two messages, which it shares with its TypeScript and Swift twins, so each renders the same id with the
// same values.
var (
	replacedWordInNameMessage     = policy.MessageOf(Name, "replacedWordInName")
	replacedWordInFileNameMessage = policy.MessageOf(Name, "replacedWordInFileName")
	replacedWordInCommentMessage  = policy.MessageOf(Name, "replacedWordInComment")
)

// registeredRuleNames are every language's rule names, from internal/rule_names, read once, the names a file's name
// sets aside, as cohere-go/consistency-no-abbreviated-file-name's.
var registeredRuleNames = sync.OnceValue(func() file_name_words.RuleNames {
	return file_name_words.NewRuleNames(rule_names.RuleNames())
})

// packageState is what the rule reads once for its package and once for each file, held in its context's state.
type packageState struct {
	// directed is declared_ownership.DirectedObjects of the package, read as the walk enters its first file, since a
	// //go:linkname in any file names a declaration in any other.
	directed map[types.Object]bool
	// interfaces is the package's index of foreign interfaces, built the first time a method's name holds a replaced
	// word.
	interfaces *declared_ownership.ForeignInterfaces
	// isTestFile is whether the file being walked is a _test.go file.
	isTestFile bool
	// foreignFolder is whether the package sits under a folder whose files are someone else's, read once.
	foreignFolder bool
}

// enterFile reads whose the package's names are the first time, judging the package's name there, and judges the
// file's name.
func enterFile(context *rule.Context, file *ast.File) {
	state := rule.State[packageState](context)
	if state.directed == nil {
		state.directed = declared_ownership.DirectedObjects(context, lookupIn)
		state.interfaces = declared_ownership.NewForeignInterfaces(context, lookupIn)
		modulePath, _ := context.ModuleOf(context.Package)
		state.foreignFolder = file_name_words.InForeignFolder(
			file_name_words.GoModuleFolders(context.Package.Path(), modulePath),
		)
		// Every file repeats the package's name, so it is judged at the first file's clause alone.
		judgePackageName(context, file.Name)
	}
	// The file's own name, not one a //line directive gives it.
	fileName := context.FileSet.PositionFor(file.FileStart, false).Filename
	state.isTestFile = strings.HasSuffix(fileName, "_test.go")
	if !state.foreignFolder && !ast.IsGenerated(file) {
		judgeFileName(context, file, filepath.Base(fileName))
	}
	judgeComments(context, file)
}

// judgeComments reports each replaced word read in comments (replaced_words.GoComments) where a comment's prose says
// it, through the reading cohere-go/consistency-no-shouting reads a comment with: comment_text's group text, with the
// masks of code, quotes and command lines (shouting.MaskCodeQuotesAndCommands) blanking what is quoted grammar, so
// Loom's `loom-door-scan` in backticks says nothing. A parenthesized aside is still our prose and is read. Each finding
// covers the prose token holding the replaced word, `doorName` whole.
func judgeComments(context *rule.Context, file *ast.File) {
	if len(file.Comments) == 0 || len(replaced_words.GoComments.Entries) == 0 {
		return
	}
	var outputs map[*ast.CommentGroup]bool
	marker := comment_text.GeneratedMarker(file)
	for _, group := range file.Comments {
		if !anyReadCommentHolds(group, marker) {
			continue
		}
		// An example's output is whatever the example prints, read only once a group could say a word, since nearly
		// none do.
		if outputs == nil {
			outputs = comment_text.ExampleOutputGroups(context.FileSet, file)
		}
		if outputs[group] {
			continue
		}
		joined := comment_text.Join(group, marker)
		masked := shouting.MaskCodeQuotesAndCommands(joined.Text)
		for _, span := range joined.Spans {
			for _, found := range replaced_words.GoComments.FindInProse(masked[span.Start:span.End]) {
				start := span.Position(found.Offset)
				context.Report(analysis.Diagnostic{
					Pos:      start,
					End:      start + token.Pos(len(found.Token)),
					Category: replacedWordInCommentMessage.Id,
					Message: replacedWordInCommentMessage.Render(map[string]string{
						"word":    found.Entry.Word,
						"name":    found.Token,
						"message": found.Entry.Message,
					}),
				})
			}
		}
	}
}

// anyReadCommentHolds is the gate asked of each read comment's own text before a group is joined and masked: whether
// it holds a replaced word's letters where one could be found (replaced_words.Vocabulary.Holds), which nearly no
// comment does. Joining keeps each comment's body whole, and masking only blanks, so a word the group's text says is a
// word one comment's text holds.
func anyReadCommentHolds(group *ast.CommentGroup, marker *ast.Comment) bool {
	for _, comment := range group.List {
		if comment_text.IsRead(comment, marker) && replaced_words.GoComments.Holds(comment.Text) {
			return true
		}
	}
	return false
}

// lookupIn is the rule's own question of a package's scope, which declared_ownership asks through it: of the judged
// package for a //go:linkname's local name, and of each package its imports reach for the interfaces that may fix a
// method's name, each answer of which Fixes records.
func lookupIn(declaring *types.Package, name string) types.Object {
	return declaring.Scope().Lookup(name)
}

// judgePackageName reports the package clause's name when it holds a replaced word. A package's name is its own:
// the package clause declares it, and an importer that renames it declares an import name, which is the importer's.
func judgePackageName(context *rule.Context, name *ast.Ident) {
	if finding, found := replaced_words.Go.Find(name.Name); found {
		report(context, name, finding)
	}
}

// judgeFileName reports a file's name holding a replaced word, at the file's start, as every language's file-name
// finding is, since no text inside the file is to blame.
func judgeFileName(context *rule.Context, file *ast.File, fileName string) {
	if !replaced_words.Go.Holds(fileName) {
		return
	}
	words, judged := file_name_words.Words(fileName, file_name_words.LanguageGo)
	if !judged {
		return
	}
	finding, found := replaced_words.Go.FindInWords(registeredRuleNames().WithoutRuleName(words))
	if !found {
		return
	}
	context.Report(analysis.Diagnostic{
		Pos:      file.FileStart,
		End:      file.FileStart,
		Category: replacedWordInFileNameMessage.Id,
		Message: replacedWordInFileNameMessage.Render(map[string]string{
			"fileName": fileName,
			"word":     finding.Entry.Word,
			"message":  finding.Entry.Message,
		}),
	})
}

// judgeNode judges a name the package declares, or the name a type switch binds.
func judgeNode(context *rule.Context, node ast.Node, _ []ast.Node) {
	switch declaring := node.(type) {
	case *ast.Ident:
		// The letters are asked first, and nearly every name answers no from its own bytes, before the lookup in Defs.
		if !replaced_words.Go.Holds(declaring.Name) {
			return
		}
		// Defs holds an identifier only where it declares, so a use of a name declared elsewhere, another package's
		// included, is never judged here. The package clause's name has no object, and is judged as the walk enters
		// the package's first file.
		object := context.TypeInformation.Defs[declaring]
		if object == nil {
			return
		}
		finding, found := replaced_words.Go.Find(declaring.Name)
		if !found {
			return
		}
		state := rule.State[packageState](context)
		// A re-export spells another package's name, and that name is judged where it is declared.
		if state.directed[object] || re_export.Declares(context, declaring) {
			return
		}
		if isOurs(object, state.isTestFile, state.interfaces) {
			report(context, declaring, finding)
		}
	case *ast.TypeSwitchStmt:
		// go/types gives the name a type switch binds no object of its own, only one per clause, so it is judged here
		// by its spelling alone.
		assignment, isAssignment := declaring.Assign.(*ast.AssignStmt)
		if !isAssignment || len(assignment.Lhs) != 1 {
			return
		}
		if guard, isIdentifier := assignment.Lhs[0].(*ast.Ident); isIdentifier {
			if finding, found := replaced_words.Go.Find(guard.Name); found {
				report(context, guard, finding)
			}
		}
	}
}

// isOurs is whether object's name is ours to choose. An import's name is the imported package's, an embedded field
// is named by its type, which is judged where that type is declared, and a method may be named by an interface.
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
		// An example's name is go doc's grammar for what it documents, `ExampleDoorOpener_Open`, so it spells whatever
		// that is spelled, and that name is judged where it is declared.
		return !isTestFile || !declared_ownership.IsExampleName(declared.Name())
	}
	return false
}

// report reports a declared name holding a replaced word, with the entry's own message, what we write instead.
func report(context *rule.Context, identifier *ast.Ident, finding replaced_words.Finding) {
	context.Report(analysis.Diagnostic{
		Pos:      identifier.Pos(),
		End:      identifier.End(),
		Category: replacedWordInNameMessage.Id,
		Message: replacedWordInNameMessage.Render(map[string]string{
			"name":    identifier.Name,
			"word":    finding.Entry.Word,
			"message": finding.Entry.Message,
		}),
	})
}
