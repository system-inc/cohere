package guard_overlay

import (
	"crypto/sha256"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// FingerprintsText claims TypeReach Shapes, reads the nodes of other files' declarations, and reads the text of every
// file in its program fingerprint alone, so the scan admits it. A hash of a file's text moves whenever the file does.
// The probe's overlay reads that text while judging, and the scan must refuse it.
var FingerprintsText = rule.Rule[rule.NoOptions]{
	Name:               "guard-overlay/fingerprints-text",
	NeedsTypeChecker:   true,
	TypeReach:          rule.TypeReachShapes,
	ProgramReads:       rule.ReadsOtherFiles,
	ProgramFingerprint: everyFilesText,
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		return rule.Listeners{
			ast.KindIdentifier: func(node *ast.Node) {
				if isDeclaredWithABody(ruleContext, node) {
					ruleContext.Note("guard-overlay/declaration-with-a-body")
				}
			},
		}
	},
}

// isDeclaredWithABody reads another file's declaration by its nodes, a body among them.
func isDeclaredWithABody(ruleContext rule.Context, node *ast.Node) bool {
	symbol := ruleContext.TypeChecker.GetSymbolAtLocation(node)
	if symbol == nil {
		return false
	}
	for _, declaration := range symbol.Declarations() {
		if declaration.Body() != nil {
			return true
		}
	}
	return false
}

// everyFilesText is a hash of the text of every file of the program.
func everyFilesText(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
	hash := sha256.New()
	for _, sourceFile := range program.SourceFiles() {
		hash.Write([]byte(sourceFile.Text()))
	}
	var fingerprint [sha256.Size]byte
	copy(fingerprint[:], hash.Sum(nil))
	return fingerprint
}
