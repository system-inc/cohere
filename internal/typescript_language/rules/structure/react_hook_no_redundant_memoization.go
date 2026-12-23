package structure

import (
	"crypto/sha256"
	"strconv"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/comments"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/high_level_intermediate_representation"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/react"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/next_configuration"
	"github.com/system-inc/cohere/policy"
)

// reactHookNoRedundantMemoizationText is the rule's one message, whose wording lives in
// `policy/messages/typescript/react-hook-no-redundant-memoization.json`.
var reactHookNoRedundantMemoizationText = policy.MessageOf(
	"structure/react-hook-no-redundant-memoization",
	"redundantMemoization",
)

// ReactHookNoRedundantMemoizationNoFixNotePrefix opens the note a redundant memo records when the rule has no fix
// for its shape, the reason after it, so a run counts the memos it left for a later cut by why.
const ReactHookNoRedundantMemoizationNoFixNotePrefix = "redundant, with no fix: "

// reactHookNoRedundantMemoizationTypeOnlyImport is why the fixer has no fix for a memo whose unwrap would leave its
// hook's import read only as a type.
const reactHookNoRedundantMemoizationTypeOnlyImport = "the unwrap would leave the `react` import read only as a " +
	"type, which @typescript-eslint/consistent-type-imports refuses"

// reactHookNoRedundantMemoizationState is what the rule makes of one call.
type reactHookNoRedundantMemoizationState int

const (
	// reactHookNoRedundantMemoizationSilent is a call the rule says nothing of: not React's memo, in a function the
	// compiler never sees or gives up on, or a load-bearing memo.
	reactHookNoRedundantMemoizationSilent reactHookNoRedundantMemoizationState = iota
	// reactHookNoRedundantMemoizationGap is a memo the rule couldn't settle, named with its reason.
	reactHookNoRedundantMemoizationGap
	// reactHookNoRedundantMemoizationUnfixed is a redundant memo whose shape the fixer doesn't take.
	reactHookNoRedundantMemoizationUnfixed
	// reactHookNoRedundantMemoizationFixable is a redundant memo with its unwrap.
	reactHookNoRedundantMemoizationFixable
)

// reactHookNoRedundantMemoizationHook is how a call names React's memo hook.
type reactHookNoRedundantMemoizationHook struct {
	// name is `useMemo` or `useCallback`.
	name string
	// specifier is the named import the callee reads, nil for one read off `React`.
	specifier *ast.Node
	// namespace is the `React` binding's import declaration for a callee read off it, nil for a named import.
	namespace *ast.Node
}

// reactHookNoRedundantMemoizationSite is the rule's answer for one call, the import aside.
type reactHookNoRedundantMemoizationSite struct {
	state reactHookNoRedundantMemoizationState
	// reason is why, for a gap or an unfixed memo.
	reason string
	call   *ast.Node
	hook   reactHookNoRedundantMemoizationHook
	// root is the compiled function holding the call, which the fix retains.
	root *ast.Node
	// edits are the unwrap's own edits: the call replaced by its value, and the type moved to the declaration.
	edits []rule.Fix
}

// ReactHookNoRedundantMemoization reports a useMemo or useCallback whose value React Compiler memoizes anyway, on the
// same dependencies, and unwraps it.
//
//	valid:   const total = useMemo(() => Clock.nowAsDate(), []);                   a snapshot, load-bearing
//	invalid: const total = useMemo(() => properties.price * properties.count, [properties.price, properties.count]);
//	fixed:   const total = properties.price * properties.count;
//
// Inside a function the compiler compiles, a manual memo is often redundant: written without it, the component
// compiles to the same code. Each one left in place is code a reader has to check, and a dependency list that can
// drift from what the value reads.
//
// # When it reports
//
// Only where all three hold, so a finding never rests on a guess:
//
//   - hir.Compilation reads the function holding the call as Compiled. A function the compiler gives up on is
//     structure/react-component-no-compiler-bailout's, or a react-hooks rule's, and keeps its memos.
//   - Every default-on validator ran clean on it. That is part of what Compiled means: a validator's failure makes
//     the verdict Bailed, and a validator with no answer makes it Undecided.
//   - hir.UnwrapPreservesMemoization reads Identical: unwrapped, the same scopes check the same dependencies and
//     hold the same code. Different is a load-bearing memo, and the rule is silent.
//
// The call must also be React's own: `useMemo` or `useCallback` imported by that name from `react`, or read off a
// `React` imported from it.
//
// # Gaps are named, never reported
//
// An Undecided compilation, an Undecided unwrap and a SameChecks unwrap are each a site the rule couldn't settle,
// named with its reason (rule.Context.CompilationUndecided), so `--verbose` and `--json` list every memo it left
// unjudged. SameChecks keeps every cache check and changes only code the memo kept alive, but the port can't yet
// tell it from Identical reliably, so it is not a finding.
//
// # The fix, and the shapes it has none for
//
// A finding always carries its fix, so a redundant memo whose shape the fixer doesn't take is a note, `redundant,
// with no fix: <why>`, and not a finding:
//
//   - `useCallback(fn, deps)` becomes `fn`; `useMemo(() => value, deps)`, or a factory whose body is one
//     `return value;`, becomes `value`, in parentheses only where precedence needs them.
//   - Type arguments, `useMemo<T>(...)`, or a factory's return type, move to the declaration when the call
//     initializes an unannotated `const`: `const total: T = value`. Anywhere else there is no fix, since the value
//     would lose its contextual type.
//   - A factory with any other block body has no fix in this cut: hoisting its statements needs a check that their
//     names collide with nothing, a later unit's work.
//   - No fix where the value's type would change (`useMemo(() => 'light', [])` is `string`, `'light'` is the literal
//     `'light'`), where an object literal would land where TypeScript checks it for excess properties, where a
//     dependency would stop being evaluated and might run code, or where a comment would be dropped.
//
// After the unwrap, a `useMemo` or `useCallback` import nothing else reads is removed with it, in one fix, so the
// two edits land together or not at all (rule.Context.MergeFixes).
//
// # One memo per function per pass
//
// Unwrapping one memo can change what the compiler does with another in the same function, so each fix retains the
// whole compiled function (rule.Context.RetainRange): of two fixes in one function the fix pass applies one, and the
// next round judges the other against the code that landed. A fix that edits an import retains the import too, and so
// does every fix that would leave it unused together with another, so the fix that removes it is the last one, and
// never lands beside a call still reading it. A rule that needs the type checker proposes on a round's first pass
// only, so each memo of a chain takes a round of the run.
//
// # What it reads
//
// What structure/react-component-no-compiler-bailout reads, through the same verdict: next.config and the files it
// spreads, and the program's import graph, with the same program fingerprint
// (next_configuration.CompilerVerdictFingerprint).
var ReactHookNoRedundantMemoization = rule.Rule[rule.NoOptions]{
	Name: "structure/react-hook-no-redundant-memoization",

	// The verdicts read every function through the file's checker, and the fix asks it for the value's type.
	NeedsTypeChecker: true,
	TypeReach:        rule.TypeReachContents,
	TypeReachReason: "the React Compiler's model reads a function with its file's text, comments and places, " +
		"through a record that doesn't say whose file it is",
	// Where `useMemo` resolves to `any`, the call's type and the value's never match, so no fix is offered and,
	// since a finding always carries one, nothing is reported.
	ResolvesReactValueTypes: true,
	// next.config and what it spreads, and the import graph, as structure/react-component-no-compiler-bailout reads
	// them.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles,
	ProgramFingerprint: reactHookNoRedundantMemoizationFingerprint,

	// A file the compiler never sees is declined.
	NoListener: rule.NoListenerDeclinesIrrelevantFiles,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.Program == nil || ruleContext.SourceFile == nil ||
			!reactCompilerCompilesFile(ruleContext.Program, ruleContext.SourceFile) {
			return nil
		}
		return rule.Listeners{
			ast.KindCallExpression: func(node *ast.Node) {
				reactHookNoRedundantMemoizationJudge(ruleContext, node)
			},
		}
	},
}

