// Whether unwrapping one useMemo or useCallback leaves React Compiler's memoization as it was (#7c2y6ad).
//
// Inside a function the compiler compiles, a manual memo is often redundant: the compiler memoizes the value
// itself, on the same dependencies, and `useMemo(() => value, deps)` written as `value`, or
// `useCallback(fn, deps)` written as `fn`, compiles to the same function. It isn't always. With the options Next
// passes, `enablePreserveExistingMemoizationGuarantees` is on, so a manual memo freezes its dependencies and its
// value and forces its value into a scope; take it away and the compiler may memoize nothing (a hook returning a
// fresh array), or memoize on dependencies the developer left out (a `[]` snapshot of `Date`).
//
// # How it is decided
//
// The port lowers the compiled function once and runs the reactive-scope pipeline twice on copies of it, the
// passes AnalyzePreservedManualMemoization runs in upstream's order: once as written, and once with the call's
// `StartMemoize` and `FinishMemoize` taken away right after DropManualMemoization makes them. Without its markers
// a call is what the unwrapped source lowers to: DropManualMemoization has already rewritten `useMemo(fn, deps)`
// to `fn()`, which the inliner opens in place, and `useCallback(fn, deps)` to `fn`, and dead-code elimination
// removes the `useMemo` load and the dependency array nothing reads any more. Then the two trees are compared:
//
//   - Identical: the same surviving scopes, each with the same dependencies and declarations, holding the same
//     instructions, and the same instructions around them, the call's own markers aside.
//   - SameChecks: every surviving scope checks the same dependencies, but some instruction differs. Upstream's
//     cases are what the markers kept alive and nothing else reads: a dependency array's optional chain left as
//     a statement, a constant the array named, a `useMemo` result nothing uses.
//   - Different: a scope appears, disappears, or checks other dependencies. So does a function the rewrite makes
//     bail, because the unwrap leaves another memo's preservation check failing, or one infer mode stops
//     compiling, because the call was its only hook and the factory held no JSX.
//   - Undecided, with why: a function hir.Compilation doesn't call Compiled, a call with no plain unwrap (a
//     factory that isn't an inline function, or takes parameters, or is async), a call in a function nested in
//     the compiled one, one the port's DropManualMemoization made no markers for, a memo value neither the
//     checker nor the graph can type, or one of the paths below.
//
// # Where the port can't follow upstream's unwrap
//
// The comparison is of the port's scopes, not upstream's, and four paths are measured where the port's scopes
// would call an unwrap unchanged that upstream changes. Each is answered Undecided, with its path and what
// retires it in the reason, never guessed:
//
//   - The memo's value meets an array-callback method (`map`, `flatMap`, `filter`, `every`, `some`, `find`,
//     `findIndex`, `forEach`), as the receiver or captured by a callback handed to one. Upstream conditionally
//     mutates both and Applies the callback, so the unfrozen value's range can grow past the call; the port's
//     signatures for these methods are older and read-only. Retires with #qgzpt6a's array-callback signatures.
//   - The useMemo factory is the only closure over a context binding, a reassigned `let` it reads. Unwrapped,
//     upstream lowers the binding as a plain local, and the range its context writes gave a scope goes. The port
//     unwraps by taking markers off the same lowering, so the closure and its context survive. Retires when the
//     unwrap can re-lower the function without the factory's closure.
//   - The memo's value is captured by a closure and also handed to a call with no signature. Upstream counts a
//     closure's capture only when its body captures the value, so freezing the closure may leave the value
//     mutable for that call; the port freezes every value a closure reads. Retires with #qgzpt6a's
//     function-expression effects.
//   - The memo's value is handed to a hook whose argument also reads the hook's own result, as
//     `const form = useForm({ fields, onSubmit() { send(form.values) } })` does. That result is a context binding,
//     and a later call that may mutate it, `properties.children?.(form)`, grows the unfrozen value's range with it,
//     so upstream stops memoizing the value; the port's ranges stop at the hook. Measured on www's Structure, where
//     two forms memoize their linked fields this way, and in 1.0.0 the same whatever the value is: a `.map`
//     result, a call, an array, an object. Retires with #qgzpt6a's function-expression effects.
//
// Measured on www's own files and Structure in ahra against upstream 1.0.0's unwrap of every compiled memo:
// without the paths, some sites read Identical where upstream's memoization changes; with them, none do, and about
// one in fifteen of the sites where the port and upstream both say Identical read Undecided instead. The score test
// beside the corpus (unwrap_memoization_test.go in conformance/score) pins the corpus's agreement.
//
// Only Identical is a safe unwrap for a fixer to make. SameChecks keeps every cache check, and what it changes is
// code the memo alone kept alive, but the port can't yet tell it from Identical reliably, so a fixer reports it
// unfixed.
package high_level_intermediate_representation

