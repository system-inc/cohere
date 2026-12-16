package structure

import (
	"sort"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/text"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/comments"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/directives"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// directiveComments are the trailing comments the two directives are re-emitted with.
var directiveComments = map[string]string{
	"use client": "// Uses client-only features",
	"use server": "// Uses server-only features",
}

// classifiedImport is one import declaration with the heading it belongs under, the text it renders as when it is
// written alone (its own source text with any comments it owns stacked above it), and what a merge with another
// import of its module reads (consistency_require_organized_imports_merge.go).
type classifiedImport struct {
	source  string
	heading string
	text    string
	// isSideEffect is an import with no clause, which the rendering never moves (canonicalBlocks).
	isSideEffect bool
	// statement is the declaration's own text, and carried its comments, leading then trailing, in source order.
	statement string
	carried   []string
	// hasSemicolon is whether the statement ends in one, which a merged statement written in its place keeps.
	hasSemicolon bool
	// importMerge is what a merge with another import of its module reads
	// (consistency_require_organized_imports_merge.go).
	importMerge
}

// leadingDirective returns the `'use client'` or `'use server'` directive when it is the file's
// first statement, along with the statement node.
//
// Only the first statement counts. A directive written after an import is not a directive to the
// runtime either, so declining it is fidelity to the language rather than to the original.
func leadingDirective(statements *ast.NodeList) (string, *ast.Node) {
	if statements == nil || len(statements.Nodes) == 0 {
		return "", nil
	}
	first := statements.Nodes[0]
	if first.Kind != ast.KindExpressionStatement {
		return "", nil
	}
	expression := first.AsExpressionStatement().Expression
	if expression == nil || expression.Kind != ast.KindStringLiteral {
		return "", nil
	}
	text := expression.Text()
	if text != "use client" && text != "use server" {
		return "", nil
	}
	return text, first
}

// importSectionStart is the offset the canonical rendering is compared from.
//
// Three answers, in the original's order. With a directive the section starts at the directive. With
// no directive it starts at the earliest header line comment above the first import (isImportHeaderComment), if
// there is one. Otherwise it starts at the first import's own text, counting the next-line
// suppressions it owns as part of that text (ownedSuppressionsStart).
//
// **That last case is where the original's fixer displaces a suppression**: it starts at the import
// itself, so a suppression above the first import stays above the first group header the rewrite
// writes, and silences the header. Here every comment inside the section is preserved, and any other
// comment above the first import is outside the section and stays where it is. The verdict is the
// same either way: with no header above the first import, the section's text never opens with one,
// so it differs from the rendering however far up it starts.
func importSectionStart(
	sourceFile *ast.SourceFile,
	sourceText string,
	fileComments []comments.Comment,
	firstImport *ast.Node,
	firstImportRun []comments.Comment,
	directiveNode *ast.Node,
) int {
	if directiveNode != nil {
		return tokenStart(sourceFile, directiveNode)
	}

	firstImportStart := tokenStart(sourceFile, firstImport)
	earliest := -1
	for _, comment := range fileComments {
		if comment.IsBlock {
			continue
		}
		if comment.Range.End() > firstImportStart {
			continue
		}
		if comment.Range.Pos() < leadingTriviaStart(firstImport) {
			continue
		}
		if !isImportHeaderComment(comment) {
			continue
		}
		if earliest < 0 || comment.Range.Pos() < earliest {
			earliest = comment.Range.Pos()
		}
	}
	if earliest >= 0 {
		return earliest
	}
	return ownedSuppressionsStart(sourceText, firstImportRun, firstImportStart)
}

// ownedSuppressionsStart is where the first import's text begins once the next-line suppressions it
// owns are counted in it: the topmost of the `-next-line` disable directives written directly above
// it, one per line with no blank line between, or the import's own start when there are none.
// `firstImportRun` is the import's leading run of comments (comments.LeadingRunFor).
//
// A next-line suppression silences the line beneath it, so one written directly above an import is
// that import's, the way a comment the section already holds travels with the import it leads. Taking
// it into the section is what lets the fix carry it: preservedCommentsFor collects it as the import's
// own comment, and the rendering writes it directly above its import, under that import's group
// header, wherever the import sorts. Left outside the section, the fix would put a header between
// the suppression and its import, and the suppression would silence the header. A run of them moves
// whole and in order, so each silences the same line it did.
//
// Every other comment above the first import stays outside, where suppressionPrecedesSection declines
// the fix when one of them is a suppression: one with a blank line or a plain comment under it
// silences that line and not the import, a file-scope disable covers the file from wherever it sits,
// and one on the same line as code above belongs to that code, which preservedCommentsFor would drop
// from the rendering.
func ownedSuppressionsStart(sourceText string, firstImportRun []comments.Comment, firstImportStart int) int {
	start := firstImportStart
	for index := len(firstImportRun) - 1; index >= 0; index-- {
		comment := firstImportRun[index]
		disable, isDisable := directives.ParseDisable(comment.Text)
		if !isDisable || disable.Scope != directives.ScopeNextLine {
			break
		}
		if trailsPrecedingLine(sourceText, comment.Range.Pos()) {
			break
		}
		start = comment.Range.Pos()
	}
	return start
}

// fileDescriptionBlock is the block comment that describes the whole file rather than one import.
//
// Only present when the file opens with a directive, which is the original's condition and not an
// accident: without a directive there is nothing above the block to separate it from a preamble, so
// the original leaves it alone. The last such block wins, matching the original's `.pop()`.
func fileDescriptionBlock(
	sourceFile *ast.SourceFile,
	fileComments []comments.Comment,
	firstImport *ast.Node,
	directiveNode *ast.Node,
) *comments.Comment {
	if directiveNode == nil {
		return nil
	}
	directiveEnd := directiveNode.End()
	firstImportStart := tokenStart(sourceFile, firstImport)

	var found *comments.Comment
	for index := range fileComments {
		comment := fileComments[index]
		if !comment.IsBlock {
			continue
		}
		if comment.Range.Pos() < directiveEnd {
			continue
		}
		if comment.Range.End() >= firstImportStart {
			continue
		}
		found = &fileComments[index]
	}
	return found
}

// classifyDeclarations turns each import into its heading, its rendered text, and what a merge reads of it.
func classifyDeclarations(
	sourceFile *ast.SourceFile,
	sourceText string,
	fileComments []comments.Comment,
	importDeclarations []*ast.Node,
	sectionStart int,
	descriptionBlock *comments.Comment,
	houseAliases imports.HouseAliases,
) []classifiedImport {
	classified := make([]classifiedImport, 0, len(importDeclarations))

	for _, declaration := range importDeclarations {
		source := moduleSpecifierText(declaration)

		preserved := preservedCommentsFor(
			sourceFile,
			sourceText,
			fileComments,
			declaration,
			sectionStart,
			descriptionBlock,
		)

		statement := sourceText[tokenStart(sourceFile, declaration):declaration.End()]
		importText := statement
		carried := preserved
		if trailing, hasTrailing := trailingCommentFor(sourceText, fileComments, declaration); hasTrailing {
			importText += " " + trailing
			carried = append(append([]string{}, preserved...), trailing)
		}
		fullText := importText
		if len(preserved) > 0 {
			fullText = strings.Join(preserved, "\n") + "\n" + importText
		}

		classifiedImport := classifiedImport{
			source:       source,
			heading:      houseAliases.HeadingOf(source),
			text:         fullText,
			isSideEffect: isSideEffectImport(declaration),
			statement:    statement,
			carried:      carried,
			hasSemicolon: strings.HasSuffix(statement, ";"),
			importMerge:  readMergeShape(sourceFile, fileComments, declaration, carried),
		}
		classified = append(classified, classifiedImport)
	}
	return classified
}

// trailingCommentFor returns a comment written on the same line as an import, after it.
//
// # Why this is not left to preservedCommentsFor
//
// A trailing comment is, syntactically, the leading trivia of whatever comes next. So a section
// that only ever collects leading comments moves `import zebra from 'zebra'; // note about zebra`
// to sit above whichever import sorts next, and the note ends up describing a module it was never
// about. Measured against the original on exactly that input: the comment came back above the
// React import.
//
// That is one of three defects the original's fixer carries, and it is the reason this rule
// declined to ship a fixer at all. Attaching the comment to the import it trails removes it, which
// is what lets the fixer exist.
//
// A comment counts as trailing when it starts after the import ends and no newline separates them.
// The newline test is the whole predicate: a comment on the next line is a leading comment of the
// next statement and belongs to it, which is the case this must not steal.
func trailingCommentFor(sourceText string, fileComments []comments.Comment,
	declaration *ast.Node) (string, bool) {
	for _, comment := range fileComments {
		if comment.Range.Pos() < declaration.End() {
			continue
		}
		between := sourceText[declaration.End():comment.Range.Pos()]
		if strings.ContainsAny(between, "\n\r") {
			continue
		}
		if text.TrimWhitespace(between) != "" {
			continue
		}
		return comment.Text, true
	}
	return "", false
}

// preservedCommentsFor collects the comments that render above one import.
//
// Three kinds are dropped rather than preserved, because the rendering regenerates them: a group
// header, a stray or misspelled one among them (isImportHeaderComment), a directive comment, and
// the file description. Everything else a reader wrote above an
// import travels with it.
func preservedCommentsFor(
	sourceFile *ast.SourceFile,
	sourceText string,
	fileComments []comments.Comment,
	declaration *ast.Node,
	sectionStart int,
	descriptionBlock *comments.Comment,
) []string {
	preserved := []string{}
	triviaStart := leadingTriviaStart(declaration)
	declarationStart := tokenStart(sourceFile, declaration)

	for _, comment := range fileComments {
		if comment.Range.Pos() < triviaStart || comment.Range.End() > declarationStart {
			continue
		}
		// A comment on the same line as whatever precedes it trails that statement rather than
		// leading this one, and `trailingCommentFor` has already attached it there. Without this
		// the comment renders twice: once beside the import it describes and once above the import
		// that happens to sort next.
		if trailsPrecedingLine(sourceText, comment.Range.Pos()) {
			continue
		}
		// A comment above the section start is preamble: a license header, a file banner. It stays
		// where it is rather than being pulled into a group.
		if comment.Range.Pos() < sectionStart {
			continue
		}
		if isImportHeaderComment(comment) {
			continue
		}
		inner := strings.TrimLeft(commentInnerText(comment), " \t")
		if strings.Contains(inner, "client-only features") || strings.Contains(inner, "server-only features") {
			continue
		}
		if descriptionBlock != nil && comment.Range.Pos() == descriptionBlock.Range.Pos() {
			continue
		}
		preserved = append(preserved, comment.Text)
	}
	return preserved
}

// trailsPrecedingLine reports whether a comment begins on a line that already holds code.
//
// Walking backwards to the line start and asking whether anything non-blank precedes it is the
// whole test, and it is the difference between a comment that describes the statement it sits
// beside and one that introduces the statement below.
func trailsPrecedingLine(sourceText string, commentStart int) bool {
	for cursor := commentStart - 1; cursor >= 0; cursor-- {
		character := sourceText[cursor]
		if character == '\n' || character == '\r' {
			return false
		}
		if character != ' ' && character != '\t' {
			return true
		}
	}
	return false
}

// interleavedStatements collects the non-import statements written between the first and last
// import, and returns the offset the section ends at.
//
// The original appends these below the organized imports, which is one of the three reasons this
// port declines to ship the fixer: a statement that ran before an import would run after it. They
// are still collected, because the comparison has to reproduce the original's verdict exactly, and
// a file with interleaved code is one the original reports on.
func interleavedStatements(
	sourceFile *ast.SourceFile,
	sourceText string,
	fileComments []comments.Comment,
	statements *ast.NodeList,
	importDeclarations []*ast.Node,
	sectionStart int,
) ([]string, int) {
	firstImport := importDeclarations[0]
	lastImport := importDeclarations[len(importDeclarations)-1]

	firstIndex, lastIndex := -1, -1
	for index, statement := range statements.Nodes {
		if statement == firstImport {
			firstIndex = index
		}
		if statement == lastImport {
			lastIndex = index
		}
	}
	sectionEnd := lastImport.End()
	if firstIndex < 0 || lastIndex < 0 {
		return nil, extendPastNewline(sourceText, sectionEnd)
	}

	interleaved := []string{}
	for index := firstIndex; index <= lastIndex; index++ {
		statement := statements.Nodes[index]
		if statement.Kind == ast.KindImportDeclaration {
			continue
		}
		commentLines := []string{}
		triviaStart := leadingTriviaStart(statement)
		statementStart := tokenStart(sourceFile, statement)
		for _, comment := range fileComments {
			if comment.Range.Pos() < triviaStart || comment.Range.End() > statementStart {
				continue
			}
			if comment.Range.Pos() < sectionStart {
				continue
			}
			commentLines = append(commentLines, comment.Text)
		}
		statementText := sourceText[statementStart:statement.End()]
		if len(commentLines) > 0 {
			statementText = strings.Join(commentLines, "\n") + "\n" + statementText
		}
		interleaved = append(interleaved, statementText)

		if statement.End() > sectionEnd {
			sectionEnd = statement.End()
		}
	}

	return interleaved, extendPastNewline(sourceText, sectionEnd)
}

// extendPastNewline swallows one trailing newline after the section, matching the original.
//
// A comment trailing the last statement is swallowed first, because the rendering now carries it
// with the import it trails. Leaving it outside the span would put it in both places at once: the
// rendered section would hold a copy and the source would keep the original, so the fix would
// duplicate the comment. The verdict is unaffected, since the comparison uses the same span on both
// sides.
func extendPastNewline(sourceText string, offset int) int {
	pastComment := skipTrailingComment(sourceText, offset)
	if pastComment < len(sourceText) && sourceText[pastComment] == '\n' {
		return pastComment + 1
	}
	return pastComment
}

// skipTrailingComment advances past a comment written on the same line as what precedes it.
//
// Only a line comment: a block comment can carry a newline of its own, and swallowing one would
// pull an unrelated following line into the section. The same-line test is what makes this a
// trailing comment rather than the leading comment of whatever comes next.
func skipTrailingComment(sourceText string, offset int) int {
	cursor := offset
	for cursor < len(sourceText) && (sourceText[cursor] == ' ' || sourceText[cursor] == '\t') {
		cursor++
	}
	if cursor+1 >= len(sourceText) || sourceText[cursor] != '/' || sourceText[cursor+1] != '/' {
		return offset
	}
	for cursor < len(sourceText) && sourceText[cursor] != '\n' && sourceText[cursor] != '\r' {
		cursor++
	}
	return cursor
}

// sectionBlock is one header's worth of the canonical rendering: a heading, and the statements written under it, in
// the order they are written.
type sectionBlock struct {
	heading    string
	statements []string
}

// canonicalBlocks lays out the canonical rendering as the blocks it emits, in order, and says whether the rendering
// can be written back as a fix (planMerges).
//
// # A side-effect import is a barrier
//
// A side-effect import (`import './RegisterRuntime'`, one with no import clause) exists to run when
// it is evaluated, and the imports below it may depend on it having run: a runtime registration that
// makes the next imports resolvable, a preload that installs error handlers before the modules below
// it load. Imports evaluate in the order they are written, so a form that moved one, or moved another
// import across one, would change what the program does.
//
// So the imports split, in source order, into barriers (the side-effect imports) and runs (the
// imports between them). Each run is laid out as a whole section with no barrier is: heading by heading
// in `headings`, each sorted. Each barrier stays where it was written, as a block of its own under its
// own heading. A heading may then head more than one block in a section, which is the cost of never
// reordering across a barrier. A section with no side-effect import is one run.
//
// The one thing that crosses a barrier is a statement-level `import type {..}`, which no runtime ever
// evaluates, when it joins the value import of its module on the other side (planMerges).
func canonicalBlocks(classified []classifiedImport, headings []string) ([]sectionBlock, bool) {
	plan := planMerges(classified)
	blocks := []sectionBlock{}
	run := []int{}
	for index := range classified {
		if !classified[index].isSideEffect {
			run = append(run, index)
			continue
		}
		blocks = append(blocks, runBlocks(classified, plan, headings, run)...)
		blocks = append(blocks, sectionBlock{
			heading:    classified[index].heading,
			statements: []string{classified[index].text},
		})
		run = []int{}
	}
	return append(blocks, runBlocks(classified, plan, headings, run)...), plan.fixable
}

// runBlocks lays out one run between barriers: a block per heading that holds any of its statements, in
// `headings`, each sorted. An import merged into another of its module renders inside that one's statement
// rather than on its own. Every import is placed, because every heading HouseAliases.HeadingOf answers is in
// HouseAliases.Headings.
func runBlocks(classified []classifiedImport, plan mergePlan, headings []string, run []int) []sectionBlock {
	grouped := map[string][]int{}
	for _, index := range run {
		if plan.absorbed[index] {
			continue
		}
		grouped[classified[index].heading] = append(grouped[classified[index].heading], index)
	}

	blocks := []sectionBlock{}
	for _, heading := range headings {
		if len(grouped[heading]) == 0 {
			continue
		}
		sortGroup(classified, grouped[heading])
		statements := make([]string, 0, len(grouped[heading]))
		for _, index := range grouped[heading] {
			statements = append(statements, renderedText(plan, classified, index))
		}
		blocks = append(blocks, sectionBlock{heading: heading, statements: statements})
	}
	return blocks
}

// renderSection builds the canonical text the real section is compared against.
func renderSection(
	directive string,
	descriptionBlock *comments.Comment,
	blocks []sectionBlock,
	interleaved []string,
) string {
	lines := []string{}

	if directive != "" {
		lines = append(lines, "'"+directive+"'; "+directiveComments[directive], "")
	}
	if descriptionBlock != nil {
		lines = append(lines, descriptionBlock.Text, "")
	}

	// Every block opens with its header, and every header but the first has a blank line above it.
	for blockIndex, block := range blocks {
		if blockIndex > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, imports.OrganizedGroupHeader(block.heading))
		lines = append(lines, block.statements...)
	}

	rendered := strings.Join(lines, "\n") + "\n"

	// **Appending the interleaved text cannot change this rule's verdict, and that was scored as a
	// survivor before it was understood rather than after.**
	//
	// Whenever `interleaved` is non-empty the comparison fails either way. `sectionEnd` was extended
	// to cover the last interleaved node, so the current text ends with that node's own source,
	// while the imports block above ends with an import statement. An interleaved node is by
	// construction not an import declaration, so those two tails cannot match, and the verdict is
	// report with the append or without it. Confirmed by applying the mutation and running the whole
	// suite, including all 137 classification rows: nothing moved.
	//
	// It is kept because the text is what a fixer would emit, and because deleting it would make
	// this function stop describing the canonical form it exists to describe. A reader comparing
	// this to the original would otherwise find a rendering that silently omits a section the
	// original renders.
	if len(interleaved) > 0 {
		rendered += "\n" + strings.Join(interleaved, "\n\n") + "\n"
	}
	return rendered
}

