package typescript

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

const noUnsafeReturnName = "@typescript-eslint/no-unsafe-return"

// NoUnsafeReturn flags returning a value typed `any` from a function typed as something else.
//
//	valid:   function foo(): unknown { return JSON.parse('') as any; }
//	valid:   function foo(): any { return {} as any; }
//	valid:   function foo(): unknown[] { return [] as any[]; }
//	valid:   const foo = () => new Set<any>();
//	invalid: function foo() { return 1 as any; }
//	invalid: function foo() { return [] as any[]; }
//	invalid: async function foo() { return Promise.resolve({} as any); }
//	invalid: function foo(): Set<string> { return new Set<any>(); }
//
// A function that returns `any` hands its caller a value the type system has stopped checking, and
// the caller has no way to know: the signature reads `Set<string>` while the value inside is
// `Set<any>`. Every use downstream inherits the hole.
//
// # Three messages, and each one describes a different defect
//
// `unsafeReturn` is the plain case, and its slot names what the value actually was: `any`, `any[]`,
// `Promise<any>`, or the word `error` when the checker could not resolve the type at all.
// `unsafeReturnAssignment` is the subtler one, for a value that is not itself `any` but carries an
// `any` in a generic position, so `Set<any>` returned where `Set<string>` was promised. And
// `unsafeReturnThis` replaces the plain message when the value is `this` and `this` is implicitly
// `any`, since the fix there is a compiler option rather than a cast.
//
// # An explicit return annotation is a decision, and the rule respects it
//
// If the function declares a return type and the returned value's type is that type, the rule
// declines even when the type is `any`. Upstream's comment says why: it is intentional, even if
// unsafe. The same test runs a second time through `getAwaitedType` for an async function, so
// `async function f(): Promise<any> { return 1 as any; }` is a decision rather than an accident.
//
// # `unknown` absorbs `any`, and that is the whole point of `unknown`
//
// Returning `any` where `unknown` was declared is safe, because `unknown` forces the caller to
// narrow before using it. The same holds for `any[]` into `unknown[]` and for `Promise<any>` into a
// function whose awaited return is `unknown`. Three of upstream's passing cases are exactly these,
// and a port without them reports the safest thing a caller can do with an `any`.
//
// Upstream compares the function's return type itself with `unknown[]`, so it reports a checked list returned from an
// `async` function, from a getter, or where the list is one type among others. The rule departs from it there and asks
// what is wanted at the returned value (isUnsafeReturnTakenAsUnknown, #emes4g6).
//
// # A library that writes `any` as what it wants back
//
//	valid: router.get('/count', (context) => context.count); // get(path: string, handler: (context: any) => any)
//
// Upstream reports it unless the arrow says `: any`. The rule departs from it where an installed package or TypeScript
// itself writes that `any` (isUnsafeReturnAskedForByLibrary, #e48t363).
//
// # A function expression takes its return type from the receiver, not from itself
//
//	const foo: () => Set<string> = () => new Set<any>();
//
// The arrow's own type is `() => Set<any>`, so asking the function node produces the wrong answer
// and the rule stays silent on a real finding. Upstream asks for the contextual type instead for a
// function expression and an arrow, and falls back to the node's own type when there is none.
//
// # A promise of unchecked data, with `async` or without it
//
//	invalid: function load(reply: Response): Promise<Person> { return reply.json(); }
//	valid:   function load(reply: Response): Promise<unknown> { return reply.json(); }
//	valid:   function load(reply: Response) { return reply.json(); }
//
// Upstream reports the first only where it is `async`, and otherwise leaves the `any` to whoever awaits
// it. They are told they have a Person, so nobody hears of it. The rule departs from upstream there and
// reports both (#yc7pnyb), where a type is promised by the function's annotation or by the place it is
// handed to (unsafeReturnPromisedType). The words go further than upstream's for both, since the mend is
// to check the data, or to be given the check (unsafeReturnPromiseAdvice), and dropping `async` or adding
// it changes nothing. Where a callback inside the returned chain is reported for the same `any`, the
// return is quiet (unsafeReturnChain).
//
// # A value nobody reads
//
//	valid: button.on('press', (event) => event.data); // strict-void-return reports it
//	valid: button.on('press', (event) => (last = event.data));
//
// Where `button.on` takes a function that gives back nothing, upstream reports both. Nobody reads the `any` there, so
// this rule leaves the first to strict-void-return, where that rule reports it, and says nothing of the second, whose
// value is kept (isUnsafeReturnUnread, #gz30c3q).
//
// # The `this` branch, and why no fixture in this package can produce its id
//
// Upstream runs this rule's whole corpus under `tsconfig.noImplicitThis.json`, and our harness pins
// `strict: true` with no way for a fixture to override it. Measured on the installed 8.67.0 build
// under both settings: the corpus's `return this` case reports twice either way, and only the id
// moves, from `unsafeReturnThis` under upstream's configuration to `unsafeReturn` under ours. The
// branch is ported and the fixtures assert the id our harness can actually observe, with the other
// recorded here rather than dropped.
//
// # Cost
//
// Two anchors. A return statement with no argument returns immediately, and a concise arrow body is
// a single kind test on the parent, so the checker is asked only where there is a value to judge. What
// is promised is asked only of a `Promise<any>`, and the callbacks only where a type is. strict-void-return is asked
// only of a return this rule would report, and of the place around it once, however many returns it holds.
var NoUnsafeReturn = rule.Rule[rule.NoOptions]{
	Name: "@typescript-eslint/no-unsafe-return",

	// Every judgment compares the returned value's type against the function's declared one.
	NeedsTypeChecker: true,
	TypeReach:        rule.TypeReachShapes,

	// What strict-void-return reads, where this rule asks what it says.
	ProgramReads: rule.ReadsCompilerOptions | rule.ReadsDefaultLibrary | rule.ReadsModuleResolution,

	// That rule, and the three it asks about in turn.
	Guards: []string{
		strictVoidReturnName, strictVoidReturnExecutorGuard, strictVoidReturnPromiseGuard, noFloatingPromisesName,
	},

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		unwanted := newUnwantedReturns(ruleContext)
		return rule.Listeners{
			ast.KindReturnStatement: func(node *ast.Node) {
				argument := node.AsReturnStatement().Expression
				if argument == nil {
					return
				}
				// The finding points at the whole return statement while the type comes from its
				// argument. Upstream passes both, and collapsing them would underline `1 as any`
				// where upstream underlines `return 1 as any;`.
				checkUnsafeReturn(ruleContext, unwanted, argument, node)
			},
			ast.KindArrowFunction: func(node *ast.Node) {
				body := node.AsArrowFunction().Body
				if body == nil || body.Kind == ast.KindBlock {
					// A block body's returns are handled by the statement anchor above. Upstream's
					// selector says the same thing with `:not(BlockStatement).body`.
					return
				}
				checkUnsafeReturn(ruleContext, unwanted, body, body)
			},
		}
	},
}