import (
	"fmt"
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	utilsreact "github.com/system-inc/cohere/internal/typescript_language/ecmascript/react"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/modules/static_single_assignment"
)

// UnwrapState is the verdict on unwrapping one memo call.
type UnwrapState string

const (
	// UnwrapIdentical is a call whose unwrapped function compiles to the same scopes holding the same code.
	UnwrapIdentical UnwrapState = "Identical"

	// UnwrapSameChecks is a call whose unwrapped function makes the same cache checks with different code.
	UnwrapSameChecks UnwrapState = "SameChecks"

	// UnwrapDifferent is a call whose unwrap changes what the compiler memoizes.
	UnwrapDifferent UnwrapState = "Different"

	// UnwrapUndecided is a call the port can't judge, with why.
	UnwrapUndecided UnwrapState = "Undecided"
)

// UnwrapVerdict is what unwrapping one memo call does to the compiled function.
type UnwrapVerdict struct {
	State UnwrapState
	// Reason is why, for every state but Identical.
	Reason string
}

// UnwrapPreservesMemoization is whether unwrapping call, a `useMemo` or `useCallback` (bare, or read off `React`),
// leaves the compiler's memoization of the function holding it as it was.
//
// compilation is hir.Compilation's verdict on call, whose Root is the function compared; any state but Compiled
// is Undecided. It reads only the file and its checker, as ForFunction does, so a caller declares nothing more
// for it than for hir.Compilation.
func UnwrapPreservesMemoization(ruleContext rule.Context, compilation CompilationVerdict,
	call *ast.Node) UnwrapVerdict {
	if compilation.State != CompilationCompiled || compilation.Root == nil {
		return undecidedUnwrap("hir.Compilation reads the function holding it as " + string(compilation.State) +
			", and only a compiled function's memoization can be compared")
	}
	shape := unwrapShapeOf(call)
	if shape.gap != "" {
		return undecidedUnwrap(shape.gap)
	}
	if enclosing := enclosingFunctionOf(call); enclosing != compilation.Root {
		return undecidedUnwrap("the call sits in a function nested in the compiled one, which no rewrite of " +
			"the compiled function's own memo models")
	}
	lowered := ForFunction(ruleContext, compilation.Root)
	if lowered == nil {
		return undecidedUnwrap("the port's lowering returned nothing for the function")
	}

	before := CloneFunction(lowered)
	beforePipeline := runReactiveScopePipeline(before, ruleContext.TypeChecker, nil)
	memoId, marked := manualMemoIdOf(before, call)
	if !marked {
		return undecidedUnwrap("the port's DropManualMemoization made no markers for the call, so there is " +
			"no manual memo to take away")
	}
	after := CloneFunction(lowered)
	afterPipeline := runReactiveScopePipeline(after, ruleContext.TypeChecker, func(function *Function) {
		removeManualMemoMarkers(function, memoId)
	})
	if beforePipeline.tree == nil || afterPipeline.tree == nil {
		return undecidedUnwrap("the port built no reactive tree for the function")
	}

	beforeMemoization := memoizationOf(before, beforePipeline, memoId)
	if compilation.ChosenByInferMode &&
		!utilsreact.CallsHooksOrCreatesJsxWithout(compilation.Root, call, shape.inlined) {
		if len(beforeMemoization.checks) == 0 {
			return UnwrapVerdict{State: UnwrapSameChecks, Reason: "unwrapped, the function calls no hook and " +
				"writes no JSX, so infer mode stops compiling it, and compiled it memoized nothing"}
		}
		return UnwrapVerdict{State: UnwrapDifferent, Reason: fmt.Sprintf("unwrapped, the function calls no "+
			"hook and writes no JSX, so infer mode stops compiling it, and %d memoized scopes are lost",
			len(beforeMemoization.checks))}
	}
	if gap := unmodelledUnwrapPath(lowered, before, memoId, shape); gap != "" {
		return undecidedUnwrap(gap)
	}
	if gap := handedToSelfReadingHook(ruleContext, compilation.Root, call); gap != "" {
		return undecidedUnwrap(gap)
	}
	if findings := ValidatePreservedManualMemoizationWithPruned(afterPipeline.tree, after, afterPipeline.scopes,
		afterPipeline.dependencies, afterPipeline.prunedByChain); len(findings) > 0 {
		return UnwrapVerdict{State: UnwrapDifferent, Reason: "unwrapped, another memo in the function fails " +
			"the compiler's preservation check, so it bails on the whole function"}
	}
	verdict := compareMemoization(ruleContext, before, beforePipeline, beforeMemoization, after, afterPipeline, memoId)
	if verdict.State == UnwrapIdentical && dependencyHoldsOptionalChain(call) {
		return UnwrapVerdict{State: UnwrapSameChecks, Reason: "a dependency is an optional chain, which upstream " +
			"keeps as a statement of its own while the memo holds it, and the unwrap takes away"}
	}
	return verdict
}

