package nexus

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/control_flow_graph"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// narrowCatchJudgment is one file's state: what the rule read of the program for it, read before the file is
// judged, since a program without the defect check declines every file.
type narrowCatchJudgment struct {
	ruleContext rule.Context
	// modulePaths is where the program's `paths` map the module's name, each without an extension, and empty when
	// they don't map it.
	modulePaths []string
	// caseSensitive is whether the program's host tells file names apart by case.
	caseSensitive bool
}

// check judges one catch clause, and reports it unless it takes one of the shapes the rule allows.
func (judgment *narrowCatchJudgment) check(node *ast.Node) {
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
	kind, fixable := judgment.refusal(clause.Block, bindingSymbol)
	if kind == "" {
		return
	}
	judgment.ruleContext.Note(kind)

	catchStart := rule.TokenRange(judgment.ruleContext.SourceFile, node).Pos()
	catchKeyword := core.NewTextRange(catchStart, catchStart+len("catch"))
	if fixable {
		if fixes, written := judgment.fixes(clause.Block, bindingName); written {
			judgment.ruleContext.Note(narrowCatchFixed)
			judgment.ruleContext.ReportRangeWithFixes(catchKeyword, correctnessRequireNarrowCatchMessage(), fixes...)
			return
		}
	}
	judgment.ruleContext.ReportRange(catchKeyword, correctnessRequireNarrowCatchMessage())
}

// refusal is the kind of finding a catch is, empty when it takes an allowed shape, and whether opening it with the
// defect check would make it pass: true when it reports its binding and doesn't open with the check already.
//
// The shapes are read cheapest first. A catch that opens with the defect check and reports its binding is a
// boundary; failing that, one whose every open path ends in a rethrow of its binding, past the narrowing tests'
// guarded edges, handles only what it names. The kinds are read in the order a fix wave meets them: a catch with
// nothing to judge, then one whose opening check reports nothing, then one that reports and drops.
func (judgment *narrowCatchJudgment) refusal(block *ast.Node, bindingSymbol *ast.Symbol) (string, bool) {
	if bindingSymbol == nil {
		// No binding, or a destructured one: there is no error to narrow, rethrow or report.
		return narrowCatchNoBinding, false
	}
	statements := block.AsBlock().Statements
	if statements == nil || len(statements.Nodes) == 0 {
		return narrowCatchEmpty, false
	}

	opener := firstStatementCall(block)
	opensWithDefectCheck := opener != nil && judgment.isDefectCheckCall(opener, bindingSymbol)
	if !opensWithDefectCheck && opener != nil && !judgment.callsUnresolvedDefectCheckName(opener) {
		opener = nil
	}
	// The opening call, resolved or a fix's call whose import is still missing, is not a report: it is the check.
	reports := judgment.reportsBinding(block, bindingSymbol, opener)
	if opensWithDefectCheck && reports {
		return "", false
	}

	narrowing := &narrowCatchNarrowing{judgment: judgment, block: block, bindingSymbol: bindingSymbol}
	exits := control_flow_graph.ExitsOf(block, narrowing.guards)
	wraps := false
	for _, throw := range exits.Throws {
		if !judgment.isRethrow(throw, block, bindingSymbol) {
			wraps = true
		}
	}
	if !wraps && !exits.EndReachable && !exits.Escapes {
		return "", false
	}

	switch {
	case opensWithDefectCheck:
		return narrowCatchUnreported, false
	case wraps:
		return narrowCatchWraps, reports
	case reports:
		return narrowCatchDrops, true
	case narrowing.seen:
		return narrowCatchNarrowsSome, false
	}
	return narrowCatchFallback, false
}

// reportsBinding says whether the block hands its binding on anywhere but the call skip, nil for none: passes it,
// or a property read off it, to a call, returns it, puts it in an object or an array, interpolates it, concatenates
// it, or stores it. A reference inside a nested function counts, since a callback that reports is how a boundary
// often reports. Testing it, `instanceof`, `typeof`, `void`, a comparison or a call that answers a boolean, hands
// nothing on, and neither does
// rethrowing it on the block's own path: a rethrow on some paths is how a fallback reads that takes the rest
// silently. A rethrow inside a function the block makes does hand it on, to whoever calls the function.
func (judgment *narrowCatchJudgment) reportsBinding(block *ast.Node, bindingSymbol *ast.Symbol, skip *ast.Node) bool {
	reports := false
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if reports || node == skip {
			return reports
		}
		if node.Kind == ast.KindIdentifier && judgment.referencesBinding(node, bindingSymbol) &&
			judgment.handsOn(node, block) {
			reports = true
			return true
		}
		node.ForEachChild(visit)
		return reports
	}
	block.ForEachChild(visit)
	return reports
}

