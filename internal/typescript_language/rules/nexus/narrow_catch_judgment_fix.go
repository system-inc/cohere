package nexus

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// fixes are the edits that make one catch open with the defect check, and false when they can't be written
// safely. They are offered only for a catch that already reports its binding, which the check makes a boundary
// that passes, so the one edit settles the catch for certain.
//
// Every catch carries the import, never only the first. A catch's fix can fail to land, since a disable comment
// drops a finding and its fixes together, and a file whose import rode on that catch alone would take the other
// catches' calls without it, a name that resolves to nothing. Each catch's import is the same insertion at the
// same place, so the fix pass keeps one and refuses the rest as overlapping it, and the calls land beside it in
// the same pass. That matters because a run asks a rule that needs the type checker on its first pass only: a
// fix that waited for a later pass would wait for the next run.
func (judgment *narrowCatchJudgment) fixes(block *ast.Node, bindingName *ast.Node) ([]rule.Fix, bool) {
	fixes := []rule.Fix{}
	binding := bindingName.Text()

	callName, needsImport, nameable := judgment.defectCheckName(block)
	if !nameable {
		return nil, false
	}
	if needsImport && !ast.IsExternalModule(judgment.ruleContext.SourceFile) {
		return nil, false
	}

	if !judgment.opensWithUnresolvedDefectCheckName(block, callName) {
		fixes = append(fixes, judgment.callInsertion(block, callName+"("+binding+");"))
	}
	if needsImport {
		importFix, importable := judgment.importInsertion()
		if !importable {
			return nil, false
		}
		fixes = append(fixes, importFix)
	}
	if len(fixes) == 0 {
		return nil, false
	}
	return fixes, true
}

// defectCheckName is the name a call to the defect check is written with at the block, and whether the file must
// import it first. It is the local name of an import of the check the file already has, the check's own name
// where it is already in scope, as it is in the module itself, or the check's own name to import. False when the
// name is bound to something else at the block, where an import would collide or be shadowed.
func (judgment *narrowCatchJudgment) defectCheckName(block *ast.Node) (string, bool, bool) {
	typeChecker := judgment.ruleContext.TypeChecker
	for _, statement := range judgment.ruleContext.SourceFile.Statements.Nodes {
		if statement.Kind != ast.KindImportDeclaration {
			continue
		}
		clause := statement.AsImportDeclaration().ImportClause
		if clause == nil || clause.IsTypeOnly() {
			continue
		}
		for _, specifier := range imports.BindingsOf(statement).Named {
			if specifier.AsImportSpecifier().IsTypeOnly {
				continue
			}
			local := specifier.Name()
			if local == nil || !judgment.isDefectCheck(typeChecker.GetSymbolAtLocation(local)) {
				continue
			}
			return local.Text(), false, judgment.isDefectCheck(
				typeChecker.ResolveName(local.Text(), block, ast.SymbolFlagsValue, false),
			)
		}
	}
	inScope := typeChecker.ResolveName(narrowCatchDefectCheck, block, ast.SymbolFlagsValue, false)
	if inScope == nil {
		return narrowCatchDefectCheck, true, true
	}
	return narrowCatchDefectCheck, false, judgment.isDefectCheck(inScope)
}

// opensWithUnresolvedDefectCheckName says whether the block already opens with a call written with the defect
// check's name that resolves to nothing: a fix whose call landed while its import was crowded out. The import is
// all it lacks, and a second call would be a second statement to remove.
func (judgment *narrowCatchJudgment) opensWithUnresolvedDefectCheckName(block *ast.Node, callName string) bool {
	call := firstStatementCall(block)
	if call == nil {
		return false
	}
	callee := ast.SkipParentheses(call.AsCallExpression().Expression)
	return callee.Kind == ast.KindIdentifier && callee.Text() == callName &&
		judgment.ruleContext.TypeChecker.GetSymbolAtLocation(callee) == nil
}

