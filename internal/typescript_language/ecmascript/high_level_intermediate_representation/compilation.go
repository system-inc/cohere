// Whether React Compiler compiles a function whole, gives up on it, or the port can't tell (#7c2y6ad).
//
// A rule judging compiled code, such as one calling a useMemo redundant because the compiler memoizes the value
// anyway, is right only inside a function the compiler compiles. The compiler compiles a component or hook whole
// or not at all, so the verdict is per compilation root, composed from what the port already knows, in the order
// upstream's pipeline (`runWithEnvironment` in babel-plugin-react-compiler 1.0.0) reaches it:
//
//  1. The project's configuration, read by next_configuration.ReactCompilerFor for the file. Off is no verdict. A
//     configuration it can't settle is undecided. `infer` is the only compilation mode modelled, and `none` the
//     only panic threshold, so any other is undecided until someone needs it.
//  2. The infer-mode gate the react rules share (react.CompilationRootOf): the function asked about, or the
//     component or hook it is nested in. A function no root holds is no verdict, except a callback handed to
//     `memo` or `forwardRef`, which upstream compiles and the gate doesn't reach, so it is undecided.
//  3. The opt-out directives, suppressions and `Todo` constructs CompilerBailoutsFor finds.
//  4. The failures of upstream's default-on validators, as the port's react-hooks rules find them, through
//     CompilationValidators.
//  5. Undecided wherever the port can't tell: a shape where upstream raises an `Invariant`, a hook called inside a
//     function the root defines (hooksInNestedFunctions) or read as a value (hooksReadAsValues), a function read
//     before its declaration (hoistedFunctionReads), a construct the port's lowering doesn't model, or a validator
//     the port has no per-function answer for.
//
// # Which reason wins
//
// Upstream throws at the end of each stage that found something, so it reports the earliest stage's reasons
// alone (CompilerStage). The verdict does the same: an opt-out directive first, since upstream compiles such a
// function and then declines the result, then every reason of the earliest stage among the suppressions, the
// BuildHIR `Todo`s, the validators in pipeline order, and the later passes' `Todo`s. So a function holding a
// value block inside a `try` body and a dynamic hook bails for Hooks, as upstream says, and not for the
// `BuildReactiveFunction` `Todo` the walk finds, which upstream never reaches there.
//
// A definite reason outranks an undecided one. Upstream bails on an `Invariant` shape too, and for some of them
// before a validator runs, so where both meet upstream may name the `Invariant` where this names the validator;
// the verdict is Bailed either way.
//
// # What a caller declares
//
// The verdict's first input is the project's configuration, which ReactCompilerFor reads from next.config and
// the files it spreads, so a rule calling this reads them too. It takes the rule's Program as its own argument,
// so the call names ctx.Program and the guard counting what each rule reads of its Program
// (TestRulesDeclareExactlyWhatTheyReadOfTheProgram, which follows this function into ReactCompilerFor) makes the
// rule declare `ReadsCompilerOptions | ReadsModuleResolution | ReadsOtherFiles`. With ReactCompilerFingerprint
// in its program fingerprint the findings cache replays its verdicts until next.config or a file it spreads
// changes; without one it is walked on every file, which is the sound default.
//
// The validators read the program under their own rules' declarations, not the caller's
// (rule.ViewProgramUnder): only react-hooks/unsupported-syntax reads it, the compiler options and the default
// library, which every findings key already holds, so the caller inherits nothing it must declare. Their
// TypeReach is Shapes, so a caller's findings key, on contents or on shapes, is never looser than theirs. Everything
// else reads only the file, its comments and its checker, as ForFunction and CompilerBailoutsFor do, so the
// verdict is cached per root in the file cache.
package high_level_intermediate_representation

import (
	"strconv"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	utilsreact "github.com/system-inc/cohere/internal/typescript_language/ecmascript/react"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/next_configuration"
)

// CompilationState is the verdict on one function.
type CompilationState string

const (
	// CompilationNotConsidered is no verdict: the compiler never sees the function, because it is off for the
	// file or because infer mode picks no root holding the function. A rule stays silent there, with no note.
	CompilationNotConsidered CompilationState = "NotConsidered"

	// CompilationCompiled is a root the compiler compiles whole, as far as everything the port reads can tell.
	CompilationCompiled CompilationState = "Compiled"

	// CompilationBailed is a root the compiler gives up on, with upstream's reasons.
	CompilationBailed CompilationState = "Bailed"

	// CompilationUndecided is a root the port can't decide, with why. A rule reads it as a gap, named per site
	// (rule.Context.CompilationUndecided), and never as compiled or bailed.
	CompilationUndecided CompilationState = "Undecided"
)

