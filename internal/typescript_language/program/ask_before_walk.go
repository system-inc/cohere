package program

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// askBeforeWalk stands in for @system_cohere_types's until it lands.
func (dispatcher *fileDispatcher) askBeforeWalk(
	sourceFile *ast.SourceFile,
	subject rule.Entry,
	resolution settings.Resolved,
	ask func(ruleContext rule.Context),
) *RuleCrash {
	containment := ruleContainment{ruleName: subject.Name, fileName: sourceFile.FileName().AsString()}
	func() {
		defer containment.recoverPanic()
		shapeOf := func(fileName string) string { return dispatcher.graph.Shapes[fileName].Syntax }
		ask(rule.Context{
			SourceFile:   sourceFile,
			Program:      rule.ViewProgramToFingerprint(dispatcher.graph.Program, shapeOf, subject.Traits),
			RuleSettings: dispatcher.graph.RuleSettingsFor(resolution),
			ReadFiles: func(reads *rule.FileReads) {
				part := dispatcher.reads
				part.reading.mutex.Lock()
				defer part.reading.mutex.Unlock()
				part.reading.ask(reads, subject.Name)
				for !reads.Ended() {
					if part.reading.homeFiles[part.worker] == nil || !part.serveLocked() {
						part.reading.changed.Wait()
					}
				}
			},
		})
	}()
	return containment.crash
}