// referencesBinding says whether an identifier is a reference to the binding: its value, written as a name or
// as a shorthand property, and not a declaration's name or a type.
func (judgment *narrowCatchJudgment) referencesBinding(identifier *ast.Node, bindingSymbol *ast.Symbol) bool {
	if ast.IsPartOfTypeNode(identifier) {
		return false
	}
	if parent := identifier.Parent; parent != nil && parent.Kind == ast.KindShorthandPropertyAssignment {
		return judgment.ruleContext.TypeChecker.GetShorthandAssignmentValueSymbol(parent) == bindingSymbol
	}
	if ast.IsDeclarationName(identifier) {
		return false
	}
	return judgment.ruleContext.TypeChecker.GetSymbolAtLocation(identifier) == bindingSymbol
}

// handsOn says whether a reference's value leaves the expression it sits in for somewhere a person reads it: as an
// argument, a returned value, a value thrown from a function the block makes, a member of an object or an array,
// an interpolation, or a stored value. The walk climbs through what carries the value on unchanged or reads off it,
// parentheses, casts, property reads, a method's result, a conditional's branches, `??`, `||`, the right of `&&`,
// and `+`, which joins it into a message.
func (judgment *narrowCatchJudgment) handsOn(reference *ast.Node, block *ast.Node) bool {
	current := reference
	for parent := current.Parent; parent != nil; current, parent = parent, parent.Parent {
		switch parent.Kind {
		case ast.KindParenthesizedExpression, ast.KindAsExpression, ast.KindSatisfiesExpression,
			ast.KindTypeAssertionExpression, ast.KindNonNullExpression, ast.KindAwaitExpression:
			continue
		case ast.KindPropertyAccessExpression, ast.KindElementAccessExpression:
			if parent.Expression() == current {
				continue
			}
			return false
		case ast.KindCallExpression:
			// The callee's own result carries the value on, `error.toString()`; an argument hands it on, unless the
			// call is a test of it, which answers a question and keeps the error.
			if parent.AsCallExpression().Expression == current {
				continue
			}
			return !judgment.isTestCall(parent)
		case ast.KindNewExpression:
			return parent.Expression() != current
		case ast.KindConditionalExpression:
			if parent.AsConditionalExpression().Condition == current {
				return false
			}
			continue
		case ast.KindBinaryExpression:
			binary := parent.AsBinaryExpression()
			switch binary.OperatorToken.Kind {
			case ast.KindQuestionQuestionToken, ast.KindBarBarToken, ast.KindPlusToken:
				continue
			case ast.KindAmpersandAmpersandToken:
				if binary.Right == current {
					continue
				}
				return false
			case ast.KindEqualsToken, ast.KindQuestionQuestionEqualsToken, ast.KindBarBarEqualsToken,
				ast.KindAmpersandAmpersandEqualsToken, ast.KindPlusEqualsToken:
				return binary.Right == current
			}
			return false
		case ast.KindThrowStatement:
			// A rethrow on this catch's own path hands nothing on; one inside a function the catch makes hands
			// the error to whoever calls it, as a test's body or a deferred read does.
			return insideNestedFunction(parent, block)
		case ast.KindReturnStatement, ast.KindShorthandPropertyAssignment,
			ast.KindArrayLiteralExpression, ast.KindSpreadElement, ast.KindSpreadAssignment, ast.KindTemplateSpan,
			ast.KindJsxExpression, ast.KindYieldExpression:
			return true
		case ast.KindPropertyAssignment, ast.KindVariableDeclaration:
			return parent.Initializer() == current
		case ast.KindArrowFunction:
			// An arrow's expression body is what it returns.
			return parent.Body() == current
		}
		return false
	}
	return false
}

// isRethrow says whether a throw that leaves the block rethrows: it throws the clause's binding, or the binding of
// a catch the block holds and the throw sits in, which rethrows the rest of what that catch narrowed on and is
// judged as a catch of its own. A throw of a catch's binding from outside it, an error caught earlier and thrown
// in place of this one, is not a rethrow of this one.
func (judgment *narrowCatchJudgment) isRethrow(throw *ast.Node, block *ast.Node, bindingSymbol *ast.Symbol) bool {
	thrown := throw.AsThrowStatement().Expression
	if judgment.isBinding(thrown, bindingSymbol) {
		return true
	}
	for ancestor := throw.Parent; ancestor != nil && ancestor != block; ancestor = ancestor.Parent {
		if ancestor.Kind != ast.KindCatchClause || ancestor.AsCatchClause().VariableDeclaration == nil {
			continue
		}
		name := ancestor.AsCatchClause().VariableDeclaration.Name()
		if name.Kind == ast.KindIdentifier &&
			judgment.isBinding(thrown, judgment.ruleContext.TypeChecker.GetSymbolAtLocation(name)) {
			return true
		}
	}
	return false
}