// callInsertion writes the call as the block's first statement, on a line of its own.
func (judgment *narrowCatchJudgment) callInsertion(block *ast.Node, call string) rule.Fix {
	text := judgment.ruleContext.SourceFile.Text()
	newline := newlineOf(text)
	openBrace := rule.TokenRange(judgment.ruleContext.SourceFile, block).Pos()
	closeBrace := block.End() - 1
	outer := lineIndentation(text, openBrace)
	inner := outer + indentationUnit(outer)

	after := openBrace + 1
	for after < closeBrace && (text[after] == ' ' || text[after] == '\t') {
		after++
	}
	// A line comment after the brace ends the brace's line, so the call goes below it.
	if strings.HasPrefix(text[after:], "//") {
		if offset := strings.IndexAny(text[after:closeBrace], lineBreakCharacters); offset >= 0 {
			after += offset
		}
	}
	if after < closeBrace && strings.ContainsRune(lineBreakCharacters, rune(text[after])) {
		// The brace ends its line, so the call takes a line of its own below it, indented like what follows.
		lineStart := after + 1
		if text[after] == '\r' && lineStart < len(text) && text[lineStart] == '\n' {
			lineStart++
		}
		if next := nextCodeLineIndentation(text, lineStart, closeBrace); next != "" {
			inner = next
		}
		return rule.ReplaceRange(core.NewTextRange(lineStart, lineStart), inner+call+newline)
	}
	if after == closeBrace {
		// An empty block on one line opens into three.
		return rule.ReplaceRange(
			core.NewTextRange(openBrace+1, closeBrace),
			newline+inner+call+newline+lineIndentation(text, closeBrace),
		)
	}
	// Code shares the brace's line, so the call and that code each start a line of their own.
	return rule.ReplaceRange(core.NewTextRange(openBrace+1, after), newline+inner+call+newline+inner)
}

// importInsertion is the edit that imports the defect check: into an existing value import from the module, else as a
// declaration of its own. False when neither can be written.
func (judgment *narrowCatchJudgment) importInsertion() (rule.Fix, bool) {
	sourceFile := judgment.ruleContext.SourceFile
	text := sourceFile.Text()
	var declarations []*ast.Node
	for _, statement := range sourceFile.Statements.Nodes {
		if statement.Kind == ast.KindImportDeclaration {
			declarations = append(declarations, statement)
		}
	}
	for _, declaration := range declarations {
		if fix, merged := judgment.mergedImport(declaration); merged {
			return fix, true
		}
	}

	// The quote the file's first import writes, or the house's single quote.
	quote := "'"
	if len(declarations) > 0 {
		specifier := rule.TokenRange(sourceFile, declarations[0].AsImportDeclaration().ModuleSpecifier)
		if specifier.End() > specifier.Pos() && text[specifier.Pos()] == '"' {
			quote = "\""
		}
	}
	newline := newlineOf(text)
	statement := "import { " + narrowCatchDefectCheck + " } from " + quote + narrowCatchModule + quote + ";"
	header := imports.OrganizedGroupHeader("Nexus")

	if len(declarations) == 0 {
		at, opening := judgment.importSectionStart()
		if opening {
			return rule.ReplaceRange(core.NewTextRange(at, at), header+newline+statement+newline+newline), true
		}
		return rule.ReplaceRange(core.NewTextRange(at, at), newline+newline+header+newline+statement), true
	}

	// Among the Nexus imports, by module path, as the organized section sorts a group.
	var lastNexus *ast.Node
	for _, declaration := range declarations {
		source := importSource(declaration)
		if !imports.IsNexusImportSource(source) {
			continue
		}
		if source > narrowCatchModule {
			at := lineStartOf(text, rule.TokenRange(sourceFile, declaration).Pos())
			return rule.ReplaceRange(core.NewTextRange(at, at), statement+newline), true
		}
		lastNexus = declaration
	}
	if lastNexus != nil {
		at := lineEndOf(text, lastNexus.End())
		return rule.ReplaceRange(core.NewTextRange(at, at), newline+statement), true
	}

	// A group of its own, under its header above the first group that renders below Nexus.
	lastDeclarationEnd := declarations[len(declarations)-1].End()
	headed := false
	for lineStart := 0; lineStart < lastDeclarationEnd; {
		lineEnd := lineEndOf(text, lineStart)
		if group, isHeader := imports.OrganizedGroupOfHeader(text[lineStart:lineEnd]); isHeader {
			headed = true
			if !rendersAboveNexus(group) {
				return rule.ReplaceRange(
					core.NewTextRange(lineStart, lineStart),
					header+newline+statement+newline+newline,
				), true
			}
		}
		lineStart = lineEnd + 1
		if lineEnd < len(text) && text[lineEnd] == '\r' && lineStart < len(text) && text[lineStart] == '\n' {
			lineStart++
		}
	}
	at := lineEndOf(text, lastDeclarationEnd)
	if headed {
		return rule.ReplaceRange(core.NewTextRange(at, at), newline+newline+header+newline+statement), true
	}
	// A file that writes no headers gets none: its section is the organized-imports rule's to judge.
	return rule.ReplaceRange(core.NewTextRange(at, at), newline+statement), true
}

