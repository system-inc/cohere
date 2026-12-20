package base

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/decorators"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/policy"
)

// correctnessRequireMatchingInjectTypeText is the rule's message, whose wording lives in
// `policy/messages/typescript/correctness-require-matching-inject-type.json`.
var correctnessRequireMatchingInjectTypeText = policy.MessageOf(
	"base/correctness-require-matching-inject-type",
	"mismatch",
)

// CorrectnessRequireMatchingInjectType checks that a typed injection decorator resolves to a type the
// decorated parameter accepts.
//
//	valid:   constructor(@Inject<Service>() private s: Service) {}
//	valid:   constructor(@PlainDecorator() private anything: Other) {}   no contract to check
//	valid:   constructor(@Inject<any>() private loose: Other) {}         no concrete contract
//	invalid: constructor(@Inject<Service>() private wrong: Other) {}
//
// The contract lives on the decorator's call return type, as a phantom brand:
//
//	type TypedParameterDecorator<TResolved> = ParameterDecorator & {
//	    readonly __resolvedType?: TResolved;
//	}
//
// Any decorator factory returning that branded type opts into the check by doing so, and one
// returning a plain `ParameterDecorator` opts out by having no brand to read. The brand is never
// present at runtime, so the whole rule runs through the type checker.
//
// # The optional brand carries an `undefined` that is an artifact, and stripping it is the rule
//
// `__resolvedType?` is declared optional, so the symbol's type is `TResolved | undefined`. Probed
// here before writing anything: without stripping that member, the brand for `@Inject<Service>()`
// reads as `Service | undefined`, which is not assignable to a parameter typed `Service`, so the
// correct case reports and the rule inverts. The original strips it for exactly this reason and
// carries a shared option distinguishing this brand from a sibling whose `undefined` is meaningful.
//
// # `any` and `unknown` mean the decorator carried no contract
//
// A brand resolving to either is a site that has not been migrated to a typed injection key, and
// checking it would noise on every legacy call. The original skips both and says so; reproduced.
//
// # Three parameter shapes, and the third is where the original's own copies drifted
//
// A decorated parameter reaches the rule as a plain parameter, as a parameter property, or as one
// carrying a default. The original consolidates four drifting copies of this resolution into one
// helper and records that one of them returned the assignment pattern itself rather than its left
// side, which read the wrong node's type for defaulted parameters. Our parser puts the default on
// the parameter node rather than wrapping it, so all three shapes are one node kind here and the
// drift it fixed cannot arise. That is a parser difference rather than a decision.
//
// # Cost
//
// One type question per decorator on a parameter, and per call in a method's `parameters` option.
// A file with neither costs one kind test per decorator and one look at each method's decorators.
var CorrectnessRequireMatchingInjectType = rule.Rule[rule.NoOptions]{
	Name: "base/correctness-require-matching-inject-type",

	// Every judgment is an assignability question between two resolved types.
	NeedsTypeChecker: true,
	TypeReach:        rule.TypeReachShapes,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil {
			return nil
		}

		return rule.Listeners{
			ast.KindDecorator: func(node *ast.Node) {
				// Only a decorator on a parameter carries this contract. The original resolves the
				// node whose type should be read and declines when there is none.
				parameterNode := node.Parent
				if parameterNode == nil || parameterNode.Kind != ast.KindParameter {
					return
				}
				checkInjectType(ruleContext, node.AsDecorator().Expression, parameterNode)
			},
			// The same contract written in a method decorator's `parameters` option, the form
			// standard decorators leave a parameter decorator, where each entry is the call its
			// decorator was and names the parameter at its index. Without this the rule goes
			// silent on every injection Base moves there.
			ast.KindMethodDeclaration: func(node *ast.Node) {
				for _, decoration := range decorators.ParametersOption(node) {
					checkInjectType(ruleContext, decoration.Call, decoration.Parameter)
				}
			},
		}
	},
}