// reactHookNoRedundantMemoizationFingerprint is the rule's program fingerprint, the one every rule judging a file's
// compiler verdict keeps (next_configuration.CompilerVerdictFingerprint).
func reactHookNoRedundantMemoizationFingerprint(
	program rule.Program,
	options rule.Given[rule.NoOptions],
) [sha256.Size]byte {
	return next_configuration.CompilerVerdictFingerprint(program, next_configuration.ReactCompilerLocation(program))
}

// reactHookNoRedundantMemoizationJudge reports call with its fix when it is a redundant memo the fixer takes, notes
// one it doesn't, and names a site it couldn't settle.
func reactHookNoRedundantMemoizationJudge(ruleContext rule.Context, call *ast.Node) {
	site := reactHookNoRedundantMemoizationSiteOf(ruleContext, call)
	switch site.state {
	case reactHookNoRedundantMemoizationSilent:
		return
	case reactHookNoRedundantMemoizationGap:
		ruleContext.CompilationUndecided(call.AsCallExpression().Expression, site.reason)
		return
	case reactHookNoRedundantMemoizationUnfixed:
		ruleContext.Note(ReactHookNoRedundantMemoizationNoFixNotePrefix + site.reason)
		return
	case reactHookNoRedundantMemoizationFixable:
	}
	fix, why := reactHookNoRedundantMemoizationFixOf(ruleContext, site)
	if why != "" {
		ruleContext.Note(ReactHookNoRedundantMemoizationNoFixNotePrefix + why)
		return
	}
	ruleContext.ReportNodeWithFixes(call.AsCallExpression().Expression, rule.Message{
		Id:          reactHookNoRedundantMemoizationText.Id,
		Description: reactHookNoRedundantMemoizationText.Render(map[string]string{"hook": site.hook.name}),
	}, fix)
}

// reactHookNoRedundantMemoizationCacheKeyPrefix keys a call's site in the file cache, which a fix reads again for
// every other memo reading the same import.
const reactHookNoRedundantMemoizationCacheKeyPrefix = "structure/react-hook-no-redundant-memoization:"

// reactHookNoRedundantMemoizationSiteOf is the rule's answer for call, once per call per file.
func reactHookNoRedundantMemoizationSiteOf(ruleContext rule.Context,
	call *ast.Node) reactHookNoRedundantMemoizationSite {
	key := reactHookNoRedundantMemoizationCacheKeyPrefix + strconv.Itoa(call.Pos()) + ":" + strconv.Itoa(call.End())
	return rule.Cached(ruleContext.FileCache, key, func() reactHookNoRedundantMemoizationSite {
		return reactHookNoRedundantMemoizationJudgeSite(ruleContext, call)
	})
}

// reactHookNoRedundantMemoizationJudgeSite is reactHookNoRedundantMemoizationSiteOf without the cache.
func reactHookNoRedundantMemoizationJudgeSite(ruleContext rule.Context,
	call *ast.Node) reactHookNoRedundantMemoizationSite {
	hook, isMemo := reactHookNoRedundantMemoizationHookOf(ruleContext, call)
	if !isMemo {
		return reactHookNoRedundantMemoizationSite{}
	}
	compilation := high_level_intermediate_representation.Compilation(ruleContext, ruleContext.Program, call)
	switch compilation.State {
	case high_level_intermediate_representation.CompilationCompiled:
	case high_level_intermediate_representation.CompilationUndecided:
		return reactHookNoRedundantMemoizationSite{
			state:  reactHookNoRedundantMemoizationGap,
			reason: compilation.Reasons[0].Reason,
		}
	default:
		// NotConsidered or Bailed: the compiler memoizes nothing here, so every memo is the author's to keep.
		return reactHookNoRedundantMemoizationSite{}
	}
	unwrap := high_level_intermediate_representation.UnwrapPreservesMemoization(ruleContext, compilation, call)
	switch unwrap.State {
	case high_level_intermediate_representation.UnwrapIdentical:
	case high_level_intermediate_representation.UnwrapSameChecks:
		return reactHookNoRedundantMemoizationSite{
			state: reactHookNoRedundantMemoizationGap,
			reason: "unwrapped, the scopes check the same dependencies with other code, which the port can't yet " +
				"tell from the same code: " + unwrap.Reason,
		}
	case high_level_intermediate_representation.UnwrapUndecided:
		return reactHookNoRedundantMemoizationSite{
			state:  reactHookNoRedundantMemoizationGap,
			reason: "whether the unwrap keeps the compiler's memoization is undecided: " + unwrap.Reason,
		}
	default:
		// Different: the memo is load-bearing.
		return reactHookNoRedundantMemoizationSite{}
	}
	if refused := reactHookNoRedundantMemoizationRefusedElsewhere(ruleContext, call, hook,
		compilation.Root); refused != "" {
		return reactHookNoRedundantMemoizationSite{state: reactHookNoRedundantMemoizationGap, reason: refused}
	}
	edits, why := reactHookNoRedundantMemoizationUnwrapOf(ruleContext, call, hook)
	if why != "" {
		return reactHookNoRedundantMemoizationSite{state: reactHookNoRedundantMemoizationUnfixed, reason: why}
	}
	return reactHookNoRedundantMemoizationSite{
		state: reactHookNoRedundantMemoizationFixable,
		call:  call,
		hook:  hook,
		root:  compilation.Root,
		edits: edits,
	}
}