// suppressionPrecedesSection reports whether a lint suppression sits above the section boundary.
//
// A suppression comment's meaning is positional. A comment above the first import is outside the
// compared section by design (only a `Dependencies` header, or a next-line suppression the import
// owns, moves the boundary earlier), which means the fix rewrites everything below it and leaves the
// comment where it was. For an ordinary comment that is correct and is what keeps a license header
// in place. For a suppression it is not: the lines below it have moved, and what it silenced is a
// group header now, or a different stretch of the section.
//
// A next-line suppression written directly above the first import is not this shape, because the
// section takes it in and the import carries it (ownedSuppressionsStart). What reaches here is every
// suppression the import does not own: one with a blank line or another comment under it, a
// file-scope disable, one trailing code above the section.
//
// Upstream's fixer leaves the comment displaced, which is the first of the three defects that kept
// this rule from shipping a fixer. These files are reported without a fix instead, and a reader moves
// the comment onto the line it belongs to.
//
// It exists because a suppression that stops suppressing is the one failure here that hides.
func suppressionPrecedesSection(sourceText string, fileComments []comments.Comment, sectionStart int) bool {
	for _, comment := range fileComments {
		if comment.Range.End() > sectionStart {
			continue
		}
		inner := strings.TrimLeft(commentInnerText(comment), " \t")
		if strings.HasPrefix(inner, "eslint-disable") || strings.HasPrefix(inner, "cohere-disable") ||
			strings.HasPrefix(inner, "verify-disable") {
			return true
		}
	}
	return false
}

