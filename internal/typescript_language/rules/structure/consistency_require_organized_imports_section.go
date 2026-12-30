package structure

import (
	"slices"
	"sort"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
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
	carried   []comments.Comment
	// hasSemicolon is whether the statement ends in one, which a merged statement written in its place keeps.
	hasSemicolon bool
	// importMerge is what a merge with another import of its module reads
	// (consistency_require_organized_imports_merge.go).
	importMerge
}

// leadingDirective returns the `'use client'` or `'use server'` directive when it is the file's
// first statement and the first import comes right after it, along with the statement node.
//
// Only the first statement counts. A directive written after an import is not a directive to the
// runtime either, so declining it is fidelity to the language rather than to the original.
//
// With anything else between the two, such as a `'use no memo'` or a line of code, the rendering has no place for it.
// So the directive is left alone, and the section starts at the imports as it does in a file with no directive, below
// everything that stands above them.
func leadingDirective(statements *ast.NodeList) (string, *ast.Node) {
	if statements == nil || len(statements.Nodes) < 2 || statements.Nodes[1].Kind != ast.KindImportDeclaration {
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

// importSectionStart is the offset the canonical rendering is compared from in a file whose section opens with no
// directive. One that opens with a directive starts there (importsUnderDirective).
//
// Two answers, in the original's order. It starts at the earliest header line comment above the first
// import (imports.IsHeaderComment), if there is one. Otherwise it starts at the first import's own text,
// counting the next-line suppressions it owns as part of that text (ownedSuppressionsStart).
//
// **That last case is where the original's fixer displaces a suppression**: it starts at the import
// itself, so a suppression above the first import stays above the first group header the rewrite
// writes, and silences the header. Here every comment inside the section is preserved, and any other
// comment above the first import is outside the section and stays where it is. The verdict is the
// same either way: with no header above the first import, the section's text never opens with one,
// so it differs from the rendering however far up it starts.
func importSectionStart(
	sourceFile *ast.SourceFile,
	fileComments []comments.Comment,
	firstImport *ast.Node,
	firstImportRun []comments.Comment,
) int {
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
		if !imports.IsHeaderComment(comment) {
			continue
		}
		if earliest < 0 || comment.Range.Pos() < earliest {
			earliest = comment.Range.Pos()
		}
	}
	if earliest >= 0 {
		return earliest
	}
	return ownedSuppressionsStart(firstImportRun, firstImportStart)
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
// Every other comment above the first import stays outside, where movesASuppression declines the fix
// when one of them silences a line: one with a blank line or a plain comment under it silences that
// line and not the import. One right above the import that shares its line with code belongs to that
// code, so no import carries it, and the fix is declined for it too.
func ownedSuppressionsStart(firstImportRun []comments.Comment, firstImportStart int) int {
	start := firstImportStart
	for index := len(firstImportRun) - 1; index >= 0; index-- {
		comment := firstImportRun[index]
		disable, isDisable := directives.ParseDisable(comment.Text)
		if !isDisable || disable.Scope != directives.ScopeNextLine {
			break
		}
		start = comment.Range.Pos()
	}
	return start
}

// importsUnderDirective parts the comments between a directive's line and the first import: the ones about the file,
// its preamble, and the ones about its imports, which begin at the offset it answers.
//
// The imports begin at the first header. With no header they begin at the first import, counting the comments right
// above it that silence the next line, which go along with it: the disables ownedSuppressionsStart counts, and a
// `@ts-ignore` or `@ts-expect-error`. Everything above is the preamble: what the file is, its license, a note on it.
// The rendering writes it back above every header as it was written, blank lines and all, so it stays at the top as it
// does in a file with no directive.
//
// The directive's own comment on a line of its own is left out at either end of the preamble, since the rendering
// writes it beside the directive. Another comment on the directive's line is in neither, and has no place there
// (losesAComment).
func importsUnderDirective(
	sourceFile *ast.SourceFile,
	fileComments []comments.Comment,
	firstImport *ast.Node,
	directiveNode *ast.Node,
) (preamble []comments.Comment, importsStart int) {
	lineEnd := directiveNode.End()
	if beside := trailingCommentsFor(sourceFile.Text(), fileComments, lineEnd); len(beside) > 0 {
		lineEnd = beside[len(beside)-1].Range.End()
	}
	importsStart = tokenStart(sourceFile, firstImport)
	for _, comment := range fileComments {
		if comment.Range.Pos() >= lineEnd && comment.Range.End() <= importsStart {
			preamble = append(preamble, comment)
		}
	}

	count := slices.IndexFunc(preamble, imports.IsHeaderComment)
	if count < 0 {
		count = len(preamble)
		for count > 0 && silencesTheNextLine(sourceFile, preamble[count-1]) {
			count--
		}
	}
	if count < len(preamble) {
		importsStart = preamble[count].Range.Pos()
	}
	preamble = preamble[:count]

	for len(preamble) > 0 && isDirectiveComment(preamble[0]) {
		preamble = preamble[1:]
	}
	for len(preamble) > 0 && isDirectiveComment(preamble[len(preamble)-1]) {
		preamble = preamble[:len(preamble)-1]
	}
	return preamble, importsStart
}

// silencesTheNextLine reports a next-line disable, a `@ts-ignore` or a `@ts-expect-error`.
func silencesTheNextLine(sourceFile *ast.SourceFile, comment comments.Comment) bool {
	if disable, isDisable := directives.ParseDisable(comment.Text); isDisable {
		return disable.Scope == directives.ScopeNextLine
	}
	return isSuppressionComment(sourceFile, comment)
}

// preambleText is the source from a preamble's first comment to the end of its last.
func preambleText(sourceText string, preamble []comments.Comment) string {
	if len(preamble) == 0 {
		return ""
	}
	return sourceText[preamble[0].Range.Pos():preamble[len(preamble)-1].Range.End()]
}

// classifyDeclarations turns each import into its heading, its rendered text, and what a merge reads of it.
func classifyDeclarations(
	sourceFile *ast.SourceFile,
	sourceText string,
	fileComments []comments.Comment,
	importDeclarations []*ast.Node,
	importsStart int,
	pathAliases imports.PathAliases,
) []classifiedImport {
	classified := make([]classifiedImport, 0, len(importDeclarations))

	for _, declaration := range importDeclarations {
		source := moduleSpecifierText(declaration)

		preserved := preservedCommentsFor(
			sourceFile,
			sourceText,
			fileComments,
			declaration,
			importsStart,
		)

		statement := sourceText[tokenStart(sourceFile, declaration):declaration.End()]
		trailing := trailingCommentsFor(sourceText, fileComments, declaration.End())
		importText := strings.Join(append([]string{statement}, commentTexts(trailing)...), " ")
		fullText := importText
		if len(preserved) > 0 {
			fullText = strings.Join(commentTexts(preserved), "\n") + "\n" + importText
		}

		classifiedImport := classifiedImport{
			source:       source,
			heading:      pathAliases.HeadingOf(source),
			text:         fullText,
			isSideEffect: isSideEffectImport(declaration),
			statement:    statement,
			carried:      slices.Concat(preserved, trailing),
			hasSemicolon: strings.HasSuffix(statement, ";"),
			importMerge:  readMergeShape(sourceFile, fileComments, declaration, slices.Concat(preserved, trailing)),
		}
		classified = append(classified, classifiedImport)
	}
	return classified
}

// trailingCommentsFor returns the comments written on the same line as a statement, after it, given where it ends.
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
// A comment counts as trailing when it starts after the import, or after another comment trailing it,
// and no newline separates them. The newline test is the whole predicate: a comment on the next line is
// a leading comment of the next statement and belongs to it, which is the case this must not steal.
func trailingCommentsFor(sourceText string, fileComments []comments.Comment, end int) []comments.Comment {
	trailing := []comments.Comment{}
	lineReached := end
	for _, comment := range fileComments {
		if comment.Range.Pos() < end {
			continue
		}
		// The compiler says what is blank here, so a blank outside ASCII counts as it did when the file was parsed.
		isBesideCode := scanner.SkipTrivia(sourceText, lineReached) < comment.Range.Pos()
		if isBesideCode || strings.ContainsAny(sourceText[lineReached:comment.Range.Pos()], "\n\r") {
			break
		}
		trailing = append(trailing, comment)
		lineReached = comment.Range.End()
	}
	return trailing
}

// preservedCommentsFor collects the comments that render above one import.
//
// A group header is dropped rather than preserved, because the rendering writes them itself, and a stray or
// misspelled one with it (imports.IsHeaderComment). Everything else a reader wrote above an import, and below where
// the imports begin, travels with it.
func preservedCommentsFor(
	sourceFile *ast.SourceFile,
	sourceText string,
	fileComments []comments.Comment,
	declaration *ast.Node,
	importsStart int,
) []comments.Comment {
	preserved := []comments.Comment{}
	triviaStart := leadingTriviaStart(declaration)
	declarationStart := tokenStart(sourceFile, declaration)

	// The comments on the line the statement above ends trail that statement rather than leading this
	// one, and trailingCommentsFor has already attached them there. Without this one of them renders
	// twice: once beside the import it describes and once above the import that happens to sort next.
	leadingStart := triviaStart
	if triviaStart > 0 {
		if above := trailingCommentsFor(sourceText, fileComments, triviaStart); len(above) > 0 {
			leadingStart = above[len(above)-1].Range.End()
		}
	}

	for _, comment := range fileComments {
		if comment.Range.Pos() < leadingStart || comment.Range.End() > declarationStart {
			continue
		}
		// A comment above where the imports begin is preamble: a license header, a file banner, a note on the
		// file. It stays where it is rather than being pulled into a group.
		if comment.Range.Pos() < importsStart {
			continue
		}
		if imports.IsHeaderComment(comment) {
			continue
		}
		preserved = append(preserved, comment)
	}
	return preserved
}

// isDirectiveComment reports a comment that says what one of directiveComments says and nothing more, which the
// rendering writes beside the directive itself.
func isDirectiveComment(comment comments.Comment) bool {
	inner := text.TrimWhitespace(commentInnerText(comment))
	for _, directiveComment := range directiveComments {
		if inner == strings.TrimPrefix(directiveComment, "// ") {
			return true
		}
	}
	return false
}

// losesAComment reports whether the section holds a comment the rendering has no place for, such as one a reader wrote
// beside the `'use client'` directive, where the rendering writes its own. The section is then reported without a fix.
//
// It asks of every comment rather than of the places known to have no room, so that one nobody thought of holds the
// fix back and isn't deleted.
func losesAComment(sourceFile *ast.SourceFile, fileComments []comments.Comment, section organizedImportSection) bool {
	for _, comment := range fileComments {
		if comment.Range.Pos() < section.sectionStart || comment.Range.Pos() >= section.sectionEnd {
			continue
		}
		isRewritten := isRewrittenComment(comment)
		isPreamble := slices.ContainsFunc(section.preamble, func(above comments.Comment) bool {
			return above.Range == comment.Range
		})
		if !isRewritten && !isPreamble && !isWithAnImport(sourceFile, section, comment) {
			return true
		}
	}
	return false
}

// isRewrittenComment reports a comment the rendering writes itself, in its own words and place: a group's header, and
// what stands beside the directive.
func isRewrittenComment(comment comments.Comment) bool {
	return imports.IsHeaderComment(comment) || isDirectiveComment(comment)
}

// rewrittenComments is the range of each comment of the section the rendering leaves out or writes itself. One in the
// preamble stays as it was written.
func rewrittenComments(fileComments []comments.Comment, section organizedImportSection) []core.TextRange {
	var rewritten []core.TextRange
	for _, comment := range fileComments {
		isInSection := comment.Range.Pos() >= section.sectionStart && comment.Range.Pos() < section.sectionEnd
		isPreamble := slices.ContainsFunc(section.preamble, func(above comments.Comment) bool {
			return above.Range == comment.Range
		})
		if isInSection && !isPreamble && isRewrittenComment(comment) {
			rewritten = append(rewritten, comment.Range)
		}
	}
	return rewritten
}

// isWithAnImport reports a comment inside an import, or one an import carries above it or after it.
func isWithAnImport(sourceFile *ast.SourceFile, section organizedImportSection, comment comments.Comment) bool {
	for index, declaration := range section.importDeclarations {
		if comment.Range.Pos() >= tokenStart(sourceFile, declaration) && comment.Range.End() <= declaration.End() {
			return true
		}
		if slices.ContainsFunc(section.classified[index].carried, func(carried comments.Comment) bool {
			return carried.Range == comment.Range
		}) {
			return true
		}
	}
	return false
}

// commentTexts is each comment as written, with its delimiters.
func commentTexts(written []comments.Comment) []string {
	texts := make([]string, 0, len(written))
	for _, comment := range written {
		texts = append(texts, comment.Text)
	}
	return texts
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
		return nil, extendPastNewline(sourceText, fileComments, sectionEnd)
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

	return interleaved, extendPastNewline(sourceText, fileComments, sectionEnd)
}

// extendPastNewline swallows the comments trailing the section's last import, then one line ending, matching the
// original.
//
// The comments are the ones trailingCommentsFor attaches to that import, line comments or block comments, so the
// rendering carries them with the import and the span takes them out of the source. A span that stopped short of one
// would leave the source's copy beside the rendering's, and the fix would write the comment twice. A block comment
// running onto later lines is swallowed whole, as the rendering carries it whole. The verdict is unaffected, since
// the comparison uses the same span on both sides.
func extendPastNewline(sourceText string, fileComments []comments.Comment, offset int) int {
	end := offset
	if trailing := trailingCommentsFor(sourceText, fileComments, offset); len(trailing) > 0 {
		end = trailing[len(trailing)-1].Range.End()
	}
	switch rest := sourceText[end:]; {
	case strings.HasPrefix(rest, "\r\n"):
		return end + 2
	case strings.HasPrefix(rest, "\n"):
		return end + 1
	}
	return end
}

// withLineFeeds is a text with each Windows line ending in it written as a line feed.
func withLineFeeds(written string) string {
	return strings.ReplaceAll(written, "\r\n", "\n")
}

// withLineEndingsOf is a text of line feeds with the line endings of a file, which are those of its first line.
func withLineEndingsOf(sourceText string, written string) string {
	firstLine, _, _ := strings.Cut(sourceText, "\n")
	if strings.HasSuffix(firstLine, "\r") {
		return strings.ReplaceAll(written, "\n", "\r\n")
	}
	return written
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
// rather than on its own. Every import is placed, because every heading PathAliases.HeadingOf answers is in
// PathAliases.Headings.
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
	preamble string,
	blocks []sectionBlock,
	interleaved []string,
) string {
	lines := []string{}

	if directive != "" {
		lines = append(lines, "'"+directive+"'; "+directiveComments[directive], "")
	}
	if preamble != "" {
		lines = append(lines, preamble, "")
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

// losesAStatement reports whether the span the fix replaces holds a statement the rendering has no place for: any but
// an import and the directive the section opens with. The section is then reported without a fix.
//
// # Why a rendering that is correct to compare is not always correct to apply
//
// `renderSection` describes the canonical form, and for the verdict that is all it has to do: a
// file whose section differs from the canonical form is reported, and how the difference would be
// repaired never enters the question. A fixer asks a second thing of the same string, which is that
// writing it back preserves what the file meant.
//
// A statement written between two imports runs before the imports below it, and the rendering appends it after every
// one of them, so applying the text would move code across an evaluation boundary. That is upstream's third fixer
// defect, reproduced here deliberately because the verdict has to match, and it is the one thing that cannot simply be
// corrected: the canonical form has no place to put a statement mid-section, since the imports around it are being
// reordered relative to each other. So the fixer declines these files, and a reader moves the statement.
//
// It asks of every statement in the span rather than of the places known to hold one, so that one nobody thought of
// holds the fix back and isn't deleted.
func losesAStatement(sourceFile *ast.SourceFile, section organizedImportSection) bool {
	return slices.ContainsFunc(sourceFile.Statements.Nodes, func(statement *ast.Node) bool {
		if statement.Kind == ast.KindImportDeclaration || statement == section.directiveNode {
			return false
		}
		return tokenStart(sourceFile, statement) < section.sectionEnd && statement.End() > section.sectionStart
	})
}

// sortGroup orders one heading's statements, given as indices into `classified`, by module path
// (imports.CompareModulePaths).
//
// A stable sort, so two statements of one module that stay two, a namespace import beside a named one, keep their
// written order.
func sortGroup(classified []classifiedImport, groupIndices []int) {
	sort.SliceStable(groupIndices, func(first, second int) bool {
		return imports.CompareModulePaths(
			classified[groupIndices[first]].source,
			classified[groupIndices[second]].source,
		) < 0
	})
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