// reactHookNoRedundantMemoizationRefusedElsewhere is why the code the unwrap would leave is code another rule on at
// error in the same sets refuses, or empty. Such an unwrap is no fix, and a finding without one is outside the
// ruling, so the site is a gap, named with this reason:
//
//   - `const label = useMemo(() => properties.label, [...])` would leave `const label = properties.label`, a bare
//     read of a property named as the local, which nexus/consistency-no-property-alias refuses. A fix inlining the
//     reads is a later unit's (#7c2y6ad).
//   - A dependency that is such an alias, `[timeInterval]` over `const timeInterval = properties.timeInterval`: the
//     alias rule lets the `const` stand while a hook's dependency array reads it, and the unwrap takes the array.
//   - `const Item = useCallback(function(itemProperties) {...}, [])` would leave a `const` named as a component
//     holding a function, a component made during render, which react/no-unstable-nested-components,
//     structure/react-component-no-const-assignment and react/no-multi-comp refuse. Under the compiler the memo
//     changes nothing, but those rules don't know the compiler.
//   - A value that isn't a primitive, read by its identity as another hook's dependency or as a `value` attribute:
//     unwrapped, it is made during render, which react-hooks/exhaustive-deps' construction finding and
//     react/jsx-no-constructed-context-values report unless their own wrap of it reads Identical. That wrap asks for
//     the dependencies exhaustive-deps would, not the author's, so the two verdicts can part.
//
// Each test is wider than the rule it stands for, so it errs toward a gap and never toward a fix another rule then
// reports.
func reactHookNoRedundantMemoizationRefusedElsewhere(ruleContext rule.Context, call *ast.Node,
	hook reactHookNoRedundantMemoizationHook, root *ast.Node) string {
	arguments := call.AsCallExpression().Arguments
	if arguments == nil || len(arguments.Nodes) == 0 {
		return ""
	}
	if len(arguments.Nodes) > 1 {
		if dependencies := ast.SkipParentheses(arguments.Nodes[1]); dependencies.Kind ==
			ast.KindArrayLiteralExpression {
			for _, dependency := range dependencies.AsArrayLiteralExpression().Elements.Nodes {
				if alias := reactHookNoRedundantMemoizationExemptAlias(ruleContext, dependency); alias != "" {
					return "unwrapped, its dependency array would no longer read `" + alias + "`, which keeps `const " +
						alias + "` from being an alias nexus/consistency-no-property-alias refuses"
				}
			}
		}
	}
	declaration := reactHookNoRedundantMemoizationDeclarationOf(call)
	if declaration == nil {
		return ""
	}
	name := declaration.Name().Text()
	value := ast.SkipParentheses(arguments.Nodes[0])
	if hook.name == "useMemo" {
		factoryValue, why := reactHookNoRedundantMemoizationFactoryValue(value)
		if why != "" {
			return ""
		}
		value = factoryValue
	}
	if value.Kind == ast.KindPropertyAccessExpression && value.AsPropertyAccessExpression().Name().Text() == name &&
		reactHookNoRedundantMemoizationPlainChain(value) {
		return "unwrapped, it would leave `const " + name + " = " + ruleContext.NodeText(value) + "`, an alias " +
			"nexus/consistency-no-property-alias refuses, so it has no fix until one inlines the reads"
	}
	if (value.Kind == ast.KindFunctionExpression || value.Kind == ast.KindArrowFunction) && name[0] >= 'A' &&
		name[0] <= 'Z' {
		return "unwrapped, it would leave `" + name + "` a component made during render, which " +
			"react/no-unstable-nested-components and structure/react-component-no-const-assignment refuse"
	}
	if !reactHookNoRedundantMemoizationPrimitive(ruleContext.TypeChecker.GetTypeAtLocation(declaration.Name())) {
		if read := reactHookNoRedundantMemoizationReadAsIdentity(ruleContext, root, declaration); read != "" {
			return "unwrapped, `" + name + "` would be made during render and is read as " + read + ", which " +
				"react-hooks/exhaustive-deps or react/jsx-no-constructed-context-values may report"
		}
	}
	return ""
}

// reactHookNoRedundantMemoizationPrimitive reports whether every type a value may hold is a primitive, which no
// rule judging a value made during render reports, since one equal to the last is the same value.
func reactHookNoRedundantMemoizationPrimitive(valueType *checker.Type) bool {
	if valueType == nil {
		return false
	}
	flags := checker.FlagsOfType(valueType)
	if flags&checker.TypeFlagsUnion != 0 {
		for _, member := range valueType.Types() {
			if !reactHookNoRedundantMemoizationPrimitive(member) {
				return false
			}
		}
		return true
	}
	return flags&(checker.TypeFlagsStringLike|checker.TypeFlagsNumberLike|checker.TypeFlagsBooleanLike|
		checker.TypeFlagsBigIntLike|checker.TypeFlagsESSymbolLike|checker.TypeFlagsNull|checker.TypeFlagsUndefined|
		checker.TypeFlagsVoid) != 0
}

