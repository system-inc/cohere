package structure

import (
	"crypto/sha256"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/jsx"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
	"github.com/system-inc/cohere/policy"
)

// reactElementNoAnchorText is the rule's message, whose wording lives in
// `policy/messages/typescript/react-element-no-anchor.json`.
var reactElementNoAnchorText = policy.MessageOf("structure/react-element-no-anchor", "noAnchorElement")

// linkModule is the module the rule sends a file to.
const linkModule = "@structure/source/components/navigation/Link"

func messageNoAnchorElement() rule.Message {
	return rule.Message{Id: reactElementNoAnchorText.Id, Description: reactElementNoAnchorText.Render(nil)}
}

// ReactElementNoAnchor flags a raw <a> element outside the Link component's own implementation, in a project that can
// import Link (mapped_module.CanImport). Anywhere else an <a> is the way to write a link.
//
//	valid:   <Link href="/about">About</Link>
//	valid:   an <a> inside components/navigation/Link.tsx
//	invalid: <a href="/about">About</a>
var ReactElementNoAnchor = rule.Rule[rule.NoOptions]{
	Name: "structure/react-element-no-anchor",
	// FileContextFor reads the file's path from the project root, which reads where the tsconfig sits, and whether the
	// program can import the component reads its `paths` and whether a file is there.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsOtherFiles,
	ProgramFingerprint: linkFingerprint,
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		fileContext := FileContextFor(ruleContext.SourceFile.FileName().AsString(), ruleContext.FilePathFromRoot())
		if fileContext.IsLinkComponentFile {
			return nil
		}
		return intrinsicElementListeners(ruleContext, "a", linkModule, messageNoAnchorElement())
	},
}

// linkFingerprint is the rule's program fingerprint: whether the program can import Link.
func linkFingerprint(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
	return mapped_module.CanImportFingerprint(program, []string{linkModule})
}

// intrinsicElementListeners reports every opening element with the given intrinsic tag name, in a program that can
// import the module that holds the component to use instead.
//
// Two rules share this because they are the same rule with two nouns, and the shared version is
// what stops them drifting: the next intrinsic element somebody bans should get the same treatment
// of self-closing elements and the same handling of the name node rather than a third
// implementation that handles one of them differently.
//
// Both JSX opening forms are listened to. A `<hr />` is a JsxSelfClosingElement and never produces
// a JsxOpeningElement, so a rule listening only to the latter is silent on the shape `<hr>` is
// almost always written in. That asymmetry is the same class of miss as no-var's loop forms.
func intrinsicElementListeners(
	ruleContext rule.Context,
	tagName string,
	module string,
	message rule.Message,
) rule.Listeners {
	report := func(node *ast.Node, name *ast.Node) {
		// The name is compared as text and required to be a plain identifier. An intrinsic element
		// is lowercase and unqualified by definition, so a member-expression name (`<Foo.a />`) or
		// a namespaced one is a component reference rather than the HTML tag, and reporting it
		// would flag code that never emits an <a> at all.
		if name == nil || name.Kind != ast.KindIdentifier || name.Text() != tagName {
			return
		}
		// Asked last, so a file with no such element asks nothing outside itself.
		if !mapped_module.CanImport(ruleContext.Program, module) {
			return
		}
		ruleContext.ReportNode(node, message)
	}

	return rule.Listeners{
		ast.KindJsxOpeningElement: func(node *ast.Node) {
			tagName, _ := jsx.ElementParts(node)
			report(node, tagName)
		},
		ast.KindJsxSelfClosingElement: func(node *ast.Node) {
			tagName, _ := jsx.ElementParts(node)
			report(node, tagName)
		},
	}
}
