package react

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/system-inc/cohere/internal/text"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/semicolon_insertion"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/tokens"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

var messageForwardReferenceUsesReference = rule.Message{
	Id: "forwardRefUsesRef",
	Description: "A function wrapped in `forwardRef` takes only one parameter, so the ref React " +
		"passes as the second one is dropped on the floor. Every consumer writing " +
		"`<Component ref={r} />` gets a ref that never attaches, and it fails silently rather " +
		"than erroring. Accept the second parameter and forward it to whatever should receive " +
		"it, or drop the `forwardRef` wrapper, which does nothing for a component that " +
		"ignores the ref.",
}

var messageForwardReferenceAddReferenceParameter = rule.Message{
	Id:          "forwardRefAddRefParameter",
	Description: "Add a `ref` parameter.",
}

var messageForwardReferenceRemoveWrapper = rule.Message{
	Id:          "forwardRefRemoveWrapper",
	Description: "Remove the `forwardRef` wrapper.",
}

// ForwardReferenceUsesReference flags a `forwardRef` call whose function takes exactly one parameter.
//
//	valid:   forwardRef((props, ref) => null)
//	valid:   forwardRef(() => {})
//	valid:   forwardRef(function (a, b, c) {})
//	valid:   forwardRef(function (...a) {})
//	invalid: forwardRef((props) => null)
//	invalid: React.forwardRef(function Component(props) { return null; })
//
// Ported from `react/forward-ref-uses-ref`, read against oxc's `forward_ref_uses_ref.rs` and
// measured against the release oxlint binary on inputs the imported corpus does not contain.
//
// # The name says "uses ref" and the rule never asks whether the ref is used
//
// This is the first thing to get wrong and the corpus settles it in one case. Upstream counts
// parameters. It does not look at the body, does not check whether the second parameter is read,
// and does not care what it is called:
//
//	forwardRef((props, ref) => null)      passes, and `ref` is never referenced
//	forwardRef((props, whatever) => null) passes, and the parameter is not named `ref` at all
//
// A port implementing the name rather than the behavior would look for a reference to the second
// binding, and the first of those two upstream pass cases would fail. The rule is a parameter-arity
// check wearing a use-analysis name.
//
// # Exactly one, which makes zero and three both silent
//
// The condition is `parameters_count() != 1`, so the reportable shape is narrow on both sides.
// `forwardRef(() => {})` and `forwardRef(function (a, b, c) {})` are both upstream pass cases. Only
// one is wrong, because only one is unambiguously a component that forgot the ref: none is a
// component that takes no props, and more than two is not a shape upstream is willing to guess at.
//
// A rest parameter disqualifies separately, and it has to, because oxc counts rest outside the
// parameter list. `forwardRef((a, ...b) => {})` has a `parameters_count()` of one and is silent
// only because `params.rest.is_some()` short-circuits first. Our tree carries rest *inside*
// `Parameters()`, so reproducing this means excluding it explicitly rather than inheriting the
// behavior, and the two spellings would diverge on exactly that input. Measured silent on oxlint.
//
// A TypeScript `this` parameter is likewise not counted, so `forwardRef(function (this: any, a) {})`
// reports: `a` is the only real parameter. oxc gets that from its own parameter model; we get it
// from `ast.IsThisParameter`. Also measured on oxlint rather than assumed.
//
// # What counts as a `forwardRef` call, which is looser than the plugin's name suggests
//
// Upstream matches `CallExpression::callee_name()`, which is a bare identifier's name or a member
// expression's static property name, and nothing else. There is no import tracking and no receiver
// check whatsoever, so all of these report, measured on oxlint:
//
//	NotReact.forwardRef(function (a) {})    any receiver at all
//	obj.deep.forwardRef(function (a) {})    any depth
//	React["forwardRef"](function (a) {})    a computed static string
//	(React).forwardRef(function (a) {})     parens on the object are irrelevant
//
// and an aliased import is silent, because the name at the call site is what is read:
//
//	import { forwardRef as fr } from 'react'; fr(function (a) {})
//
// `internal/utilities/react/IsNamespacedMember` is the helper whose name matches this question and it
// is the wrong one twice over: it hardcodes its receiver to `React` alone, which would silence the
// four receivers above, and it requires a property access, which would silence the bare
// `forwardRef(...)` form that is most of the corpus. Its body was read rather than its name.
//
// # Parentheses, measured in three places because they fall two different ways
//
// No imported fixture writes a parenthesized anything, so each of these is pinned by a fixture
// below and every one was run against the release binary rather than reasoned about.
//
// Upstream destructures the callee and the argument directly, with no paren skipping, so wrapping
// either one makes the rule blind:
//
//	(forwardRef)(function (a) {})           silent
//	(React.forwardRef)(function (a) {})     silent
//	forwardRef((function (a) {}))           silent, the argument is parenthesized
//
// But the *statement-context* question below runs through `outermost_paren_parent`, which does see
// through parens, so there the answer flips:
//
//	(forwardRef(function (a) {}));          reports, and offers only the add-ref suggestion
//
// Reproducing all four means declining parens at the callee and the argument while skipping them
// when walking to the parent. That asymmetry is upstream's, not ours, and a port applying paren
// skipping uniformly in either direction is wrong on three of these four inputs.
//
// # Two suggestions, or one, decided by whether removing the wrapper would break the file
//
// Both repairs are suggestions rather than fixes: each changes what the code means. Removing the
// wrapper changes the component's identity, and adding a parameter changes its signature.
//
// The wrapper-removal suggestion is withheld for two shapes. One is an *anonymous* function
// expression whose call sits directly in an expression statement. Unwrapping there would leave
// `function (a) {}` as a statement, which does not parse. The other is a member read or set straight
// on the call, as in `forwardRef((props) => null).displayName = 'One'`, where upstream offers it: a
// plain function has no such member, or another one by that name. Every other shape gets both.
//
// Upstream guards only the anonymous case of a whole statement, and the named one is a real wart that is reproduced
// rather than improved on. `forwardRef(function Named(a) {});` at statement level offers a removal
// producing `function Named(a) {};`, which parses but is now a hoisted function *declaration*
// rather than an expression. That is a meaning change beyond the one intended, and it is a
// suggestion a human reads before applying, which is the only reason it is tolerable. Measured by
// running oxlint with suggestions applied rather than by reading the branch.
//
// # No options and no type checker
//
// oxc's struct is a unit struct with no configuration parsing, and its single tester block carries
// no option tuples, so the surface is empty rather than merely unused. Every question here is
// syntactic: which name the callee spells, how many parameters the function has, what kind the
// parent node is. Nothing asks what an identifier binds to, so nothing declares `NeedsTypeChecker`,
// and declaring it would not let the rule answer the aliased-import case anyway, because upstream
// does not ask that question either.
var ForwardReferenceUsesReference = rule.Rule[rule.NoOptions]{
	Name: "react/forward-ref-uses-ref",
	Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
		return rule.Listeners{
			ast.KindCallExpression: func(node *ast.Node) {
				call := node.AsCallExpression()

				// The callee is read without skipping parentheses, because upstream destructures
				// it directly. `(forwardRef)(fn)` is silent upstream and is silent here.
				if calleeName(call.Expression) != "forwardRef" {
					return
				}
				if call.Arguments == nil || len(call.Arguments.Nodes) == 0 {
					return
				}

				// Likewise unparenthesized: `forwardRef((function (a) {}))` is silent upstream.
				// A spread argument is not an expression upstream and is not a function-like kind
				// here, so it declines through the same switch below.
				first := call.Arguments.Nodes[0]

				var parameters []*ast.Node
				switch first.Kind {
				case ast.KindArrowFunction:
					parameters = parameterNodesOf(first.AsArrowFunction().Parameters)
				case ast.KindFunctionExpression:
					parameters = parameterNodesOf(first.AsFunctionExpression().Parameters)
				default:
					return
				}

				if !hasExactlyOneCountedParameter(parameters) {
					return
				}

				ruleContext.ReportNodeWithSuggestions(first, messageForwardReferenceUsesReference,
					suggestionsFor(ruleContext, node, first, parameters)...)
			},
		}
	},
}