// CompilationVerdict is what the compiler does with one function.
type CompilationVerdict struct {
	State CompilationState

	// Root is the function the compiler compiles that holds the one asked about: itself, or the component or
	// hook it is nested in. Nil when the state is NotConsidered.
	Root *ast.Node

	// ChosenByInferMode is whether infer mode's gate chose Root, as Compilation's verdicts are, and not a caller
	// that already knew the root, as CompilationOfRoot's are. A rewrite that takes away the root's only hook
	// call or JSX takes it out of infer mode's compilation, so only then can it change whether Root compiles.
	ChosenByInferMode bool

	// Reasons are why, for every state but Compiled. For Bailed, upstream's reasons in the order it gives them;
	// for Undecided, what the port can't tell and where; for NotConsidered, the one reason the compiler never
	// sees the function. A reason about the configuration or the mode has an empty range.
	Reasons []CompilerBailout
}

// compilationCacheKeyPrefix keys the per-root verdict in the file cache.
const compilationCacheKeyPrefix = "hir.Compilation:"

// Compilation is whether React Compiler compiles node, the function it compiles node within, or gives up on it.
//
// program is the calling rule's ctx.Program, whose reads the rule declares (see the package comment above). node
// is any function in the rule's file, or any node inside one: a memo call's callback asks for the component
// holding it.
func Compilation(ruleContext rule.Context, program rule.Program, node *ast.Node) CompilationVerdict {
	reactCompiler := next_configuration.ReactCompilerFor(program, ruleContext.SourceFile)
	switch reactCompiler.State {
	case next_configuration.ReactCompilerOff:
		return notConsidered("the React Compiler is off for this file: " + reactCompiler.Reason)
	case next_configuration.ReactCompilerUndecided:
		return undecidedCompilation(nil, "the React Compiler configuration can't be settled: "+reactCompiler.Reason,
			core.TextRange{})
	}
	if reactCompiler.CompilationMode != "infer" {
		return undecidedCompilation(nil, "compilationMode `"+reactCompiler.CompilationMode+
			"` picks the functions the compiler compiles by a rule the port doesn't model; only `infer` is",
			core.TextRange{})
	}
	if reactCompiler.PanicThreshold != "none" {
		return undecidedCompilation(nil, "panicThreshold `"+reactCompiler.PanicThreshold+
			"` makes a bailout fail the build, which the port doesn't model; only `none` is", core.TextRange{})
	}

	root := utilsreact.CompilationRootOf(node)
	if root == nil {
		if callback := utilsreact.MemoOrForwardReferenceCallbackOf(node); callback != nil {
			sourceFile := ast.GetSourceFileOfNode(callback)
			return undecidedCompilation(callback, "a callback handed to `memo` or `forwardRef`, which upstream "+
				"compiles and the port's infer-mode gate doesn't reach, so no validator of the port's judged it",
				tokenRange(sourceFile, callback))
		}
		return notConsidered("infer mode compiles no component or hook holding this function")
	}
	verdict := CompilationOfRoot(ruleContext, program, root)
	verdict.ChosenByInferMode = true
	return verdict
}

// CompilationOfRoot is the verdict on root as a function the compiler compiles, whatever chose it: the infer
// gate for Compilation, or a caller that already knows, as a harness compiling every function does. It is
// steps 3 to 5 of the package comment, cached per root. program is the calling rule's ctx.Program, which only
// the validators read, under their own declarations.
func CompilationOfRoot(ruleContext rule.Context, program rule.Program, root *ast.Node) CompilationVerdict {
	if root == nil || ruleContext.TypeChecker == nil {
		return undecidedCompilation(root, "the file has no type checker, which the port reads every function "+
			"through", core.TextRange{})
	}
	requireOwnFile(ruleContext, root)
	return rule.Cached(ruleContext.FileCache, compilationCacheKeyPrefix+cacheKeyFor(root), func() CompilationVerdict {
		return compileRoot(ruleContext, program, root)
	})
}

