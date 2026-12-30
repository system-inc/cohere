package nexus

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/next_js"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// environmentVariableBundledName is the variable every bundler writes the value of into the code it builds. In code
// shipped to a page `process.env.NODE_ENV` reads no variable at all, and a call of `EnvironmentVariables` there would
// answer nothing, since a page's only variables are what the build wrote in, so a read of it is never reported.
const environmentVariableBundledName = "NODE_ENV"

// environmentVariableNextName is the variable Next writes in as text, and environmentVariableNextPrefix opens the name
// of every other one, each left alone only in a Next program, since anywhere else they are the process's.
const (
	environmentVariableNextName   = "NEXT_RUNTIME"
	environmentVariableNextPrefix = "NEXT_PUBLIC_"
)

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

// environmentVariableCapabilityJudgment is one file's state: nexus's EnvironmentVariables, read of the program on the
// first use of a `process`-shaped name's `env`, since most files have none, and whether the file is loaded before
// nexus can be, asked on its first reach.
type environmentVariableCapabilityJudgment struct {
	capability *capabilityJudgment
	// isLoadedBeforeNexus asks whether the file is loaded where nothing of nexus's can be imported yet, by next.config
	// or before the loader that resolves aliases, the rule's own read of its program, and loadedBeforeRead and
	// loadedBeforeNexus are whether it was asked yet and its answer.
	isLoadedBeforeNexus func() bool
	loadedBeforeRead    bool
	loadedBeforeNexus   bool
	// buildInlinedNames are the names the project's build replaces with literals, from the rule's option.
	buildInlinedNames []string
	// program is the rule's own, asked whether it is a Next program, its file list a read beyond the file.
	program rule.Program
	// nextRead and isNext are whether the program was asked yet whether it is a Next program, and its answer, asked on
	// the first read of a Next name, since most files have none.
	nextRead bool
	isNext   bool
	// swapRead and swapsWhole are whether the file was asked yet whether it assigns `process.env` whole, and its
	// answer, asked on the first read of the whole object, since most files have none.
	swapRead   bool
	swapsWhole bool
	// quote is the quote the file writes its strings with, read on the first variable read by its dotted name, which
	// the fix quotes as a string, and empty until then.
	quote string
	// readCounts are how many times each variable is read in a function body or the module's top level, by the scope
	// and then the variable's identity (environmentVariableReadIdentity), each scope counted on the first read in it.
	readCounts map[*ast.Node]map[string]int
}

// checkPropertyAccess reports a use of `process.env`: one variable read, assigned or deleted through it, or the whole
// object used. In a file loaded before nexus can be it reports nothing, asked here, before any reach is judged, so a
// declined file records none of the notes a reach's missing fix would.
func (judgment *environmentVariableCapabilityJudgment) checkPropertyAccess(node *ast.Node) {
	name := node.Name()
	if name == nil || name.Kind != ast.KindIdentifier || name.Text() != "env" {
		return
	}
	if !judgment.capability.isGlobal(ast.SkipParentheses(node.Expression()), environmentVariableGlobal) {
		return
	}
	if !judgment.loadedBeforeRead {
		judgment.loadedBeforeNexus = judgment.isLoadedBeforeNexus()
		judgment.loadedBeforeRead = true
	}
	if judgment.loadedBeforeNexus {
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
	key, name := judgment.keyOf(access)
	user := ast.WalkUpParenthesizedExpressions(access.Parent)
	if user.Kind == ast.KindDeleteExpression {
		judgment.report(user, environmentVariableDelete, nil, "")
		return
	}
	if target := type_checking.WriteOf(access); target != nil {
		judgment.checkAssignment(access, target, key)
		return
	}
	if judgment.isBuildInlined(name) {
		return
	}
	if judgment.isReadAgain(access) {
		// TypeScript narrows `process.env.NAME` where a guard tested it, and never a call's result, so rewriting the
		// guard's read, or every read, leaves the guarded use typed as possibly undefined.
		judgment.capability.ruleContext.Note("no fix: a variable read more than once in its scope")
		judgment.report(access, environmentVariableReadAgain, nil, "")
		return
	}
	judgment.report(
		access,
		environmentVariableRead,
		access,
		environmentVariableCapabilityName+"."+environmentVariableCapabilityGet+"("+key+")",
	)
}

// isReadAgain says whether the variable access reads is read more than once in its scope: the function body it sits
// in, or the module's top level outside every function. A read in a nested function is that function's own, since
// TypeScript carries no narrowing of `process.env` into a function from around it.
func (judgment *environmentVariableCapabilityJudgment) isReadAgain(access *ast.Node) bool {
	scope := ast.FindAncestor(access.Parent, ast.IsFunctionLikeOrClassStaticBlockDeclaration)
	if scope == nil {
		scope = judgment.capability.ruleContext.SourceFile.AsNode()
	}
	if judgment.readCounts == nil {
		judgment.readCounts = map[*ast.Node]map[string]int{}
	}
	counts, counted := judgment.readCounts[scope]
	if !counted {
		counts = judgment.countReads(scope)
		judgment.readCounts[scope] = counts
	}
	return counts[judgment.readIdentity(access)] > 1
}

// countReads counts the reads of each variable in scope, by its identity, outside the functions nested in it: each
// `process.env.NAME` or `process.env[key]` on the global `process` that is neither written nor deleted.
func (judgment *environmentVariableCapabilityJudgment) countReads(scope *ast.Node) map[string]int {
	counts := map[string]int{}
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if ast.IsFunctionLikeOrClassStaticBlockDeclaration(node) {
			return false
		}
		if access, isRead := judgment.readOf(node); isRead {
			counts[judgment.readIdentity(access)]++
		}
		return node.ForEachChild(visit)
	}
	scope.ForEachChild(visit)
	return counts
}

