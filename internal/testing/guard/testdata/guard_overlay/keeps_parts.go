package guard_overlay

import (
	"crypto/sha256"
	"strconv"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// KeepsParts claims TypeReach Shapes and keeps a part of each project file whose types moved, how many statements it
// has, which a shape holds, so the scan admits it. The probe's overlay makes the part of the file's text, and the scan
// must refuse the rule.
var KeepsParts = rule.Rule[rule.NoOptions]{
	Name:             "guard-overlay/keeps-parts",
	NeedsTypeChecker: true,
	TypeReach:        rule.TypeReachShapes,
	ProgramReads:     rule.ReadsOtherFiles,
	ProgramFingerprint: func(rule.Program, rule.Given[rule.NoOptions]) [sha256.Size]byte {
		return [sha256.Size]byte{1}
	},
	AnswerKept: func(_ rule.Context, _ rule.Given[rule.NoOptions], asked []byte) ([sha256.Size]byte, bool) {
		return sha256.Sum256(asked), true
	},
	Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
		kept := ruleContext.KeptParts
		if kept == nil {
			return nil
		}
		for _, sourceFile := range kept.Moved() {
			part := []byte(strconv.Itoa(len(sourceFile.Statements.Nodes)))
			kept.Keep(sourceFile, part)
		}
		return nil
	},
}