// compareMemoization is the verdict on two runs of the pipeline over copies of one lowering, before with memo
// memoId's markers and after without them, once every gap and bail has been ruled out: Different when the scopes
// check other dependencies, Identical when the trees match, and SameChecks otherwise.
func compareMemoization(ruleContext rule.Context, before *Function, beforePipeline reactiveScopePipeline,
	beforeMemoization memoization, after *Function, afterPipeline reactiveScopePipeline, memoId int) UnwrapVerdict {
	afterMemoization := memoizationOf(after, afterPipeline, memoId)
	if !slices.Equal(beforeMemoization.checks, afterMemoization.checks) {
		return UnwrapVerdict{State: UnwrapDifferent, Reason: fmt.Sprintf("unwrapped, the scopes check %s "+
			"where they checked %s", checksText(afterMemoization.checks), checksText(beforeMemoization.checks))}
	}
	// The memo's markers are what keep its value's scope apart from the scope reading it next, and whether the
	// compiler merges the two once they're gone turns on whether the value is an array, an object, a function
	// or JSX. A value neither the checker nor the graph can type is one the port can't call unchanged.
	if value, found := manualMemoValueOf(before, memoId); found &&
		InvalidationIsUnknown(before, value.Identifier, ruleContext.TypeChecker) {
		return undecidedUnwrap("the port can't type the memo's value, and whether the compiler merges its " +
			"scope into the next one once the memo is gone turns on that type")
	}
	if beforeMemoization.tree == afterMemoization.tree {
		return UnwrapVerdict{State: UnwrapIdentical}
	}
	return UnwrapVerdict{State: UnwrapSameChecks, Reason: "unwrapped, every scope checks the same " +
		"dependencies, and code the memo kept alive changes"}
}

// undecidedUnwrap is an Undecided verdict for one reason.
func undecidedUnwrap(reason string) UnwrapVerdict {
	return UnwrapVerdict{State: UnwrapUndecided, Reason: reason}
}

// unwrapShape is what a memo call unwraps to, or why it has no plain unwrap.
type unwrapShape struct {
	// inlined is what is written where the call was, for infer mode's evidence: a useMemo factory's body, or
	// nil for a useCallback, whose callback stays a function.
	inlined *ast.Node
	// factory is a useMemo's inline factory, nil for a useCallback.
	factory *ast.Node
	gap     string
}