// compileRoot is CompilationOfRoot without the cache.
func compileRoot(ruleContext rule.Context, program rule.Program, root *ast.Node) CompilationVerdict {
	findings := compilerFindingsFor(ruleContext, root)

	var optOuts []CompilerBailout
	var staged []CompilerBailout
	for _, bailout := range findings.bailouts {
		if bailout.Category == CompilerBailoutCategoryOptOut {
			optOuts = append(optOuts, bailout)
			continue
		}
		staged = append(staged, bailout)
	}
	var unanswered []CompilerBailout
	for _, validator := range compilationValidators {
		if validator.Failures == nil {
			unanswered = append(unanswered, CompilerBailout{
				Category: CompilerBailoutCategoryUnmodelled,
				Reason: validator.Rule + ", which ports upstream's " + validator.Category.String() +
					" validator, isn't linked into this program, so the port has no answer from it",
			})
			continue
		}
		failures, gap := validator.Failures(ruleContext, program, root)
		if gap != "" {
			unanswered = append(unanswered, CompilerBailout{Category: CompilerBailoutCategoryUnmodelled, Reason: gap})
			continue
		}
		for _, failure := range failures {
			failure.Category = validator.Category
			failure.Stage = validator.Stage
			staged = append(staged, failure)
		}
	}

	if reasons := append(optOuts, earliestStage(staged)...); len(reasons) > 0 {
		return CompilationVerdict{State: CompilationBailed, Root: root, Reasons: reasons}
	}

	var gaps []CompilerBailout
	gaps = append(gaps, findings.invariants...)
	gaps = append(gaps, hooksInNestedFunctions(root)...)
	gaps = append(gaps, hooksReadAsValues(root)...)
	gaps = append(gaps, hoistedFunctionReads(ruleContext, root)...)
	gaps = append(gaps, unmodelledLowering(ruleContext, root)...)
	gaps = append(gaps, unanswered...)
	if len(gaps) > 0 {
		return CompilationVerdict{State: CompilationUndecided, Root: root, Reasons: gaps}
	}
	return CompilationVerdict{State: CompilationCompiled, Root: root}
}

// earliestStage keeps the reasons of the earliest stage among reasons, in their order, which is what upstream
// reports: each stage throws what it found before the next one runs.
func earliestStage(reasons []CompilerBailout) []CompilerBailout {
	if len(reasons) == 0 {
		return nil
	}
	earliest := reasons[0].Stage
	for _, reason := range reasons[1:] {
		earliest = min(earliest, reason.Stage)
	}
	var kept []CompilerBailout
	for _, reason := range reasons {
		if reason.Stage == earliest {
			kept = append(kept, reason)
		}
	}
	return kept
}

// hooksInNestedFunctions is each hook called inside a function root defines: a callback, or a component the root
// makes, as `useMemo(() => function Notice() { useStore(...) })` does. Upstream's hooks validation refuses every one
// ("may not be called within function expressions") and gives up on root, while the port's rules-of-hooks reads a
// component-named function as a component of its own and lets its hooks pass. So until rules-of-hooks ports that
// family, no verdict of the port's can say root compiles, and each such call is a reason it is undecided. A call
// rules-of-hooks does report has made the verdict Bailed before this is read.
func hooksInNestedFunctions(root *ast.Node) []CompilerBailout {
	sourceFile := ast.GetSourceFileOfNode(root)
	var gaps []CompilerBailout
	var visit func(node *ast.Node, withinNested bool)
	visit = func(node *ast.Node, withinNested bool) {
		nested := withinNested || (node != root && ast.IsFunctionLike(node))
		if nested && node.Kind == ast.KindCallExpression {
			if name := hookNameOfCallee(node.AsCallExpression().Expression); name != "" {
				line, _ := scanner.GetECMALineAndByteOffsetOfPosition(sourceFile,
					scanner.GetTokenPosOfNode(node, sourceFile, false))
				gaps = append(gaps, CompilerBailout{
					Category: CompilerBailoutCategoryUnmodelled,
					Reason: "`" + name + "` is called on line " + strconv.Itoa(line+1) + " inside a function this " +
						"one defines, which upstream's hooks validation refuses and the port's rules-of-hooks " +
						"doesn't judge yet, so no verdict of the port's says the function compiles",
					Range: tokenRange(sourceFile, node),
				})
			}
		}
		node.ForEachChild(func(child *ast.Node) bool {
			visit(child, nested)
			return false
		})
	}
	visit(root, false)
	return gaps
}

