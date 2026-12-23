package guard_overlay

import (
	"crypto/sha256"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// ReadsEveryFile claims TypeReach Shapes, has a program fingerprint, and reads every file of the program while judging,
// by its nodes, and no declaration the checker hands back. The scan admits it, and must refuse it when the probe's
// overlay reads those files' text instead, off the program or off the disk.
var ReadsEveryFile = rule.Rule[rule.NoOptions]{
	Name:             "guard-overlay/reads-every-file",
	NeedsTypeChecker: true,
	TypeReach:        rule.TypeReachShapes,
	ProgramReads:     rule.ReadsOtherFiles,
	ProgramFingerprint: func(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
		return everyFilesText(program, rule.Given[rule.NoOptions]{})
	},
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		return rule.Listeners{
			ast.KindSourceFile: func(*ast.Node) {
				for _, sourceFile := range ruleContext.Program.SourceFiles() {
					if len(sourceFile.Statements.Nodes) == 0 {
						ruleContext.Note("guard-overlay/empty-file")
					}
				}
			},
		}
	},
}