// unwrapShapeOf reads call as a memo call with a plain unwrap: `useCallback(fn, ...)` becomes `fn`, and
// `useMemo(() => value, ...)` or a factory with a body becomes the value. A factory that isn't written inline,
// takes parameters, or is async or a generator has no unwrap that is only the value.
func unwrapShapeOf(call *ast.Node) unwrapShape {
	if call == nil || call.Kind != ast.KindCallExpression {
		return unwrapShape{gap: "not a call"}
	}
	expression := call.AsCallExpression()
	kind := manualMemoKindOfCallee(expression.Expression)
	if kind == ManualMemoKindNone {
		return unwrapShape{gap: "not a `useMemo` or `useCallback` call"}
	}
	if expression.Arguments == nil || len(expression.Arguments.Nodes) == 0 {
		return unwrapShape{gap: "the call has no arguments, so there is nothing to unwrap"}
	}
	first := expression.Arguments.Nodes[0]
	if first.Kind == ast.KindSpreadElement {
		return unwrapShape{gap: "its first argument is a spread, so there is no one value to unwrap"}
	}
	if kind == ManualMemoKindUseCallback {
		return unwrapShape{}
	}
	factory := ast.SkipParentheses(first)
	if factory.Kind != ast.KindArrowFunction && factory.Kind != ast.KindFunctionExpression {
		return unwrapShape{gap: "its factory isn't written inline, so unwrapping it means calling it, which is " +
			"no plain unwrap"}
	}
	if parameters := factory.Parameters(); len(parameters) > 0 {
		return unwrapShape{gap: "its factory takes parameters, so the value can't be written in its place"}
	}
	generator := factory.Kind == ast.KindFunctionExpression && factory.AsFunctionExpression().AsteriskToken != nil
	if ast.HasSyntacticModifier(factory, ast.ModifierFlagsAsync) || generator {
		return unwrapShape{gap: "its factory is async or a generator, so it returns no plain value"}
	}
	return unwrapShape{inlined: utilsreact.FunctionBody(factory), factory: factory}
}

// manualMemoKindOfCallee is which memo hook a callee names, as DropManualMemoization recognises it: the bare name
// or the name read off `React`.
func manualMemoKindOfCallee(callee *ast.Node) ManualMemoKind {
	written := ast.SkipParentheses(callee)
	name := ""
	switch written.Kind {
	case ast.KindIdentifier:
		name = written.Text()
	case ast.KindPropertyAccessExpression:
		access := written.AsPropertyAccessExpression()
		if access.Expression.Kind != ast.KindIdentifier || access.Expression.Text() != "React" {
			return ManualMemoKindNone
		}
		name = access.Name().Text()
	}
	switch name {
	case "useMemo":
		return ManualMemoKindUseMemo
	case "useCallback":
		return ManualMemoKindUseCallback
	}
	return ManualMemoKindNone
}

// enclosingFunctionOf is the nearest function-like node holding node.
func enclosingFunctionOf(node *ast.Node) *ast.Node {
	for current := node.Parent; current != nil; current = current.Parent {
		if ast.IsFunctionLike(current) {
			return current
		}
	}
	return nil
}

// manualMemoIdOf is the id DropManualMemoization gave call's markers in function's own body, read off the
// `StartMemoize` it anchored at the call.
func manualMemoIdOf(function *Function, call *ast.Node) (int, bool) {
	for _, block := range function.Blocks {
		for _, instructionId := range block.Instructions {
			instruction := function.Instructions[instructionId]
			if start, isStart := instruction.Value.(*StartMemoize); isStart && instruction.Node == call {
				return start.ManualMemoId, true
			}
		}
	}
	return 0, false
}

// manualMemoValueOf is the value memo memoId's `FinishMemoize` holds: the `useMemo` call's result, or the
// `useCallback`'s callback.
func manualMemoValueOf(function *Function, memoId int) (Place, bool) {
	for _, block := range function.Blocks {
		for _, instructionId := range block.Instructions {
			if finish, isFinish := function.Instructions[instructionId].Value.(*FinishMemoize); isFinish &&
				finish.ManualMemoId == memoId {
				return finish.Value, true
			}
		}
	}
	return Place{}, false
}

// removeManualMemoMarkers takes memo memoId's `StartMemoize` and `FinishMemoize` out of their blocks, so every
// later pass reads the call as unwrapped. The instructions stay in the table, unreachable, as dead-code
// elimination leaves the ones it drops, so no id moves.
//
// Mutates: function memoId's markers leave their blocks, and evaluation order is renumbered over what remains
func removeManualMemoMarkers(function *Function, memoId int) {
	for _, block := range function.Blocks {
		block.Instructions = slices.DeleteFunc(block.Instructions, func(instructionId InstructionId) bool {
			switch marker := function.Instructions[instructionId].Value.(type) {
			case *StartMemoize:
				return marker.ManualMemoId == memoId
			case *FinishMemoize:
				return marker.ManualMemoId == memoId
			default:
				// Every other instruction is the function's own, kept.
				return false
			}
		})
	}
	MarkEvaluationOrder(function)
}

// memoization is one reactive tree as the unwrap comparison reads it.
type memoization struct {
	// tree is every statement in order: each scope with its dependencies and declarations, each instruction
	// and terminal with the places it reads and writes, with memo memoId's markers left out.
	tree string
	// checks is each surviving scope's cache check, its dependencies or the sentinel when it has none, sorted.
	checks []string
}

