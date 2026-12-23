// What makes React Compiler give up on a function before its validators ever judge it.
//
// React Compiler compiles a component or hook whole or not at all, and three things make it give up
// that no validator reports: an opt-out directive, a suppression comment naming a React rule, and a
// construct its lowering has not implemented yet, which it files under the `Todo` category. This file
// answers which of those apply to one function, each with upstream's own reason text, so the
// compiled-or-bailed verdict can name why and a rule reporting the bailout can say what the compiler
// said.
//
// The truth is babel-plugin-react-compiler 1.0.0, the version the projects install. Every condition
// here is ported from its source, not inferred from fixtures: `Entrypoint/Program.ts` for the
// directives, `Entrypoint/Suppression.ts` for the comments, `HIR/BuildHIR.ts` and `HIR/HIRBuilder.ts`
// for the lowering, `HIR/FindContextIdentifiers.ts`, and the two later passes whose `Todo`s fire on
// shapes a syntax walk can see, `ReactiveScopes/BuildReactiveFunction.ts` and
// `ReactiveScopes/CodegenReactiveFunction.ts`.
//
// # Why this walks the syntax rather than reading the lowering
//
// cohere's lowering (`lower.go`) never abandons a function, on purpose: an unmodelled construct
// becomes `UnsupportedNode` so every rule can still read the rest. Upstream's lowering is the
// opposite, and the shape of where it gives up does not survive into cohere's graph: it returns from
// a `var` declaration without lowering its initializer, skips the body of a `try` with no `catch`,
// never lowers a `finally` block, and decides reachability from a block layout cohere's builder does
// not share. So this is a second walk over the same nodes the lowering reads, laid out the way
// upstream's `lowerStatement` and `lowerExpression` are, so each condition sits where upstream
// checks it and the walk skips exactly what upstream skips.
//
// # What upstream bails on that this does not see
//
// These `Todo`s depend on analysis past lowering, so a syntax walk would be guessing:
//   - `[hoisting] EnterSSA: Expected identifier to be defined before being used`, a block-scoped
//     binding read before its declaration in the same function, which TypeScript itself rejects
//     (TS2448), so typed code does not reach it.
//   - `[PruneHoistedContexts] Rewrite hoisted function references`, which depends on which reactive
//     scope declares the hoisted function.
//   - `Support spread syntax for hook arguments`, which depends on the effect inference deciding the
//     spread operand is mutable at the call: `useThing(...props.args)` bails, `useThing(...local)`
//     compiles.
//   - `Support destructuring of context variables`, `Support impure effect declarations`,
//     `Support CreateFrom effects in signatures` and `[PruneHoistedContexts] Unexpected kind`, all
//     reached only through the effect and scope passes.
//   - `Encountered conflicting global in generated program`, a naming clash in the emitted module.
//   - `Bailing out due to blocklisted import`, which needs the `validateBlocklistedImports` option
//     Next does not pass.
//
// Shapes that reach no `Todo` at all are not reported either, even when upstream bails on them:
// a `while` or `do...while` loop or an optional chain inside a `try` body raises an `Invariant`, and
// a destructuring default in a `for...of` head does too. Those are a different category with no reason a rule could
// promise, so the walk keeps them apart from the bailouts, and hir.Compilation reads them as undecided.
//
// The `Todo`s that only class bodies, Flow or invalid syntax can reach are left out because typed
// code cannot write them: a private name read or written outside a class, a pipe operator, a
// `TemplateLiteral` holding a type, an `ArgumentPlaceholder` or `JSXNamespacedName` argument, a v8
// intrinsic callee, a parameter property, an empty JSX attribute expression (Babel refuses to parse
// it), and the four `Expected reassignment of globals to enable forceTemporaries` sites, which
// `forceTemporaries` makes unreachable for a reassignment and `lowerIdentifierForAssignment` makes
// an `Invariant` for a declaration.
package high_level_intermediate_representation

