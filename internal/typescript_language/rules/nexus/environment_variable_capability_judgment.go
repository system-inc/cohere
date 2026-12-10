package nexus

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// environmentVariableBundledNames are the variables a bundler writes the value of into the code it builds, and
// environmentVariableBundledPrefix opens the name of every other one: Next.js writes `NODE_ENV`, `NEXT_RUNTIME` and
// each `NEXT_PUBLIC_` name in as text. In code shipped to a page `process.env.NODE_ENV` reads no process at all, and a
// call of `Process` there would read a process the page doesn't have, so a use of one is never reported.
var environmentVariableBundledNames = map[string]bool{"NODE_ENV": true, "NEXT_RUNTIME": true}

const environmentVariableBundledPrefix = "NEXT_PUBLIC_"

// environmentVariableWriters are the methods of a global that write the object handed them first, by the
// global's name: `Object.assign(process.env, values)` and `Reflect.deleteProperty(process.env, name)` write the
// machine's variables as an assignment does.
var environmentVariableWriters = map[string]map[string]bool{
	"Object": {
		"assign":            true,
		"defineProperties":  true,
		"defineProperty":    true,
		"freeze":            true,
		"preventExtensions": true,
		"seal":              true,
		"setPrototypeOf":    true,
	},
	"Reflect": {
		"defineProperty":    true,
		"deleteProperty":    true,
		"preventExtensions": true,
		"set":               true,
		"setPrototypeOf":    true,
	},
}

// environmentVariableCapabilityJudgment is one file's state: nexus's Process, read of the program on the first use of a
// `process`-shaped name's `env`, since most files have none.
type environmentVariableCapabilityJudgment struct {
	capability *capabilityJudgment
	// quote is the quote the file writes its strings with, read on the first variable read by its dotted name, which
	// the fix quotes as a string, and empty until then.
	quote string
}

// checkPropertyAccess reports a use of `process.env`: one variable read, assigned or deleted through it, or the whole
// object used.
func (judgment *environmentVariableCapabilityJudgment) checkPropertyAccess(node *ast.Node) {
	name := node.Name()
	if name == nil || name.Kind != ast.KindIdentifier || name.Text() != "env" {
		return
	}
	if !judgment.capability.isGlobal(ast.SkipParentheses(node.Expression()), environmentVariableGlobal) {
		return
	}
	holder := ast.WalkUpParenthesizedExpressions(node.Parent)
	if !ast.IsAccessExpression(holder) || ast.SkipParentheses(holder.Expression()) != node ||
		environmentVariableIsCallee(holder) {
		// `process.env.hasOwnProperty(name)` calls a method of the object, so it uses the object whole.
		judgment.checkWhole(node)
		return
	}
	judgment.checkVariable(holder)
}

// environmentVariableIsCallee says whether an expression is what a call calls.
func environmentVariableIsCallee(expression *ast.Node) bool {
	call := ast.WalkUpParenthesizedExpressions(expression.Parent)
	return call.Kind == ast.KindCallExpression && ast.SkipParentheses(call.Expression()) == expression
}

// checkVariable reports one variable of the machine's process reached through access, `process.env.NAME` or
// `process.env[key]`, by what the code does with it.
func (judgment *environmentVariableCapabilityJudgment) checkVariable(access *ast.Node) {
	key, name, literal := judgment.keyOf(access)
	if literal && (environmentVariableBundledNames[name] ||
		strings.HasPrefix(name, environmentVariableBundledPrefix)) {
		return
	}
	user := ast.WalkUpParenthesizedExpressions(access.Parent)
	if user.Kind == ast.KindDeleteExpression {
		judgment.report(user, environmentVariableDelete, nil, "")
		return
	}
	if target := ast.GetAssignmentTarget(access); target != nil {
		judgment.checkAssignment(access, target, key)
		return
	}
	judgment.report(
		access,
		environmentVariableRead,
		access,
		environmentVariableCapabilityName+"."+environmentVariableCapabilityVariable+"("+key+")",
	)
}

// keyOf is the key access reads, as the call on `Process` is handed it: a string key as written, a dotted name quoted
// as the file quotes its strings, and a computed key's expression as written. name is the variable's name and literal
// true where the key is written out, a dotted name or a string, and so known before the code runs.
func (judgment *environmentVariableCapabilityJudgment) keyOf(access *ast.Node) (string, string, bool) {
	if access.Kind == ast.KindPropertyAccessExpression {
		name := access.Name().Text()
		quote := judgment.fileQuote()
		return quote + name + quote, name, true
	}
	argument := access.AsElementAccessExpression().ArgumentExpression
	keyText := judgment.capability.ruleContext.NodeText(argument)
	if ast.IsStringLiteralLike(argument) {
		return keyText, argument.Text(), true
	}
	return keyText, "", false
}

