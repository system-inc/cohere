package structure

import (
	"crypto/sha256"
	"strconv"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/high_level_intermediate_representation"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/react"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/next_configuration"
	"github.com/system-inc/cohere/policy"
)

// The rule's messages, one handle per kind of reason it reports, whose wording lives in
// `policy/messages/react-component-no-compiler-bailout.json`.
var (
	reactComponentNoCompilerBailoutTodoText = policy.MessageOf(
		"structure/react-component-no-compiler-bailout",
		"compilerTodo",
	)
	reactComponentNoCompilerBailoutOptOutText = policy.MessageOf(
		"structure/react-component-no-compiler-bailout",
		"compilerOptOut",
	)
	reactComponentNoCompilerBailoutSuppressionText = policy.MessageOf(
		"structure/react-component-no-compiler-bailout",
		"compilerSuppression",
	)
)

// reactComponentNoCompilerBailoutCoveredNotePrefix opens the note a validator's reason records, the react-hooks rule
// that reports it after it, once for each function bailing for it.
const reactComponentNoCompilerBailoutCoveredNotePrefix = "bailout covered by "

// ReactComponentNoCompilerBailout reports a component or hook React Compiler gives up on, at its name, with the
// compiler's own reason, for the reasons no other rule reports.
//
//	valid:   function Receipt(properties) { const total = properties.compute(); return <p>{total}</p>; }
//	invalid: function Receipt(properties) { try { ... } finally { ... } return <p>{total}</p>; }   a Todo construct
//	invalid: function Receipt(properties) { 'use no memo'; return <p>{properties.total}</p>; }     the opt-out
//
// The compiler compiles a component or hook whole or not at all, and a function it skips renders with none of the
// memoization it would have added, silently: the build passes and nothing says so. A redundant useMemo rule is sound
// only where the compiler compiles, so a skipped function is one the memoization rules can't help either.
//
// # Whose finding a bailout is
//
// The verdict is hir.Compilation's, which keeps upstream's earliest-stage reasons. This rule reports the three kinds
// only it would report: a construct the compiler hasn't implemented (upstream's `Todo`), an opt-out directive
// (`'use no memo'`, `'use no forget'`), and a comment suppressing react-hooks/exhaustive-deps or
// react-hooks/rules-of-hooks. A bailout a validator causes is already an error under that validator's react-hooks
// rule, so this records it as covered by that rule, a note naming the rule for each function bailing for it, and
// never reports it twice: each bailout has one owning rule (#4b337jk). A function bailing for both kinds is reported
// for its own kinds alone.
//
// # Where it is silent
//
//   - The compiler off for the file, by next.config or by next_configuration.ReactCompilerFor's per-file reading,
//     as in a project with no next.config or a file importing `server-only`: the verdict is NotConsidered.
//   - A module only server components import (next_configuration.ServerComponentsOnly), which ReactCompilerFor
//     reads On because it reads one file, while Next compiles it only for the server, where the compiler never runs.
//   - A function infer mode doesn't compile, and a compiled one.
//   - An undecided verdict, which is a gap, never a finding: it is named at the function with the verdict's reason
//     (rule.Context.CompilationUndecided), so the account lists every function the rule couldn't judge.
//
// # What it reads
//
// The verdict reads next.config and the files it spreads, and ServerComponentsOnly reads the program's import graph,
// so the rule declares ReadsCompilerOptions, ReadsModuleResolution and ReadsOtherFiles, and its program fingerprint
// holds both readings. Everything else the verdict reads is the file and its checker, which the findings key holds.
//
// Where the project sits is read only when the plugin's `sources` name part of its path, an absolute source above
// all: ReactCompilerFor matches each against a file's absolute name, as the plugin does. So the rule declares no
// ReadsFileLocation, which would key every file on the root and walk a copied project again, and its fingerprint
// folds in next_configuration.ReactCompilerLocation, the path the answers turn on, only when there is one (#5esed6j).
//
// # No fix
//
// Rewriting a construct the compiler hasn't implemented changes what the function does, and an opt-out or a
// suppression is the author's decision to undo.
var ReactComponentNoCompilerBailout = rule.Rule[rule.NoOptions]{
	Name: "structure/react-component-no-compiler-bailout",

	// The verdict reads every function through the file's checker.
	NeedsTypeChecker: true,
	// next.config and what it spreads, and the import graph, all reached through the project's tsconfig. Where the
	// project sits is in the program fingerprint, and only when the reactCompiler plugin's `sources` read it.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles,
	ProgramFingerprint: reactComponentNoCompilerBailoutFingerprint,

	// A file the compiler never sees is declined.
	NoListener: rule.NoListenerDeclinesIrrelevantFiles,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.Program == nil || ruleContext.SourceFile == nil {
			return nil
		}
		reactCompiler := next_configuration.ReactCompilerFor(ruleContext.Program, ruleContext.SourceFile)
		if reactCompiler.State == next_configuration.ReactCompilerOff ||
			next_configuration.ServerComponentsOnly(ruleContext.Program, ruleContext.SourceFile) {
			return nil
		}
		judge := func(node *ast.Node) {
			reactComponentNoCompilerBailoutJudge(ruleContext, node)
		}
		return rule.Listeners{
			ast.KindFunctionDeclaration: judge,
			ast.KindFunctionExpression:  judge,
			ast.KindArrowFunction:       judge,
		}
	},
}

