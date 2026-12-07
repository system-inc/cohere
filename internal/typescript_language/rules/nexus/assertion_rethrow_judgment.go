package nexus

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/control_flow_graph"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// assertionRethrowModuleExtensions are the extensions a file the module's name maps to is written with, Adamic's
// `.a` among them, the declaration file's first so its `.ts` is cut whole.
var assertionRethrowModuleExtensions = []string{".d.ts", ".ts", ".tsx", ".mts", ".cts", ".a"}

// assertionRethrowJudgment is one file's state: what the rule read of the program for it, read before the file is
// judged, since a program without the helper declines every file.
type assertionRethrowJudgment struct {
	ruleContext rule.Context
	// modulePaths is where the program's `paths` map the module's name, each without an extension, and empty when
	// they don't map it.
	modulePaths []string
	// caseSensitive is whether the program's host tells file names apart by case.
	caseSensitive bool
}

// check judges one catch clause.
func (judgment *assertionRethrowJudgment) check(node *ast.Node) {
	clause := node.AsCatchClause()
	if clause.Block == nil {
		return
	}
	var bindingName *ast.Node
	var bindingSymbol *ast.Symbol
	if clause.VariableDeclaration != nil {
		bindingName = clause.VariableDeclaration.Name()
		if bindingName != nil && bindingName.Kind == ast.KindIdentifier {
			bindingSymbol = judgment.ruleContext.TypeChecker.GetSymbolAtLocation(bindingName)
		}
	}

	if bindingSymbol != nil && judgment.opensWithHelper(clause.Block, bindingSymbol) {
		return
	}
	if judgment.namesAssertionError(clause.Block) {
		return
	}
	exits := control_flow_graph.ExitsOf(clause.Block)
	kind, rethrows := judgment.rethrowKind(exits, bindingSymbol)
	if rethrows {
		return
	}
	judgment.ruleContext.Note(kind)

	catchStart := rule.TokenRange(judgment.ruleContext.SourceFile, node).Pos()
	catchKeyword := core.NewTextRange(catchStart, catchStart+len("catch"))
	fixes, fixable := judgment.fixes(node, bindingName)
	if !fixable {
		judgment.ruleContext.Note(assertionRethrowFixDeclinedKey)
		judgment.ruleContext.ReportRange(catchKeyword, correctnessRequireAssertionRethrowMessage())
		return
	}
	judgment.ruleContext.ReportRangeWithFixes(catchKeyword, correctnessRequireAssertionRethrowMessage(), fixes...)
}

// rethrowKind says whether every path through the block ends in a throw of the binding, and when not, which
// kind of finding it is.
func (judgment *assertionRethrowJudgment) rethrowKind(
	exits control_flow_graph.BlockExits,
	bindingSymbol *ast.Symbol,
) (string, bool) {
	if len(exits.Throws) == 0 {
		return assertionRethrowNeverThrows, false
	}
	for _, throw := range exits.Throws {
		if bindingSymbol == nil || !judgment.isBinding(throw.AsThrowStatement().Expression, bindingSymbol) {
			return assertionRethrowWraps, false
		}
	}
	if exits.EndReachable || exits.Escapes {
		return assertionRethrowThrowsOnSome, false
	}
	return "", true
}

// isBinding says whether an expression is the clause's binding itself, through parentheses.
func (judgment *assertionRethrowJudgment) isBinding(expression *ast.Node, bindingSymbol *ast.Symbol) bool {
	if expression == nil {
		return false
	}
	unwrapped := ast.SkipParentheses(expression)
	return unwrapped.Kind == ast.KindIdentifier &&
		judgment.ruleContext.TypeChecker.GetSymbolAtLocation(unwrapped) == bindingSymbol
}

// opensWithHelper says whether the block's first statement is nexus's helper called with the binding.
func (judgment *assertionRethrowJudgment) opensWithHelper(block *ast.Node, bindingSymbol *ast.Symbol) bool {
	call := firstStatementCall(block)
	if call == nil {
		return false
	}
	arguments := call.AsCallExpression().Arguments
	if arguments == nil || len(arguments.Nodes) != 1 || !judgment.isBinding(arguments.Nodes[0], bindingSymbol) {
		return false
	}
	return judgment.isHelper(judgment.calleeSymbol(call))
}

// firstStatementCall is the block's first statement when it is a plain call, not an optional one, or nil.
func firstStatementCall(block *ast.Node) *ast.Node {
	statements := block.AsBlock().Statements
	if statements == nil || len(statements.Nodes) == 0 || statements.Nodes[0].Kind != ast.KindExpressionStatement {
		return nil
	}
	expression := ast.SkipParentheses(statements.Nodes[0].AsExpressionStatement().Expression)
	if expression.Kind != ast.KindCallExpression || expression.Flags&ast.NodeFlagsOptionalChain != 0 {
		return nil
	}
	return expression
}