// checkInjectType judges one decorator expression against the parameter it describes.
func checkInjectType(ruleContext rule.Context, decoratorExpression *ast.Node, parameterNode *ast.Node) {
	if decoratorExpression == nil {
		return
	}
	decoratorType := ruleContext.TypeChecker.GetTypeAtLocation(decoratorExpression)
	if decoratorType == nil {
		return
	}

	resolvedType := readInjectResolvedTypeBrand(ruleContext, decoratorType)
	if resolvedType == nil {
		// Not a branded decorator, so there is no contract to check.
		return
	}

	// A brand of `any` or `unknown` is a decorator that carried no concrete contract.
	if type_checking.IsTypeFlagSet(resolvedType,
		checker.TypeFlagsAny|checker.TypeFlagsUnknown) {
		return
	}

	parameterType := ruleContext.TypeChecker.GetTypeAtLocation(parameterNode)
	if parameterType == nil {
		return
	}
	if checker.CheckerIsTypeAssignableTo(ruleContext.TypeChecker, resolvedType, parameterType) {
		return
	}

	// The finding points at the parameter rather than at the decorator, which is the original's
	// `node: parameterNode`. The parameter is the half the reader changes, in either form.
	//
	// The span starts at the parameter's name rather than at its own start. estree's parameter
	// node is the identifier, with the decorators and modifiers as siblings; ours is the whole
	// declaration and its range therefore covers `@Inject<T>() private x: T` entire. Measured
	// against the original on five reporting shapes, whose spans are `wrong: Other`,
	// `s: SubService`, `d: Other = new Other()`, `plain: Other` and `n: Other`, so the span runs
	// from the name through the end of the declaration and a defaulted parameter keeps its default.
	ruleContext.ReportRange(core.NewTextRange(
		rule.TokenRange(ruleContext.SourceFile, parameterNode.Name()).Pos(),
		parameterNode.End(),
	), rule.Message{
		Id: correctnessRequireMatchingInjectTypeText.Id,
		Description: correctnessRequireMatchingInjectTypeText.Render(map[string]string{
			"decoratorName": injectDecoratorName(decoratorExpression),
			"resolvedType":  ruleContext.TypeChecker.TypeToString(resolvedType),
			"parameterType": ruleContext.TypeChecker.TypeToString(parameterType),
		}),
	})
}

// readInjectResolvedTypeBrand reads the phantom `__resolvedType` brand, with its artifact
// `undefined` removed.
//
// Returns nil when the decorator's type carries no such property, which is how a plain
// `ParameterDecorator` opts out.
//
// The strip is not a tidy-up. Measured before this rule was written: the brand field is declared
// optional, so its type is `T | undefined`, and comparing that against a parameter typed `T` answers
// not assignable. Without the strip the rule reports every correct site and is silent on none of
// them, which is the exact inversion of its purpose.
func readInjectResolvedTypeBrand(ruleContext rule.Context, decoratorType *checker.Type) *checker.Type {
	symbol := ruleContext.TypeChecker.GetPropertyOfType(decoratorType, "__resolvedType")
	if symbol == nil {
		return nil
	}
	brandType := ruleContext.TypeChecker.GetTypeOfSymbol(symbol)
	if brandType == nil || !type_checking.IsUnionType(brandType) {
		return brandType
	}

	kept := []*checker.Type{}
	for _, member := range brandType.Types() {
		if !type_checking.IsTypeFlagSet(member, checker.TypeFlagsUndefined) {
			kept = append(kept, member)
		}
	}
	switch len(kept) {
	case 0:
		// A brand of exactly `undefined`, which no real declaration produces. Answering the
		// original union keeps this conservative: the assignability test then decides, rather than
		// this helper inventing a type.
		return brandType
	case 1:
		return kept[0]
	}
	// More than one member survived, so the contract is a genuine union, `@Inject<boolean>()` among
	// them, since `boolean` is `true | false`. Recombined without the artifact `undefined`: the
	// unstripped union would report every correct site, because `boolean | undefined` is not
	// assignable to a parameter typed `boolean`, the same inversion the strip prevents for a single
	// member.
	return ruleContext.TypeChecker.GetUnionType(kept)
}

// injectDecoratorName derives the name printed in the message, from a decorator's expression or a
// `parameters` entry, which is the same call.
//
// The original resolves a member-expression callee to its property name, so `@Namespace.inject(...)`
// prints `inject`, and falls back to a printable sentinel so a report always has a name in it.
//
// # Why this is not `decorators.CallName`
//
// The shelf has a decorator-name reader and three base rules use it, so not calling it deserves a
// reason rather than looking like an oversight. It answers a narrower question, which its own doc
// states and a probe confirmed: `@Foo()` gives "Foo", while `@ns.Foo()` and a bare `@Foo` both give
// the empty string, because every rule using it keys on a bare identifier and treats a qualified
// name as a different symbol.
//
// This rule does not key on the name at all. It prints it, in a message the reader uses to find the
// decorator, so the empty string is the one answer that helps nobody. Measured against the original:
// `@Namespace.inject<Service>()` prints `@inject`, which a fixture asserts, and `CallName` would
// make that `@`. The sentinel exists for the same reason, so a report always names something.
//
// If a second rule ever wants this wider reading, that is the moment to lift it beside CallName
// rather than widening CallName underneath its three existing callers.
func injectDecoratorName(expression *ast.Node) string {
	const fallback = "<decorator>"
	if expression == nil {
		return fallback
	}

	if expression.Kind == ast.KindCallExpression {
		callee := expression.AsCallExpression().Expression
		if callee == nil {
			return fallback
		}
		switch callee.Kind {
		case ast.KindIdentifier:
			return callee.Text()
		case ast.KindPropertyAccessExpression:
			name := callee.AsPropertyAccessExpression().Name()
			if name != nil && name.Kind == ast.KindIdentifier {
				return name.Text()
			}
		}
		return fallback
	}
	if expression.Kind == ast.KindIdentifier {
		return expression.Text()
	}
	return fallback
}
