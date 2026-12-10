package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/comments"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// clockDoorJudgment is one file's state: what the rule read of the program for it, read on the first read of a
// clock-shaped name, since most files have none.
type clockDoorJudgment struct {
	ruleContext rule.Context
	// modulePaths is where the program's `paths` map the module's name, each without an extension, and empty when
	// they don't map it.
	modulePaths []string
	// moduleFiles are the program's files the module's name maps to, whose exports say whether it has the door.
	moduleFiles []*ast.SourceFile
	// caseSensitive is whether the program's host tells file names apart by case.
	caseSensitive bool
	// doorRead and hasDoor are whether the program was read yet, and whether its module exports the door.
	doorRead bool
	hasDoor  bool
	// globals are the global symbols asked about so far, by name, nil for a name no global has.
	globals map[string]*ast.Symbol
}

// checkCall reports `Date.now()`, `performance.now()`, and a call of `setTimeout` or `setInterval`.
func (judgment *clockDoorJudgment) checkCall(node *ast.Node) {
	callee := ast.SkipParentheses(node.AsCallExpression().Expression)
	if callee.Kind == ast.KindPropertyAccessExpression && callee.Name().Text() == "now" {
		receiver := ast.SkipParentheses(callee.Expression())
		switch {
		case judgment.isGlobal(receiver, "Date"):
			judgment.report(node, clockDoorDateNow)
		case judgment.isGlobal(receiver, "performance"):
			judgment.report(node, clockDoorPerformanceNow)
		}
		return
	}
	switch {
	case judgment.isGlobal(callee, "setTimeout"):
		judgment.report(callee, clockDoorTimeout)
	case judgment.isGlobal(callee, "setInterval"):
		judgment.report(callee, clockDoorInterval)
	}
}

// checkNew reports `new Date()` with no argument; one with an argument converts a value and reads no clock.
func (judgment *clockDoorJudgment) checkNew(node *ast.Node) {
	expression := node.AsNewExpression()
	if expression.Arguments != nil && len(expression.Arguments.Nodes) > 0 {
		return
	}
	if judgment.isGlobal(ast.SkipParentheses(expression.Expression), "Date") {
		judgment.report(node, clockDoorNewDate)
	}
}

// isGlobal says whether an expression, a name or a property read off `globalThis`, is the global of a name: its
// symbol is the one the name resolves to with no scope around it, declared only in declaration files. The name is
// compared first, so the checker is asked only about a clock's name, in a program whose nexus has the door.
func (judgment *clockDoorJudgment) isGlobal(expression *ast.Node, name string) bool {
	var nameNode *ast.Node
	switch expression.Kind {
	case ast.KindIdentifier:
		nameNode = expression
	case ast.KindPropertyAccessExpression:
		nameNode = expression.Name()
	}
	if nameNode == nil || nameNode.Kind != ast.KindIdentifier || nameNode.Text() != name || !judgment.programHasDoor() {
		return false
	}
	global, asked := judgment.globals[name]
	if !asked {
		global = judgment.ruleContext.TypeChecker.ResolveName(name, nil, ast.SymbolFlagsValue, false)
		if !rule.IsDeclaredOnlyInDeclarationFiles(global) {
			// A global the program's own source declares is the program's, not the machine's.
			global = nil
		}
		judgment.globals[name] = global
	}
	return global != nil && judgment.ruleContext.TypeChecker.GetSymbolAtLocation(nameNode) == global
}

// programHasDoor says whether the program's nexus has the door, read once for the file: one of the files the
// module's name maps to exports both `currentClock` and `currentDate`, read through the checker by name.
func (judgment *clockDoorJudgment) programHasDoor() bool {
	if judgment.doorRead {
		return judgment.hasDoor
	}
	judgment.doorRead = true
	typeChecker := judgment.ruleContext.TypeChecker
	for _, moduleFile := range judgment.moduleFiles {
		module := typeChecker.GetSymbolOfDeclaration(moduleFile.AsNode())
		if module == nil {
			// A file that isn't a module exports nothing.
			continue
		}
		exported := map[string]bool{}
		for _, symbol := range typeChecker.GetExportsOfModule(module) {
			exported[symbol.Name()] = true
		}
		if exported[clockDoorClock] && exported[clockDoorDate] {
			judgment.hasDoor = true
			break
		}
	}
	return judgment.hasDoor
}