// calleeSymbol is the symbol a call's callee names: a bare name, or a property of a namespace.
func (judgment *assertionRethrowJudgment) calleeSymbol(call *ast.Node) *ast.Symbol {
	callee := ast.SkipParentheses(call.AsCallExpression().Expression)
	switch callee.Kind {
	case ast.KindIdentifier:
		return judgment.ruleContext.TypeChecker.GetSymbolAtLocation(callee)
	case ast.KindPropertyAccessExpression:
		return judgment.ruleContext.TypeChecker.GetSymbolAtLocation(callee.AsPropertyAccessExpression().Name())
	}
	return nil
}

// namesAssertionError says whether the block's own code refers to the AssertionError the module declares, by a
// value reference that resolves to it: an instanceof test, a property read off the class, anything but a type. A
// catch that names it handles a broken claim on purpose, as Assert.throws does when it marks a failure judged, so
// it swallows nothing by accident and needs no helper. A reference inside a nested function doesn't count, since
// the function may never run on the catch's path.
func (judgment *assertionRethrowJudgment) namesAssertionError(block *ast.Node) bool {
	names := false
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if names || control_flow_graph.IsRoot(node) {
			return names
		}
		// Every identifier is resolved rather than its text compared, so an import of the class under another name
		// counts and a local class of the same name doesn't.
		if node.Kind == ast.KindIdentifier && !ast.IsPartOfTypeNode(node) && judgment.isModuleExport(
			judgment.ruleContext.TypeChecker.GetSymbolAtLocation(node),
			assertionRethrowErrorClass,
		) {
			names = true
			return true
		}
		node.ForEachChild(visit)
		return names
	}
	block.ForEachChild(visit)
	return names
}

// exportsHelper says whether one of the module's files exports the helper a call is known by, read through the
// checker: the file's module symbol, and among its exports one of the helper's name that is, through any alias, the
// module's own declaration of it. A module that exports another function under the helper's name, or the helper
// only under another name, has no call isHelper would know.
func (judgment *assertionRethrowJudgment) exportsHelper(moduleFiles []*ast.SourceFile) bool {
	for _, moduleFile := range moduleFiles {
		module := judgment.ruleContext.TypeChecker.GetSymbolOfDeclaration(moduleFile.AsNode())
		if module == nil {
			// A file that isn't a module exports nothing.
			continue
		}
		for _, exported := range judgment.ruleContext.TypeChecker.GetExportsOfModule(module) {
			if exported.Name() == assertionRethrowHelper && judgment.isHelper(exported) {
				return true
			}
		}
	}
	return false
}

// isHelper says whether a symbol, through any import alias, is the helper the module declares.
func (judgment *assertionRethrowJudgment) isHelper(symbol *ast.Symbol) bool {
	return judgment.isModuleExport(symbol, assertionRethrowHelper)
}

// isModuleExport says whether a symbol, through any import alias, is the declaration of the given name in the
// module.
func (judgment *assertionRethrowJudgment) isModuleExport(symbol *ast.Symbol, name string) bool {
	if symbol == nil {
		return false
	}
	resolved := symbol
	if symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		resolved = checker.SkipAlias(symbol, judgment.ruleContext.TypeChecker)
	}
	if resolved == nil || resolved.Name() != name || len(resolved.Declarations()) == 0 {
		return false
	}
	for _, declaration := range resolved.Declarations() {
		file := ast.GetSourceFileOfNode(declaration)
		if file == nil || !judgment.isModuleFile(file.FileName().AsString()) {
			return false
		}
	}
	return true
}

// isModuleFile says whether a file is the one the module's name maps to: a mapped path with a source extension,
// or the index file of a mapped directory.
func (judgment *assertionRethrowJudgment) isModuleFile(fileName string) bool {
	stem := normalizedPathText(fileName)
	for _, extension := range assertionRethrowModuleExtensions {
		if trimmed, cut := strings.CutSuffix(stem, extension); cut {
			stem = trimmed
			break
		}
	}
	for _, modulePath := range judgment.modulePaths {
		for _, candidate := range []string{modulePath, modulePath + "/index"} {
			if candidate == stem || (!judgment.caseSensitive && strings.EqualFold(candidate, stem)) {
				return true
			}
		}
	}
	return false
}