// checkUnsafeReturn is upstream's `checkReturn`, the single body both anchors share.
//
// `returnNode` is the value being returned and `reportingNode` is where the finding points. They
// are the same node for a concise arrow body and they differ for a return statement.
//
// Mutates: unwanted hears the places around the function an `any` is given back from
func checkUnsafeReturn(
	ruleContext rule.Context,
	unwanted *unwantedReturns,
	returnNode *ast.Node,
	reportingNode *ast.Node,
) {
	if ruleContext.TypeChecker == nil {
		return
	}
	chain := &unsafeReturnChain{ruleContext: ruleContext, program: ruleContext.Program, readFor: returnNode}
	message, isUnsafe := judgeUnsafeReturn(ruleContext, returnNode, chain)
	if isUnsafe && !isUnsafeReturnUnread(ruleContext, unwanted, returnNode, reportingNode) {
		ruleContext.ReportNode(reportingNode, message)
	}
}

// judgeUnsafeReturn is what the rule says of returning returnNode, and whether it says anything. chain reads where a
// returned promise came from, and is the one the return around it is read by where returnNode is a callback's.
//
// Mutates: chain follows the constants returnNode is made of
func judgeUnsafeReturn(
	ruleContext rule.Context,
	returnNode *ast.Node,
	chain *unsafeReturnChain,
) (rule.Message, bool) {
	functionNode := type_checking.GetParentFunctionNode(returnNode)
	if functionNode == nil {
		// Upstream marks this unreachable with an istanbul directive. Kept as a guard rather than
		// a panic, because our parser recovers from broken source and can hand back a return
		// outside any function.
		return rule.Message{}, false
	}

	returnNodeType := ruleContext.TypeChecker.GetTypeAtLocation(returnNode)
	if returnNodeType == nil {
		return rule.Message{}, false
	}
	anyType := type_checking.DiscriminateAnyType(
		returnNodeType,
		ruleContext.TypeChecker,
		ruleContext.Program,
		returnNode,
	)
	constrainedReturnNodeType := type_checking.GetConstrainedTypeAtLocation(ruleContext.TypeChecker, returnNode)

	functionType := unsafeReturnFunctionType(ruleContext, functionNode)
	if functionType == nil {
		return rule.Message{}, false
	}
	// Upstream uses `tsutils.getCallSignaturesOfType`, which flattens a union and an intersection.
	// The shelf's `GetCallSignatures` does not, and the difference is not academic: an arrow passed
	// to `foo(arg: null | (() => any))` has contextual type `(() => any) | null`, which reports zero
	// call signatures unflattened. That silently skipped the explicit-annotation check and turned
	// one of upstream's own passing cases into a finding. `CollectAllCallSignatures` is the shelf's
	// equivalent and its doc comment names the upstream function it mirrors.
	callSignatures := type_checking.CollectAllCallSignatures(ruleContext.TypeChecker, functionType)

	isAsync := unsafeReturnIsAsync(functionNode)

	// An explicit return annotation that matches what is actually returned is a decision the author
	// made, so the rule declines even when the type is `any`.
	if unsafeReturnTypeAnnotation(functionNode) != nil {
		for _, signature := range callSignatures {
			signatureReturnType := checker.CheckerGetReturnTypeOfSignature(ruleContext.TypeChecker, signature)
			if signatureReturnType == nil {
				continue
			}
			if returnNodeType == signatureReturnType ||
				type_checking.IsTypeFlagSet(signatureReturnType,
					checker.TypeFlagsAny|checker.TypeFlagsUnknown) {
				return rule.Message{}, false
			}
			if !isAsync {
				continue
			}
			// The same comparison one layer in, so an async function declaring `Promise<any>` is
			// recognised as the same decision.
			awaitedSignatureReturnType := checker.CheckerGetAwaitedType(ruleContext.TypeChecker, signatureReturnType)
			awaitedReturnNodeType := checker.CheckerGetAwaitedType(ruleContext.TypeChecker, returnNodeType)
			if awaitedReturnNodeType == awaitedSignatureReturnType ||
				(awaitedSignatureReturnType != nil &&
					type_checking.IsTypeFlagSet(awaitedSignatureReturnType,
						checker.TypeFlagsAny|checker.TypeFlagsUnknown)) {
				return rule.Message{}, false
			}
		}
	}

	if anyType != type_checking.DiscriminatedAnyTypeSafe {
		// `unknown` is what a caller is supposed to receive when the value cannot be trusted, so
		// returning `any` into it is the safe move rather than the unsafe one.
		for _, signature := range callSignatures {
			functionReturnType := checker.CheckerGetReturnTypeOfSignature(ruleContext.TypeChecker, signature)
			if functionReturnType == nil {
				continue
			}
			if anyType == type_checking.DiscriminatedAnyTypeAny &&
				type_checking.IsTypeUnknownType(functionReturnType) {
				return rule.Message{}, false
			}
			if anyType == type_checking.DiscriminatedAnyTypeAnyArray &&
				type_checking.IsTypeUnknownArrayType(functionReturnType, ruleContext.TypeChecker) {
				return rule.Message{}, false
			}
			awaitedType := checker.CheckerGetAwaitedType(ruleContext.TypeChecker, functionReturnType)
			if awaitedType != nil && anyType == type_checking.DiscriminatedAnyTypePromiseAny &&
				type_checking.IsTypeUnknownType(awaitedType) {
				return rule.Message{}, false
			}
		}

		if isUnsafeReturnTakenAsUnknown(ruleContext, functionNode, callSignatures, returnNode, anyType) ||
			isUnsafeReturnAskedForByLibrary(ruleContext, ruleContext.Program, functionNode) {
			return rule.Message{}, false
		}

		// Upstream lets every `Promise<any>` out of a function that isn't async, since the promise is the
		// value, and leaves the `any` to whoever awaits it. Where the function promises a type, whoever
		// awaits it is told they have that type, so nobody would hear of it (#yc7pnyb).
		var promisedType *checker.Type
		if anyType == type_checking.DiscriminatedAnyTypePromiseAny {
			promisedType = unsafeReturnPromisedType(ruleContext, functionNode, callSignatures)
			if !isAsync && (promisedType == nil || chain.isSaidInCallback(returnNode)) {
				return rule.Message{}, false
			}
		}

		messageId := "unsafeReturn"
		if !type_checking.IsStrictCompilerOptionEnabled(
			ruleContext.Program.Options(), ruleContext.Program.Options().NoImplicitThis) {
			// See the doc comment: this arm is correct and its id is unreachable through this
			// package's fixtures, because the harness pins the option above the rule.
			thisExpression := type_checking.GetThisExpression(returnNode)
			if thisExpression != nil {
				thisType := type_checking.GetConstrainedTypeAtLocation(ruleContext.TypeChecker, thisExpression)
				if thisType != nil && type_checking.IsTypeAnyType(thisType) {
					messageId = "unsafeReturnThis"
				}
			}
		}

		message := unsafeReturnMessageFor(messageId, unsafeReturnTypeText(anyType, constrainedReturnNodeType))
		if promisedType != nil {
			fromTheStart := &unsafeReturnChain{
				ruleContext: ruleContext, program: ruleContext.Program, readFor: returnNode,
			}
			message.Description += unsafeReturnPromiseAdvice(ruleContext, fromTheStart, promisedType)
		}
		return message, true
	}

	// The value is not itself `any`, so the remaining question is whether it carries one in a
	// generic position. Upstream takes the first call signature here rather than looping, which is
	// a narrower question than the loops above: those ask "does any signature excuse this", and
	// this one asks "what does this function actually return".
	//
	// Note which accessor upstream uses here: `functionType.getCallSignatures()`, the checker's own
	// method, rather than the flattening helper it used above. On a union that answers nothing,
	// which is why a union-typed receiver reaches this branch and declines rather than comparing
	// against an arbitrary member. Reproduced deliberately; using the flattened list here would
	// report inputs upstream is silent on.
	directSignatures := type_checking.GetCallSignatures(ruleContext.TypeChecker, functionType)
	if len(directSignatures) == 0 {
		return rule.Message{}, false
	}
	functionReturnType := checker.CheckerGetReturnTypeOfSignature(ruleContext.TypeChecker, directSignatures[0])
	if functionReturnType == nil {
		return rule.Message{}, false
	}
	receiver, sender, unsafe := type_checking.IsUnsafeAssignment(returnNodeType, functionReturnType,
		ruleContext.TypeChecker, returnNode)
	if !unsafe {
		return rule.Message{}, false
	}
	return rule.Message{
		Id: "unsafeReturnAssignment",
		Description: "Unsafe return of type `" + ruleContext.TypeChecker.TypeToString(sender) +
			"` from function with return type `" + ruleContext.TypeChecker.TypeToString(receiver) + "`.",
	}, true
}

