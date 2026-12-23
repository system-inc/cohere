package guard_overlay

import (
	"crypto/sha256"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// ReadsManifest claims TypeReach Shapes and reads an installed package's package.json while judging, whose version its
// program fingerprint holds, so the scan admits it. The probe's overlay takes that version out of the fingerprint, and
// the scan must refuse the rule.
var ReadsManifest = rule.Rule[rule.NoOptions]{
	Name:             "guard-overlay/reads-manifest",
	NeedsTypeChecker: true,
	TypeReach:        rule.TypeReachShapes,
	ProgramReads:     rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles,
	ProgramFingerprint: func(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
		return sha256.Sum256([]byte(rule.InstalledPackageVersion(program, "/node_modules/effect")))
	},
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		return rule.Listeners{
			ast.KindSourceFile: func(*ast.Node) {
				if rule.InstalledPackageVersion(ruleContext.Program, "/node_modules/effect") == "" {
					ruleContext.Note("guard-overlay/not-installed")
				}
			},
		}
	},
}