// mergedImport adds the defect check to a value import from the module, at the place its name sorts to among the
// names there, and false when the declaration is no such import.
func (judgment *narrowCatchJudgment) mergedImport(declaration *ast.Node) (rule.Fix, bool) {
	sourceFile := judgment.ruleContext.SourceFile
	text := sourceFile.Text()
	clause := declaration.AsImportDeclaration().ImportClause
	if clause == nil || clause.IsTypeOnly() {
		return rule.Fix{}, false
	}
	// A list with no names in it, `import {} from`, is left alone, and the check takes a declaration of its own.
	specifiers := imports.BindingsOf(declaration).Named
	if len(specifiers) == 0 || !judgment.importsModule(declaration) {
		return rule.Fix{}, false
	}
	// The named specifiers' parent is the braces they sit in.
	braces := rule.TokenRange(sourceFile, specifiers[0].Parent)
	multiline := holdsLineBreak(text[braces.Pos():braces.End()])
	newline := newlineOf(text)
	for _, specifier := range specifiers {
		if compareNames(exportedNameOf(specifier), narrowCatchDefectCheck) <= 0 {
			continue
		}
		start := rule.TokenRange(sourceFile, specifier).Pos()
		if multiline {
			at := lineStartOf(text, start)
			return rule.ReplaceRange(
				core.NewTextRange(at, at),
				lineIndentation(text, start)+narrowCatchDefectCheck+","+newline,
			), true
		}
		return rule.ReplaceRange(core.NewTextRange(start, start), narrowCatchDefectCheck+", "), true
	}
	last := specifiers[len(specifiers)-1]
	at := last.End()
	commaAt := at
	for commaAt < braces.End() && (text[commaAt] == ' ' || text[commaAt] == '\t') {
		commaAt++
	}
	trailingComma := commaAt < braces.End() && text[commaAt] == ','
	indentation := lineIndentation(text, rule.TokenRange(sourceFile, last).Pos())
	switch {
	case multiline && trailingComma:
		return rule.ReplaceRange(
			core.NewTextRange(commaAt+1, commaAt+1),
			newline+indentation+narrowCatchDefectCheck+",",
		), true
	case multiline:
		return rule.ReplaceRange(core.NewTextRange(at, at), ","+newline+indentation+narrowCatchDefectCheck), true
	case trailingComma:
		return rule.ReplaceRange(core.NewTextRange(commaAt+1, commaAt+1), " "+narrowCatchDefectCheck+","), true
	}
	return rule.ReplaceRange(core.NewTextRange(at, at), ", "+narrowCatchDefectCheck), true
}

