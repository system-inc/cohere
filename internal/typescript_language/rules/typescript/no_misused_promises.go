package typescript

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/caught_promise"
)

func buildConditionalMessage() rule.Message {
	return rule.Message{
		Id:          "conditional",
		Description: "Expected non-Promise value in a boolean conditional.",
	}
}
func buildPredicateMessage() rule.Message {
	return rule.Message{
		Id:          "predicate",
		Description: "Expected a non-Promise value to be returned.",
	}
}
func buildSpreadMessage() rule.Message {
	return rule.Message{
		Id:          "spread",
		Description: "Expected a non-Promise value to be spreaded in an object.",
	}
}

// The six ids say which kind of place it is, and the words are voidPlaceWords', the same for each kind.
func buildVoidReturnArgumentMessage(words string) rule.Message {
	return rule.Message{Id: "voidReturnArgument", Description: words}
}
func buildVoidReturnAttributeMessage(words string) rule.Message {
	return rule.Message{Id: "voidReturnAttribute", Description: words}
}
func buildVoidReturnInheritedMethodMessage(words string) rule.Message {
	return rule.Message{Id: "voidReturnInheritedMethod", Description: words}
}
func buildVoidReturnPropertyMessage(words string) rule.Message {
	return rule.Message{Id: "voidReturnProperty", Description: words}
}
func buildVoidReturnReturnValueMessage(words string) rule.Message {
	return rule.Message{Id: "voidReturnReturnValue", Description: words}
}
func buildVoidReturnVariableMessage(words string) rule.Message {
	return rule.Message{Id: "voidReturnVariable", Description: words}
}

type NoMisusedPromisesChecksVoidReturnOptions struct {
	Arguments        *bool `json:"arguments"`
	Attributes       *bool `json:"attributes"`
	InheritedMethods *bool `json:"inheritedMethods"`
	Properties       *bool `json:"properties"`
	Returns          *bool `json:"returns"`
	Variables        *bool `json:"variables"`
}