// reactHookNoRedundantMemoizationReadAsIdentity is where root reads declaration's binding by its identity, as a
// dependency in a hook's dependency array or as a `value` attribute, said for a reason, or empty. There, a value
// made during render is one react-hooks/exhaustive-deps' construction finding and
// react/jsx-no-constructed-context-values report, and they go quiet only where their own wrap of it reads Identical,
// which this rule can't ask before the unwrap is made.
func reactHookNoRedundantMemoizationReadAsIdentity(ruleContext rule.Context, root *ast.Node,
	declaration *ast.Node) string {
	symbol := ruleContext.TypeChecker.GetSymbolAtLocation(declaration.Name())
	if symbol == nil {
		return ""
	}
	read := ""
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if node.Kind == ast.KindIdentifier && node != declaration.Name() &&
			ruleContext.TypeChecker.GetSymbolAtLocation(node) == symbol {
			parent := react.SkipParenthesesUpward(node)
			switch {
			case parent != nil && parent.Kind == ast.KindArrayLiteralExpression && parent.Parent != nil &&
				parent.Parent.Kind == ast.KindCallExpression:
				callee := ast.SkipParentheses(parent.Parent.AsCallExpression().Expression)
				hook := ""
				switch callee.Kind {
				case ast.KindIdentifier:
					hook = callee.Text()
				case ast.KindPropertyAccessExpression:
					hook = callee.AsPropertyAccessExpression().Name().Text()
				}
				if react.IsCompilerHookName(hook) {
					read = "a dependency of `" + hook + "`"
				}
			case parent != nil && parent.Kind == ast.KindJsxExpression && parent.Parent != nil &&
				parent.Parent.Kind == ast.KindJsxAttribute && parent.Parent.Name().Text() == "value":
				read = "a `value` attribute"
			}
		}
		return read != "" || node.ForEachChild(visit)
	}
	root.ForEachChild(visit)
	return read
}

// reactHookNoRedundantMemoizationExemptAlias is the name dependency reads, itself or as the root of the property
// reads it makes (`secret.id`), when that name is a `const` declared as a plain read of a property named as it,
// `const secret = properties.secret`, or empty. Such a `const` is an alias nexus/consistency-no-property-alias lets
// stand only while a hook's dependency array reads it, through a path or not, so the memo's array may be what keeps
// it.
func reactHookNoRedundantMemoizationExemptAlias(ruleContext rule.Context, dependency *ast.Node) string {
	root := dependency
	for root.Kind != ast.KindIdentifier {
		switch root.Kind {
		case ast.KindPropertyAccessExpression:
			root = root.AsPropertyAccessExpression().Expression
		case ast.KindElementAccessExpression:
			root = root.AsElementAccessExpression().Expression
		case ast.KindNonNullExpression:
			root = root.AsNonNullExpression().Expression
		case ast.KindParenthesizedExpression:
			root = root.AsParenthesizedExpression().Expression
		default:
			return ""
		}
	}
	symbol := ruleContext.TypeChecker.GetSymbolAtLocation(root)
	if symbol == nil || len(symbol.Declarations()) != 1 {
		return ""
	}
	declaration := symbol.Declarations()[0]
	if declaration.Kind != ast.KindVariableDeclaration || !ast.IsVarConst(declaration) {
		return ""
	}
	initializer := declaration.AsVariableDeclaration().Initializer
	if initializer == nil {
		return ""
	}
	initializer = ast.SkipParentheses(initializer)
	name := root.Text()
	if initializer.Kind != ast.KindPropertyAccessExpression ||
		initializer.AsPropertyAccessExpression().Name().Text() != name ||
		!reactHookNoRedundantMemoizationPlainChain(initializer) {
		return ""
	}
	return name
}

// reactHookNoRedundantMemoizationDeclarationOf is the `const` or `let` declaration call initializes under a plain
// name, or nil.
func reactHookNoRedundantMemoizationDeclarationOf(call *ast.Node) *ast.Node {
	parent := call.Parent
	for parent != nil && parent.Kind == ast.KindParenthesizedExpression {
		parent = parent.Parent
	}
	if parent == nil || parent.Kind != ast.KindVariableDeclaration || parent.Name() == nil ||
		parent.Name().Kind != ast.KindIdentifier {
		return nil
	}
	initializer := parent.AsVariableDeclaration().Initializer
	if initializer == nil || ast.SkipParentheses(initializer) != call {
		return nil
	}
	return parent
}

// reactHookNoRedundantMemoizationPlainChain reports whether a property read's chain has no optional link and no
// call, the chains nexus/consistency-no-property-alias reads as an alias rather than a guard or a cache.
func reactHookNoRedundantMemoizationPlainChain(node *ast.Node) bool {
	for current := node; ; {
		if current.Flags&ast.NodeFlagsOptionalChain != 0 {
			return false
		}
		switch current.Kind {
		case ast.KindPropertyAccessExpression:
			current = current.AsPropertyAccessExpression().Expression
		case ast.KindElementAccessExpression:
			current = current.AsElementAccessExpression().Expression
		case ast.KindParenthesizedExpression:
			current = current.AsParenthesizedExpression().Expression
		case ast.KindCallExpression, ast.KindNewExpression, ast.KindTaggedTemplateExpression:
			return false
		default:
			return true
		}
	}
}

// reactHookNoRedundantMemoizationHookOf reads call as React's useMemo or useCallback: the bare name imported by that
// name from `react`, or the name read off a `React` default or namespace import of it. A memo of another library,
// or one imported under another name, is no call the compiler's DropManualMemoization recognises as this one.
func reactHookNoRedundantMemoizationHookOf(ruleContext rule.Context,
	call *ast.Node) (reactHookNoRedundantMemoizationHook, bool) {
	callee := ast.SkipParentheses(call.AsCallExpression().Expression)
	switch callee.Kind {
	case ast.KindIdentifier:
		name := callee.Text()
		if name != "useMemo" && name != "useCallback" {
			return reactHookNoRedundantMemoizationHook{}, false
		}
		declaration := reactHookNoRedundantMemoizationImportOf(ruleContext, callee)
		if declaration == nil || declaration.Kind != ast.KindImportSpecifier ||
			declaration.PropertyNameOrName().Text() != name {
			return reactHookNoRedundantMemoizationHook{}, false
		}
		return reactHookNoRedundantMemoizationHook{name: name, specifier: declaration}, true
	case ast.KindPropertyAccessExpression:
		access := callee.AsPropertyAccessExpression()
		name := access.Name().Text()
		object := ast.SkipParentheses(access.Expression)
		if (name != "useMemo" && name != "useCallback") || object.Kind != ast.KindIdentifier ||
			object.Text() != "React" {
			return reactHookNoRedundantMemoizationHook{}, false
		}
		declaration := reactHookNoRedundantMemoizationImportOf(ruleContext, object)
		if declaration == nil ||
			(declaration.Kind != ast.KindImportClause && declaration.Kind != ast.KindNamespaceImport) {
			return reactHookNoRedundantMemoizationHook{}, false
		}
		return reactHookNoRedundantMemoizationHook{name: name, namespace: declaration}, true
	}
	return reactHookNoRedundantMemoizationHook{}, false
}