// canRenderSafely reports whether the rendered section can be written back over the source.
//
// # Why a rendering that is correct to compare is not always correct to apply
//
// `renderSection` describes the canonical form, and for the verdict that is all it has to do: a
// file whose section differs from the canonical form is reported, and how the difference would be
// repaired never enters the question. A fixer asks a second thing of the same string, which is that
// writing it back preserves what the file meant.
//
// One shape fails that. A statement written between two imports runs before the imports below it,
// and the rendering appends it after every one of them, so applying the text would move code across
// an evaluation boundary. That is upstream's third fixer defect, reproduced here deliberately
// because the verdict has to match, and it is the one thing that cannot simply be corrected: the
// canonical form has no place to put a statement mid-section, since the imports around it are being
// reordered relative to each other.
//
// So the fixer declines these files rather than guessing. The finding still reports and a reader
// still moves the statement, which is the same outcome the rule had before it could fix anything at
// all. Measured on Kirk's tree: zero files carry the shape, so the decline costs nothing today and
// exists for the file somebody writes next.
func canRenderSafely(interleaved []string) bool {
	return len(interleaved) == 0
}

// sortGroup orders one heading's statements, given as indices into `classified`, by module path (compareModulePaths).
//
// A stable sort, so two statements of one module that stay two, a namespace import beside a named one, keep their
// written order.
func sortGroup(classified []classifiedImport, groupIndices []int) {
	sort.SliceStable(groupIndices, func(first, second int) bool {
		return compareModulePaths(classified[groupIndices[first]].source, classified[groupIndices[second]].source) < 0
	})
}