// calleeName answers what upstream's `CallExpression::callee_name` answers.
//
// A bare identifier gives its own name; a member access gives the static property name, which is
// the identifier after the dot or a string literal in brackets. Everything else, including a
// parenthesized callee and a computed subscript that is not a literal, answers nothing. There is no
// receiver check at any point, which is upstream's behavior rather than an omission here.
func calleeName(callee *ast.Expression) string {
	if callee == nil {
		return ""
	}
	switch callee.Kind {
	case ast.KindIdentifier:
		return callee.Text()
	case ast.KindPropertyAccessExpression:
		// `Text()` panics on this kind, so the name node is read through the guarded accessor
		// rather than off the access expression itself.
		name, ok := ast.TryGetTextOfPropertyName(callee.AsPropertyAccessExpression().Name())
		if !ok {
			return ""
		}
		return name
	case ast.KindElementAccessExpression:
		// A no-substitution template is a static name upstream just as a string literal is, and
		// leaving it out was a real defect here that no imported fixture could see: the corpus
		// writes only `forwardRef` and `React.forwardRef`. A surviving mutant on this branch is
		// what surfaced it, and oxlint confirms ``React[`forwardRef`](function (a) {})`` reports.
		//
		// Anything else, including a bare identifier subscript, answers no name. That matters more
		// than it looks: `Text()` on an identifier would happily return `forwardRef` for
		// `React[forwardRef]`, which oxlint is silent on, so the kind check is the whole guard
		// rather than a formality.
		argument := callee.AsElementAccessExpression().ArgumentExpression
		if argument == nil {
			return ""
		}
		if argument.Kind != ast.KindStringLiteral &&
			argument.Kind != ast.KindNoSubstitutionTemplateLiteral {
			return ""
		}
		return argument.Text()
	}
	return ""
}