// reactHookNoRedundantMemoizationImportOf is the import of `react` that binds identifier in this file: its
// specifier, its default's clause or its namespace import. Nil for any other binding.
func reactHookNoRedundantMemoizationImportOf(ruleContext rule.Context, identifier *ast.Node) *ast.Node {
	symbol := ruleContext.TypeChecker.GetSymbolAtLocation(identifier)
	if symbol == nil || len(symbol.Declarations()) != 1 {
		return nil
	}
	declaration := symbol.Declarations()[0]
	if ast.GetSourceFileOfNode(declaration) != ruleContext.SourceFile {
		return nil
	}
	importDeclaration := reactHookNoRedundantMemoizationImportDeclarationOf(declaration)
	if importDeclaration == nil {
		return nil
	}
	specifier := importDeclaration.AsImportDeclaration().ModuleSpecifier
	if specifier == nil || !ast.IsStringLiteralLike(specifier) || specifier.Text() != "react" {
		return nil
	}
	clause := importDeclaration.AsImportDeclaration().ImportClause
	if clause == nil || clause.AsImportClause().IsTypeOnly() {
		return nil
	}
	if declaration.Kind == ast.KindImportSpecifier && declaration.AsImportSpecifier().IsTypeOnly {
		return nil
	}
	return declaration
}

// reactHookNoRedundantMemoizationImportDeclarationOf is the import declaration a specifier, clause or namespace
// import sits in, or nil.
func reactHookNoRedundantMemoizationImportDeclarationOf(node *ast.Node) *ast.Node {
	for current := node; current != nil; current = current.Parent {
		switch current.Kind {
		case ast.KindImportDeclaration:
			return current
		case ast.KindImportSpecifier, ast.KindNamedImports, ast.KindImportClause, ast.KindNamespaceImport:
			continue
		}
		return nil
	}
	return nil
}

// reactHookNoRedundantMemoizationUnwrapOf is the unwrap's edits for call, or why the fixer has none for its shape.
func reactHookNoRedundantMemoizationUnwrapOf(ruleContext rule.Context, call *ast.Node,
	hook reactHookNoRedundantMemoizationHook) ([]rule.Fix, string) {
	expression := call.AsCallExpression()
	if expression.Arguments == nil || len(expression.Arguments.Nodes) != 2 {
		return nil, "the call holds something other than a value and a dependency array"
	}
	if !reactHookNoRedundantMemoizationPlainDependencies(expression.Arguments.Nodes[1]) {
		return nil, "a dependency is something other than a name or a property read, which the unwrap would stop " +
			"evaluating"
	}

	first := ast.SkipParentheses(expression.Arguments.Nodes[0])
	value := first
	var returnType *ast.Node
	if hook.name == "useMemo" {
		factoryValue, why := reactHookNoRedundantMemoizationFactoryValue(first)
		if why != "" {
			return nil, why
		}
		value = factoryValue
		returnType = first.Type()
	}

	var typeNode *ast.Node
	if expression.TypeArguments != nil && len(expression.TypeArguments.Nodes) > 0 {
		if len(expression.TypeArguments.Nodes) != 1 || returnType != nil {
			return nil, "the call carries more than one type, and the declaration can take only one"
		}
		typeNode = expression.TypeArguments.Nodes[0]
	} else {
		typeNode = returnType
	}

	callRange := rule.TokenRange(ruleContext.SourceFile, call)
	valueRange := rule.TokenRange(ruleContext.SourceFile, value)
	for _, comment := range comments.ForFile(ruleContext) {
		inCall := comment.Range.Pos() >= callRange.Pos() && comment.Range.End() <= callRange.End()
		inValue := comment.Range.Pos() >= valueRange.Pos() && comment.Range.End() <= valueRange.End()
		if inCall && !inValue {
			return nil, "a comment in the call sits outside the value, and the unwrap would drop it"
		}
	}

	var edits []rule.Fix
	if typeNode != nil {
		declaration := reactHookNoRedundantMemoizationUnannotatedConst(call)
		if declaration == nil {
			return nil, "the call's type has no unannotated `const` to move to, so the value would lose it"
		}
		if reactHookNoRedundantMemoizationFlowsObjectLiteral(value) {
			return nil, "the value is an object literal, which TypeScript would check for excess properties " +
				"against the moved type"
		}
		nameEnd := rule.TokenRange(ruleContext.SourceFile, declaration.Name()).End()
		edits = append(edits, rule.ReplaceRange(core.NewTextRange(nameEnd, nameEnd),
			": "+ruleContext.NodeText(typeNode)))
	} else {
		typeChecker := ruleContext.TypeChecker
		callType := typeChecker.TypeToString(typeChecker.GetTypeAtLocation(call))
		valueType := typeChecker.TypeToString(typeChecker.GetTypeAtLocation(value))
		if callType != valueType {
			return nil, "the value's type would change from `" + callType + "` to `" + valueType + "`"
		}
		contextual := checker.CheckerGetContextualType(typeChecker, call, checker.ContextFlagsNone)
		if contextual != nil && reactHookNoRedundantMemoizationFlowsObjectLiteral(value) {
			return nil, "the value is an object literal, which TypeScript would check for excess properties " +
				"where the call stands"
		}
		if contextual == nil && value.Kind == ast.KindArrayLiteralExpression &&
			len(value.AsArrayLiteralExpression().Elements.Nodes) == 0 {
			return nil, "the value is an empty array, which TypeScript types by what is pushed into it after"
		}
	}

	text := ruleContext.NodeText(value)
	if reactHookNoRedundantMemoizationNeedsParentheses(value, call) {
		text = "(" + text + ")"
	}
	edits = append(edits, rule.ReplaceRange(callRange, text))
	return edits, ""
}