// assertionRethrowModuleFiles are the program's files that isModuleFile reads as the module, looked up by name: each
// mapped path, or the index of a mapped directory, with each of the module's extensions.
func assertionRethrowModuleFiles(program rule.Program, modulePaths []string) []*ast.SourceFile {
	moduleFiles := []*ast.SourceFile{}
	for _, modulePath := range modulePaths {
		for _, stem := range []string{modulePath, modulePath + "/index"} {
			for _, extension := range assertionRethrowModuleExtensions {
				if moduleFile := program.GetSourceFile(stem + extension); moduleFile != nil {
					moduleFiles = append(moduleFiles, moduleFile)
				}
			}
		}
	}
	return moduleFiles
}

// assertionRethrowModulePaths maps the module's name through compiler `paths` as the compiler does: a key equal
// to the name wins, else the wildcard key with the longest prefix that matches, and its targets are taken in
// order, resolved against the directory of the tsconfig that wrote them. Nil when no key matches, which means
// the file's program can't import nexus by its alias.
func assertionRethrowModulePaths(options *core.CompilerOptions, currentDirectory string) []string {
	if options == nil || options.Paths.Size() == 0 {
		return nil
	}
	var matchedTargets []string
	matchedWildcard := ""
	longestPrefix := -1
	for pattern, targets := range options.Paths.Entries() {
		if pattern == assertionRethrowModule {
			matchedTargets, matchedWildcard = targets, ""
			break
		}
		star := strings.IndexByte(pattern, '*')
		if star < 0 || strings.Count(pattern, "*") != 1 {
			continue
		}
		prefix, suffix := pattern[:star], pattern[star+1:]
		if len(assertionRethrowModule) < len(prefix)+len(suffix) ||
			!strings.HasPrefix(assertionRethrowModule, prefix) ||
			!strings.HasSuffix(assertionRethrowModule, suffix) ||
			len(prefix) <= longestPrefix {
			continue
		}
		longestPrefix = len(prefix)
		matchedTargets = targets
		matchedWildcard = assertionRethrowModule[len(prefix) : len(assertionRethrowModule)-len(suffix)]
	}
	if len(matchedTargets) == 0 {
		return nil
	}
	basePath := normalizedPathText(options.GetPathsBasePath(tspath.RootedDirectoryPath(currentDirectory)).AsString())
	paths := make([]string, 0, len(matchedTargets))
	for _, target := range matchedTargets {
		substituted := strings.Replace(target, "*", matchedWildcard, 1)
		paths = append(paths, tspath.NormalizePath(tspath.ResolvePath(basePath, substituted)))
	}
	return paths
}

// fixes are the edits that make one catch open with the helper, and false when they can't be written safely.
//
// Every catch carries the import, never only the first. A catch's fix can fail to land, since a disable comment
// drops a finding and its fixes together, and a file whose import rode on that catch alone would take the other
// catches' calls without it, a name that resolves to nothing. Each catch's import is the same insertion at the
// same place, so the fix pass keeps one and refuses the rest as overlapping it, and the calls land beside it in
// the same pass. That matters because a run asks a rule that needs the type checker on its first pass only: a
// fix that waited for a later pass would wait for the next run.
func (judgment *assertionRethrowJudgment) fixes(catchNode *ast.Node, bindingName *ast.Node) ([]rule.Fix, bool) {
	block := catchNode.AsCatchClause().Block
	fixes := []rule.Fix{}

	binding := ""
	switch {
	case bindingName == nil:
		binding = judgment.freeBindingName(block)
		if binding == "" {
			return nil, false
		}
		catchStart := rule.TokenRange(judgment.ruleContext.SourceFile, catchNode).Pos()
		at := catchStart + len("catch")
		fixes = append(fixes, rule.ReplaceRange(core.NewTextRange(at, at), "("+binding+")"))
	case bindingName.Kind == ast.KindIdentifier:
		binding = bindingName.Text()
	default:
		return nil, false
	}

	callName, needsImport, nameable := judgment.helperName(block)
	if !nameable {
		return nil, false
	}
	if needsImport && !ast.IsExternalModule(judgment.ruleContext.SourceFile) {
		return nil, false
	}

	if !judgment.opensWithUnresolvedHelperName(block, callName) {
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

// helperName is the name a call to the helper is written with at the block, and whether the file must import
// it first. It is the local name of an import of the helper the file already has, the helper's own name where
// it is already in scope, as it is in the module itself, or the helper's own name to import. False when the
// name is bound to something else at the block, where an import would collide or be shadowed.
func (judgment *assertionRethrowJudgment) helperName(block *ast.Node) (string, bool, bool) {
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
			if local == nil || !judgment.isHelper(typeChecker.GetSymbolAtLocation(local)) {
				continue
			}
			return local.Text(), false, judgment.isHelper(
				typeChecker.ResolveName(local.Text(), block, ast.SymbolFlagsValue, false),
			)
		}
	}
	inScope := typeChecker.ResolveName(assertionRethrowHelper, block, ast.SymbolFlagsValue, false)
	if inScope == nil {
		return assertionRethrowHelper, true, true
	}
	return assertionRethrowHelper, false, judgment.isHelper(inScope)
}