// parameterNodesOf flattens a parameter list, tolerating the nil an empty list can carry.
func parameterNodesOf(list *ast.NodeList) []*ast.Node {
	if list == nil {
		return nil
	}
	return list.Nodes
}

// hasExactlyOneCountedParameter reproduces `params.parameters_count() != 1 || params.rest.is_some()`.
//
// The two exclusions exist because oxc's parameter model differs from ours in both directions. A
// rest element lives outside oxc's parameter list and inside ours, so `(a, ...b)` counts as one
// there and two here, and upstream is silent on it for the separate reason that `rest.is_some()`
// short-circuits. A `this` parameter is absent from oxc's list and present in ours, so
// `function (this: any, a)` counts as one there and two here, and upstream reports it. Counting the
// list directly would get both backwards, in opposite directions, and no imported fixture writes
// either shape.
func hasExactlyOneCountedParameter(parameters []*ast.Node) bool {
	counted := 0
	for _, parameter := range parameters {
		if parameter.AsParameterDeclaration().DotDotDotToken != nil {
			return false
		}
		if ast.IsThisParameter(parameter) {
			continue
		}
		counted++
	}
	return counted == 1
}

// suggestionsFor builds the repairs, in upstream's order: remove the wrapper first where it is
// offered at all, then add the parameter.
//
// Order is load-bearing rather than cosmetic. A fix pass applying "the suggestion" without a human
// choosing takes the first, and upstream's is the removal, so reversing them would silently change
// what an unattended run writes.
func suggestionsFor(
	ruleContext rule.Context,
	call *ast.Node,
	function *ast.Node,
	parameters []*ast.Node,
) []rule.Suggestion {
	var suggestions []rule.Suggestion
	if canRemoveForwardReference(function, call) {
		suggestions = append(suggestions, rule.Suggestion{
			Message: messageForwardReferenceRemoveWrapper,
			Fixes: []rule.Fix{
				// `ReplaceApart` rather than `rule.ReplaceRange`, on both halves. The
				// call's own `Pos()` starts at its leading trivia, so replacing that span
				// swallows the space in `const x = forwardRef(...)` and writes
				// `const x =function(...)`. The node form routes through `TokenRange`, which
				// trims it. The replacement text is sliced the same way for the same reason:
				// the function's `Pos()` is just inside the call's `(`, so any space there
				// would be carried into the unwrapped result.
				ruleContext.ReplaceApart(call, unwrappedFunctionText(ruleContext, call, function)),
			},
		})
	}
	if addReference, isFound := addReferenceParameterFix(ruleContext, function, parameters); isFound {
		suggestions = append(suggestions, rule.Suggestion{
			Message: messageForwardReferenceAddReferenceParameter,
			Fixes:   []rule.Fix{addReference},
		})
	}
	return suggestions
}