// isTestCall says whether a call is a test: the signature the checker resolves for it answers a type predicate or a
// boolean, `isNotFound(error)`.
func (judgment *narrowCatchJudgment) isTestCall(call *ast.Node) bool {
	typeChecker := judgment.ruleContext.TypeChecker
	signature := typeChecker.GetResolvedSignature(call)
	if signature == nil {
		return false
	}
	if typeChecker.GetTypePredicateOfSignature(signature) != nil {
		return true
	}
	return typeChecker.GetReturnTypeOfSignature(signature).Flags()&checker.TypeFlagsBooleanLike != 0
}

// insideNestedFunction says whether a node sits in a function or class body the block holds, code that runs when
// something calls it rather than on the block's own path.
func insideNestedFunction(node *ast.Node, block *ast.Node) bool {
	for ancestor := node.Parent; ancestor != nil && ancestor != block; ancestor = ancestor.Parent {
		if control_flow_graph.IsRoot(ancestor) {
			return true
		}
	}
	return false
}

// isBinding says whether an expression is the clause's binding itself, through parentheses and casts.
func (judgment *narrowCatchJudgment) isBinding(expression *ast.Node, bindingSymbol *ast.Symbol) bool {
	if expression == nil || bindingSymbol == nil {
		return false
	}
	unwrapped := skipCasts(expression)
	return unwrapped.Kind == ast.KindIdentifier &&
		judgment.ruleContext.TypeChecker.GetSymbolAtLocation(unwrapped) == bindingSymbol
}

// skipCasts is an expression without the parentheses, casts and non-null assertions around it, which change its
// type and never its value: `(error as NodeJS.ErrnoException)` is the binding.
func skipCasts(expression *ast.Node) *ast.Node {
	inner := expression
	for {
		switch inner.Kind {
		case ast.KindParenthesizedExpression, ast.KindAsExpression, ast.KindSatisfiesExpression,
			ast.KindTypeAssertionExpression, ast.KindNonNullExpression:
			inner = inner.Expression()
			continue
		}
		return inner
	}
}

// isDefectCheckCall says whether a call is nexus's defect check called with the binding alone.
func (judgment *narrowCatchJudgment) isDefectCheckCall(call *ast.Node, bindingSymbol *ast.Symbol) bool {
	arguments := call.AsCallExpression().Arguments
	if arguments == nil || len(arguments.Nodes) != 1 || !judgment.isBinding(arguments.Nodes[0], bindingSymbol) {
		return false
	}
	return judgment.isDefectCheck(judgment.calleeSymbol(call))
}

// callsUnresolvedDefectCheckName says whether a call is written with the defect check's own name and that name
// resolves to nothing, as a fix's call does while its import is still missing.
func (judgment *narrowCatchJudgment) callsUnresolvedDefectCheckName(call *ast.Node) bool {
	callee := ast.SkipParentheses(call.AsCallExpression().Expression)
	return callee.Kind == ast.KindIdentifier && callee.Text() == narrowCatchDefectCheck &&
		judgment.ruleContext.TypeChecker.GetSymbolAtLocation(callee) == nil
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
func (judgment *narrowCatchJudgment) calleeSymbol(call *ast.Node) *ast.Symbol {
	callee := ast.SkipParentheses(call.AsCallExpression().Expression)
	switch callee.Kind {
	case ast.KindIdentifier:
		return judgment.ruleContext.TypeChecker.GetSymbolAtLocation(callee)
	case ast.KindPropertyAccessExpression:
		return judgment.ruleContext.TypeChecker.GetSymbolAtLocation(callee.AsPropertyAccessExpression().Name())
	}
	return nil
}

// exportsDefectCheck says whether one of the module's files exports the defect check a call is known by, read
// through the checker: the file's module symbol, and among its exports one of the check's name that is, through any
// alias, the module's own declaration of it. A module that exports another function under the check's name, or the
// check only under another name, has no call isDefectCheck would know.
func (judgment *narrowCatchJudgment) exportsDefectCheck(moduleFiles []*ast.SourceFile) bool {
	for _, moduleFile := range moduleFiles {
		module := judgment.ruleContext.TypeChecker.GetSymbolOfDeclaration(moduleFile.AsNode())
		if module == nil {
			// A file that isn't a module exports nothing.
			continue
		}
		for _, exported := range judgment.ruleContext.TypeChecker.GetExportsOfModule(module) {
			if exported.Name() == narrowCatchDefectCheck && judgment.isDefectCheck(exported) {
				return true
			}
		}
	}
	return false
}

// isDefectCheck says whether a symbol, through any import alias, is the defect check the module declares.
func (judgment *narrowCatchJudgment) isDefectCheck(symbol *ast.Symbol) bool {
	if symbol == nil {
		return false
	}
	resolved := symbol
	if symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		resolved = checker.SkipAlias(symbol, judgment.ruleContext.TypeChecker)
	}
	if resolved == nil || resolved.Name() != narrowCatchDefectCheck || len(resolved.Declarations()) == 0 {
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
func (judgment *narrowCatchJudgment) isModuleFile(fileName string) bool {
	stem := normalizedPathText(fileName)
	for _, extension := range mappedModuleExtensions {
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