// isUnsafeReturnTakenAsUnknown is whether what is wanted at returnNode is `unknown`, or for an `any[]` a list of it,
// and callers get it as that (isUnsafeReturnGivenWhatIsWanted), so they have to check it before they use it (#emes4g6).
//
// It is TypeScript's own answer to what a return wants: the function's annotation, a getter's among them, and only
// without one what the place around it wants. Of an `async` function it is what the promise resolves to, and of a
// generator what it gives at its end. An annotation comes first because it is what the place gets, whatever that takes.
//
// A list wanted among other types counts, `unknown[] | null`, since an `any[]` is given as the list. A body under
// overloads is left out: a caller is told what the overloads say, and not what the body does.
func isUnsafeReturnTakenAsUnknown(
	ruleContext rule.Context,
	functionNode *ast.Node,
	callSignatures []*checker.Signature,
	returnNode *ast.Node,
	anyType type_checking.DiscriminatedAnyType,
) bool {
	isDeclared := functionNode.Kind == ast.KindFunctionDeclaration || functionNode.Kind == ast.KindMethodDeclaration
	if isDeclared && !slices.ContainsFunc(callSignatures, func(signature *checker.Signature) bool {
		return signature.Declaration() == functionNode
	}) {
		return false
	}
	wanted := checker.CheckerGetContextualType(ruleContext.TypeChecker, returnNode, checker.ContextFlagsNone)
	return wanted != nil && type_checking.TypeRecurser(wanted, func(part *checker.Type) bool {
		return type_checking.IsTypeUnknownType(part) || anyType == type_checking.DiscriminatedAnyTypeAnyArray &&
			type_checking.IsTypeUnknownArrayType(part, ruleContext.TypeChecker)
	}) && isUnsafeReturnGivenWhatIsWanted(ruleContext, functionNode)
}