// hooksReadAsValues is each hook root's own body reads without calling it: handed to another function,
// `useInfiniteScroll(useRowsRequest)`, a property read off it, `useStore.getState()`, stored, or returned. Upstream
// refuses every such read ("Hooks may not be referenced as normal values, they must be called") and gives up on root,
// while the port's rules-of-hooks doesn't judge that family yet, so each is a reason the verdict is undecided. A name
// that only declares a binding, labels a property or sits in a type is no read.
//
// A read inside a function root defines is none: measured on 1.0.0, `useStore.getState()` in render bails, and the
// same read in an event handler, or in a function render calls, compiles, as does a bare hook handed on from a
// handler. So the walk stops at every function below root.
func hooksReadAsValues(root *ast.Node) []CompilerBailout {
	sourceFile := ast.GetSourceFileOfNode(root)
	var gaps []CompilerBailout
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if ast.IsFunctionLike(node) {
			return false
		}
		if node.Kind == ast.KindIdentifier && utilsreact.IsCompilerHookName(node.Text()) && hookReadAsValue(node) {
			line, _ := scanner.GetECMALineAndByteOffsetOfPosition(sourceFile,
				scanner.GetTokenPosOfNode(node, sourceFile, false))
			gaps = append(gaps, CompilerBailout{
				Category: CompilerBailoutCategoryUnmodelled,
				Reason: "`" + node.Text() + "` is read as a value on line " + strconv.Itoa(line+1) + " rather than " +
					"called, which upstream's hooks validation refuses and the port's rules-of-hooks doesn't judge " +
					"yet, so no verdict of the port's says the function compiles",
				Range: tokenRange(sourceFile, node),
			})
		}
		return node.ForEachChild(visit)
	}
	root.ForEachChild(visit)
	return gaps
}

// hoistedFunctionReads is each function declared inside root that root reads before its declaration, the first
// read of each. Upstream hoists such a function as a context binding and, where its scopes keep the hoisted
// reference, gives up on root with the `Todo` `[PruneHoistedContexts] Rewrite hoisted function references`, which
// turns on reactive scopes no syntax walk can see (CompilerBailoutsFor lists it among those it doesn't). Measured on
// 1.0.0: two functions returned from a hook, the first calling the second, bail; the same pair in the other order
// compiles, and so does the first order when only a JSX handler reads them. So every such read is a reason the
// verdict is undecided, wider than upstream's condition, never narrower.
func hoistedFunctionReads(ruleContext rule.Context, root *ast.Node) []CompilerBailout {
	sourceFile := ast.GetSourceFileOfNode(root)
	declarations := map[*ast.Symbol]*ast.Node{}
	var declare func(node *ast.Node) bool
	declare = func(node *ast.Node) bool {
		if node.Kind == ast.KindFunctionDeclaration && node.Name() != nil {
			if symbol := ruleContext.TypeChecker.GetSymbolAtLocation(node.Name()); symbol != nil {
				declarations[symbol] = node
			}
		}
		return node.ForEachChild(declare)
	}
	root.ForEachChild(declare)
	if len(declarations) == 0 {
		return nil
	}
	var gaps []CompilerBailout
	reported := map[*ast.Node]bool{}
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if node.Kind == ast.KindIdentifier {
			declaration := declarations[ruleContext.TypeChecker.GetSymbolAtLocation(node)]
			if declaration != nil && !reported[declaration] && node != declaration.Name() &&
				scanner.GetTokenPosOfNode(node, sourceFile, false) <
					scanner.GetTokenPosOfNode(declaration, sourceFile, false) {
				reported[declaration] = true
				readLine, _ := scanner.GetECMALineAndByteOffsetOfPosition(sourceFile,
					scanner.GetTokenPosOfNode(node, sourceFile, false))
				declarationLine, _ := scanner.GetECMALineAndByteOffsetOfPosition(sourceFile,
					scanner.GetTokenPosOfNode(declaration, sourceFile, false))
				gaps = append(gaps, CompilerBailout{
					Category: CompilerBailoutCategoryUnmodelled,
					Reason: "`" + node.Text() + "` is read on line " + strconv.Itoa(readLine+1) + " before its " +
						"declaration on line " + strconv.Itoa(declarationLine+1) + ", which upstream hoists and may " +
						"refuse to rewrite ([PruneHoistedContexts] Rewrite hoisted function references), turning on " +
						"scopes the port can't follow, so no verdict of the port's says the function compiles",
					Range: tokenRange(sourceFile, node),
				})
			}
		}
		return node.ForEachChild(visit)
	}
	root.ForEachChild(visit)
	return gaps
}