// NoMisusedPromises flags a Promise used where the surrounding code cannot handle one: as a boolean
// condition, spread into an object, or passed somewhere a `void`-returning function was expected.
//
//	valid:   const p = Promise.resolve(); if (await p) {}
//	valid:   [1, 2].forEach(async () => {});          // forEach takes a void return AND a thenable
//	invalid: const p = Promise.resolve(); if (p) {}   // conditional, always truthy
//	invalid: [1, 2].filter(async n => n > 1);         // predicate, the array gets Promises, not booleans
//	invalid: declare function f(cb: () => void): void; f(async () => {});  // voidReturnArgument
//	invalid: const obj = { ...Promise.resolve({ a: 1 }) };                 // spread
//
// A Promise in a boolean position is always truthy, so `if (p)` takes the true branch whether the
// work succeeded or failed, and `arr.filter(async …)` filters on Promise objects rather than on what
// they resolve to. Both compile. Neither does what the author wrote it to do, and both are silent at
// runtime rather than throwing, which is what makes this worth a type-aware rule rather than review.
//
// # Absorbed from tsgolint, which is the source of record for this rule
//
// Provenance: tsgolint `internal/rules/no_misused_promises/no_misused_promises.go`, at commit
// `076823b`, absorbed onto cohere's own rule interface here. It reaches for `GetCallSignatures`,
// `GetConstructSignatures`, `IsThenableType`, `IsArrayMethodCallWithPredicate`, `GetHeritageClauses`,
// `IsRestParameterDeclaration`, `UnionTypeParts`, `IsTypeFlagSet`, `Some`, `Map`, `Flatten` and `Ref`
// because that is what upstream reaches for, and this note is why a reader finds those helpers in a
// file that otherwise looks native.
//
// The vendoring step is measurable and was measured: rewriting exactly four import paths
// (`microsoft/typescript-go/shim/` to `microsoft/TypeScript/tsc/shim/`, and
// `typescript-eslint/tsgolint/internal/{rule,utils}` to ours) produces a byte diff showing those four
// lines and nothing else. Every helper the rule calls was already on the shelf at
// `internal/utilities/typecheck/`, and every checker entry point it needs is reachable through
// our shim.
//
// tsgolint is not re-synced, so this file is now the only copy of the algorithm rather than a
// translation layer over a vendored one. The checker logic is upstream's, question for question. What
// differs is the interface it speaks, the nil-checker guard described below, and where the void-return
// half lives: in voidPlaces, which reports nothing, so another rule can ask it too. Both options structs
// came across field for field rather than being re-declared.
//
// oxc declares this rule as a tsgolint delegate and carries no algorithm and no corpus, so the
// behavior oxlint exhibits is tsgolint's: the release binary shells out to a `tsgolint` executable
// and refuses to run the rule when that binary is absent, which is what it does on this machine
// (`Failed to find tsgolint executable`). That refusal is itself the proof, so oxlint cannot serve as
// ground truth here and tsgolint's own test file is the corpus instead.
//
// # three independent checks, and one of them is an object of sub-flags
//
// This is the most structurally complex rule in this family, and the shape is the thing to hold:
//
//	checksConditionals  default TRUE   a Promise in a boolean position, plus array predicates
//	checksVoidReturn    default TRUE   a Promise-returning function where void was expected
//	checksSpreads       default TRUE   a Promise spread into an object
//
// `checksConditionals` also takes upstream's object, `{flagUnions}`, which turns the check on and
// says how a union holding a thenable is judged: "none" (the default, and what `true` means) reports
// only a value every member of which is thenable, "all" any union holding one, and "strict" only
// `Promise<T> | T`, whose awaited types are the union's other members, each assignable both ways.
// Checked against upstream's 34 checksConditionals rows and edge rows in
// no_misused_promises_conditionals_corpus_test.go.
//
// `checksVoidReturn` is not one check. It gates six sub-flags, each of which is a distinct position
// in the syntax and a distinct message id, and each of which registers its own listeners:
//
//	arguments         voidReturnArgument         KindCallExpression, KindNewExpression
//	attributes        voidReturnAttribute        KindJsxAttribute
//	inheritedMethods  voidReturnInheritedMethod  KindClassDeclaration/Expression, KindInterfaceDeclaration
//	properties        voidReturnProperty         KindPropertyAssignment, KindMethodDeclaration,
//	                                             KindShorthandPropertyAssignment
//	returns           voidReturnReturnValue      KindReturnStatement
//	variables         voidReturnVariable         KindVariableDeclaration, and the assignment arm of
//	                                             KindBinaryExpression
//
// That set is established from upstream's struct and from the corpus rather than guessed: all six
// message ids appear in tsgolint's own test file, so all six positions demonstrably report
// (voidReturnArgument 32 times, voidReturnInheritedMethod 25, voidReturnProperty 15, voidReturnVariable
// 6, voidReturnAttribute 3, voidReturnReturnValue 2). A port that invented this set would have passed
// every fixture it also invented, which is why the count is recorded here.
//
// A captured rule inventory described the option surface for this rule and it was not to be trusted as the
// authority; upstream's struct is. That is the standing lesson of this lane rather than a remark
// about this entry.
//
// # The pointer fields are load-bearing and must not be flattened to plain bools
//
// Every option on this rule defaults to true: all three top-level checks and all six void-return
// sub-flags. That is nine fields whose default is not the zero value, so a plain `bool` could not
// tell "the user wrote false" from "the user wrote nothing", and the defaults at the top of `Run` and
// in checkedVoidPlaces read exactly that distinction. Flattening any of them would silently turn the whole
// rule off for a config that merely omitted a key. `ChecksVoidReturnOpts` is a pointer to a struct
// for the same reason one level up.
//
// # Where the two references disagree, counted rather than assumed
//
// Listeners were counted on both sides rather than assumed, because a sibling in this family
// (`await-thenable`) had a fourth arm in `@typescript-eslint` that tsgolint lacks entirely. Here the
// two agree on every arm, and the two apparent differences are representational rather than
// behavioral:
//
//	SPREAD.       tsgolint registers KindSpreadElement AND KindSpreadAssignment; the plugin registers
//	              SpreadElement alone. That is because ESTree spells an object spread as a
//	              SpreadElement inside an ObjectExpression while typescript-go gives it its own kind.
//	              Same inputs, two spellings.
//
//	PREDICATES.   tsgolint registers KindPropertyAccessExpression and KindElementAccessExpression and
//	              then requires the parent to be a call; the plugin writes the selector
//	              `CallExpression > MemberExpression` and lets ESLint do that filtering. Same
//	              predicate, different layer.
//
//	VARIABLES.    tsgolint's assignment arm hangs off KindBinaryExpression guarded by
//	              `IsAssignmentExpression`; the plugin has a dedicated AssignmentExpression node.
//	              Same rule, different grammar.
//
// The one genuine, user-visible disagreement is message text on the spread id: the plugin renders
// "Expected a non-Promise value to be spread in an object" and tsgolint renders "…to be spreaded in
// an object". Upstream's wording is an error of English and it is reproduced here unrepaired, because
// oxlint runs tsgolint and the differential harness compares against oxlint, so correcting it would
// read as a difference the harness can see. A fixture asserts the exact rendered text so the next
// sync notices if upstream fixes it.
//
// # Deliberate divergence: the words for a function nobody waits for
//
// Upstream says that a promise was returned "where a void return was expected", which is true and says neither what
// goes wrong nor what to do, so people wrap the call to quiet it and the failure is as lost as before. The six
// void-return messages say instead where the function went, that nothing waits for it, and what to do about it, under
// upstream's ids (voidPlaceWords, #f3b03hs). strict-void-return leaves the places judged here to this rule.
//
// # Deliberate divergence: a function that loses nothing
//
// Upstream reports `setInterval(async () => { try { await poll(); } catch (error) { show(error); } }, 1000)`. Nothing
// is lost there, and here it's quiet (losesNothing, #gz30c3q).
//
// # Deliberate divergence: a call that waits, and one that never runs the function
//
// Upstream reports `button.removeEventListener('click', onClick)`, which never runs the function, so here it's quiet
// (libraryCalls, #22f3kh5).
//
// `@typescript-eslint` is quiet about every `finally`, which waits, and tsgolint, whose port this is, reports each one.
// Here it goes by whether anything is lost. `finally` hands the failure of its function on, and in
// `open().catch(show).finally(close);` nobody takes it: no-floating-promises looks past the `finally` and finds the
// `.catch`. So there `close` is reported, in words of its own (promiseChains, voidPlaceWords.ofFinally). With
// no-floating-promises off, so is that of `open().finally(close);`, which is how upstream's two rows of a `finally`
// come to be in the corpus's known gaps: a row there is run with this rule alone.
//
// # There are no fixes and no suggestions
//
// tsgolint ships neither for this rule, and neither does the corpus assert any. There is nothing for
// `rule_testing` to apply and nothing needing a hand-rolled suggestion applier. Upstream carries two
// `TODO(port)` markers at report sites where `@typescript-eslint` narrows the reported range to a
// function's head (`getFunctionHeadLoc`), and one at voidPlaces.memberIfExists where it would escape leading
// underscores. All three gaps are carried across and stated at their sites, so a member named
// `__proto__` resolves through the un-escaped path exactly as it does upstream.
//
// # The checker, and the nil guard that is now reachable
//
// Every listener consults `ctx.TypeChecker`, so this needs the checker and its fixtures use
// `RunTyped`. While this family was adapted through `internal/rules/upstream`, the standing
// `if ctx.TypeChecker == nil` could not be written, because the listener bodies were upstream's and
// that adapter set `NeedsTypeChecker` unconditionally, which made the nil case unreachable. That
// adapter is gone. Absorbing the rule makes the nil case reachable, so the guard is written here.
//
// The direction matters more than usual. Under a checker-less Context this rule does not panic: our
// shim's `GetTypeAtLocation` and `GetSymbolAtLocation` return nil rather than crashing, so the rule
// would go silent, and silence makes every clean fixture pass having proven nothing, which for this
// rule is one hundred and twenty-three of its two hundred and thirteen cases. The guard sits at the
// top of `Run` rather than inside each of the fourteen listeners, which is strictly stronger: no
// listener is even registered, so no arm can be added later that forgets it.
// `TestNoMisusedPromisesRequiresTheTypedHarness` pins the declaration and the guard together so a
// later revert fails loudly instead of going vacuously green.
//
// # Cost
//
// This is the most expensive rule in the family and it should be read that way. It registers up to
// fourteen listeners, several on kinds that appear on nearly every line (call expressions, binary
// expressions, property access, variable declarations), and most arms reach the checker before they
// can decline. Upstream's `checkArguments` resolves the callee's type and then walks every signature's
// every parameter for every call in the file, and its JSX arm resolves every attribute's contextual
// type; both now ask the cheap half of their conjunction first, which is the one departure from
// upstream's order (#hekjpw3). The syntactic escape hatches upstream wrote (`isPossiblyFunctionType`
// on return statements and variable declarations, the `Arguments() == nil` early exit) exist for
// exactly that reason and are carried across rather than being treated as optional.
var NoMisusedPromises = rule.Rule[NoMisusedPromisesOptions]{
	Name: "@typescript-eslint/no-misused-promises",

	// Every listener consults the checker; see the note above on why the guard lives in Run.
	NeedsTypeChecker: true,
	TypeReach:        rule.TypeReachShapes,

	// Whether what is called is declared by the default library or by Node's types (libraryCalls).
	ProgramReads: rule.ReadsCompilerOptions | rule.ReadsDefaultLibrary | rule.ReadsModuleResolution,

	// Whether it reports a statement that ends in a `finally` (promiseChains).
	Guards: []string{noFloatingPromisesName},

	Run: func(ruleContext rule.Context, options rule.Given[NoMisusedPromisesOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil {
			return nil
		}

		settings, ok := options.Read()
		if !ok {
			settings = NoMisusedPromisesOptions{}
		}
		if settings.ChecksConditionals == nil {
			settings.ChecksConditionals = type_checking.Reference(true)
		}
		if settings.ChecksConditionalsFlagUnions == "" {
			settings.ChecksConditionalsFlagUnions = "none"
		}
		if settings.ChecksSpreads == nil {
			settings.ChecksSpreads = type_checking.Reference(true)
		}
		checked := settings.checkedVoidPlaces()

		places := voidPlaces{typeChecker: ruleContext.TypeChecker}
		calls := newLibraryCalls(ruleContext, ruleContext.Program, strictVoidReturnPromiseGuard)
		words := voidPlaceWords{ruleContext: ruleContext, checked: checked}

		checkArrayPredicates := func(node *ast.Node) {
			parent := node.Parent

			if !ast.IsCallExpression(parent) {
				return
			}

			expression := parent.AsCallExpression()
			arguments := expression.Arguments.Nodes
			if len(arguments) == 0 {
				return
			}

			callback := arguments[0]

			if type_checking.IsArrayMethodCallWithPredicate(ruleContext.TypeChecker, expression) &&
				places.returnsThenable(callback) {
				ruleContext.ReportNode(callback, buildPredicateMessage())
			}
		}

		isFunctionParameter := func(
			parameter *ast.Symbol,
			node *ast.Node,
		) bool {
			subjectType := checker.CheckerGetApparentType(
				ruleContext.TypeChecker,
				ruleContext.TypeChecker.GetTypeOfSymbolAtLocation(parameter, node),
			)
			if subjectType == nil {
				return false
			}
			return type_checking.Some(type_checking.UnionTypeParts(subjectType), func(part *checker.Type) bool {
				return len(type_checking.GetCallSignatures(ruleContext.TypeChecker, part)) != 0
			})
		}

		// Variation on the thenable check which requires all forms of the type (read:
		// alternates in a union) to be thenable. Otherwise, you might be trying to
		// check if something is defined or undefined and get caught because one of the
		// branches is thenable.
		isAlwaysThenable := func(node *ast.Node) bool {
			subjectType := ruleContext.TypeChecker.GetTypeAtLocation(node)

			for subType := range type_checking.UnionTypePartsSequence(
				checker.CheckerGetApparentType(ruleContext.TypeChecker, subjectType),
			) {
				thenProperty := checker.CheckerGetPropertyOfType(ruleContext.TypeChecker, subType, "then")

				// If one of the alternates has no then property, it is not thenable in all
				// cases.
				if thenProperty == nil {
					return false
				}

				// We walk through each variation of the then property. Since we know it
				// exists at this point, we just need at least one of the alternates to
				// be of the right form to consider it thenable.
				thenType := ruleContext.TypeChecker.GetTypeOfSymbolAtLocation(thenProperty, node)
				hasThenableSignature := false
				for subType := range type_checking.UnionTypePartsSequence(thenType) {
					for _, signature := range type_checking.GetCallSignatures(ruleContext.TypeChecker, subType) {
						parameters := checker.ParametersOfSignature(signature)
						if len(parameters) != 0 && isFunctionParameter(parameters[0], node) {
							hasThenableSignature = true
						}
					}

					// We only need to find one variant of the then property that has a
					// function signature for it to be thenable.
					if hasThenableSignature {
						break
					}
				}

				// If no flavors of the then property are thenable, we don't consider the
				// overall type to be thenable
				if !hasThenableSignature {
					return false
				}
			}

			// If all variants are considered thenable (i.e. haven't returned false), we
			// consider the overall type thenable
			return true
		}

		checkedNodes := map[*ast.Node](struct{}){}

		var checkConditional func(
			node *ast.Expression,
			isTestExpression bool,
		)
		checkConditional = func(
			node *ast.Expression,
			isTestExpression bool,
		) {
			if node == nil || ast.IsAssignmentExpression(node, false) {
				return
			}
			// prevent checking the same node multiple times
			if _, ok := checkedNodes[node]; ok {
				return
			}
			checkedNodes[node] = struct{}{}

			unparenthesized := ast.SkipParentheses(node)

			if ast.IsBinaryExpression(unparenthesized) && ast.IsLogicalExpression(unparenthesized) {
				expression := unparenthesized.AsBinaryExpression()
				// ignore the left operand for nullish coalescing expressions not in a context of a test expression
				if expression.OperatorToken.Kind != ast.KindQuestionQuestionToken || isTestExpression {
					checkConditional(expression.Left, isTestExpression)
				}
				// we ignore the right operand when not in a context of a test expression
				if isTestExpression {
					checkConditional(expression.Right, isTestExpression)
				}
				return
			}

			if isAlwaysThenable(unparenthesized) {
				ruleContext.ReportNode(unparenthesized, buildConditionalMessage())
				return
			}

			// flagUnions widens the check to a union holding a thenable: every one under "all", and
			// under "strict" only one whose awaited half is the rest, as in `Promise<T> | T`.
			switch settings.ChecksConditionalsFlagUnions {
			case "all":
				if isSometimesThenable(ruleContext.TypeChecker, unparenthesized) {
					ruleContext.ReportNode(unparenthesized, buildConditionalMessage())
				}
			case "strict":
				if hasMatchingPromiseTypeArgument(ruleContext.TypeChecker, unparenthesized) {
					ruleContext.ReportNode(unparenthesized, buildConditionalMessage())
				}
			}
		}

		checkJsxAttribute := func(node *ast.JsxAttribute) {
			wanted := places.ofAttribute(node)
			if wanted == nil {
				return
			}
			if value := node.Initializer.AsJsxExpression().Expression; !losesNothing(ruleContext, value, checked) {
				ruleContext.ReportNode(node.Initializer, buildVoidReturnAttributeMessage(
					words.nobodyWaits(value, nothingWaitsFor(node.Name()), wanted)))
			}
		}

		checkSpread := func(node *ast.Node) {
			if type_checking.IsThenableType(ruleContext.TypeChecker, node.Expression(), nil) {
				ruleContext.ReportNode(node.Expression(), buildSpreadMessage())
			}
		}

		checkArguments := func(node *ast.Expression) {
			misused := places.ofArguments(node)
			if len(misused) == 0 || calls.areLossless(node) {
				return
			}
			isFinally := calls.areFinally(node)
			for index, argument := range node.Arguments() {
				wanted := misused[index]
				switch {
				case wanted == nil:
				case isFinally:
					// It waits, so a failure is all that can be lost, and an answer is nobody's to miss.
					if fate := fateOfFailures(ruleContext, argument, checked); fate != caught_promise.Caught {
						ruleContext.ReportNode(argument, buildVoidReturnArgumentMessage(words.ofFinally(fate)))
					}
				case !losesNothing(ruleContext, argument, checked):
					ruleContext.ReportNode(argument, buildVoidReturnArgumentMessage(
						words.ofArgument(node, argument, wanted)))
				}
			}
		}

		checkClassLikeOrInterfaceNode := func(node *ast.Node) {
			heritageTypes := places.heritageTypesOf(node)
			if len(heritageTypes) == 0 {
				return
			}
			for _, nodeMember := range node.Members() {
				misused := places.ofInheritedMember(nodeMember, heritageTypes)
				value := nodeMember
				if ast.IsPropertyDeclaration(nodeMember) {
					value = nodeMember.Initializer()
				}
				if len(misused) == 0 || losesNothing(ruleContext, value, checked) {
					continue
				}
				for _, inherited := range misused {
					ruleContext.ReportNode(nodeMember, buildVoidReturnInheritedMethodMessage(
						words.ofInheritedMember(nodeMember, value, inherited)))
				}
			}
		}

		checkProperty := func(node *ast.Node) {
			wanted := places.ofProperty(node)
			if wanted == nil {
				return
			}
			value := node
			switch {
			case ast.IsPropertyAssignment(node):
				value = node.AsPropertyAssignment().Initializer
			case ast.IsShorthandPropertyAssignment(node):
				value = node.Name()
			}
			if losesNothing(ruleContext, value, checked) {
				return
			}
			// A function's own return type is pointed at where it's written. Otherwise the whole function is, over a
			// wider range than upstream's, which narrows it to the function's head with `getFunctionHeadLoc`.
			reported := value
			if ast.IsFunctionLike(value) && value.Type() != nil {
				reported = value.Type()
			}
			ruleContext.ReportNode(reported, buildVoidReturnPropertyMessage(
				words.nobodyWaits(value, nothingWaitsFor(node.Name()), wanted)))
		}

		checkReturnStatement := func(node *ast.ReturnStatement) {
			if wanted := places.ofReturn(node); wanted != nil {
				ruleContext.ReportNode(node.Expression, buildVoidReturnReturnValueMessage(
					words.nobodyWaits(node.Expression, nothingWaitsFor(nil), wanted)))
			}
		}

		checkAssignment := func(node *ast.BinaryExpression) {
			if wanted := places.ofAssignment(node); wanted != nil && !losesNothing(ruleContext, node.Right, checked) {
				ruleContext.ReportNode(node.Right, buildVoidReturnVariableMessage(
					words.nobodyWaits(node.Right, nothingWaitsFor(lastNameOf(node.Left)), wanted)))
			}
		}

		checkVariableDeclaration := func(node *ast.VariableDeclaration) {
			if wanted := places.ofVariable(node); wanted != nil {
				ruleContext.ReportNode(node.Initializer, buildVoidReturnVariableMessage(
					words.nobodyWaits(node.Initializer, nothingWaitsFor(node.Name()), wanted)))
			}
		}

		listeners := rule.Listeners{
			ast.KindBinaryExpression: func(node *ast.Node) {
				if *settings.ChecksConditionals {
					checkConditional(node, false)
				}

				if checked.variables && ast.IsAssignmentExpression(node, false) {
					checkAssignment(node.AsBinaryExpression())
				}
			},
		}
		if *settings.ChecksConditionals {
			listeners[ast.KindPropertyAccessExpression] = checkArrayPredicates
			listeners[ast.KindElementAccessExpression] = checkArrayPredicates

			listeners[ast.KindPrefixUnaryExpression] = func(node *ast.Node) {
				expression := node.AsPrefixUnaryExpression()
				if expression.Operator == ast.KindExclamationToken {
					checkConditional(expression.Operand, true)
				}
			}

			listeners[ast.KindConditionalExpression] = func(
				node *ast.Node,
			) {
				checkConditional(node.AsConditionalExpression().Condition, true)
			}
			listeners[ast.KindForStatement] = func(
				node *ast.Node,
			) {
				checkConditional(node.AsForStatement().Condition, true)
			}
			listeners[ast.KindDoStatement] = func(node *ast.Node) { checkConditional(node.Expression(), true) }
			listeners[ast.KindWhileStatement] = func(node *ast.Node) { checkConditional(node.Expression(), true) }
			listeners[ast.KindIfStatement] = func(node *ast.Node) { checkConditional(node.Expression(), true) }
		}

		if checked.arguments {
			listeners[ast.KindCallExpression] = checkArguments
			listeners[ast.KindNewExpression] = checkArguments
		}
		if checked.attributes {
			listeners[ast.KindJsxAttribute] = func(node *ast.Node) { checkJsxAttribute(node.AsJsxAttribute()) }
		}
		if checked.inheritedMethods {
			listeners[ast.KindClassDeclaration] = checkClassLikeOrInterfaceNode
			listeners[ast.KindClassExpression] = checkClassLikeOrInterfaceNode
			listeners[ast.KindInterfaceDeclaration] = checkClassLikeOrInterfaceNode
		}
		if checked.properties {
			listeners[ast.KindPropertyAssignment] = checkProperty
			listeners[ast.KindMethodDeclaration] = checkProperty
			listeners[ast.KindShorthandPropertyAssignment] = checkProperty
		}
		if checked.returns {
			listeners[ast.KindReturnStatement] = func(node *ast.Node) {
				checkReturnStatement(node.AsReturnStatement())
			}
		}
		if checked.variables {
			listeners[ast.KindVariableDeclaration] = func(node *ast.Node) {
				checkVariableDeclaration(node.AsVariableDeclaration())
			}
		}
		if *settings.ChecksSpreads {
			listeners[ast.KindSpreadElement] = checkSpread
			listeners[ast.KindSpreadAssignment] = checkSpread
		}

		return listeners

	},
}

// losesNothing is whether value, a function that gives back a promise where nothing waits for it, is seen to lose
// nothing by that, by three things that must all hold. A library calls it, so nobody could have waited. It has no
// answer to give. And every failure is caught inside it. The first is asked first, since it costs the least to see.
func losesNothing(ruleContext rule.Context, value *ast.Node, checked checkedVoidPlaces) bool {
	return fateOfUnwaited(ruleContext, value, checked) == caught_promise.Caught
}

// fateOfUnwaited is what becomes of the failures of value, and GetsOut where more than a failure may be lost: an
// answer, or the waiting that code of our own could have done. value is nil for a class's member with no value yet.
func fateOfUnwaited(ruleContext rule.Context, value *ast.Node, checked checkedVoidPlaces) caught_promise.Fate {
	places := libraryPlaces{voidPlaces{typeChecker: ruleContext.TypeChecker}}
	if value == nil || !places.isLibrarysPlace(value) || !caught_promise.HasNothingToTell(ruleContext, value) {
		return caught_promise.GetsOut
	}
	return fateOfFailures(ruleContext, value, checked)
}

// fateOfFailures is what becomes of the failures of value, a function, that this rule doesn't speak of elsewhere.
//
// `orders.forEach(async (order) => { ... })` in value may lose a failure too, whatever `try` it stands in. This rule
// says so at the function `forEach` is given, which is where it's mended, and once is enough (#x2ds211). So it's held
// against value only where the rule doesn't judge that place, by the kinds of place in checked.
func fateOfFailures(ruleContext rule.Context, value *ast.Node, checked checkedVoidPlaces) caught_promise.Fate {
	places := voidPlaces{typeChecker: ruleContext.TypeChecker}
	fate, handedOn := caught_promise.FateOf(ruleContext, value)
	if slices.ContainsFunc(handedOn, func(function *ast.Node) bool { return !places.isJudged(function, checked) }) {
		return caught_promise.GetsOut
	}
	return fate
}

// isSometimesThenable reports whether any member of a value's union type is thenable, upstream's
// isSometimesThenable, which flagUnions "all" reports.
func isSometimesThenable(typeChecker *checker.Checker, node *ast.Node) bool {
	valueType := typeChecker.GetTypeAtLocation(node)
	for part := range type_checking.UnionTypePartsSequence(checker.CheckerGetApparentType(typeChecker, valueType)) {
		if type_checking.IsThenableType(typeChecker, node, part) {
			return true
		}
	}
	return false
}

// hasMatchingPromiseTypeArgument is upstream's test of the same name, which flagUnions "strict"
// reports: a union holding thenables whose awaited types are, member for member, the union's other
// members, so `Promise<T> | T` reports and `Promise<T> | U` does not. Two types are the same when each
// is assignable to the other.
func hasMatchingPromiseTypeArgument(typeChecker *checker.Checker, node *ast.Node) bool {
	valueType := typeChecker.GetTypeAtLocation(node)
	var thenables []*checker.Type
	var others []*checker.Type
	for part := range type_checking.UnionTypePartsSequence(checker.CheckerGetApparentType(typeChecker, valueType)) {
		if type_checking.IsThenableType(typeChecker, node, part) {
			thenables = append(thenables, part)
		} else {
			others = append(others, part)
		}
	}
	if len(thenables) == 0 {
		return false
	}
	var awaited []*checker.Type
	for _, thenable := range thenables {
		awaitedType := checker.CheckerGetAwaitedType(typeChecker, thenable)
		if awaitedType == nil {
			return false
		}
		awaited = append(awaited, slices.Collect(type_checking.UnionTypePartsSequence(awaitedType))...)
	}
	equivalent := func(left *checker.Type, right *checker.Type) bool {
		return checker.CheckerIsTypeAssignableTo(typeChecker, left, right) &&
			checker.CheckerIsTypeAssignableTo(typeChecker, right, left)
	}
	matchesAny := func(candidate *checker.Type, among []*checker.Type) bool {
		return slices.ContainsFunc(among, func(other *checker.Type) bool { return equivalent(candidate, other) })
	}
	for _, other := range others {
		if !matchesAny(other, awaited) {
			return false
		}
	}
	for _, each := range awaited {
		if !matchesAny(each, others) {
			return false
		}
	}
	return true
}