// memoizationOf renders pipeline's tree for the comparison. Identifiers keep their ids, which both copies share
// because they come from one lowering and the passes number what they make the same way, and evaluation
// order is left out, since taking two markers away renumbers everything after them.
func memoizationOf(function *Function, pipeline reactiveScopePipeline, memoId int) memoization {
	var tree strings.Builder
	var checks []string
	place := func(place Place) string {
		return function.PlaceString(place)
	}
	VisitReactiveFunction(pipeline.tree, ReactiveVisitor{
		Place: func(_ static_single_assignment.EvaluationOrder, visited Place, role PlaceRole) {
			fmt.Fprintf(&tree, " %d:%s", role, place(visited))
		},
		Instruction: func(instruction *ReactiveInstruction, traverse func()) {
			if plain, isPlain := instruction.Value.(*ReactiveInstructionValue); isPlain {
				switch marker := plain.Value.(type) {
				case *StartMemoize:
					if marker.ManualMemoId == memoId {
						return
					}
				case *FinishMemoize:
					if marker.ManualMemoId == memoId {
						return
					}
				default:
					// Every other instruction is rendered, the other memos' markers included.
				}
			}
			tree.WriteString("\ninstruction")
			traverse()
		},
		Value: func(_ static_single_assignment.EvaluationOrder, value ReactiveValue, traverse func()) {
			if plain, isPlain := value.(*ReactiveInstructionValue); isPlain && plain.Value != nil {
				fmt.Fprintf(&tree, " [%s]", printValue(function, plain.Value))
			} else {
				fmt.Fprintf(&tree, " %T(", value)
			}
			traverse()
			tree.WriteString(")")
		},
		Terminal: func(statement *ReactiveTerminalStatement, traverse func()) {
			fmt.Fprintf(&tree, "\n%T {", statement.Terminal)
			traverse()
			tree.WriteString("\n}")
		},
		Scope: func(scope *ReactiveScopeBlock, traverse func()) {
			if scope.Pruned {
				tree.WriteString("\npruned scope {")
				traverse()
				tree.WriteString("\n}")
				return
			}
			check := dependenciesText(function, pipeline.dependencies.DependenciesOf(scope.Scope))
			checks = append(checks, check)
			fmt.Fprintf(&tree, "\nscope checking %s declaring", check)
			for _, declaration := range pipeline.dependencies.DeclarationsOf(scope.Scope) {
				fmt.Fprintf(&tree, " $%d", declaration)
			}
			for _, reassignment := range pipeline.dependencies.ReassignmentsOf(scope.Scope) {
				fmt.Fprintf(&tree, " reassigning $%d", reassignment)
			}
			tree.WriteString(" {")
			traverse()
			tree.WriteString("\n}")
		},
	})
	slices.Sort(checks)
	return memoization{tree: tree.String(), checks: checks}
}

// dependenciesText is one scope's cache check: its dependencies as paths off their identifiers, in a fixed
// order, or the sentinel a scope with none checks.
func dependenciesText(function *Function, dependencies []ReactiveScopeDependency) string {
	if len(dependencies) == 0 {
		return "the sentinel"
	}
	texts := make([]string, 0, len(dependencies))
	for _, dependency := range dependencies {
		var text strings.Builder
		text.WriteString(function.PlaceString(Place{Identifier: dependency.Identifier}))
		for _, entry := range dependency.Path {
			if entry.Optional {
				text.WriteString("?")
			}
			text.WriteString("." + entry.Property)
		}
		texts = append(texts, text.String())
	}
	slices.Sort(texts)
	return "[" + strings.Join(texts, ", ") + "]"
}

// checksText is a list of cache checks for a reason.
func checksText(checks []string) string {
	if len(checks) == 0 {
		return "nothing"
	}
	return strings.Join(checks, " and ")
}

// arrayCallbackMethods are the methods 1.0.0 signs with a conditionally mutating receiver and callback, and
// whose callback it Applies: see unmodelledUnwrapPath.
var arrayCallbackMethods = map[string]bool{
	"map":       true,
	"flatMap":   true,
	"filter":    true,
	"every":     true,
	"some":      true,
	"find":      true,
	"findIndex": true,
	"forEach":   true,
}