// readOf is the access that reads one variable through node, where node is `process.env` on the global `process` and
// the access around it reads, as checkPropertyAccess and checkVariable tell a read from a write.
func (judgment *environmentVariableCapabilityJudgment) readOf(node *ast.Node) (*ast.Node, bool) {
	if node.Kind != ast.KindPropertyAccessExpression {
		return nil, false
	}
	name := node.Name()
	if name == nil || name.Kind != ast.KindIdentifier || name.Text() != "env" {
		return nil, false
	}
	holder := ast.WalkUpParenthesizedExpressions(node.Parent)
	if !ast.IsAccessExpression(holder) || ast.SkipParentheses(holder.Expression()) != node ||
		environmentVariableIsCallee(holder) {
		return nil, false
	}
	if ast.WalkUpParenthesizedExpressions(holder.Parent).Kind == ast.KindDeleteExpression ||
		type_checking.IsWriteTarget(holder) {
		return nil, false
	}
	if !judgment.capability.isGlobal(ast.SkipParentheses(node.Expression()), environmentVariableGlobal) {
		return nil, false
	}
	return holder, true
}

// readIdentity is the variable a read names, the same for every read of it: a written-out name, dotted or a string
// key, as itself, and a computed key as its expression written in brackets, so `process.env[name]` read twice is one
// variable read twice.
func (judgment *environmentVariableCapabilityJudgment) readIdentity(access *ast.Node) string {
	if access.Kind == ast.KindPropertyAccessExpression {
		return access.Name().Text()
	}
	argument := access.AsElementAccessExpression().ArgumentExpression
	if ast.IsStringLiteralLike(argument) {
		return argument.Text()
	}
	return "[" + judgment.capability.ruleContext.NodeText(argument) + "]"
}

// isBuildInlined says whether the build writes a variable's value into the code it builds, so a read of it by its
// written-out name is no read of a process: `NODE_ENV` everywhere, a name the rule's option lists, and Next's names in
// a Next program.
func (judgment *environmentVariableCapabilityJudgment) isBuildInlined(name string) bool {
	if name == environmentVariableBundledName || slices.Contains(judgment.buildInlinedNames, name) {
		return true
	}
	if name != environmentVariableNextName && !strings.HasPrefix(name, environmentVariableNextPrefix) {
		return false
	}
	if !judgment.nextRead {
		judgment.nextRead = true
		judgment.isNext = environmentVariableProgramIsNext(judgment.program)
	}
	return judgment.isNext
}

// environmentVariableProgramIsNext says whether a program is a Next program: one of its own files, none the compiler
// found by searching node_modules, imports `next` or a path into it, as `cohere:next` is detected. A
// package's declarations that mention `next` say nothing of how this program is built.
func environmentVariableProgramIsNext(program rule.Program) bool {
	for _, sourceFile := range program.SourceFiles() {
		if !program.IsSourceFileFromExternalLibrary(sourceFile) && next_js.ImportsNext(sourceFile) {
			return true
		}
	}
	return false
}

// keyOf is the key access reads, as the call on `EnvironmentVariables` is handed it: a string key as written, a dotted
// name quoted as the file quotes its strings, and a computed key's expression as written. name is the variable's name
// where the key is written out, a dotted name or a string, and so known before the code runs. A computed key's name is
// empty.
func (judgment *environmentVariableCapabilityJudgment) keyOf(access *ast.Node) (string, string) {
	if access.Kind == ast.KindPropertyAccessExpression {
		name := access.Name().Text()
		quote := judgment.fileQuote()
		return quote + name + quote, name
	}
	argument := access.AsElementAccessExpression().ArgumentExpression
	keyText := judgment.capability.ruleContext.NodeText(argument)
	if ast.IsStringLiteralLike(argument) {
		return keyText, argument.Text()
	}
	return keyText, ""
}