// opensWithUnresolvedHelperName says whether the block already opens with a call written with the helper's name
// that resolves to nothing: a fix whose call landed while its import was crowded out. The import is all it
// lacks, and a second call would be a second statement to remove.
func (judgment *assertionRethrowJudgment) opensWithUnresolvedHelperName(block *ast.Node, callName string) bool {
	call := firstStatementCall(block)
	if call == nil {
		return false
	}
	callee := ast.SkipParentheses(call.AsCallExpression().Expression)
	return callee.Kind == ast.KindIdentifier && callee.Text() == callName &&
		judgment.ruleContext.TypeChecker.GetSymbolAtLocation(callee) == nil
}

// freeBindingName is the first of the binding names that is no name in scope at the block and that the block
// never mentions, since a binding of a name the block reads would capture what it reads. Empty when none is.
func (judgment *assertionRethrowJudgment) freeBindingName(block *ast.Node) string {
	mentioned := map[string]bool{}
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if node.Kind == ast.KindIdentifier {
			mentioned[node.Text()] = true
		}
		node.ForEachChild(visit)
		return false
	}
	block.ForEachChild(visit)
	for _, name := range assertionRethrowBindingNames {
		if mentioned[name] {
			continue
		}
		meaning := ast.SymbolFlagsValue | ast.SymbolFlagsType | ast.SymbolFlagsNamespace
		if judgment.ruleContext.TypeChecker.ResolveName(name, block, meaning, false) != nil {
			continue
		}
		return name
	}
	return ""
}

// callInsertion writes the call as the block's first statement, on a line of its own.
func (judgment *assertionRethrowJudgment) callInsertion(block *ast.Node, call string) rule.Fix {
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

// importInsertion is the edit that imports the helper: into an existing value import from the module, else as a
// declaration of its own. False when neither can be written.
func (judgment *assertionRethrowJudgment) importInsertion() (rule.Fix, bool) {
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
	statement := "import { " + assertionRethrowHelper + " } from " + quote + assertionRethrowModule + quote + ";"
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
		if source > assertionRethrowModule {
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

// mergedImport adds the helper to a value import from the module, at the place its name sorts to among the
// names there, and false when the declaration is no such import.
func (judgment *assertionRethrowJudgment) mergedImport(declaration *ast.Node) (rule.Fix, bool) {
	sourceFile := judgment.ruleContext.SourceFile
	text := sourceFile.Text()
	clause := declaration.AsImportDeclaration().ImportClause
	if clause == nil || clause.IsTypeOnly() {
		return rule.Fix{}, false
	}
	// A list with no names in it, `import {} from`, is left alone, and the helper takes a declaration of its own.
	specifiers := imports.BindingsOf(declaration).Named
	if len(specifiers) == 0 || !judgment.importsModule(declaration) {
		return rule.Fix{}, false
	}
	// The named specifiers' parent is the braces they sit in.
	braces := rule.TokenRange(sourceFile, specifiers[0].Parent)
	multiline := holdsLineBreak(text[braces.Pos():braces.End()])
	newline := newlineOf(text)
	for _, specifier := range specifiers {
		if compareNames(exportedNameOf(specifier), assertionRethrowHelper) <= 0 {
			continue
		}
		start := rule.TokenRange(sourceFile, specifier).Pos()
		if multiline {
			at := lineStartOf(text, start)
			return rule.ReplaceRange(
				core.NewTextRange(at, at),
				lineIndentation(text, start)+assertionRethrowHelper+","+newline,
			), true
		}
		return rule.ReplaceRange(core.NewTextRange(start, start), assertionRethrowHelper+", "), true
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
			newline+indentation+assertionRethrowHelper+",",
		), true
	case multiline:
		return rule.ReplaceRange(core.NewTextRange(at, at), ","+newline+indentation+assertionRethrowHelper), true
	case trailingComma:
		return rule.ReplaceRange(core.NewTextRange(commaAt+1, commaAt+1), " "+assertionRethrowHelper+","), true
	}
	return rule.ReplaceRange(core.NewTextRange(at, at), ", "+assertionRethrowHelper), true
}

// importsModule says whether an import declaration's module is the helper's, by the file the checker resolves
// its specifier to.
func (judgment *assertionRethrowJudgment) importsModule(declaration *ast.Node) bool {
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
func (judgment *assertionRethrowJudgment) importSectionStart() (int, bool) {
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