// reactComponentNoCompilerBailoutJudge reports function when the compiler compiles it as a root and gives up on it
// for a reason this rule owns, records each validator's rule that covers a reason of its, and names an undecided
// verdict as a gap.
func reactComponentNoCompilerBailoutJudge(ruleContext rule.Context, function *ast.Node) {
	if !react.IsCompilationRoot(function) && !reactComponentNoCompilerBailoutIsMemoCallback(function) {
		return
	}
	verdict := high_level_intermediate_representation.Compilation(ruleContext, ruleContext.Program, function)
	name := reactComponentNoCompilerBailoutNameOf(function)
	switch verdict.State {
	case high_level_intermediate_representation.CompilationUndecided:
		ruleContext.CompilationUndecided(name, verdict.Reasons[0].Reason)
		return
	case high_level_intermediate_representation.CompilationBailed:
	default:
		return
	}

	var owned []high_level_intermediate_representation.CompilerBailout
	covers := map[string]bool{}
	for _, reason := range verdict.Reasons {
		if _, isOwned := reactComponentNoCompilerBailoutTextOf(reason.Category); isOwned {
			owned = append(owned, reason)
			continue
		}
		cover := reactComponentNoCompilerBailoutCoverOf(reason.Category)
		if !covers[cover] {
			covers[cover] = true
			ruleContext.Note(reactComponentNoCompilerBailoutCoveredNotePrefix + cover)
		}
	}
	if len(owned) == 0 {
		return
	}
	// Every reason in owned has a message, or the loop above would have left it out.
	text, _ := reactComponentNoCompilerBailoutTextOf(owned[0].Category)
	ruleContext.ReportNode(name, rule.Message{
		Id: text.Id,
		Description: text.Render(map[string]string{
			"name":    reactComponentNoCompilerBailoutNameText(name),
			"reasons": reactComponentNoCompilerBailoutReasons(ruleContext.SourceFile, owned),
		}),
	})
}

// reactComponentNoCompilerBailoutTextOf is the message a reason this rule reports is reported under, and false for a
// reason it doesn't report. Every reason but these three is a validator's, which its own react-hooks rule reports.
func reactComponentNoCompilerBailoutTextOf(
	category high_level_intermediate_representation.CompilerBailoutCategory,
) (policy.MessageHandle, bool) {
	switch category {
	case high_level_intermediate_representation.CompilerBailoutCategoryTodo:
		return reactComponentNoCompilerBailoutTodoText, true
	case high_level_intermediate_representation.CompilerBailoutCategoryOptOut:
		return reactComponentNoCompilerBailoutOptOutText, true
	case high_level_intermediate_representation.CompilerBailoutCategorySuppression:
		return reactComponentNoCompilerBailoutSuppressionText, true
	}
	return policy.MessageHandle{}, false
}