// report reports one read of the clock on node, with its fix where it has one.
func (judgment *clockDoorJudgment) report(node *ast.Node, read clockDoorRead) {
	message := rule.Message{
		Id:          read.id,
		Description: clockDoorTexts[read.id].Render(map[string]string{"module": clockDoorModule}),
	}
	fix, fixable := judgment.fix(node, read)
	if !fixable {
		judgment.ruleContext.ReportNode(node, message)
		return
	}
	judgment.ruleContext.ReportNodeWithFixes(node, message, fix)
}

// fix is the read rewritten as its reading on the clock in effect, joined with the import its call needs, and false
// where the rule offers none, each such reason counted under a note.
func (judgment *clockDoorJudgment) fix(node *ast.Node, read clockDoorRead) (rule.Fix, bool) {
	if read.replacement == "" {
		return rule.Fix{}, false
	}
	ruleContext := judgment.ruleContext
	fileName := ruleContext.SourceFile.FileName().AsString()
	if isMappedModuleFile(judgment.modulePaths, judgment.caseSensitive, fileName) {
		ruleContext.Note("no fix: the clock's own module")
		return rule.Fix{}, false
	}
	if node.Kind == ast.KindCallExpression && node.AsCallExpression().Arguments != nil &&
		len(node.AsCallExpression().Arguments.Nodes) > 0 {
		ruleContext.Note("no fix: a read given arguments")
		return rule.Fix{}, false
	}
	readRange := rule.TokenRange(ruleContext.SourceFile, node)
	for _, comment := range comments.ForFile(ruleContext) {
		if comment.Range.Pos() >= readRange.Pos() && comment.Range.End() <= readRange.End() {
			ruleContext.Note("no fix: a comment inside the read")
			return rule.Fix{}, false
		}
	}
	replacement := ruleContext.ReplaceNode(node, read.replacement)
	inScope, usable := judgment.doorNameAt(read.importName, node)
	if !usable {
		ruleContext.Note("no fix: " + read.importName + " names something else here")
		return rule.Fix{}, false
	}
	if inScope {
		return replacement, true
	}
	importEdit, writable := namedImportEdit(ruleContext, clockDoorModule, read.importName)
	if !writable {
		ruleContext.Note("no fix: a script, which an import would make a module")
		return rule.Fix{}, false
	}
	return ruleContext.MergeFixes([]rule.Fix{importEdit, replacement})
}

// doorNameAt says what a name of the door means at a node: in scope already when it resolves, through any import
// alias, to the module's own declaration, and usable when it is that or resolves to nothing, so an import can bring
// it in. A name that resolves to anything else, a local function of the same name, can't be called as the door.
func (judgment *clockDoorJudgment) doorNameAt(name string, at *ast.Node) (bool, bool) {
	typeChecker := judgment.ruleContext.TypeChecker
	symbol := typeChecker.ResolveName(name, at, ast.SymbolFlagsValue, false)
	if symbol == nil {
		return false, true
	}
	if symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		symbol = checker.SkipAlias(symbol, typeChecker)
	}
	if symbol == nil || len(symbol.Declarations()) == 0 {
		return false, false
	}
	for _, declaration := range symbol.Declarations() {
		file := ast.GetSourceFileOfNode(declaration)
		if file == nil ||
			!isMappedModuleFile(judgment.modulePaths, judgment.caseSensitive, file.FileName().AsString()) {
			return false, false
		}
	}
	return true, true
}