// canRemoveForwardReference answers whether unwrapping would still parse, and whether nothing is asked of the wrapper
// that the function would answer differently.
//
// Only one shape fails to parse: an anonymous function expression directly inside an expression statement,
// where the unwrapped `function (a) {}` would be read as a declaration missing its name. A named
// function expression is *not* guarded upstream even though unwrapping turns it into a declaration,
// which is reproduced deliberately. The walk to the parent skips parentheses, matching
// `outermost_paren_parent`, so `(forwardRef(function (a) {}));` is still statement context.
func canRemoveForwardReference(function *ast.Node, call *ast.Node) bool {
	if isAskedForAMember(call) {
		return false
	}
	if function.Kind != ast.KindFunctionExpression {
		return true
	}
	if function.AsFunctionExpression().Name() != nil {
		return true
	}
	return !isInExpressionStatement(call)
}

// isAskedForAMember reports whether a member is read or set straight on an expression, through what leaves its type as
// it is: parentheses, a `!` and a `satisfies`.
//
// Any member counts, and not `displayName` alone. What `forwardRef` returns is an object with `$$typeof`, `render` and
// `displayName`, though its type can be called. So `propTypes` is on its type and on no function's, and `name` is on
// every function and undefined on it.
func isAskedForAMember(expression *ast.Node) bool {
	for value := expression; ; value = value.Parent {
		switch value.Parent.Kind {
		case ast.KindParenthesizedExpression, ast.KindNonNullExpression, ast.KindSatisfiesExpression:
			continue
		case ast.KindPropertyAccessExpression, ast.KindElementAccessExpression:
			return value.Parent.Expression() == value
		}
		return false
	}
}

// isInExpressionStatement walks out through parentheses to the first node that is not one.
func isInExpressionStatement(node *ast.Node) bool {
	current := node.Parent
	for current != nil && current.Kind == ast.KindParenthesizedExpression {
		current = current.Parent
	}
	return current != nil && current.Kind == ast.KindExpressionStatement
}

// addReferenceParameterFix rewrites the parameter list to end with `, ref)`, or reports that it found no list to
// rewrite.
//
// The span is the parameter list including its parentheses where it has them, which an arrow with a
// single unparenthesized parameter does not. Upstream rebuilds the text rather than inserting,
// because it has to normalize two things at once: a trailing comma with any whitespace after it, and a
// missing opening paren. `forwardRef(a => {})` becoming `forwardRef((a, ref) => {})` needs the second, and
// `function(a, ) {}` the first, which is why upstream ships fixture pairs for both. A comment behind the last parameter
// stays where it is, on its side of the comma.
func addReferenceParameterFix(ruleContext rule.Context, function *ast.Node, parameters []*ast.Node) (rule.Fix, bool) {
	source := ruleContext.SourceFile.Text()
	start, isParenthesized := parameterListStart(source, function, parameters[0])
	end := parameters[len(parameters)-1].End()
	if !isParenthesized {
		return rule.ReplaceRange(core.NewTextRange(start, end), "("+source[start:end]+", ref)"), true
	}

	written, separator := source[start:end], ", "
	behind := end
	if comma, hasComma := tokens.CharacterAfter(source, end, ','); hasComma {
		written, behind = source[start:comma], comma+1
	}
	closing, isClosed := tokens.CharacterAfter(source, behind, ')')
	if !isClosed {
		return rule.Fix{}, false
	}
	if gap := source[behind:closing]; text.TrimWhitespace(gap) != "" {
		if behind != end {
			separator = " "
		}
		// The line break behind a `//` comment stays, or the new parameter would be part of the comment.
		written = source[start:behind] + strings.TrimRight(gap, " \t")
	}
	return rule.ReplaceRange(core.NewTextRange(start, closing+1), written+separator+"ref)"), true
}