// checkAssignment reports a write of one variable, target the expression that writes access, fixed only where it is a
// plain assignment written as a statement, whose value `EnvironmentVariables.set` can take as it is.
func (judgment *environmentVariableCapabilityJudgment) checkAssignment(access *ast.Node, target *ast.Node, key string) {
	ruleContext := judgment.capability.ruleContext
	if target.Kind != ast.KindBinaryExpression {
		ruleContext.Note("no fix: an increment")
		judgment.report(target, environmentVariableSet, nil, "")
		return
	}
	binary := target.AsBinaryExpression()
	if ast.SkipOuterExpressions(binary.Left, ast.OEKParentheses|ast.OEKAssertions) != access {
		ruleContext.Note("no fix: a destructured write")
		judgment.report(access, environmentVariableSet, nil, "")
		return
	}
	if environmentVariableSkipWrappers(binary.Left) != access {
		// A cast lets the value be anything, where `EnvironmentVariables.set` takes text alone.
		ruleContext.Note("no fix: a write through a cast")
		judgment.report(target, environmentVariableSet, nil, "")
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
		// Node writes undefined as the text "undefined", where `EnvironmentVariables.set` removes the variable.
		ruleContext.Note("no fix: a value that may be undefined")
		judgment.report(target, environmentVariableSet, nil, "")
		return
	}
	replacement := environmentVariableCapabilityName + "." + environmentVariableCapabilitySet +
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
	if judgment.isBuildInlinedNameTest(environment) {
		return
	}
	if type_checking.IsWriteTarget(environment) {
		judgment.report(environment, environmentVariableWriteAll, nil, "")
		return
	}
	user := ast.WalkUpParenthesizedExpressions(environment.Parent)
	if user.Kind == ast.KindDeleteExpression || judgment.isWrittenArgument(environment, user) {
		judgment.report(environment, environmentVariableWriteAll, nil, "")
		return
	}
	if judgment.assignsWholeObject() {
		// A file that swaps the real object saves it to put it back, and `EnvironmentVariables.all()` is a read-only
		// view typed as one, which can't be assigned back to `process.env`, so the fix would not type-check.
		judgment.capability.ruleContext.Note("no fix: the file assigns process.env whole")
		judgment.report(environment, environmentVariableReadAll, nil, "")
		return
	}
	judgment.report(
		environment,
		environmentVariableReadAll,
		environment,
		environmentVariableCapabilityName+"."+environmentVariableCapabilityAll+"()",
	)
}

// isBuildInlinedNameTest says whether environment is what `'NAME' in process.env` asks of, with a written-out name the
// build writes in (isBuildInlined), which tests one name rather than using the object whole.
func (judgment *environmentVariableCapabilityJudgment) isBuildInlinedNameTest(environment *ast.Node) bool {
	test := ast.WalkUpParenthesizedExpressions(environment.Parent)
	if test.Kind != ast.KindBinaryExpression {
		return false
	}
	binary := test.AsBinaryExpression()
	if binary.OperatorToken.Kind != ast.KindInKeyword || ast.SkipParentheses(binary.Right) != environment {
		return false
	}
	name := ast.SkipParentheses(binary.Left)
	return ast.IsStringLiteralLike(name) && judgment.isBuildInlined(name.Text())
}

// assignsWholeObject says whether the file assigns `process.env` whole anywhere, `process.env = ...` on the global
// `process`, read once for the file.
func (judgment *environmentVariableCapabilityJudgment) assignsWholeObject() bool {
	if judgment.swapRead {
		return judgment.swapsWhole
	}
	judgment.swapRead = true
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if node.Kind == ast.KindPropertyAccessExpression && node.Name().Kind == ast.KindIdentifier &&
			node.Name().Text() == "env" && type_checking.IsWriteTarget(node) &&
			judgment.capability.isGlobal(ast.SkipParentheses(node.Expression()), environmentVariableGlobal) {
			judgment.swapsWhole = true
			return true
		}
		return node.ForEachChild(visit)
	}
	judgment.capability.ruleContext.SourceFile.AsNode().ForEachChild(visit)
	return judgment.swapsWhole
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
// whose quotes follow JSX's own convention, and a single quote, ours, in a file that writes none.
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
// the part of the code the fix rewrites, rewritten as replacement, joined with the import `EnvironmentVariables`
// needs. A nil replaced has no fix.
func (judgment *environmentVariableCapabilityJudgment) report(
	node *ast.Node,
	reach capabilityMessage,
	replaced *ast.Node,
	replacement string,
) {
	judgment.capability.report(node, capabilityFinding{
		message:     reach,
		replaced:    replaced,
		replacement: replacement,
		// Each reach's message names one member, the one its rewrite calls (newEnvironmentVariableMessage).
		called: reach.members[0],
		texts:  environmentVariableReplacementTexts,
	})
}
