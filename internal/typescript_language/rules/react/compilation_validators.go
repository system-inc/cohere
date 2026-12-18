package react

import (
	"strconv"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	hir "github.com/system-inc/cohere/internal/typescript_language/ecmascript/high_level_intermediate_representation"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// The default-on validators' findings, shared by each rule's own report and by hir.Compilation (#7c2y6ad).
//
// hir.Compilation's verdict on a function holds whether upstream's default-on validators pass it, and the port's
// answer to that is what these rules find. The rules report as they walk, so nothing held their answer per
// function; judging again for the verdict would run each analysis twice on every file a verdict is asked in. So
// each of these rules runs its own listeners over the file once, into a file cache entry, and reports from it,
// and the verdict reads the same entry. Whichever asks first pays, once per file, and the rule's findings are the
// ones it reported before.
//
// The entry is keyed by the rule alone, since none of these rules reads its options (none calls Given.Read): one
// entry serves the rule's configured run and the verdict's unconfigured one. A rule that comes to read an option
// would have to key its entry by it, or the verdict would read the findings of whichever ran first.

// validatorFindings is one validator rule's run over one file: what it reported, and whether it declined the
// file by registering no listener, which the walk counts.
type validatorFindings struct {
	diagnostics []rule.Diagnostic
	notes       []string
	declined    bool
}

// validatorFindingsCacheKeyPrefix keys a rule's findings for the file in the file cache.
const validatorFindingsCacheKeyPrefix = "react.validatorFindings:"

// shareCompilationValidators makes each default-on validator rule report from its shared findings and hands
// hir.Compilation the same findings per root. It runs in the package's init, before the rules are registered,
// so the catalog holds the shared run.
func shareCompilationValidators() {
	Configuration.Run = sharedValidatorRun(Configuration)
	UnsupportedSyntax.Run = sharedValidatorRun(UnsupportedSyntax)
	UseMemo.Run = sharedValidatorRun(UseMemo)
	RulesOfHooks.Run = sharedValidatorRun(RulesOfHooks)
	Immutability.Run = sharedValidatorRun(Immutability)
	Globals.Run = sharedValidatorRun(Globals)
	IncompatibleLibrary.Run = sharedValidatorRun(IncompatibleLibrary)
	Refs.Run = sharedValidatorRun(Refs)
	SetStateInRender.Run = sharedValidatorRun(SetStateInRender)
	PreserveManualMemoization.Run = sharedValidatorRun(PreserveManualMemoization)
}

// sharedValidatorRun is subject's Run made to report from its shared findings, and registers the findings with
// hir.Compilation.
func sharedValidatorRun[Options any](
	subject rule.Rule[Options],
) func(rule.Context, rule.Given[Options]) rule.Listeners {
	run := subject.Run
	traits := rule.Traits{Name: subject.Name, ProgramReads: subject.ProgramReads}
	hir.RegisterCompilationValidatorFailures(subject.Name,
		func(ruleContext rule.Context, program rule.Program, root *ast.Node) ([]hir.CompilerBailout, string) {
			findings := validatorFindingsFor(ruleContext, program, traits, rule.Given[Options]{}, run)
			return failuresInRoot(traits.Name, findings, root)
		})
	return func(ruleContext rule.Context, options rule.Given[Options]) rule.Listeners {
		findings := validatorFindingsFor(ruleContext, nil, traits, options, run)
		for _, note := range findings.notes {
			ruleContext.Note(note)
		}
		for _, diagnostic := range findings.diagnostics {
			ruleContext.Report(diagnostic)
		}
		if findings.declined {
			return nil
		}
		return rule.Listeners{ast.KindSourceFile: func(*ast.Node) {
			// The findings are reported already. The listener stands for the rule having looked at the file,
			// which the walk counts apart from a rule that declined it.
		}}
	}
}

// validatorFindingsFor runs a validator rule's own listeners over the file once and keeps what it reports.
//
// askingProgram is nil when the rule itself asks, which reads the program through its own context as it always
// has. A verdict asking for it hands in the asking rule's Program, and the rule reads it under its own
// declaration (rule.ViewProgramUnder): the one that reads it at all, react-hooks/unsupported-syntax, reads the
// compiler options and the default library, which every findings key holds, so a rule asking for a verdict
// inherits no read it must declare. Its notes are kept and given back by the rule's own run, so a verdict asked
// first records none under the asking rule.
func validatorFindingsFor[Options any](
	ruleContext rule.Context,
	askingProgram rule.Program,
	traits rule.Traits,
	options rule.Given[Options],
	run func(rule.Context, rule.Given[Options]) rule.Listeners,
) validatorFindings {
	return rule.Cached(ruleContext.FileCache, validatorFindingsCacheKeyPrefix+traits.Name, func() validatorFindings {
		findings := validatorFindings{}
		validatorContext := ruleContext
		if askingProgram != nil {
			validatorContext.Program = rule.ViewProgramUnder(askingProgram, traits)
		}
		validatorContext.Report = func(diagnostic rule.Diagnostic) {
			findings.diagnostics = append(findings.diagnostics, diagnostic)
		}
		validatorContext.RecordNote = func(key string) {
			findings.notes = append(findings.notes, key)
		}
		listeners := run(validatorContext, options)
		if len(listeners) == 0 {
			findings.declined = true
			return findings
		}
		walkValidatorListeners(ruleContext.SourceFile.AsNode(), listeners)
		return findings
	})
}

// walkValidatorListeners visits every node of the file in the order the walk does (program.fileDispatcher.walk),
// calling the listener for its kind.
func walkValidatorListeners(node *ast.Node, listeners rule.Listeners) {
	if node == nil {
		return
	}
	if listener, isListening := listeners[node.Kind]; isListening {
		listener(node)
	}
	node.ForEachChild(func(child *ast.Node) bool {
		walkValidatorListeners(child, listeners)
		return false
	})
}

// failuresInRoot is each finding inside root, as a failure of the validator. Upstream lowers a function nested
// in root as part of it, so a finding in one fails root.
//
// react-hooks/config reports a type configuration at its import, outside every function, while upstream fails
// each function that reads the import: the port doesn't pin that finding to a function, so it is a gap for
// every root in the file. Any other rule's finding outside root is about another function or module code, which
// upstream doesn't compile.
func failuresInRoot(ruleName string, findings validatorFindings, root *ast.Node) ([]hir.CompilerBailout, string) {
	sourceFile := ast.GetSourceFileOfNode(root)
	start := scanner.GetTokenPosOfNode(root, sourceFile, false)
	var failures []hir.CompilerBailout
	for _, diagnostic := range findings.diagnostics {
		if diagnostic.Range.Pos() >= start && diagnostic.Range.End() <= root.End() {
			failures = append(failures, hir.CompilerBailout{
				Reason: diagnostic.Message.Description,
				Range:  diagnostic.Range,
			})
			continue
		}
		if ruleName == Configuration.Name {
			line, _ := scanner.GetECMALineAndByteOffsetOfPosition(sourceFile, diagnostic.Range.Pos())
			return nil, ruleName + " reports a type configuration on line " + strconv.Itoa(line+1) +
				", outside every function, and the port doesn't pin which functions it fails"
		}
	}
	return failures, ""
}