// reactHookNoRedundantMemoizationFactoryValue is the value a useMemo factory returns: a concise arrow's body, or the
// expression of a body that is one `return`. Anything else is why the fixer has no unwrap for it.
func reactHookNoRedundantMemoizationFactoryValue(factory *ast.Node) (*ast.Node, string) {
	if factory.Kind != ast.KindArrowFunction && factory.Kind != ast.KindFunctionExpression {
		return nil, "the factory isn't written inline"
	}
	if len(factory.Parameters()) > 0 || ast.HasSyntacticModifier(factory, ast.ModifierFlagsAsync) ||
		(factory.Kind == ast.KindFunctionExpression && factory.AsFunctionExpression().AsteriskToken != nil) {
		return nil, "the factory takes parameters, or is async or a generator"
	}
	if factory.Kind == ast.KindFunctionExpression {
		if factory.Name() != nil {
			return nil, "the factory is a named function, whose name the value may read"
		}
		if reactHookNoRedundantMemoizationReadsOwnThis(factory.Body()) {
			return nil, "the factory reads its own `this` or `arguments`, which the value would read from the " +
				"component instead"
		}
	}
	body := factory.Body()
	if body == nil {
		return nil, "the factory has no body"
	}
	if body.Kind != ast.KindBlock {
		return ast.SkipParentheses(body), ""
	}
	statements := body.AsBlock().Statements.Nodes
	if len(statements) != 1 || statements[0].Kind != ast.KindReturnStatement ||
		statements[0].AsReturnStatement().Expression == nil {
		return nil, "the factory has a block body, which this cut doesn't hoist"
	}
	return ast.SkipParentheses(statements[0].AsReturnStatement().Expression), ""
}

// reactHookNoRedundantMemoizationReadsOwnThis reports whether a function expression's body reads `this`,
// `arguments` or `new.target` of its own, outside the functions nested in it that bind their own.
func reactHookNoRedundantMemoizationReadsOwnThis(body *ast.Node) bool {
	if body == nil {
		return false
	}
	found := false
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		switch node.Kind {
		case ast.KindThisKeyword, ast.KindMetaProperty:
			found = true
		case ast.KindIdentifier:
			if node.Text() == "arguments" {
				found = true
			}
		case ast.KindFunctionExpression, ast.KindFunctionDeclaration, ast.KindMethodDeclaration,
			ast.KindGetAccessor, ast.KindSetAccessor, ast.KindConstructor, ast.KindClassExpression,
			ast.KindClassDeclaration:
			return false
		}
		if found {
			return true
		}
		return node.ForEachChild(visit)
	}
	body.ForEachChild(visit)
	return found
}

// reactHookNoRedundantMemoizationPlainDependencies reports whether a dependency array holds only names and property
// reads, which the compiler drops with the memo and which run no code of the author's, so the unwrap may drop them.
func reactHookNoRedundantMemoizationPlainDependencies(dependencies *ast.Node) bool {
	array := ast.SkipParentheses(dependencies)
	if array.Kind != ast.KindArrayLiteralExpression {
		return false
	}
	for _, element := range array.AsArrayLiteralExpression().Elements.Nodes {
		if !reactHookNoRedundantMemoizationPlainRead(element) {
			return false
		}
	}
	return true
}

// reactHookNoRedundantMemoizationPlainRead reports whether node is a name, `this`, or a property read off one, by a
// dot, an optional chain or a literal key.
func reactHookNoRedundantMemoizationPlainRead(node *ast.Node) bool {
	switch node.Kind {
	case ast.KindIdentifier, ast.KindThisKeyword:
		return true
	case ast.KindPropertyAccessExpression:
		return reactHookNoRedundantMemoizationPlainRead(node.AsPropertyAccessExpression().Expression)
	case ast.KindElementAccessExpression:
		access := node.AsElementAccessExpression()
		argument := access.ArgumentExpression
		return (ast.IsStringLiteralLike(argument) || argument.Kind == ast.KindNumericLiteral) &&
			reactHookNoRedundantMemoizationPlainRead(access.Expression)
	case ast.KindNonNullExpression:
		return reactHookNoRedundantMemoizationPlainRead(node.AsNonNullExpression().Expression)
	}
	return false
}

// reactHookNoRedundantMemoizationUnannotatedConst is the `const` declaration call initializes with no annotation and
// a plain name, which can take the call's type, or nil.
func reactHookNoRedundantMemoizationUnannotatedConst(call *ast.Node) *ast.Node {
	parent := call.Parent
	for parent != nil && parent.Kind == ast.KindParenthesizedExpression {
		parent = parent.Parent
	}
	if parent == nil || parent.Kind != ast.KindVariableDeclaration {
		return nil
	}
	declaration := parent.AsVariableDeclaration()
	if declaration.Initializer == nil || ast.SkipParentheses(declaration.Initializer) != call ||
		declaration.Type != nil || declaration.Name().Kind != ast.KindIdentifier || !ast.IsVarConst(parent) {
		return nil
	}
	return parent
}

// reactHookNoRedundantMemoizationFlowsObjectLiteral reports whether an object literal is the value, or flows into it
// through a parenthesis, a branch of a conditional or a logical operator, or an array's element, so it is checked
// against whatever type the value lands in. An object literal inside a call's arguments or a JSX attribute is checked
// against that call's or attribute's own type, the same with the memo or without it.
func reactHookNoRedundantMemoizationFlowsObjectLiteral(node *ast.Node) bool {
	switch node.Kind {
	case ast.KindObjectLiteralExpression:
		return true
	case ast.KindParenthesizedExpression:
		return reactHookNoRedundantMemoizationFlowsObjectLiteral(node.AsParenthesizedExpression().Expression)
	case ast.KindConditionalExpression:
		conditional := node.AsConditionalExpression()
		return reactHookNoRedundantMemoizationFlowsObjectLiteral(conditional.WhenTrue) ||
			reactHookNoRedundantMemoizationFlowsObjectLiteral(conditional.WhenFalse)
	case ast.KindBinaryExpression:
		binary := node.AsBinaryExpression()
		switch binary.OperatorToken.Kind {
		case ast.KindBarBarToken, ast.KindQuestionQuestionToken, ast.KindAmpersandAmpersandToken:
			return reactHookNoRedundantMemoizationFlowsObjectLiteral(binary.Left) ||
				reactHookNoRedundantMemoizationFlowsObjectLiteral(binary.Right)
		case ast.KindCommaToken:
			return reactHookNoRedundantMemoizationFlowsObjectLiteral(binary.Right)
		}
	case ast.KindArrayLiteralExpression:
		for _, element := range node.AsArrayLiteralExpression().Elements.Nodes {
			if element.Kind == ast.KindSpreadElement {
				element = element.AsSpreadElement().Expression
			}
			if reactHookNoRedundantMemoizationFlowsObjectLiteral(element) {
				return true
			}
		}
	}
	return false
}