// unmodelledUnwrapPath is why the port can't follow upstream's unwrap of memo memoId, or empty when nothing in the
// package comment's paths applies. lowered is the function as the shared lowering left it, and function the copy
// the pipeline ran over as written.
func unmodelledUnwrapPath(lowered *Function, function *Function, memoId int, shape unwrapShape) string {
	if shape.factory != nil {
		if binding := soleClosureOverContext(lowered, shape.factory); binding != "" {
			return "the factory is the only closure over the context binding `" + binding + "`, so unwrapped, " +
				"upstream lowers it as a plain local and the scope its writes made goes, which the port's unwrap, " +
				"keeping the closure, can't see; this retires when the unwrap re-lowers without the factory's closure"
		}
	}
	value, found := manualMemoValueOf(function, memoId)
	if !found {
		return ""
	}
	flows := identityFlowsOf(function, value.Identifier)
	if method, how := arrayCallbackMeeting(function, flows); method != "" {
		return "the memo's value is " + how + " `." + method + "`, which upstream signs as conditionally " +
			"mutating and Applies its callback, so the unfrozen value's range may grow past the call; the port " +
			"doesn't model that Apply, and this retires with #qgzpt6a's array-callback signatures"
	}
	if capturedByClosure(function, flows) && handedToUnsignedCall(function, flows) {
		return "the memo's value is captured by a closure and handed to a call with no signature, and upstream " +
			"counts the capture only when the closure's body captures it, so freezing the closure may leave the " +
			"value mutable for that call; the port can't tell, and this retires with #qgzpt6a's " +
			"function-expression effects"
	}
	return ""
}

// dependencyHoldsOptionalChain reports whether call's dependency array holds an optional chain, `[theme?.Table]`.
// Upstream lowers each dependency for the memo's markers, and an optional chain is a branch dead-code elimination
// keeps, so the compiled function evaluates it once more as a statement of its own, `theme?.Table;`, where the
// source the unwrap leaves has none: the same cache checks, other code, which is SameChecks. The port's unwrap takes
// the markers off one lowering and keeps the branch on both sides, so its two trees match. Measured in 1.0.0 on a
// chain read once and on one read again inside the factory.
func dependencyHoldsOptionalChain(call *ast.Node) bool {
	arguments := call.AsCallExpression().Arguments
	if arguments == nil || len(arguments.Nodes) < 2 {
		return false
	}
	held := false
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if node.Flags&ast.NodeFlagsOptionalChain != 0 {
			held = true
		}
		return held || node.ForEachChild(visit)
	}
	visit(arguments.Nodes[1])
	return held
}

// handedToSelfReadingHook is why the port can't follow the unwrap of call when its value is handed to a hook whose
// argument also reads the hook's own result (the fourth path in the package comment), or empty. The value is
// handed on where the call itself, or a read of the `const` it initializes, sits anywhere in a hook call's
// arguments, callbacks included, and the hook's result is the binding, or a name in the binding pattern, its call
// initializes.
func handedToSelfReadingHook(ruleContext rule.Context, root *ast.Node, call *ast.Node) string {
	if ruleContext.TypeChecker == nil {
		return "the file has no type checker to tell which binding each read names"
	}
	typeChecker := ruleContext.TypeChecker
	sites := []*ast.Node{call}
	parent := utilsreact.SkipParenthesesUpward(call)
	var memoSymbol *ast.Symbol
	if parent != nil && parent.Kind == ast.KindVariableDeclaration && parent.Name() != nil &&
		parent.Name().Kind == ast.KindIdentifier {
		memoSymbol = typeChecker.GetSymbolAtLocation(parent.Name())
	}
	var collect func(node *ast.Node) bool
	collect = func(node *ast.Node) bool {
		if memoSymbol != nil && node.Kind == ast.KindIdentifier && node != parent.Name() &&
			typeChecker.GetSymbolAtLocation(node) == memoSymbol {
			sites = append(sites, node)
		}
		return node.ForEachChild(collect)
	}
	root.ForEachChild(collect)

	for _, site := range sites {
		for current := site; current != nil && current != root; current = current.Parent {
			hookCall := current.Parent
			if hookCall == nil || hookCall.Kind != ast.KindCallExpression ||
				hookCall.AsCallExpression().Expression == current {
				continue
			}
			hook := hookNameOfCallee(hookCall.AsCallExpression().Expression)
			if hook == "" || !hookArgumentsReadResult(typeChecker, hookCall) {
				continue
			}
			return "the memo's value is handed to `" + hook + "`, whose argument also reads the hook's own result, " +
				"so upstream lets a later call that may mutate that result grow the unfrozen value's range with it; " +
				"the port's ranges stop at the hook, and this retires with #qgzpt6a's function-expression effects"
		}
	}
	return ""
}

