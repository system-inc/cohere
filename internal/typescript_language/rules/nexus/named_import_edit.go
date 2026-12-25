package nexus

import (
	"slices"
	"sort"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/system-inc/cohere/internal/text"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/comments"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// namedImportEdit is the edit that brings one named export of a module into a file, written the way we
// writes imports, for a fix whose replacement calls it.
//
// The name joins an import of the module the file already writes, so the file keeps the one statement per module
// structure/consistency-require-organized-imports renders, and lands in the place its name sorts to as
// nexus/consistency-require-sorted-named-imports sorts. A value import takes it wherever it stands, one that names
// some, `import { runWithClock } from '...'`, or binds a default alone, `import Thing from '...'`, which gains the
// braces. With none, a statement-level `import type { ClockInterface } from '...'` takes it and becomes a value
// import with its names marked inline, `import { Clock, type ClockInterface } from '...'`, as the organized
// rendering merges the two. It now loads the module, so it takes the name only below the file's last side-effect
// import, where every new load goes (insertedImport).
//
// A file with no import to join gets a declaration of its own, placed as the organized rendering orders a section:
// under the module's heading, read from the program's aliases as that rule reads it, among the heading's imports in
// the order of their module paths, after an import of the module it can't join (a namespace, a type-only default),
// under a new header placed with the file's other headers when it writes them, and with the header above the file's
// first statement when it imports nothing yet.
//
// It is for a file whose top level binds nothing under the name, which an import would collide with. One that binds
// it through a type-only import of the module gets typeOnlyImportMadeValue instead.
//
// False when the file is a script, whose top-level names are global: an import would make it a module and change
// what each of them means.
//
// A rule with several findings in one file hands each finding this edit. In a suggestion it stays an edit of its own,
// the same one in each, so whoever takes several makes it once. In a fix it is merged with the finding's replacement
// (Context.MergeFixes), so a finding's call never lands without the import it needs, whatever else the fix pass
// refuses: two edits proposed apart are judged apart, and an import refused beside a call that landed leaves a call
// to a name nothing imports. The fixes of one file then overlap at the import and the fix pass applies the first. The
// rest are asked again over a file that imports the name, where they need no import edit and land together: on the
// fix pass's next pass for a rule that reads only syntax, and on the run's next round for one that needs the type
// checker, which proposes on a round's first pass only (settleFixes in the driver).
func namedImportEdit(ruleContext rule.Context, moduleName string, name string) (rule.Fix, bool) {
	sourceFile := ruleContext.SourceFile
	if sourceFile == nil || !ast.IsExternalModule(sourceFile) {
		return rule.Fix{}, false
	}
	declarations, below := topLevelImports(sourceFile)
	for _, declaration := range declarations {
		if fix, joined := joinedValueImport(ruleContext, declaration, moduleName, name); joined {
			return fix, true
		}
	}
	for _, declaration := range below {
		if fix, joined := joinedTypeOnlyImport(ruleContext, declaration, moduleName, name); joined {
			return fix, true
		}
	}
	importText := "import { " + name + " } from '" + moduleName + "';"
	return insertedImport(ruleContext, declarations, below, moduleName, importText), true
}

// topLevelImports are a file's top-level import declarations in source order, and below those written after its last
// side-effect import, all of them in a file with none.
func topLevelImports(sourceFile *ast.SourceFile) ([]*ast.Node, []*ast.Node) {
	declarations := []*ast.Node{}
	for _, statement := range sourceFile.Statements.Nodes {
		if statement.Kind == ast.KindImportDeclaration {
			declarations = append(declarations, statement)
		}
	}
	below := declarations
	for index, declaration := range declarations {
		if declaration.AsImportDeclaration().ImportClause == nil {
			below = declarations[index+1:]
		}
	}
	return declarations, below
}

// typeOnlyImportMadeValue is the edit that lets a file use name as a value where a type-only import of the module
// binds it already, typeOnly being the specifier that makes it type-only (Checker.GetTypeOnlyAliasDeclaration). The
// specifier's own keyword goes, `import { type Clock }` becoming `import { Clock }`, or the statement's,
// `import type { Clock, ClockInterface }` becoming `import { Clock, type ClockInterface }` with every other name marked
// inline, as joinedTypeOnlyImport writes one. An import of the name beside the type-only one would bind it twice
// (TS2300), so the fix never writes one.
//
// False where the type-only binding is a re-export in another file written `export type`, an import of another module
// or of another of its names, a statement-level import above the file's last side-effect import, which would then
// load the module before that import runs, or one with a comment where the edit goes.
func typeOnlyImportMadeValue(
	ruleContext rule.Context,
	typeOnly *ast.Node,
	moduleName string,
	name string,
) (rule.Fix, bool) {
	if typeOnly.Kind != ast.KindImportSpecifier || exportedNameOf(typeOnly) != name {
		return rule.Fix{}, false
	}
	// A specifier sits in its named imports, in the import clause, in the declaration.
	declaration := typeOnly.Parent.Parent.Parent
	if declaration.Kind != ast.KindImportDeclaration || declaration.Parent != ruleContext.SourceFile.AsNode() ||
		importSpecifierText(declaration) != moduleName {
		return rule.Fix{}, false
	}
	if declaration.AsImportDeclaration().ImportClause.AsImportClause().IsTypeOnly() {
		_, below := topLevelImports(ruleContext.SourceFile)
		if !slices.Contains(below, declaration) {
			return rule.Fix{}, false
		}
		return typeOnlyStatementMadeValue(ruleContext, declaration, name, typeOnly)
	}
	specifier := rule.TokenRange(ruleContext.SourceFile, typeOnly)
	nameStart := rule.TokenRange(ruleContext.SourceFile, typeOnly.PropertyNameOrName()).Pos()
	if !typeOnly.IsTypeOnly() || holdsComment(ruleContext, specifier.Pos(), specifier.End()) {
		return rule.Fix{}, false
	}
	return rule.ReplaceRange(core.NewTextRange(specifier.Pos(), nameStart), ""), true
}

// importSpecifierText is the module an import declaration names, empty for one written another way.
func importSpecifierText(declaration *ast.Node) string {
	specifier := declaration.AsImportDeclaration().ModuleSpecifier
	if specifier == nil || !ast.IsStringLiteralLike(specifier) {
		return ""
	}
	return specifier.Text()
}

// joinedValueImport is the edit that adds name to declaration, when it is a value import of the module that names
// some, `import { a }` or `import Thing, { a }`, or binds a default alone, `import Thing`, and no comment sits inside
// the braces, which the added name could come between and the thing it describes. A namespace import has no braces to
// join, and a source phase import binds the module's source rather than its exports.
func joinedValueImport(
	ruleContext rule.Context,
	declaration *ast.Node,
	moduleName string,
	name string,
) (rule.Fix, bool) {
	clause := declaration.AsImportDeclaration().ImportClause
	if importSpecifierText(declaration) != moduleName || clause == nil || clause.AsImportClause().IsTypeOnly() ||
		clause.AsImportClause().PhaseModifier != ast.KindUnknown {
		return rule.Fix{}, false
	}
	bindings := imports.BindingsOf(declaration)
	if bindings.Namespace != nil {
		return rule.Fix{}, false
	}
	namedBindings := clause.AsImportClause().NamedBindings
	if namedBindings == nil {
		if bindings.Default == nil {
			return rule.Fix{}, false
		}
		defaultEnd := rule.TokenRange(ruleContext.SourceFile, bindings.Default).End()
		return rule.ReplaceRange(core.NewTextRange(defaultEnd, defaultEnd), ", { "+name+" }"), true
	}
	braces := rule.TokenRange(ruleContext.SourceFile, namedBindings)
	if holdsComment(ruleContext, braces.Pos(), braces.End()) {
		return rule.Fix{}, false
	}
	if len(bindings.Named) == 0 {
		return rule.ReplaceRange(core.NewTextRange(braces.Pos()+1, braces.End()-1), " "+name+" "), true
	}
	added := nameInsertion(ruleContext, bindings.Named, name)
	return rule.ReplaceRange(core.NewTextRange(added.position, added.position), added.text), true
}

// joinedTypeOnlyImport is the edit that adds name to declaration, when it is a statement-level `import type { A }`
// of the module with no comment anywhere in it, by writing it as a value import with each name it held marked inline:
// `import { type A, Clock }` (typeOnlyStatementMadeValue).
func joinedTypeOnlyImport(
	ruleContext rule.Context,
	declaration *ast.Node,
	moduleName string,
	name string,
) (rule.Fix, bool) {
	if importSpecifierText(declaration) != moduleName {
		return rule.Fix{}, false
	}
	return typeOnlyStatementMadeValue(ruleContext, declaration, name, nil)
}

// typeOnlyStatementMadeValue is the edit that writes declaration, a statement-level `import type { A }` with no
// comment anywhere in it, as a value import: with name added where value is nil, and otherwise with value, one of its
// specifiers, made the value, `import type { A, Clock }` becoming `import { type A, Clock }`. Every other name it held
// is marked inline. The keyword and the space after it go, and every name keeps its place and its text. A type-only
// default, `import type Thing`, can't sit beside a value name in one statement (TS1363), so it is left.
func typeOnlyStatementMadeValue(
	ruleContext rule.Context,
	declaration *ast.Node,
	name string,
	value *ast.Node,
) (rule.Fix, bool) {
	clause := declaration.AsImportDeclaration().ImportClause
	if clause == nil || !clause.AsImportClause().IsTypeOnly() {
		return rule.Fix{}, false
	}
	bindings := imports.BindingsOf(declaration)
	namedBindings := clause.AsImportClause().NamedBindings
	if bindings.Default != nil || namedBindings == nil || namedBindings.Kind != ast.KindNamedImports {
		return rule.Fix{}, false
	}
	sourceText := ruleContext.SourceFile.Text()
	statement := rule.TokenRange(ruleContext.SourceFile, declaration)
	if holdsComment(ruleContext, statement.Pos(), statement.End()) {
		return rule.Fix{}, false
	}
	typeKeyword := scanner.SkipTrivia(sourceText, statement.Pos()+len("import"))
	braces := rule.TokenRange(ruleContext.SourceFile, namedBindings)
	if !strings.HasPrefix(sourceText[typeKeyword:], "type") || braces.Pos() <= typeKeyword {
		return rule.Fix{}, false
	}

	// The insertions are written in the order given, so at one position the added name comes before the keyword
	// that marks the name it is written in front of.
	insertions := []textInsertion{}
	if value == nil && len(bindings.Named) == 0 {
		insertions = append(insertions, textInsertion{position: braces.Pos() + 1, text: " " + name})
	} else if value == nil {
		insertions = append(insertions, nameInsertion(ruleContext, bindings.Named, name))
	}
	for _, element := range bindings.Named {
		if element == value {
			continue
		}
		elementStart := rule.TokenRange(ruleContext.SourceFile, element).Pos()
		insertions = append(insertions, textInsertion{position: elementStart, text: "type "})
	}
	sort.SliceStable(insertions, func(first int, second int) bool {
		return insertions[first].position < insertions[second].position
	})

	var builder strings.Builder
	cursor := braces.Pos()
	for _, insertion := range insertions {
		builder.WriteString(sourceText[cursor:insertion.position])
		builder.WriteString(insertion.text)
		cursor = insertion.position
	}
	builder.WriteString(sourceText[cursor:braces.End()])
	return rule.ReplaceRange(core.NewTextRange(typeKeyword, braces.End()), builder.String()), true
}

// holdsComment reports a comment written between start and end.
func holdsComment(ruleContext rule.Context, start int, end int) bool {
	for _, comment := range comments.ForFile(ruleContext) {
		if comment.Range.Pos() > start && comment.Range.End() < end {
			return true
		}
	}
	return false
}

// textInsertion is text written at a position, which moves nothing already there.
type textInsertion struct {
	position int
	text     string
}

// nameInsertion is where name goes among the named specifiers of one import, and what is written there: before the
// first it sorts before, with a comma and the whitespace the list wrote before that one, or after the last.
func nameInsertion(ruleContext rule.Context, named []*ast.Node, name string) textInsertion {
	sourceText := ruleContext.SourceFile.Text()
	for _, element := range named {
		if compareNamedImport(name, element) < 0 {
			start := rule.TokenRange(ruleContext.SourceFile, element).Pos()
			return textInsertion{position: start, text: name + "," + separatorBefore(sourceText, start)}
		}
	}
	lastRange := rule.TokenRange(ruleContext.SourceFile, named[len(named)-1])
	return textInsertion{
		position: lastRange.End(),
		text:     "," + separatorBefore(sourceText, lastRange.Pos()) + name,
	}
}

// compareNamedImport orders a name to import, unaliased, against a specifier already written, as
// nexus/consistency-require-sorted-named-imports orders two: by the name the module exports, then by the local name.
func compareNamedImport(name string, specifier *ast.Node) int {
	if byExported := imports.CompareCaseFolded(name, exportedNameOf(specifier)); byExported != 0 {
		return byExported
	}
	return imports.CompareCaseFolded(name, localNameOf(specifier))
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

// insertedImport is the edit that writes importText as a declaration of its own, placed as the organized rendering
// orders a section. declarations are the file's top-level imports, in source order, and below those written after
// its last side-effect import.
//
// The import goes among below, never above a side-effect import: one exists to run before what is written under it,
// a runtime the modules below need entered, so a new load goes where every load already under it waits for it. The
// organized rendering keeps a side-effect import where it stands and sorts each stretch between them on its own, so
// it accepts the import there, under a header of its own in the stretch when the stretch has none.
func insertedImport(
	ruleContext rule.Context,
	declarations []*ast.Node,
	below []*ast.Node,
	moduleName string,
	importText string,
) rule.Fix {
	sourceText := ruleContext.SourceFile.Text()
	pathAliases := imports.PathAliasesFor(ruleContext)
	heading := pathAliases.HeadingOf(moduleName)
	headings := pathAliases.Headings()
	var lastOfHeading *ast.Node
	for _, declaration := range below {
		specifier := importSpecifierText(declaration)
		if pathAliases.HeadingOf(specifier) != heading {
			continue
		}
		if imports.CompareModulePaths(specifier, moduleName) > 0 {
			position := insertionAbove(ruleContext, headings, declaration)
			return rule.ReplaceRange(core.NewTextRange(position, position), importText+"\n")
		}
		lastOfHeading = declaration
	}
	if lastOfHeading != nil {
		position := lineEnd(sourceText, lastOfHeading.End())
		return rule.ReplaceRange(core.NewTextRange(position, position), "\n"+importText)
	}

	header := imports.OrganizedGroupHeader(heading)
	if len(declarations) == 0 {
		position := firstStatementInsertion(ruleContext)
		return rule.ReplaceRange(core.NewTextRange(position, position), header+"\n"+importText+"\n\n")
	}
	last := declarations[len(declarations)-1]
	headers := groupHeaders(ruleContext, headings, last.End())
	if len(headers) == 0 {
		// The file writes no headers, so the import joins its section where a person would add one, at the end.
		position := lineEnd(sourceText, last.End())
		return rule.ReplaceRange(core.NewTextRange(position, position), "\n"+importText)
	}
	belowStart := 0
	if len(below) < len(declarations) {
		belowStart = declarations[len(declarations)-len(below)-1].End()
	}
	order := slices.Index(headings, heading)
	for _, groupHeader := range headers {
		if groupHeader.start >= belowStart && groupHeader.order > order {
			return rule.ReplaceRange(
				core.NewTextRange(groupHeader.start, groupHeader.start),
				header+"\n"+importText+"\n\n",
			)
		}
	}
	position := lineEnd(sourceText, last.End())
	return rule.ReplaceRange(core.NewTextRange(position, position), "\n\n"+header+"\n"+importText)
}

// organizedGroupHeader is one `// Dependencies - <Heading>` comment a file writes: where it starts, and its heading's
// place in the order the program's headings render (imports.PathAliases.Headings).
type organizedGroupHeader struct {
	start int
	order int
}

// groupHeaders are the headers of headings written before end, in source order.
func groupHeaders(ruleContext rule.Context, headings []string, end int) []organizedGroupHeader {
	headers := []organizedGroupHeader{}
	for _, comment := range comments.ForFile(ruleContext) {
		if comment.Range.End() > end {
			break
		}
		if order, isHeader := headerOrder(headings, comment.Text); isHeader {
			headers = append(headers, organizedGroupHeader{start: comment.Range.Pos(), order: order})
		}
	}
	return headers
}

// headerOrder is the place in headings of the heading a comment is the header of, and false for a comment that is no
// heading's header. A header the organized rendering no longer writes, `// Dependencies - Utilities`, is no heading's,
// and the organized fix rewrites the section it sits in.
func headerOrder(headings []string, commentText string) (int, bool) {
	trimmed := text.TrimWhitespace(commentText)
	for order, heading := range headings {
		if trimmed == imports.OrganizedGroupHeader(heading) {
			return order, true
		}
	}
	return 0, false
}

// insertionAbove is where a line written above a declaration goes: above the comments on the lines over it, which
// are its own, a `cohere-disable-next-line` among them, and below the header of one of headings among them, which is
// its group's.
func insertionAbove(ruleContext rule.Context, headings []string, declaration *ast.Node) int {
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
		if _, isHeader := headerOrder(headings, comment.Text); isHeader {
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
	var first *ast.Node
	for _, statement := range ruleContext.SourceFile.Statements.Nodes {
		if !ast.IsPrologueDirective(statement) {
			first = statement
			break
		}
	}
	return insertionAboveStatement(ruleContext, first)
}

// insertionAboveStatement is where a line written above one of the file's top-level statements goes: past a `#!` line
// and every statement before it, the directive prologue among them, and above the statement and the comments on the
// lines over it, below a blank line that sets a comment above apart from it, the way a file's description sits apart
// from its code. A nil statement is the end of the file.
func insertionAboveStatement(ruleContext rule.Context, statement *ast.Node) int {
	sourceText := ruleContext.SourceFile.Text()
	floor := 0
	if strings.HasPrefix(sourceText, "#!") {
		floor = lineEnd(sourceText, 0) + 1
	}
	for _, earlier := range ruleContext.SourceFile.Statements.Nodes {
		if earlier == statement {
			break
		}
		floor = max(floor, lineEnd(sourceText, earlier.End())+1)
	}
	start := len(sourceText)
	if statement != nil {
		start = rule.TokenRange(ruleContext.SourceFile, statement).Pos()
	}
	// A statement can follow another on its line, so what is written above it goes between the two.
	floor = min(floor, start)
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
