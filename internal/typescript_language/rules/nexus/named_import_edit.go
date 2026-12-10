package nexus

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/system-inc/cohere/internal/text"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/comments"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// nexusGroup is the organized group every nexus import sits in (imports.IsNexusImportSource).
const nexusGroup = "Nexus"

// namedImportEdit is the edit that brings one named export of a module into a file, written the way the house
// writes imports, for a fix whose replacement calls it.
//
// The name joins an import of the module that already names some, `import { runWithClock } from '...'`, in the
// place its name sorts to as nexus/consistency-require-sorted-named-imports sorts. A file with no such import gets a
// declaration of its own, placed as structure/consistency-require-organized-imports orders a section: among the
// file's nexus imports in the order of their specifiers, after an import of the module that names nothing it can
// join (`import type`, a namespace, a default), under a new `// Dependencies - Nexus` header placed with the house's
// other headers when the file writes them, and with the header above the file's first statement when it imports
// nothing yet.
//
// False when the file is a script, whose top-level names are global: an import would make it a module and change
// what each of them means.
//
// A rule with several findings in one file hands each finding this edit, merged with its replacement into one fix
// (Context.MergeFixes), so a finding's call never lands without the import it needs, whatever else the fix pass
// refuses: two edits proposed apart are judged apart, and an import refused beside a call that landed leaves a call
// to a name nothing imports. The fixes of one file then overlap at the import and the fix pass applies the first. The
// rest are asked again over a file that imports the name, where they need no import edit and land together: on the
// fix pass's next pass for a rule that reads only syntax, and on the next run for one that needs the type checker,
// which proposes on a run's first pass only (proposalsForText in the driver).
func namedImportEdit(ruleContext rule.Context, moduleName string, name string) (rule.Fix, bool) {
	sourceFile := ruleContext.SourceFile
	if sourceFile == nil || !ast.IsExternalModule(sourceFile) {
		return rule.Fix{}, false
	}
	declarations := []*ast.Node{}
	for _, statement := range sourceFile.Statements.Nodes {
		if statement.Kind == ast.KindImportDeclaration {
			declarations = append(declarations, statement)
		}
	}
	for _, declaration := range declarations {
		if fix, joined := joinedNamedImport(ruleContext, declaration, moduleName, name); joined {
			return fix, true
		}
	}
	return insertedImport(ruleContext, declarations, moduleName, "import { "+name+" } from '"+moduleName+"';"), true
}

// importSpecifierText is the module an import declaration names, empty for one written another way.
func importSpecifierText(declaration *ast.Node) string {
	specifier := declaration.AsImportDeclaration().ModuleSpecifier
	if specifier == nil || !ast.IsStringLiteralLike(specifier) {
		return ""
	}
	return specifier.Text()
}

// joinedNamedImport is the edit that adds name to the braces of declaration, when it is a value import of the module
// that names some, `import { a }` or `import Thing, { a }`, and no comment sits inside the braces, which the added
// name could come between and the thing it describes.
func joinedNamedImport(
	ruleContext rule.Context,
	declaration *ast.Node,
	moduleName string,
	name string,
) (rule.Fix, bool) {
	clause := declaration.AsImportDeclaration().ImportClause
	if importSpecifierText(declaration) != moduleName || clause == nil || clause.AsImportClause().IsTypeOnly() {
		return rule.Fix{}, false
	}
	namedBindings := clause.AsImportClause().NamedBindings
	if namedBindings == nil || namedBindings.Kind != ast.KindNamedImports {
		return rule.Fix{}, false
	}
	sourceText := ruleContext.SourceFile.Text()
	braces := rule.TokenRange(ruleContext.SourceFile, namedBindings)
	for _, comment := range comments.ForFile(ruleContext) {
		if comment.Range.Pos() > braces.Pos() && comment.Range.End() < braces.End() {
			return rule.Fix{}, false
		}
	}
	elements := imports.BindingsOf(declaration).Named
	if len(elements) == 0 {
		return rule.ReplaceRange(core.NewTextRange(braces.Pos()+1, braces.End()-1), " "+name+" "), true
	}
	for _, element := range elements {
		if compareNamedImport(name, element) < 0 {
			start := rule.TokenRange(ruleContext.SourceFile, element).Pos()
			return rule.ReplaceRange(core.NewTextRange(start, start), name+","+separatorBefore(sourceText, start)), true
		}
	}
	last := elements[len(elements)-1]
	lastRange := rule.TokenRange(ruleContext.SourceFile, last)
	return rule.ReplaceRange(
		core.NewTextRange(lastRange.End(), lastRange.End()),
		","+separatorBefore(sourceText, lastRange.Pos())+name,
	), true
}