import (
	"regexp"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/comments"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// CompilerBailout is one reason React Compiler does not compile a function.
type CompilerBailout struct {
	Category CompilerBailoutCategory
	// Stage is where in upstream's pipeline the reason is raised, which decides which reason upstream
	// names when several apply (see CompilerStage).
	Stage CompilerStage
	// Reason is upstream's own reason text, so a finding can say what the compiler says.
	Reason string
	// Range is the construct, directive or comment upstream points at, from its first token.
	Range core.TextRange
}

// compilerBailoutsCacheKeyPrefix keys the per-function answer in the file cache.
const compilerBailoutsCacheKeyPrefix = "hir.CompilerBailouts:"

// CompilerBailoutsFor answers FindCompilerBailouts once per function per file, so every rule that
// asks whether a function compiles shares one walk.
//
// The answer depends on nothing outside the file: the function, the file's comments and the
// directives at its top, and the file's checker resolving names to bindings. So it needs no
// `ProgramReads` declaration, for the same reason `ForFunction` needs none.
func CompilerBailoutsFor(ruleContext rule.Context, node *ast.Node) []CompilerBailout {
	return compilerFindingsFor(ruleContext, node).bailouts
}

// compilerFindings is everything one walk of a function finds: the bailouts, and the shapes where
// upstream raises an `Invariant` instead, which hir.Compilation reads as undecided.
type compilerFindings struct {
	bailouts   []CompilerBailout
	invariants []CompilerBailout
}

// compilerFindingsFor is findCompilerFindings once per function per file, for the reason
// CompilerBailoutsFor gives.
func compilerFindingsFor(ruleContext rule.Context, node *ast.Node) compilerFindings {
	if node == nil || ruleContext.TypeChecker == nil {
		return compilerFindings{}
	}
	requireOwnFile(ruleContext, node)
	key := compilerBailoutsCacheKeyPrefix + cacheKeyFor(node)
	return rule.Cached(ruleContext.FileCache, key, func() compilerFindings {
		return findCompilerFindings(node, ruleContext.TypeChecker, comments.ForFile(ruleContext))
	})
}

// FindCompilerBailouts returns why React Compiler 1.0.0 would give up on a function it was asked to
// compile, or nothing when none of the reasons this file models applies.
//
// node is the function the compiler compiles: a component or hook, as the caller decided. A
// function nested inside it is part of it, as upstream lowers it. fileComments is every comment in
// the node's file, which is where the suppressions live.
//
// The order is upstream's. A suppression is checked before anything is compiled and returns at once,
// so it comes alone. A directive does not stop compilation, upstream compiles first and then declines
// to use the result, so a directive comes first and the lowering's reasons follow it.
func FindCompilerBailouts(
	node *ast.Node,
	typeChecker *checker.Checker,
	fileComments []comments.Comment,
) []CompilerBailout {
	return findCompilerFindings(node, typeChecker, fileComments).bailouts
}

// findCompilerFindings is FindCompilerBailouts with the `Invariant` shapes the walk met beside them.
func findCompilerFindings(
	node *ast.Node,
	typeChecker *checker.Checker,
	fileComments []comments.Comment,
) compilerFindings {
	sourceFile := ast.GetSourceFileOfNode(node)
	if sourceFile == nil || functionBody(node) == nil {
		return compilerFindings{}
	}

	findings := compilerFindings{}
	if optOut, found := optOutDirective(sourceFile, node); found {
		findings.bailouts = append(findings.bailouts, optOut)
	}
	if suppressions := suppressionsAffecting(sourceFile, node, fileComments); len(suppressions) > 0 {
		findings.bailouts = append(findings.bailouts, suppressions...)
		return findings
	}
	todos, invariants := findCompilationTodos(node, typeChecker)
	findings.bailouts = append(findings.bailouts, todos...)
	findings.invariants = invariants
	return findings
}

// optOutDirectives are upstream's `OPT_OUT_DIRECTIVES`.
var optOutDirectives = map[string]bool{"use no forget": true, "use no memo": true}

// optOutDirective finds an opt-out directive on the function or on its module.
//
// Upstream reads the function's own body directives (`processFn`) and the program's
// (`hasModuleScopeOptOut`). A module-level one still lets every function compile, and then
// `processFn` returns nothing for each, so no function in the file is compiled. A directive on a
// nested function is never read: only the function being compiled has its directives checked.
//
// A concise arrow body has no directives, which is upstream's `fn.node.body.type !==
// "BlockStatement"` branch.
func optOutDirective(sourceFile *ast.SourceFile, node *ast.Node) (CompilerBailout, bool) {
	if body := functionBody(node); body != nil && body.Kind == ast.KindBlock {
		if directive := findOptOut(body.AsBlock().Statements); directive != nil {
			return optOutBailout(sourceFile, directive), true
		}
	}
	if directive := findOptOut(sourceFile.Statements); directive != nil {
		return optOutBailout(sourceFile, directive), true
	}
	return CompilerBailout{}, false
}

// findOptOut returns the first opt-out among the directive prologue of a statement list.
//
// Babel's `directives` are the leading run of string-literal expression statements, and
// `findDirectiveDisablingMemoization` takes the first whose value is an opt-out.
func findOptOut(statements *ast.NodeList) *ast.Node {
	if statements == nil {
		return nil
	}
	for _, statement := range statements.Nodes {
		if !ast.IsPrologueDirective(statement) {
			return nil
		}
		if optOutDirectives[statement.AsExpressionStatement().Expression.Text()] {
			return statement
		}
	}
	return nil
}

// optOutBailout is the skip upstream logs: `Skipped due to '<directive>' directive.`
func optOutBailout(sourceFile *ast.SourceFile, directive *ast.Node) CompilerBailout {
	return CompilerBailout{
		Category: CompilerBailoutCategoryOptOut,
		Stage:    CompilerStageProgram,
		Reason:   "Skipped due to '" + directive.AsExpressionStatement().Expression.Text() + "' directive.",
		Range:    tokenRange(sourceFile, directive),
	}
}

// The patterns `findProgramSuppressions` builds from its defaults: no `eslintSuppressionRules`
// option, so `DEFAULT_ESLINT_SUPPRESSIONS`, and `flowSuppressions` on. Next hands the plugin no
// options at all, and a config that sets either is an unmodelled option the configuration reader
// already answers as undecided.
//
// The rule names are joined into the pattern unescaped, as upstream joins them; neither default
// holds a character a regular expression reads specially.
var (
	suppressedRules         = `(react-hooks/exhaustive-deps|react-hooks/rules-of-hooks)`
	disableNextLinePattern  = regexp.MustCompile(`eslint-disable-next-line ` + suppressedRules)
	disablePattern          = regexp.MustCompile(`eslint-disable ` + suppressedRules)
	enablePattern           = regexp.MustCompile(`eslint-enable ` + suppressedRules)
	flowSuppressionPattern  = regexp.MustCompile(`\$(FlowFixMe\w*|FlowExpectedError|FlowIssue)\[react\-rule`)
	eslintSuppressionReason = "React Compiler has skipped optimizing this component because one or more React " +
		"ESLint rules were disabled"
	flowSuppressionReason = "React Compiler has skipped optimizing this component because one or more React " +
		"rule violations were reported by Flow"
)

// suppressionRangeNotClosing is the end of a suppression that runs to the end of the file.
const suppressionRangeNotClosing = -1

// suppressionRange is one suppression, upstream's `SuppressionRange`.
type suppressionRange struct {
	disable comments.Comment
	// enableEnd is where the suppression ends, or suppressionRangeNotClosing.
	enableEnd int
	reason    string
}

// suppressionsAffecting returns the suppressions upstream's `filterSuppressionsThatAffectFunction`
// keeps for a function.
//
// # A block `eslint-disable` covers the whole file, whatever follows it
//
// `findProgramSuppressions` closes each range in the same iteration that opens it, so a later
// `eslint-enable` comment finds no open range and is never paired. A block disable therefore has no
// end, and the filter's two arms between them accept every function in the file: one starting before
// the comment and one starting after it. That is upstream's behaviour, and
// `error.invalid-unclosed-eslint-suppression.js` is its record: every function in the file bails.
//
// A next-line disable is its own end, so it affects only a function whose range strictly holds the
// comment. One on the line before a function sits outside it and affects nothing.
//
// # Where a function starts
//
// Upstream compares Babel's `node.start`, the function's first token. A TypeScript node's `Pos()`
// includes the trivia before it, so a comment just above the function would fall inside; the first
// token is read instead.
func suppressionsAffecting(
	sourceFile *ast.SourceFile,
	node *ast.Node,
	fileComments []comments.Comment,
) []CompilerBailout {
	var ranges []suppressionRange
	for _, comment := range fileComments {
		value := commentValue(comment)
		// One comment at a time, in upstream's order of tests, each able to overwrite what the one
		// before it set, because the range is opened and closed within the same comment.
		var opened *suppressionRange
		if disableNextLinePattern.MatchString(value) {
			opened = &suppressionRange{
				disable:   comment,
				enableEnd: comment.Range.End(),
				reason:    eslintSuppressionReason,
			}
		}
		if opened == nil && flowSuppressionPattern.MatchString(value) {
			opened = &suppressionRange{disable: comment, enableEnd: comment.Range.End(), reason: flowSuppressionReason}
		}
		if disablePattern.MatchString(value) {
			if opened == nil {
				opened = &suppressionRange{enableEnd: suppressionRangeNotClosing}
			}
			opened.disable = comment
			opened.reason = eslintSuppressionReason
		}
		if opened != nil && opened.reason == eslintSuppressionReason && enablePattern.MatchString(value) {
			opened.enableEnd = comment.Range.End()
		}
		if opened != nil {
			ranges = append(ranges, *opened)
		}
	}

	functionStart := scanner.GetTokenPosOfNode(node, sourceFile, false)
	functionEnd := node.End()
	var bailouts []CompilerBailout
	for _, suppression := range ranges {
		disableStart := suppression.disable.Range.Pos()
		holdsTheEnable := suppression.enableEnd == suppressionRangeNotClosing || suppression.enableEnd < functionEnd
		spansTheFunction := suppression.enableEnd == suppressionRangeNotClosing || suppression.enableEnd > functionEnd
		if (disableStart > functionStart && holdsTheEnable) || (disableStart < functionStart && spansTheFunction) {
			bailouts = append(bailouts, CompilerBailout{
				Category: CompilerBailoutCategorySuppression,
				Stage:    CompilerStageProgram,
				Reason:   suppression.reason,
				Range:    suppression.disable.Range,
			})
		}
	}
	return bailouts
}

// commentValue is a comment's text without its delimiters, which is Babel's `comment.value`.
func commentValue(comment comments.Comment) string {
	if comment.IsBlock {
		return strings.TrimSuffix(strings.TrimPrefix(comment.Text, "/*"), "*/")
	}
	return strings.TrimPrefix(comment.Text, "//")
}

// tokenRange is a node's range from its first token, which is where upstream's locations start.
func tokenRange(sourceFile *ast.SourceFile, node *ast.Node) core.TextRange {
	return core.NewTextRange(scanner.GetTokenPosOfNode(node, sourceFile, false), node.End())
}
