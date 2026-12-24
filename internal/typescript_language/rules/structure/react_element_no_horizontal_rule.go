package structure

import (
	"crypto/sha256"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
	"github.com/system-inc/cohere/policy"
)

// reactElementNoHorizontalRuleText is the rule's message, whose wording lives in
// `policy/messages/typescript/react-element-no-horizontal-rule.json`.
var reactElementNoHorizontalRuleText = policy.MessageOf("structure/react-element-no-horizontal-rule", "noHrElement")

// horizontalRuleModule is the module the rule sends a file to.
const horizontalRuleModule = "@structure/source/components/layout/HorizontalRule"

func messageNoHorizontalRuleElement() rule.Message {
	return rule.Message{
		Id:          reactElementNoHorizontalRuleText.Id,
		Description: reactElementNoHorizontalRuleText.Render(nil),
	}
}

// ReactElementNoHorizontalRule flags a raw <hr> element outside HorizontalRule's implementation, in a project that can
// import HorizontalRule (mapped_module.CanImport).
//
//	valid:   <HorizontalRule />
//	valid:   an <hr> inside components/layout/HorizontalRule.tsx
//	invalid: <hr />
var ReactElementNoHorizontalRule = rule.Rule[rule.NoOptions]{
	Name: "structure/react-element-no-horizontal-rule",
	// FileContextFor reads the file's path from the project root, which reads where the tsconfig sits, and whether the
	// program can import the component reads its `paths` and whether a file is there.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsOtherFiles,
	ProgramFingerprint: horizontalRuleFingerprint,
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		fileContext := FileContextFor(ruleContext.SourceFile.FileName().AsString(), ruleContext.FilePathFromRoot())
		if fileContext.IsHorizontalRuleComponentFile {
			return nil
		}
		return intrinsicElementListeners(ruleContext, "hr", horizontalRuleModule, messageNoHorizontalRuleElement())
	},
}

// horizontalRuleFingerprint is the rule's program fingerprint: whether the program can import HorizontalRule.
func horizontalRuleFingerprint(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
	return mapped_module.CanImportFingerprint(program, []string{horizontalRuleModule})
}