// hookReadAsValue reports whether identifier, a hook's name, is read as a value: not called, not the name a
// declaration, parameter, property or import gives, and not in a type.
func hookReadAsValue(identifier *ast.Node) bool {
	if ast.IsPartOfTypeNode(identifier) {
		return false
	}
	parent := identifier.Parent
	called := identifier
	if parent.Kind == ast.KindPropertyAccessExpression {
		if parent.AsPropertyAccessExpression().Name() != identifier {
			// The object a property is read off, `useThing.property`, is a read of the hook itself.
			return true
		}
		called = parent
	}
	callee := called
	for callee.Parent != nil && callee.Parent.Kind == ast.KindParenthesizedExpression {
		callee = callee.Parent
	}
	if callee.Parent != nil && (callee.Parent.Kind == ast.KindCallExpression ||
		callee.Parent.Kind == ast.KindNewExpression) && callee.Parent.Expression() == callee {
		return false
	}
	switch parent.Kind {
	case ast.KindVariableDeclaration, ast.KindFunctionDeclaration, ast.KindFunctionExpression, ast.KindParameter,
		ast.KindBindingElement, ast.KindPropertyAssignment, ast.KindPropertyDeclaration, ast.KindPropertySignature,
		ast.KindMethodDeclaration, ast.KindMethodSignature, ast.KindGetAccessor, ast.KindSetAccessor,
		ast.KindImportSpecifier, ast.KindExportSpecifier, ast.KindJsxAttribute, ast.KindLabeledStatement,
		ast.KindBreakStatement, ast.KindContinueStatement, ast.KindEnumMember:
		return parent.Name() != identifier
	}
	return true
}

// hookNameOfCallee is the hook a callee names, bare or read off an object, or empty for a callee that names none.
func hookNameOfCallee(callee *ast.Node) string {
	written := ast.SkipParentheses(callee)
	name := ""
	switch written.Kind {
	case ast.KindIdentifier:
		name = written.Text()
	case ast.KindPropertyAccessExpression:
		name = written.AsPropertyAccessExpression().Name().Text()
	}
	if !utilsreact.IsCompilerHookName(name) {
		return ""
	}
	return name
}

// unmodelledLowering is each construct the port's lowering of root, or of a function inside it, reads as an
// `UnsupportedNode`: syntax it doesn't model, so no validator of the port's judged what it does there. A
// construct upstream gives up on is a bailout the walk already found, which outranks this.
func unmodelledLowering(ruleContext rule.Context, root *ast.Node) []CompilerBailout {
	lowered := ForFunction(ruleContext, root)
	if lowered == nil {
		return []CompilerBailout{{
			Category: CompilerBailoutCategoryUnmodelled,
			Reason:   "the port's lowering returned nothing for this function",
		}}
	}
	sourceFile := ast.GetSourceFileOfNode(root)
	var gaps []CompilerBailout
	var visit func(function *Function)
	visit = func(function *Function) {
		for _, instruction := range function.Instructions {
			unsupported, isUnsupported := instruction.Value.(*UnsupportedNode)
			if !isUnsupported || unsupported.Node == nil {
				continue
			}
			line, _ := scanner.GetECMALineAndByteOffsetOfPosition(sourceFile,
				scanner.GetTokenPosOfNode(unsupported.Node, sourceFile, false))
			gaps = append(gaps, CompilerBailout{
				Category: CompilerBailoutCategoryUnmodelled,
				Reason: "the port's lowering doesn't model the " + unsupported.Reason + " on line " +
					strconv.Itoa(line+1) + ", so no validator of the port's judged it",
				Range: tokenRange(sourceFile, unsupported.Node),
			})
		}
		for _, nested := range function.Functions {
			visit(nested)
		}
	}
	visit(lowered)
	return gaps
}

// notConsidered is the verdict on a function the compiler never sees. Its reason has no category, since
// nothing failed and nothing is unread.
func notConsidered(reason string) CompilationVerdict {
	return CompilationVerdict{
		State:   CompilationNotConsidered,
		Reasons: []CompilerBailout{{Reason: reason}},
	}
}

// undecidedCompilation is an undecided verdict for one reason.
func undecidedCompilation(root *ast.Node, reason string, reasonRange core.TextRange) CompilationVerdict {
	return CompilationVerdict{
		State: CompilationUndecided,
		Root:  root,
		Reasons: []CompilerBailout{{
			Category: CompilerBailoutCategoryUnmodelled,
			Reason:   reason,
			Range:    reasonRange,
		}},
	}
}