// reactComponentNoCompilerBailoutIsMemoCallback says whether function is a callback handed to `memo` or
// `forwardRef` that no root holds, which upstream compiles and the infer gate doesn't reach, so its verdict is
// undecided and named as a gap.
func reactComponentNoCompilerBailoutIsMemoCallback(function *ast.Node) bool {
	call := react.SkipParenthesesUpward(function)
	if call == nil || call.Kind != ast.KindCallExpression {
		return false
	}
	return react.MemoOrForwardRefCallbackOf(function) == function && react.CompilationRootOf(function) == nil
}

// reactComponentNoCompilerBailoutCoverOf is the react-hooks rule that reports a validator's reason, by the
// validator's category. A category no validator names, which hir.Compilation never puts in a bailed verdict, is
// named by itself.
func reactComponentNoCompilerBailoutCoverOf(
	category high_level_intermediate_representation.CompilerBailoutCategory,
) string {
	for _, validator := range high_level_intermediate_representation.CompilationValidators() {
		if validator.Category == category {
			return validator.Rule
		}
	}
	return category.String()
}

// reactComponentNoCompilerBailoutNameOf is where a function is reported: its own name, or the variable it
// initializes, or the function itself when it has neither, as a memo callback has.
func reactComponentNoCompilerBailoutNameOf(function *ast.Node) *ast.Node {
	if name := function.Name(); name != nil {
		return name
	}
	if parent := react.SkipParenthesesUpward(function); parent != nil && parent.Kind == ast.KindVariableDeclaration {
		if name := parent.Name(); name != nil {
			return name
		}
	}
	return function
}

// reactComponentNoCompilerBailoutNameText is how a message names the function: its name, or a stand-in when the
// report sits on the function itself.
func reactComponentNoCompilerBailoutNameText(name *ast.Node) string {
	if name.Kind == ast.KindIdentifier {
		return name.Text()
	}
	return "this function"
}

// reactComponentNoCompilerBailoutReasons is the compiler's reasons as a message lists them, each with the line it
// points at, in the verdict's order.
func reactComponentNoCompilerBailoutReasons(
	sourceFile *ast.SourceFile,
	reasons []high_level_intermediate_representation.CompilerBailout,
) string {
	written := make([]string, 0, len(reasons))
	for _, reason := range reasons {
		line, _ := scanner.GetLineAndCharacterOfPosition(sourceFile, reason.Range.Pos())
		written = append(written, strings.TrimSuffix(reason.Reason, ".")+" (line "+strconv.Itoa(line+1)+")")
	}
	return strings.Join(written, "; ")
}

// reactComponentNoCompilerBailoutFingerprint is the rule's program fingerprint: the configuration reader's, and, where
// next.config turns the compiler on, which modules only the server holds. A file's verdict reads those two beyond
// the file and its checker, so an edit to next.config or to what it spreads, or one that moves a module into a
// browser bundle or out of one, moves this, and any other edit replays. Where `sources` name part of the project's
// path, the path they name is in it too, so a copy of the project elsewhere walks again; otherwise a copy replays.
func reactComponentNoCompilerBailoutFingerprint(
	program rule.Program,
	options rule.Given[rule.NoOptions],
) [sha256.Size]byte {
	hash := sha256.New()
	configuration := next_configuration.ReactCompilerFingerprint(program)
	hash.Write(configuration[:])
	// With the compiler off for the project every file is declined before the graph is asked, so it isn't read.
	if next_configuration.ReactCompilerOf(program).State != next_configuration.ReactCompilerOff {
		serverComponents := next_configuration.ServerComponentsOnlyFingerprint(program)
		hash.Write(serverComponents[:])
		if location := next_configuration.ReactCompilerLocation(program); location != "" {
			hash.Write([]byte("location\x00" + location))
		}
	}
	var fingerprint [sha256.Size]byte
	copy(fingerprint[:], hash.Sum(nil))
	return fingerprint
}