// hookArgumentsReadResult reports whether hookCall's arguments read a name the binding its call initializes
// declares: `const form = useForm({ onSubmit() { form.reset() } })`.
func hookArgumentsReadResult(typeChecker *checker.Checker, hookCall *ast.Node) bool {
	declaration := utilsreact.SkipParenthesesUpward(hookCall)
	if declaration == nil || declaration.Kind != ast.KindVariableDeclaration || declaration.Name() == nil {
		return false
	}
	results := map[*ast.Symbol]bool{}
	var declare func(node *ast.Node) bool
	declare = func(node *ast.Node) bool {
		if node.Kind == ast.KindIdentifier {
			if symbol := typeChecker.GetSymbolAtLocation(node); symbol != nil {
				results[symbol] = true
			}
		}
		return node.ForEachChild(declare)
	}
	if name := declaration.Name(); name.Kind == ast.KindIdentifier {
		declare(name)
	} else {
		name.ForEachChild(declare)
	}
	read := false
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if node.Kind == ast.KindIdentifier && results[typeChecker.GetSymbolAtLocation(node)] {
			read = true
		}
		return read || node.ForEachChild(visit)
	}
	for _, argument := range hookCall.AsCallExpression().Arguments.Nodes {
		if visit(argument) {
			return true
		}
	}
	return false
}

// soleClosureOverContext is the name of a context binding the factory closes over and no other closure in the
// function does, or empty.
func soleClosureOverContext(lowered *Function, factory *ast.Node) string {
	var factoryCaptures []Place
	capturedElsewhere := map[static_single_assignment.DeclarationId]bool{}
	for _, instruction := range lowered.Instructions {
		if instruction == nil {
			continue
		}
		expression, isFunction := instruction.Value.(*FunctionExpression)
		if !isFunction {
			continue
		}
		if instruction.Node == factory {
			factoryCaptures = expression.Captures
			continue
		}
		for _, capture := range expression.Captures {
			capturedElsewhere[declarationOf(lowered, capture.Identifier)] = true
		}
	}
	for _, capture := range factoryCaptures {
		declaration := declarationOf(lowered, capture.Identifier)
		if lowered.ContextDeclarations[declaration] && !capturedElsewhere[declaration] {
			return lowered.Identifiers[capture.Identifier].Name
		}
	}
	return ""
}

// identityFlowsOf is every binding that holds value itself: value, and what loads, stores, phis and type casts
// carry it into, by declaration.
func identityFlowsOf(function *Function,
	value static_single_assignment.IdentifierId) map[static_single_assignment.DeclarationId]bool {
	flows := map[static_single_assignment.DeclarationId]bool{declarationOf(function, value): true}
	holds := func(place Place) bool {
		return flows[declarationOf(function, place.Identifier)]
	}
	carry := func(place Place) bool {
		declaration := declarationOf(function, place.Identifier)
		if flows[declaration] {
			return false
		}
		flows[declaration] = true
		return true
	}
	for changed := true; changed; {
		changed = false
		for _, block := range function.Blocks {
			for _, phi := range block.Phis {
				for _, predecessor := range PhiOperandsInOrder(phi) {
					if holds(phi.Operands.At(predecessor)) && carry(phi.Place) {
						changed = true
					}
				}
			}
			for _, instructionId := range block.Instructions {
				instruction := function.Instructions[instructionId]
				switch carried := instruction.Value.(type) {
				case *LoadLocal:
					if holds(carried.Place) && carry(instruction.LValue) {
						changed = true
					}
				case *LoadContext:
					if holds(carried.Place) && carry(instruction.LValue) {
						changed = true
					}
				case *TypeCastExpression:
					if holds(carried.Value) && carry(instruction.LValue) {
						changed = true
					}
				case *StoreLocal:
					if holds(carried.Value) {
						// Both, without short-circuiting: the binding and the store's own temporary.
						stored := carry(carried.LValue)
						if carry(instruction.LValue) || stored {
							changed = true
						}
					}
				case *StoreContext:
					if holds(carried.Value) && carry(carried.LValue) {
						changed = true
					}
				default:
					// Every other instruction makes a new value, which holds the memo's value at most as a part.
				}
			}
		}
	}
	return flows
}