// unsafeReturnFunctionType answers the type whose call signatures describe what this function
// returns.
//
// A function expression and an arrow do not have their return type adjusted by the receiver, so
// asking the node itself gives `() => Set<any>` for `const foo: () => Set<string> = () => new
// Set<any>()` and the rule goes silent on a real finding. Upstream asks for the contextual type in
// exactly those two cases and falls back to the node's own type when there is none.
func unsafeReturnFunctionType(ruleContext rule.Context, functionNode *ast.Node) *checker.Type {
	if functionNode.Kind == ast.KindFunctionExpression || functionNode.Kind == ast.KindArrowFunction {
		if contextual := type_checking.GetContextualType(ruleContext.TypeChecker, functionNode); contextual != nil {
			return contextual
		}
	}
	return ruleContext.TypeChecker.GetTypeAtLocation(functionNode)
}

// unsafeReturnTypeAnnotation answers the function's declared return type, or nil when it has none.
//
// Upstream reads `functionTSNode.type`, which is one field across every function-like node. Our AST
// splits them by kind, so this is the same field reached four ways.
func unsafeReturnTypeAnnotation(functionNode *ast.Node) *ast.Node {
	switch functionNode.Kind {
	case ast.KindFunctionDeclaration:
		return functionNode.AsFunctionDeclaration().Type
	case ast.KindFunctionExpression:
		return functionNode.AsFunctionExpression().Type
	case ast.KindArrowFunction:
		return functionNode.AsArrowFunction().Type
	case ast.KindMethodDeclaration:
		return functionNode.AsMethodDeclaration().Type
	case ast.KindGetAccessor:
		return functionNode.AsGetAccessorDeclaration().Type
	case ast.KindSetAccessor:
		return functionNode.AsSetAccessorDeclaration().Type
	case ast.KindConstructor:
		return functionNode.AsConstructorDeclaration().Type
	}
	return nil
}