// compareNamedImport orders a name to import, unaliased, against a specifier already written, as
// nexus/consistency-require-sorted-named-imports orders two: by the name the module exports, then by the local name.
func compareNamedImport(name string, specifier *ast.Node) int {
	if byExported := compareNames(name, exportedNameOf(specifier)); byExported != 0 {
		return byExported
	}
	return compareNames(name, localNameOf(specifier))
}

// separatorBefore is the whitespace a list wrote before the element at start, so a name added beside it sits as its
// neighbours do: a space in a one-line list, a line break and its indent in one written a name a line. A list written
// with no space at all gets one.
func separatorBefore(sourceText string, start int) string {
	whitespaceStart := start
	for whitespaceStart > 0 && strings.ContainsRune(" \t\r\n", rune(sourceText[whitespaceStart-1])) {
		whitespaceStart--
	}
	if whitespaceStart == start {
		return " "
	}
	return sourceText[whitespaceStart:start]
}

// insertedImport is the edit that writes importText as a declaration of its own, placed as the house orders a
// section. declarations are the file's top-level imports, in source order.
func insertedImport(ruleContext rule.Context, declarations []*ast.Node, moduleName string, importText string) rule.Fix {
	sourceText := ruleContext.SourceFile.Text()
	var lastNexus *ast.Node
	for _, declaration := range declarations {
		specifier := importSpecifierText(declaration)
		if !imports.IsNexusImportSource(specifier) {
			continue
		}
		if specifier > moduleName {
			position := insertionAbove(ruleContext, declaration)
			return rule.ReplaceRange(core.NewTextRange(position, position), importText+"\n")
		}
		lastNexus = declaration
	}
	if lastNexus != nil {
		position := lineEnd(sourceText, lastNexus.End())
		return rule.ReplaceRange(core.NewTextRange(position, position), "\n"+importText)
	}

	header := imports.OrganizedGroupHeader(nexusGroup)
	if len(declarations) == 0 {
		position := firstStatementInsertion(ruleContext)
		return rule.ReplaceRange(core.NewTextRange(position, position), header+"\n"+importText+"\n\n")
	}
	headers := groupHeaders(ruleContext, declarations[len(declarations)-1].End())
	if len(headers) == 0 {
		// The file writes no headers, so the import joins its section where a person would add one, at the end.
		position := lineEnd(sourceText, declarations[len(declarations)-1].End())
		return rule.ReplaceRange(core.NewTextRange(position, position), "\n"+importText)
	}
	nexusOrder := groupOrder(nexusGroup)
	for _, groupHeader := range headers {
		if groupHeader.order > nexusOrder {
			return rule.ReplaceRange(
				core.NewTextRange(groupHeader.start, groupHeader.start),
				header+"\n"+importText+"\n\n",
			)
		}
	}
	position := lineEnd(sourceText, declarations[len(declarations)-1].End())
	return rule.ReplaceRange(core.NewTextRange(position, position), "\n\n"+header+"\n"+importText)
}

// organizedGroupHeader is one `// Dependencies - <Group>` comment a file writes: where it starts, and its group's
// place in imports.OrganizedGroupOrder.
type organizedGroupHeader struct {
	start int
	order int
}