// arrayCallbackMeeting is the first array-callback method a value in flows meets, and how: as its receiver, or
// captured by a callback handed to it, the callback written inline or read through a binding.
func arrayCallbackMeeting(function *Function, flows map[static_single_assignment.DeclarationId]bool) (string, string) {
	producers := map[static_single_assignment.IdentifierId]InstructionValue{}
	for _, instruction := range function.Instructions {
		if instruction != nil {
			producers[instruction.LValue.Identifier] = instruction.Value
		}
	}
	for _, block := range function.Blocks {
		for _, instructionId := range block.Instructions {
			call, isCall := function.Instructions[instructionId].Value.(*MethodCall)
			if !isCall {
				continue
			}
			name, isName := producers[call.Property.Identifier].(*Primitive)
			if !isName {
				continue
			}
			method, isString := name.Value.(PrimitiveString)
			if !isString || !arrayCallbackMethods[string(method)] {
				continue
			}
			if flows[declarationOf(function, call.Receiver.Identifier)] {
				return string(method), "the receiver of"
			}
			for _, argument := range call.Arguments {
				if callbackCaptures(function, producers, argument.Place, flows) {
					return string(method), "captured by the callback handed to"
				}
			}
		}
	}
	return "", ""
}

// callbackCaptures reports whether the function argument names, written inline or read through loads and a
// binding's store, closes over a value in flows.
func callbackCaptures(function *Function, producers map[static_single_assignment.IdentifierId]InstructionValue,
	argument Place, flows map[static_single_assignment.DeclarationId]bool) bool {
	current := argument.Identifier
	seen := map[static_single_assignment.IdentifierId]bool{}
	for !seen[current] {
		seen[current] = true
		switch produced := producers[current].(type) {
		case *FunctionExpression:
			for _, capture := range produced.Captures {
				if flows[declarationOf(function, capture.Identifier)] {
					return true
				}
			}
			return false
		case *LoadLocal:
			current = produced.Place.Identifier
		case *LoadContext:
			current = produced.Place.Identifier
		default:
			stored, found := storedInto(function, current)
			if !found {
				return false
			}
			current = stored
		}
	}
	return false
}

// storedInto is the value a StoreLocal wrote into the binding identifier belongs to.
func storedInto(function *Function,
	identifier static_single_assignment.IdentifierId) (static_single_assignment.IdentifierId, bool) {
	declaration := declarationOf(function, identifier)
	for _, instruction := range function.Instructions {
		if instruction == nil {
			continue
		}
		if store, isStore := instruction.Value.(*StoreLocal); isStore &&
			declarationOf(function, store.LValue.Identifier) == declaration {
			return store.Value.Identifier, true
		}
	}
	return 0, false
}

// capturedByClosure reports whether a closure in the function closes over a value in flows.
func capturedByClosure(function *Function, flows map[static_single_assignment.DeclarationId]bool) bool {
	for _, instruction := range function.Instructions {
		if instruction == nil {
			continue
		}
		if expression, isFunction := instruction.Value.(*FunctionExpression); isFunction {
			for _, capture := range expression.Captures {
				if flows[declarationOf(function, capture.Identifier)] {
					return true
				}
			}
		}
	}
	return false
}

// handedToUnsignedCall reports whether a value in flows is an argument to a call the signature table doesn't
// know, which upstream conditionally mutates.
func handedToUnsignedCall(function *Function, flows map[static_single_assignment.DeclarationId]bool) bool {
	producers := &calleeProducers{function: function}
	for _, instruction := range function.Instructions {
		if instruction == nil {
			continue
		}
		var callee Place
		var arguments []Argument
		switch call := instruction.Value.(type) {
		case *CallExpression:
			callee, arguments = call.Callee, call.Arguments
		case *MethodCall:
			callee, arguments = call.Property, call.Arguments
		default:
			continue
		}
		handed := false
		for _, argument := range arguments {
			if flows[declarationOf(function, argument.Place.Identifier)] {
				handed = true
			}
		}
		if !handed {
			continue
		}
		name := calleeName(function, instruction, callee)
		if _, known := lookupSignature(function, producers, instruction, name); !known {
			return true
		}
	}
	return false
}
