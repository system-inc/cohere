package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// standardStreamsDoorJudgment is one file's state: the doors of standard output and standard error, read of the
// program on the first call of a console-shaped name, since most files have none.
type standardStreamsDoorJudgment struct {
	standardOutput *doorJudgment
	standardError  *doorJudgment
	// membersRead and hasMembers are whether the doors' members were read yet, and whether each door the program
	// exports has every method a fix calls.
	membersRead bool
	hasMembers  bool
}

// checkCall reports `console.log`, `console.info` and `console.debug`, and `console.error` and `console.warn`, each
// called on the global `console`.
//
// Every other method of the console is left alone: `table`, `dir`, `time`, `timeEnd`, `group`, `groupEnd`, `trace`,
// `assert`, `count` and the rest have no counterpart on either door yet, so the rule would report a call with nowhere
// to send it.
func (judgment *standardStreamsDoorJudgment) checkCall(node *ast.Node) {
	callee := ast.SkipParentheses(node.AsCallExpression().Expression)
	if callee.Kind != ast.KindPropertyAccessExpression || callee.Name().Kind != ast.KindIdentifier {
		return
	}
	stream, written := standardStreamsDoorMethods[callee.Name().Text()]
	if !written {
		return
	}
	if !judgment.standardOutput.isGlobal(ast.SkipParentheses(callee.Expression()), standardStreamsDoorGlobal) ||
		!judgment.programHasDoors() {
		return
	}
	judgment.report(node, callee, stream)
}

// programHasDoors says whether the program's nexus has both doors, each exported with every method a fix calls, read
// once for the file. The output door's export is read already by the time this is asked, since isGlobal reads it
// before it answers that a name is the global.
func (judgment *standardStreamsDoorJudgment) programHasDoors() bool {
	if judgment.membersRead {
		return judgment.hasMembers
	}
	judgment.membersRead = true
	judgment.hasMembers = judgment.standardOutput.programHasDoor() && judgment.standardError.programHasDoor() &&
		judgment.exportHasMembers(judgment.standardOutput, standardStreamsDoorOutputName) &&
		judgment.exportHasMembers(judgment.standardError, standardStreamsDoorErrorName)
	return judgment.hasMembers
}

// exportHasMembers says whether one of the files a door's module maps to exports name as a value whose type has
// every method a fix calls, `writeLine` and `writeValues`, read through the checker by name.
func (judgment *standardStreamsDoorJudgment) exportHasMembers(door *doorJudgment, name string) bool {
	typeChecker := judgment.standardOutput.ruleContext.TypeChecker
	for _, moduleFile := range door.moduleFiles {
		module := typeChecker.GetSymbolOfDeclaration(moduleFile.AsNode())
		if module == nil {
			// A file that isn't a module exports nothing.
			continue
		}
		for _, symbol := range typeChecker.GetExportsOfModule(module) {
			if symbol.Name() != name {
				continue
			}
			if symbol.Flags()&ast.SymbolFlagsAlias != 0 {
				symbol = checker.SkipAlias(symbol, typeChecker)
			}
			if symbol == nil {
				continue
			}
			exportType := typeChecker.GetTypeOfSymbol(symbol)
			hasEvery := exportType != nil
			for _, member := range []string{standardStreamsDoorWriteLine, standardStreamsDoorWriteValues} {
				hasEvery = hasEvery && typeChecker.GetPropertyOfType(exportType, member) != nil
			}
			if hasEvery {
				return true
			}
		}
	}
	return false
}

// report reports one write to the machine's console on node, with its fix where it has one: callee rewritten as the
// door's method, joined with the import the door's name needs. The arguments are never touched, so each keeps its
// text exactly.
func (judgment *standardStreamsDoorJudgment) report(
	node *ast.Node,
	callee *ast.Node,
	stream standardStreamsDoorStream,
) {
	door := judgment.standardOutput
	if stream.name == standardStreamsDoorErrorName {
		door = judgment.standardError
	}
	method := standardStreamsDoorWriteValues
	if judgment.writesALine(node) {
		method = standardStreamsDoorWriteLine
	}
	ruleContext := door.ruleContext
	message := rule.Message{
		Id: stream.id,
		Description: standardStreamsDoorTexts[stream.id].Render(map[string]string{
			"console": standardStreamsDoorGlobal + "." + callee.Name().Text(),
			"door":    stream.name + "." + method,
			"module":  stream.module,
		}),
	}
	fix, fixable := door.fix(callee, stream.name+"."+method, stream.name)
	if !fixable {
		ruleContext.ReportNode(node, message)
		return
	}
	ruleContext.ReportNodeWithFixes(node, message, fix)
}

// writesALine says whether a console call prints what `writeLine` writes: given nothing, an empty line, or given one
// argument whose type is only a string, which the console prints byte for byte since it formats a string's `%s` and
// `%d` only when values follow it. Anything else, a number, `any`, `unknown`, a union with a non-string, a spread or
// two arguments, is written by `writeValues`, which formats its values as the console does.
func (judgment *standardStreamsDoorJudgment) writesALine(node *ast.Node) bool {
	arguments := node.AsCallExpression().Arguments
	if arguments == nil || len(arguments.Nodes) == 0 {
		return true
	}
	if len(arguments.Nodes) != 1 || arguments.Nodes[0].Kind == ast.KindSpreadElement {
		return false
	}
	argumentType := judgment.standardOutput.ruleContext.TypeChecker.GetTypeAtLocation(arguments.Nodes[0])
	if argumentType == nil {
		return false
	}
	for part := range type_checking.UnionTypePartsSequence(argumentType) {
		if !type_checking.IsTypeFlagSet(part, checker.TypeFlagsStringLike) {
			return false
		}
	}
	return true
}
