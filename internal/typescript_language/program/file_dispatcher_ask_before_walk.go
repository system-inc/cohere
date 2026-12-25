package program

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// askBeforeWalk hands ask the Context of subject on sourceFile before the file is dispatched, for a question that
// decides whether the file is walked at all. The Context reads the program, the settings and, through ReadEachFile,
// every file on its owner. It holds no checker, so the caller must hold none either, and it can't report. It is good
// only until ask returns. It says who asks as the walk's own does, so the rule is held to its Guards here too.
//
// A panic in ask, a reader's among them, is returned as subject's crash on the file rather than raised: no dispatch is
// around it to contain it. The question then has no answer, so the caller walks the file, and records nothing of it.
func (dispatcher *fileDispatcher) askBeforeWalk(
	sourceFile *ast.SourceFile,
	subject rule.Entry,
	resolution settings.Resolved,
	ask func(ruleContext rule.Context),
) *RuleCrash {
	slot := dispatcher.slotFor(subject.Name)
	ruleContext := rule.Context{
		SourceFile:           sourceFile,
		ByteOrderMark:        dispatcher.graph.ByteOrderMarkOf(sourceFile),
		Program:              slot.programView.Point(dispatcher.graph.Program, sourceFile, subject.Traits),
		RuleSettings:         dispatcher.graph.RuleSettingsFor(resolution),
		Asking:               &subject.Traits,
		ComponentFingerprint: dispatcher.componentFingerprint,
	}
	if subject.NeedsTypeChecker && dispatcher.reads != nil {
		ruleContext.ReadFiles = func(reads *rule.FileReads) { dispatcher.reads.awaitUnheld(reads, subject.Name) }
	}
	containment := ruleContainment{ruleName: subject.Name, fileName: sourceFile.FileName().AsString()}
	func() {
		defer slot.programView.Release()
		defer containment.recoverPanic()
		ask(ruleContext)
	}()
	return containment.crash
}