// checkAssignment reports a write of one variable, target the expression that writes access, fixed only where it is a
// plain assignment written as a statement, whose value `Process.setEnvironmentVariable` can take as it is.
func (judgment *environmentVariableCapabilityJudgment) checkAssignment(access *ast.Node, target *ast.Node, key string) {
	ruleContext := judgment.capability.ruleContext
	if target.Kind != ast.KindBinaryExpression {
		ruleContext.Note("no fix: an increment")
		judgment.report(target, environmentVariableSet, nil, "")
		return
	}
	binary := target.AsBinaryExpression()
	if environmentVariableSkipWrappers(binary.Left) != access {
		ruleContext.Note("no fix: a destructured write")
		judgment.report(access, environmentVariableSet, nil, "")
		return
	}
	if binary.OperatorToken.Kind != ast.KindEqualsToken {
		ruleContext.Note("no fix: a compound assignment")
		judgment.report(target, environmentVariableSet, nil, "")
		return
	}
	if ast.WalkUpParenthesizedExpressions(target.Parent).Kind != ast.KindExpressionStatement {
		ruleContext.Note("no fix: an assignment used as a value")
		judgment.report(target, environmentVariableSet, nil, "")
		return
	}
	if judgment.mayBeUndefined(binary.Right) {
		// Node writes undefined as the text "undefined", where `Process.setEnvironmentVariable` removes the variable.
		ruleContext.Note("no fix: a value that may be undefined")
		judgment.report(target, environmentVariableSet, nil, "")
		return
	}
	replacement := environmentVariableCapabilityName + "." + environmentVariableCapabilitySetVariable +
		"(" + key + ", " + ruleContext.NodeText(binary.Right) + ")"
	judgment.report(target, environmentVariableSet, target, replacement)
}

// environmentVariableSkipWrappers is an assignment's left side without the parentheses and non-null assertions
// written around it, which change nothing about what it writes.
func environmentVariableSkipWrappers(left *ast.Node) *ast.Node {
	written := left
	for written.Kind == ast.KindParenthesizedExpression || written.Kind == ast.KindNonNullExpression {
		written = written.Expression()
	}
	return written
}

// mayBeUndefined says whether the checker's type of a value admits undefined.
func (judgment *environmentVariableCapabilityJudgment) mayBeUndefined(value *ast.Node) bool {
	valueType := judgment.capability.ruleContext.TypeChecker.GetTypeAtLocation(value)
	for part := range type_checking.UnionTypePartsSequence(valueType) {
		if type_checking.IsTypeFlagSet(part, checker.TypeFlagsUndefined|checker.TypeFlagsVoid) {
			return true
		}
	}
	return false
}

// checkWhole reports `process.env` used whole: a write where it is assigned, deleted or handed to a method that
// writes it, and otherwise a read.
func (judgment *environmentVariableCapabilityJudgment) checkWhole(environment *ast.Node) {
	if ast.IsAssignmentTarget(environment) {
		judgment.report(environment, environmentVariableWriteAll, nil, "")
		return
	}
	user := ast.WalkUpParenthesizedExpressions(environment.Parent)
	if user.Kind == ast.KindDeleteExpression || judgment.isWrittenArgument(environment, user) {
		judgment.report(environment, environmentVariableWriteAll, nil, "")
		return
	}
	judgment.report(
		environment,
		environmentVariableReadAll,
		environment,
		environmentVariableCapabilityName+"."+environmentVariableCapabilityVariables+"()",
	)
}

// isWrittenArgument says whether environment is the first argument of user, a call of a global's method that writes
// the object it is handed first (environmentVariableWriters).
func (judgment *environmentVariableCapabilityJudgment) isWrittenArgument(environment *ast.Node, user *ast.Node) bool {
	if user.Kind != ast.KindCallExpression {
		return false
	}
	arguments := user.AsCallExpression().Arguments
	if arguments == nil || len(arguments.Nodes) == 0 || ast.SkipParentheses(arguments.Nodes[0]) != environment {
		return false
	}
	callee := ast.SkipParentheses(user.Expression())
	if callee.Kind != ast.KindPropertyAccessExpression || callee.Name().Kind != ast.KindIdentifier {
		return false
	}
	receiver := ast.SkipParentheses(callee.Expression())
	for global, methods := range environmentVariableWriters {
		if methods[callee.Name().Text()] && judgment.capability.isGlobal(receiver, global) {
			return true
		}
	}
	return false
}

// fileQuote is the quote the file writes its strings with: the quote of its first string outside a JSX attribute,
// whose quotes follow JSX's own convention, and a single quote, the house's, in a file that writes none.
func (judgment *environmentVariableCapabilityJudgment) fileQuote() string {
	if judgment.quote != "" {
		return judgment.quote
	}
	judgment.quote = "'"
	ruleContext := judgment.capability.ruleContext
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if node.Kind == ast.KindStringLiteral && node.Parent.Kind != ast.KindJsxAttribute {
			judgment.quote = ruleContext.NodeText(node)[:1]
			return true
		}
		return node.ForEachChild(visit)
	}
	ruleContext.SourceFile.AsNode().ForEachChild(visit)
	return judgment.quote
}

// report reports one reach into the machine's environment variables on node, with its fix where it has one: replaced,
// the part of the code the fix rewrites, rewritten as replacement, joined with the import `Process` needs. A nil
// replaced has no fix.
func (judgment *environmentVariableCapabilityJudgment) report(
	node *ast.Node,
	reach environmentVariableReach,
	replaced *ast.Node,
	replacement string,
) {
	ruleContext := judgment.capability.ruleContext
	description := environmentVariableTexts[reach.id].Render(
		map[string]string{"module": environmentVariableCapabilityModule},
	)
	message := rule.Message{Id: reach.id, Description: description}
	if replaced == nil {
		ruleContext.ReportNode(node, message)
		return
	}
	fix, fixable := judgment.capability.fix(replaced, replacement)
	if !fixable {
		ruleContext.ReportNode(node, message)
		return
	}
	ruleContext.ReportNodeWithFixes(node, message, fix)
}