// compareModulePaths is the order of statements under one heading: by module path with case folded, and byte order
// breaking a tie, the order nexus/consistency-require-sorted-named-imports gives the names inside the braces, so
// `@nexus/source/Zebra` sorts after `@nexus/source/apple` as `Zebra` sorts after `apple` in a list of names.
//
// The order inside a heading waits on Kirk's ruling (D5 on #76rs2g8). Byte order, the other candidate, is
// strings.Compare here and nothing else.
func compareModulePaths(first string, second string) int {
	return imports.CompareCaseFolded(first, second)
}

// moduleSpecifierText reads an import's module specifier.
func moduleSpecifierText(declaration *ast.Node) string {
	importDeclaration := declaration.AsImportDeclaration()
	if importDeclaration == nil || importDeclaration.ModuleSpecifier == nil {
		return ""
	}
	if !ast.IsStringLiteralLike(importDeclaration.ModuleSpecifier) {
		return ""
	}
	return importDeclaration.ModuleSpecifier.Text()
}

// isSideEffectImport reports `import './RegisterRuntime'`, an import with no import clause, which is
// written only to run the module. `import {} from 'm'` has a clause, empty, and is not one.
func isSideEffectImport(declaration *ast.Node) bool {
	importDeclaration := declaration.AsImportDeclaration()
	return importDeclaration != nil && importDeclaration.ImportClause == nil
}