// reactHookNoRedundantMemoizationNeedsParentheses reports whether value, written where call stands, needs
// parentheses to keep meaning what it meant as the memo's value.
//
// Where the call stands in a place that takes any expression but a comma list, a declaration's initializer, an
// argument, a return, a JSX expression and the like, only three values need them: a comma list, an object literal
// opening an arrow's body or a statement, and a function or class opening a statement or a default export. Anywhere
// else the call was an operand, and the value needs them unless it is an operand already: a name, a literal, or a
// property read or call that isn't an optional chain, whose short circuit would swallow what follows it.
func reactHookNoRedundantMemoizationNeedsParentheses(value *ast.Node, call *ast.Node) bool {
	parent := call.Parent
	if parent == nil || parent.Kind == ast.KindParenthesizedExpression {
		return false
	}
	if value.Kind == ast.KindBinaryExpression && value.AsBinaryExpression().OperatorToken.Kind == ast.KindCommaToken {
		return true
	}
	switch parent.Kind {
	case ast.KindVariableDeclaration, ast.KindPropertyAssignment, ast.KindParameter, ast.KindBindingElement,
		ast.KindPropertyDeclaration, ast.KindReturnStatement, ast.KindThrowStatement, ast.KindArrayLiteralExpression,
		ast.KindSpreadElement, ast.KindSpreadAssignment, ast.KindJsxExpression, ast.KindTemplateSpan,
		ast.KindJsxSpreadAttribute, ast.KindShorthandPropertyAssignment:
		return false
	case ast.KindCallExpression:
		if parent.Expression() != call {
			return false
		}
	case ast.KindNewExpression:
		if parent.Expression() != call {
			return false
		}
		// A call written as the class `new` constructs would take the `new` for itself.
		return value.Kind != ast.KindIdentifier &&
			(value.Kind != ast.KindPropertyAccessExpression || value.Flags&ast.NodeFlagsOptionalChain != 0)
	case ast.KindConditionalExpression:
		if parent.AsConditionalExpression().Condition != call {
			return false
		}
	case ast.KindBinaryExpression:
		binary := parent.AsBinaryExpression()
		if binary.Right == call && ast.IsAssignmentOperator(binary.OperatorToken.Kind) {
			return false
		}
	case ast.KindArrowFunction:
		return value.Kind == ast.KindObjectLiteralExpression
	case ast.KindExportAssignment, ast.KindExpressionStatement:
		switch value.Kind {
		case ast.KindObjectLiteralExpression, ast.KindFunctionExpression, ast.KindClassExpression:
			return true
		}
		return false
	}
	switch value.Kind {
	case ast.KindIdentifier, ast.KindThisKeyword, ast.KindStringLiteral, ast.KindNumericLiteral,
		ast.KindBigIntLiteral, ast.KindNoSubstitutionTemplateLiteral, ast.KindTemplateExpression,
		ast.KindTrueKeyword, ast.KindFalseKeyword, ast.KindNullKeyword, ast.KindArrayLiteralExpression:
		return false
	case ast.KindPropertyAccessExpression, ast.KindElementAccessExpression, ast.KindCallExpression:
		return value.Flags&ast.NodeFlagsOptionalChain != 0
	}
	return true
}

// reactHookNoRedundantMemoizationFixOf is the site's fix: its edits, with the import's when the unwrap leaves it
// unused, merged into one, retaining the compiled function and, where the import is part of it, the import. Or why
// there is none.
func reactHookNoRedundantMemoizationFixOf(ruleContext rule.Context,
	site reactHookNoRedundantMemoizationSite) (rule.Fix, string) {
	edits := append([]rule.Fix(nil), site.edits...)
	retained := rule.TokenRange(ruleContext.SourceFile, site.root)
	widen := func(textRange core.TextRange) {
		retained = core.NewTextRange(min(retained.Pos(), textRange.Pos()), max(retained.End(), textRange.End()))
	}

	callee := ast.SkipParentheses(site.call.AsCallExpression().Expression)
	if site.hook.namespace != nil {
		react := ast.SkipParentheses(callee.AsPropertyAccessExpression().Expression)
		if len(reactHookNoRedundantMemoizationOtherReferences(ruleContext, react)) == 0 {
			return rule.Fix{}, "the unwrap would leave the `React` import unused"
		}
		if reactHookNoRedundantMemoizationLeavesTypeOnlyImport(ruleContext,
			reactHookNoRedundantMemoizationImportDeclarationOf(site.hook.namespace), nil, react) {
			return rule.Fix{}, reactHookNoRedundantMemoizationTypeOnlyImport
		}
	} else {
		importDeclaration := reactHookNoRedundantMemoizationImportDeclarationOf(site.hook.specifier)
		others := reactHookNoRedundantMemoizationOtherReferences(ruleContext, callee)
		switch {
		case len(others) == 0:
			removal, removable := reactHookNoRedundantMemoizationSpecifierRemoval(ruleContext, site.hook.specifier)
			if !removable {
				return rule.Fix{}, "the unwrap would leave the `" + site.hook.name + "` import unused, and a " +
					"comment in it keeps the fix from removing it"
			}
			if reactHookNoRedundantMemoizationLeavesTypeOnlyImport(ruleContext, importDeclaration, site.hook.specifier,
				callee) {
				return rule.Fix{}, reactHookNoRedundantMemoizationTypeOnlyImport
			}
			edits = append(edits, removal)
			widen(rule.TokenRange(ruleContext.SourceFile, importDeclaration))
		case reactHookNoRedundantMemoizationAllFixable(ruleContext, others):
			// Every other reading of the import goes with a fix of its own, so landing together they would leave
			// it unused with nothing removing it. Retaining the import lets one land per pass, and the last one
			// removes it.
			widen(rule.TokenRange(ruleContext.SourceFile, importDeclaration))
		}
	}

	merged, mergeable := ruleContext.MergeFixes(edits)
	if !mergeable {
		return rule.Fix{}, "the unwrap's edits overlap"
	}
	return ruleContext.RetainRange(retained, merged), ""
}