// groupHeaders are the organized group headers written before end, in source order.
func groupHeaders(ruleContext rule.Context, end int) []organizedGroupHeader {
	headers := []organizedGroupHeader{}
	for _, comment := range comments.ForFile(ruleContext) {
		if comment.Range.End() > end {
			break
		}
		if order, isHeader := headerOrder(comment.Text); isHeader {
			headers = append(headers, organizedGroupHeader{start: comment.Range.Pos(), order: order})
		}
	}
	return headers
}

// headerOrder is the place in imports.OrganizedGroupOrder of the group a comment is the header of, and false for a
// comment that is no group's header.
func headerOrder(commentText string) (int, bool) {
	trimmed := text.TrimWhitespace(commentText)
	for order, group := range imports.OrganizedGroupOrder {
		if trimmed == imports.OrganizedGroupHeader(group) {
			return order, true
		}
	}
	return 0, false
}

// groupOrder is a group's place in imports.OrganizedGroupOrder.
func groupOrder(group string) int {
	for order, candidate := range imports.OrganizedGroupOrder {
		if candidate == group {
			return order
		}
	}
	return len(imports.OrganizedGroupOrder)
}

// insertionAbove is where a line written above a declaration goes: above the comments on the lines over it, which
// are its own, a `cohere-disable-next-line` among them, and below a group header among them, which is its group's.
func insertionAbove(ruleContext rule.Context, declaration *ast.Node) int {
	sourceText := ruleContext.SourceFile.Text()
	start := rule.TokenRange(ruleContext.SourceFile, declaration).Pos()
	insertion := -1
	for _, comment := range comments.ForFile(ruleContext) {
		if comment.Range.Pos() < declaration.Pos() || comment.Range.End() > start {
			continue
		}
		if !strings.ContainsRune(sourceText[declaration.Pos():comment.Range.Pos()], '\n') {
			// A comment on the line of the statement before is that statement's.
			continue
		}
		if _, isHeader := headerOrder(comment.Text); isHeader {
			insertion = -1
			continue
		}
		if insertion < 0 {
			insertion = comment.Range.Pos()
		}
	}
	if insertion < 0 {
		return start
	}
	return insertion
}

// firstStatementInsertion is where a file that imports nothing gets its first import: past a `#!` line and the
// directive prologue, and above the first statement and the comments on the lines over it, below a blank line that
// sets a comment above apart from it, the way a file's description sits apart from its code.
func firstStatementInsertion(ruleContext rule.Context) int {
	sourceFile := ruleContext.SourceFile
	sourceText := sourceFile.Text()
	floor := 0
	if strings.HasPrefix(sourceText, "#!") {
		floor = lineEnd(sourceText, 0) + 1
	}
	var first *ast.Node
	for _, statement := range sourceFile.Statements.Nodes {
		if ast.IsPrologueDirective(statement) {
			floor = max(floor, lineEnd(sourceText, statement.End())+1)
			continue
		}
		first = statement
		break
	}
	start := len(sourceText)
	if first != nil {
		start = rule.TokenRange(sourceFile, first).Pos()
	}
	floor = min(floor, len(sourceText))
	trivia := sourceText[floor:start]
	if blankLine := strings.LastIndex(trivia, "\n\n"); blankLine >= 0 {
		return floor + blankLine + 2
	}
	for _, comment := range comments.ForFile(ruleContext) {
		if comment.Range.Pos() >= floor && comment.Range.End() <= start {
			return comment.Range.Pos()
		}
	}
	return start
}

// lineEnd is the position of the line break that ends the line holding position, or the end of the text.
func lineEnd(sourceText string, position int) int {
	if position >= len(sourceText) {
		return len(sourceText)
	}
	if lineBreak := strings.IndexByte(sourceText[position:], '\n'); lineBreak >= 0 {
		return position + lineBreak
	}
	return len(sourceText)
}
