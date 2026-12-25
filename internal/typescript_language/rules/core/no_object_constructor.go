package core

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/semicolon_insertion"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

var messagePreferLiteral = rule.Message{
	Id: "preferLiteral",
	Description: "This calls the `Object` constructor with no argument, which builds the same " +
		"empty object `{}` builds, more slowly and less legibly. The constructor form also does " +
		"something different from what it looks like when it is given an argument, since " +
		"`Object(x)` returns `x` itself rather than a copy, so a reader has to check the argument " +
		"list before knowing what the line means. Write the literal.",
}

var messageUseLiteral = rule.Message{
	Id:          "useLiteral",
	Description: "Replace with an object literal.",
}

var messageUseLiteralAfterSemicolon = rule.Message{
	Id: "useLiteralAfterSemicolon",
	Description: "Replace with an object literal, adding the preceding semicolon that the " +
		"parenthesis would otherwise swallow.",
}

// NoObjectConstructor flags calling `Object` with no arguments.
//
//	valid:   new Object(x)
//	valid:   Object(x)
//	valid:   new globalThis.Object
//	valid:   const createObject = Object => new Object()
//	valid:   var Object; new Object;
//	invalid: new Object
//	invalid: Object()
//	invalid: const obj = Object?.();
//
// # The judgment is three tests and the corpus states each one
//
// The callee must be the bare identifier `Object`, there must be no arguments, and the name must
// resolve to the global rather than a local shadowing it. `Object(x)` is clean because the
// one-argument form is a different operation entirely: it returns its argument boxed rather than a
// new object. `new globalThis.Object` is clean because the callee is a member access rather than the
// identifier, which is upstream's own reading and is narrower than "evaluates to Object".
//
// Both call shapes report, since the constructor ignores `new`, and the optional form `Object?.()`
// reports too.
//
// # The suggestion, and why it is a suggestion rather than a fix
//
// Upstream declares `hasSuggestions` and offers no fix, so the repair is one a human chooses. That
// is ported as-is: replacing a call with a literal is mechanical here only because the argument list
// is empty, and the linter should not be rewriting expressions unattended on the strength of that.
//
// The replacement text is `{}` or `({})` depending on position, and which one is not cosmetic. An
// object literal at the start of an expression statement parses as a block, so `Object()` alone on a
// line has to become `({})` rather than `{}` or the meaning changes. The same is true directly after
// an arrow, where `() => {}` is a function with an empty body. Measured on eslint 10.8.1:
//
//	Object()                      suggests ({})
//	const fn = () => Object();    suggests ({})
//	const obj = Object?.();       suggests {}
//	(new Object() instanceof Object);   suggests {}, because the paren is already there
//
// # One divergence, measured: a `with` body
//
// `with (obj) Object();` reports upstream and is silent here. The checker returns no symbol at all
// for `Object` inside a `with` block, so `resolvesToAGlobal` answers false and the call is declined.
//
// That is the predicate being right rather than wrong. Inside `with (obj)`, whether `Object` names
// the global depends on whether `obj` happens to carry an `Object` property at runtime, which is
// exactly the question no static analysis can answer and precisely why `with` is banned in strict
// mode and by `no-with`. Upstream's scope analysis reports because it does not model `with` bodies
// at all; ours declines because it does. Reproducing upstream here would mean asserting a binding we
// cannot see.
//
// Measured with a probe reading `GetSymbolAtLocation` directly: `Object();` at the top level
// resolves to a symbol carrying 2 declarations, and the same call inside a `with` resolves to none.
// The case is kept in the fixture table as silent with this reasoning at the line, rather than
// dropped, so the difference stays visible.

// # The preceding semicolon, which is the expensive half
//
// When the literal needs parentheses and the previous line ended without a semicolon, the `(` would
// continue that previous expression instead of starting a new one, so upstream emits `;({})` under a
// second message id. Twelve of the corpus's fifty cases take that arm.
//
// Upstream decides it with `needsPrecedingSemicolon`, and this with semicolon_insertion.NeededBefore, which every rule
// whose repair can join two statements asks.
var NoObjectConstructor = rule.Rule[rule.NoOptions]{
	TypeReach: rule.TypeReachShapes,
	Name:      "no-object-constructor",

	// The whole discrimination between a report and a false positive on `const createObject =
	// Object => new Object()` is whether `Object` is the global, and nothing structural answers it.
	NeedsTypeChecker: true,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		check := func(node *ast.Node) {
			if ruleContext.TypeChecker == nil {
				return
			}

			var callee *ast.Node
			var arguments *ast.NodeList
			switch node.Kind {
			case ast.KindNewExpression:
				callee = node.AsNewExpression().Expression
				arguments = node.AsNewExpression().Arguments
			case ast.KindCallExpression:
				callee = node.AsCallExpression().Expression
				arguments = node.AsCallExpression().Arguments
			default:
				return
			}

			// No `ast.SkipParentheses` here, and that is upstream's reading rather than an omission:
			// it tests `node.callee.type !== "Identifier"` directly, and a parenthesized callee is a
			// different node in ESTree too. Measured on eslint 10.8.1, `(Object)()` is clean.
			if callee == nil || callee.Kind != ast.KindIdentifier || callee.Text() != "Object" {
				return
			}
			// `new Object` with no argument list at all has a nil Arguments, and it reports.
			if arguments != nil && len(arguments.Nodes) > 0 {
				return
			}
			if !resolvesToAGlobal(ruleContext, callee) {
				return
			}

			replacement := "{}"
			message := messageUseLiteral
			if literalNeedsParentheses(node) {
				replacement = "({})"
				if semicolon_insertion.NeededBefore(node, '(') {
					replacement = ";({})"
					message = messageUseLiteralAfterSemicolon
				}
			}

			ruleContext.ReportNodeWithSuggestions(node, messagePreferLiteral, rule.Suggestion{
				Message: message,
				Fixes: []rule.Fix{
					// `rule.TokenRange` rather than `node.Pos()`: a node's Pos includes its leading
					// trivia, so a fix built from it eats the whitespace and comments before the
					// call. `const fn = () => Object();` came out as `const fn = () =>({});` before
					// this, which is a repair that is right and anchored wrong.
					rule.ReplaceRange(rule.TokenRange(ruleContext.SourceFile, node), replacement),
				},
			})
		}

		return rule.Listeners{
			ast.KindNewExpression:  check,
			ast.KindCallExpression: check,
		}
	},
}

// literalNeedsParentheses reports whether an object literal replacing this node would be misparsed
// without them.
//
// Two positions need them, and upstream tests exactly these two. A literal at the start of an
// expression statement parses as a block, so `Object();` alone must become `({});`. And a literal
// directly after an arrow is the function's body, so `() => Object()` must become `() => ({})`.
//
// "At the start of" is positional rather than structural: `Object() instanceof Object;` needs them
// because the statement begins at the call even though the call is not the whole statement.
func literalNeedsParentheses(node *ast.Node) bool {
	if semicolon_insertion.StatementStartedBy(node) != nil {
		return true
	}
	// A concise arrow body: `() => Object()`. The braces would otherwise read as a block body.
	if parent := node.Parent; parent != nil && parent.Kind == ast.KindArrowFunction &&
		parent.AsArrowFunction().Body == node {
		return true
	}
	return false
}