// importsModule says whether an import declaration's module is the defect check's, by the file the checker resolves
// its specifier to.
func (judgment *narrowCatchJudgment) importsModule(declaration *ast.Node) bool {
	specifier := declaration.AsImportDeclaration().ModuleSpecifier
	if specifier == nil {
		return false
	}
	module := judgment.ruleContext.TypeChecker.GetSymbolAtLocation(specifier)
	if module == nil {
		return false
	}
	for _, moduleDeclaration := range module.Declarations() {
		if moduleDeclaration.Kind == ast.KindSourceFile &&
			judgment.isModuleFile(moduleDeclaration.AsSourceFile().FileName().AsString()) {
			return true
		}
	}
	return false
}

// importSectionStart is where a file with no imports takes its first: after a block comment that opens the file
// and describes it, or after a directive prologue, else at the very top, after any `#!` line. True when the
// place is the top, so what follows it is the file's code.
func (judgment *narrowCatchJudgment) importSectionStart() (int, bool) {
	sourceFile := judgment.ruleContext.SourceFile
	text := sourceFile.Text()
	start := 0
	if strings.HasPrefix(text, "#!") {
		start = lineEndOf(text, 0)
		if start < len(text) {
			start++
		}
	}
	statements := sourceFile.Statements.Nodes
	lastDirective := -1
	for index, statement := range statements {
		if !ast.IsPrologueDirective(statement) {
			break
		}
		lastDirective = index
	}
	if lastDirective >= 0 {
		return lineEndOf(text, statements[lastDirective].End()), false
	}
	if strings.HasPrefix(text[start:], "/*") {
		if end := strings.Index(text[start:], "*/"); end >= 0 {
			return start + end + len("*/"), false
		}
	}
	return start, true
}

// importSource is an import declaration's module specifier as written, without its quotes.
func importSource(declaration *ast.Node) string {
	specifier := declaration.AsImportDeclaration().ModuleSpecifier
	if specifier == nil || !ast.IsStringLiteralLike(specifier) {
		return ""
	}
	return specifier.Text()
}

// rendersAboveNexus says whether the organized rendering puts a group above the Nexus group. A group it doesn't
// name renders nowhere, so it is read as below.
func rendersAboveNexus(group string) bool {
	position := slices.Index(imports.OrganizedGroupOrder, group)
	return position >= 0 && position < slices.Index(imports.OrganizedGroupOrder, "Nexus")
}

// newlineOf is the line ending a text writes, `\r\n` when it writes any.
func newlineOf(text string) string {
	if strings.Contains(text, "\r\n") {
		return "\r\n"
	}
	return "\n"
}

// lineStartOf is the offset of the start of the line holding position.
func lineStartOf(text string, position int) int {
	return strings.LastIndexAny(text[:position], lineBreakCharacters) + 1
}

// lineEndOf is the offset of the line break ending the line holding position, or the text's end.
func lineEndOf(text string, position int) int {
	if offset := strings.IndexAny(text[position:], lineBreakCharacters); offset >= 0 {
		return position + offset
	}
	return len(text)
}

// lineIndentation is the spaces and tabs opening the line holding position.
func lineIndentation(text string, position int) string {
	start := lineStartOf(text, position)
	end := start
	for end < len(text) && (text[end] == ' ' || text[end] == '\t') {
		end++
	}
	return text[start:end]
}

// indentationUnit is one level more of the indentation a line already has: a tab where it indents with tabs,
// else four spaces, the house's width.
func indentationUnit(indentation string) string {
	if strings.Contains(indentation, "\t") {
		return "\t"
	}
	return "    "
}

// nextCodeLineIndentation is the indentation of the first line from lineStart that holds anything but
// whitespace, or empty when that line is the one the block closes on.
func nextCodeLineIndentation(text string, lineStart int, closeBrace int) string {
	for start := lineStart; start <= closeBrace; {
		end := lineEndOf(text, start)
		indentation := lineIndentation(text, start)
		content := start + len(indentation)
		if content < end {
			if content == closeBrace {
				return ""
			}
			return indentation
		}
		start = end + 1
	}
	return ""
}