// parameterListStart finds where the span upstream calls `params.span` starts, and whether that is a parenthesis.
//
// Our tree has no node for the parameter list, so the place is recovered from the source. Scanning back from the first
// parameter rather than forward from the function keeps `function Component(a)` from finding the paren-free stretch
// before the name.
func parameterListStart(text string, function *ast.Node, first *ast.Node) (int, bool) {
	// `Pos()` on the first parameter starts at its leading trivia rather than at the parameter, so
	// this has to step over that whitespace rather than trusting it. Getting this
	// wrong is invisible in the common spelling and shows up only when the source has a space where
	// most code does not: `forwardRef( a => {})` would otherwise produce `forwardRef(( a, ref) =>
	// {})`, inserting the opening paren before the space instead of after it.
	//
	// A parameter whose name isn't written yet is empty, and the space after it isn't its own.
	start := first.Pos()
	for start < first.End() && isSpaceByte(text[start]) {
		start++
	}

	// An opening paren immediately before the first parameter means the list is parenthesized.
	open := start
	for open > function.Pos() && isSpaceByte(text[open-1]) {
		open--
	}
	if open > function.Pos() && text[open-1] == '(' {
		return open - 1, true
	}

	// A lone arrow parameter with no parens. oxc's `params.span` starts at the parameter itself,
	// measured from the diagnostic label offset on `const x = forwardRef( a => {});`, which oxlint
	// reports at the `a` rather than at the space before it.
	return start, false
}

func isSpaceByte(character byte) bool {
	return character == ' ' || character == '\t' || character == '\r' || character == '\n'
}

// unwrappedFunctionText is what stands in place of the call: the function, in parentheses where the call was an
// operand and the function can't be one, with a semicolon in front where the line above would go on into it.
//
// Upstream writes the function alone, which doesn't parse in `flag && forwardRef((props) => null)`, and in
// `forwardRef((props) => null) || Other` parses with the rest of the line inside the arrow.
func unwrappedFunctionText(ruleContext rule.Context, call *ast.Node, function *ast.Node) string {
	text := functionSourceText(ruleContext, function)
	if function.Kind == ast.KindArrowFunction && isOperand(call) ||
		function.Kind == ast.KindFunctionExpression && startsLongerStatement(call) {
		text = "(" + text + ")"
	}
	if semicolon_insertion.NeededBefore(call, text[0]) {
		text = ";" + text
	}
	return text
}

// isOperand reports whether an expression stands where an operand does, which an arrow function is only in parentheses.
// A call with a member behind it isn't unwrapped, so that place isn't among these.
func isOperand(expression *ast.Node) bool {
	parent := expression.Parent
	switch parent.Kind {
	case ast.KindBinaryExpression:
		binary := parent.AsBinaryExpression()
		return binary.OperatorToken.Kind != ast.KindCommaToken &&
			!(binary.Right == expression && ast.IsAssignmentOperator(binary.OperatorToken.Kind))
	case ast.KindConditionalExpression:
		return parent.AsConditionalExpression().Condition == expression
	case ast.KindCallExpression, ast.KindNewExpression:
		return parent.Expression() == expression
	case ast.KindTaggedTemplateExpression, ast.KindNonNullExpression,
		ast.KindAsExpression, ast.KindSatisfiesExpression, ast.KindTypeAssertionExpression,
		ast.KindPrefixUnaryExpression, ast.KindPostfixUnaryExpression, ast.KindTypeOfExpression,
		ast.KindVoidExpression, ast.KindDeleteExpression, ast.KindAwaitExpression,
		ast.KindExpressionWithTypeArguments, ast.KindDecorator:
		return true
	}
	return false
}

// startsLongerStatement reports whether an expression is the beginning, and not the whole, of a statement or a default
// export. `function` there begins a declaration, and nothing can go on with one. canRemoveForwardReference answers for
// a call that is the whole statement, and a call that is the whole default export becomes a declaration as it should.
func startsLongerStatement(expression *ast.Node) bool {
	outer := expression
	for outer.Parent.Pos() == expression.Pos() && outer.Parent.Kind != ast.KindExpressionStatement {
		outer = outer.Parent
	}
	return outer != expression &&
		(outer.Parent.Kind == ast.KindExpressionStatement || outer.Parent.Kind == ast.KindExportAssignment)
}

// functionSourceText is the unwrapped function's own text, without leading trivia.
//
// Split out rather than inlined because the trivia trim has to match the one on the span being
// replaced: a slice from `Pos()` would carry whatever whitespace sits after the call's `(`.
func functionSourceText(ruleContext rule.Context, function *ast.Node) string {
	span := rule.TokenRange(ruleContext.SourceFile, function)
	return ruleContext.SourceFile.Text()[span.Pos():span.End()]
}