// unsafeReturnIsAsync answers whether the function carries an `async` modifier.
//
// Upstream reads `functionNode.async`, a boolean estree puts on every function node. Here it is a
// modifier, and the shelf already knows how to read it.
func unsafeReturnIsAsync(functionNode *ast.Node) bool {
	return ast.IsAsyncFunction(functionNode)
}

// unsafeReturnTypeText renders the `{{type}}` slot.
//
// Upstream fills it with one of four literal strings and never with a type name, so the slot has
// exactly four fillings. The backticks are upstream's message text rather than markup added here,
// and `error` is deliberately the one without them: it is a word about the checker's state rather
// than the name of a type anybody wrote.
func unsafeReturnTypeText(
	anyType type_checking.DiscriminatedAnyType,
	constrainedReturnNodeType *checker.Type,
) string {
	if type_checking.IsIntrinsicErrorType(constrainedReturnNodeType) {
		return "error"
	}
	switch anyType {
	case type_checking.DiscriminatedAnyTypeAny:
		return "`any`"
	case type_checking.DiscriminatedAnyTypePromiseAny:
		return "`Promise<any>`"
	}
	return "`any[]`"
}

// unsafeReturnMessageFor renders the two `{{type}}`-carrying messages.
//
// The `unsafeReturnThis` text is two lines joined by a newline, which is upstream's own shape: the
// second line is advice about the compiler option rather than a separate suggestion, because there
// is no edit to propose.
func unsafeReturnMessageFor(messageId string, typeText string) rule.Message {
	if messageId == "unsafeReturnThis" {
		return rule.Message{
			Id: messageId,
			Description: "Unsafe return of a value of type " + typeText +
				". `this` is typed as `any`.\nYou can try to fix this by turning on the " +
				"`noImplicitThis` compiler option, or adding a `this` parameter to the function.",
		}
	}
	return rule.Message{
		Id:          "unsafeReturn",
		Description: "Unsafe return of a value of type " + typeText + ".",
	}
}