// isTypeOnlyImport reports `import type { T } from 'm'`, the statement-level form.
//
// Only the statement form counts. An inline `import { type T } from 'm'` is a value import under
// verbatimModuleSyntax, which still loads the module, so it merges and crosses a barrier as one (planMerges).
func isTypeOnlyImport(declaration *ast.Node) bool {
	importDeclaration := declaration.AsImportDeclaration()
	if importDeclaration == nil || importDeclaration.ImportClause == nil {
		return false
	}
	clause := importDeclaration.ImportClause.AsImportClause()
	return clause != nil && clause.IsTypeOnly()
}

// commentInnerText strips a comment's delimiters, giving the text the original's `comment.value`
// holds.
func commentInnerText(comment comments.Comment) string {
	text := comment.Text
	if comment.IsBlock {
		text = strings.TrimPrefix(text, "/*")
		return strings.TrimSuffix(text, "*/")
	}
	return strings.TrimPrefix(text, "//")
}

// tokenStart is a node's own text start, past its leading trivia.
//
// The SourceFile is required rather than optional: `rule.TokenRange` falls back to `node.Loc` when
// handed nil, and `Loc.Pos()` is where the trivia begins, which is the opposite of what this asks
// for. A nil here would silently return the comment's start and every offset downstream would be
// wrong by however long the comment is.
func tokenStart(sourceFile *ast.SourceFile, node *ast.Node) int {
	return int(rule.TokenRange(sourceFile, node).Pos())
}

// leadingTriviaStart is where a node's leading trivia begins, which is where its comments live.
func leadingTriviaStart(node *ast.Node) int {
	return node.Pos()
}