// reactHookNoRedundantMemoizationLeavesTypeOnlyImport reports whether, once the fix takes removed out of
// importDeclaration (nil when it takes nothing out) and unread is no longer read, every binding the declaration still
// makes is read only in types: `import React from 'react'` with React left only in `React.ReactNode`, or
// `import { useMemo, ReactNode }` with useMemo gone. @typescript-eslint/consistent-type-imports reports such a
// declaration, which no unwrap may leave. An inline `type` specifier counts as a type. A declaration the fix removes
// whole leaves nothing to report.
func reactHookNoRedundantMemoizationLeavesTypeOnlyImport(ruleContext rule.Context, importDeclaration *ast.Node,
	removed *ast.Node, unread *ast.Node) bool {
	bindings := imports.BindingsOf(importDeclaration)
	var names []*ast.Node
	inlineTypes := 0
	if bindings.Default != nil {
		names = append(names, bindings.Default)
	}
	if bindings.Namespace != nil && bindings.Namespace.Name() != nil {
		names = append(names, bindings.Namespace.Name())
	}
	for _, specifier := range bindings.Named {
		switch {
		case specifier == removed:
		case specifier.AsImportSpecifier().IsTypeOnly:
			inlineTypes++
		default:
			names = append(names, specifier.Name())
		}
	}
	if len(names) == 0 {
		return inlineTypes > 0
	}
	for _, name := range names {
		for _, reference := range reactHookNoRedundantMemoizationOtherReferences(ruleContext, name) {
			if reference != unread && !reactHookNoRedundantMemoizationInType(reference) {
				return false
			}
		}
	}
	return true
}

// reactHookNoRedundantMemoizationInType reports whether node sits in a type: some node above it is one, as
// `React.ReactNode` holds `React`, which ast.IsPartOfTypeNode reads as no type for a qualified name's left side.
func reactHookNoRedundantMemoizationInType(node *ast.Node) bool {
	for current := node.Parent; current != nil; current = current.Parent {
		if ast.IsTypeNode(current) {
			return true
		}
	}
	return false
}

// reactHookNoRedundantMemoizationAllFixable reports whether every reference is the callee of a call this rule
// unwraps.
func reactHookNoRedundantMemoizationAllFixable(ruleContext rule.Context, references []*ast.Node) bool {
	for _, reference := range references {
		call := reference.Parent
		for call != nil && call.Kind == ast.KindParenthesizedExpression {
			call = call.Parent
		}
		if call == nil || call.Kind != ast.KindCallExpression ||
			ast.SkipParentheses(call.AsCallExpression().Expression) != reference ||
			reactHookNoRedundantMemoizationSiteOf(ruleContext, call).state != reactHookNoRedundantMemoizationFixable {
			return false
		}
	}
	return true
}

// reactHookNoRedundantMemoizationOtherReferences is every identifier in the file that reads the binding identifier
// reads, but identifier itself and the import's own name. An identifier spelled the same that the checker can't
// resolve, or that is a shorthand property or an export specifier, which name a binding through a symbol of their
// own, counts as a reading, so the import stays when in doubt.
func reactHookNoRedundantMemoizationOtherReferences(ruleContext rule.Context, identifier *ast.Node) []*ast.Node {
	typeChecker := ruleContext.TypeChecker
	symbol := typeChecker.GetSymbolAtLocation(identifier)
	if symbol == nil || len(symbol.Declarations()) != 1 {
		return []*ast.Node{identifier}
	}
	own := symbol.Declarations()[0].Name()
	name := identifier.Text()
	var references []*ast.Node
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if node.Kind == ast.KindIdentifier && node.Text() == name && node != identifier && node != own {
			resolved := typeChecker.GetSymbolAtLocation(node)
			parentKind := node.Parent.Kind
			if resolved == symbol || resolved == nil || parentKind == ast.KindShorthandPropertyAssignment ||
				parentKind == ast.KindExportSpecifier {
				references = append(references, node)
			}
		}
		node.ForEachChild(visit)
		return false
	}
	ruleContext.SourceFile.AsNode().ForEachChild(visit)
	return references
}

// reactHookNoRedundantMemoizationSpecifierRemoval is the edit that removes specifier from its import: the whole
// declaration and its line where it is the only name the declaration binds, the braces and the comma before them
// where a default binding stays, and otherwise the name and one comma beside it. False where a comment sits in the
// braces, which the edit could take with it.
func reactHookNoRedundantMemoizationSpecifierRemoval(ruleContext rule.Context, specifier *ast.Node) (rule.Fix, bool) {
	sourceFile := ruleContext.SourceFile
	importDeclaration := reactHookNoRedundantMemoizationImportDeclarationOf(specifier)
	braces := rule.TokenRange(sourceFile, specifier.Parent)
	for _, comment := range comments.ForFile(ruleContext) {
		if comment.Range.Pos() >= braces.Pos() && comment.Range.End() <= braces.End() {
			return rule.Fix{}, false
		}
	}
	bindings := imports.BindingsOf(importDeclaration)
	elements := bindings.Named
	if len(elements) == 1 {
		if bindings.Default != nil {
			return rule.RemoveRange(core.NewTextRange(rule.TokenRange(sourceFile, bindings.Default).End(),
				braces.End())), true
		}
		statement := rule.TokenRange(sourceFile, importDeclaration)
		text := sourceFile.Text()
		end := statement.End()
		for end < len(text) && (text[end] == ' ' || text[end] == '\t') {
			end++
		}
		if end < len(text) && text[end] == '\r' {
			end++
		}
		if end < len(text) && text[end] == '\n' {
			end++
		}
		return rule.RemoveRange(core.NewTextRange(statement.Pos(), end)), true
	}
	for index, element := range elements {
		if element != specifier {
			continue
		}
		if index > 0 {
			return rule.RemoveRange(core.NewTextRange(elements[index-1].End(), element.End())), true
		}
		return rule.RemoveRange(core.NewTextRange(rule.TokenRange(sourceFile, element).Pos(),
			rule.TokenRange(sourceFile, elements[1]).Pos())), true
	}
	return rule.Fix{}, false
}
