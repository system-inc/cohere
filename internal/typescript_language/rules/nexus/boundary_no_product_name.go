package nexus

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/system-inc/cohere/internal/text_rules/product_names"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// The rule's four messages, whose wording lives in `policy/messages/typescript/boundary-no-product-name.json`, one for
// each place a product's name can stand.
var (
	productNameInNameText     = policy.MessageOf("nexus/boundary-no-product-name", "productNameInName")
	productNameInFileNameText = policy.MessageOf("nexus/boundary-no-product-name", "productNameInFileName")
	productNameInCommentText  = policy.MessageOf("nexus/boundary-no-product-name", "productNameInComment")
	productNameInStringText   = policy.MessageOf("nexus/boundary-no-product-name", "productNameInString")
)

// BoundaryNoProductName refuses a product's name in a shared library's own names, file names, comments and strings
// (#4de1x11, Kirk's ruling on #1ddjmw7). Nexus, Base and Structure are shared by the projects of Phi, Connected, ahra
// and Loom, so none of them names a product: an example takes a neutral name, `ExampleApi` or `example.com`, and what
// a product owns lives in its own project. The rule is on in the library sets of Nexus, Base and Structure alone, so a
// product's own project names it freely. Phi's nexus-project is not among them: it is Phi's own library, shared
// between Phi's api and www, and Kirk's ruling names Nexus, Base and Structure.
//
//	valid:   export class ExampleApi {}
//	valid:   export const goldenGap = 'gap-phi'          (lowercase phi is the golden ratio)
//	valid:   export const isConnected = true             (the bare word connected is ordinary English)
//	invalid: export class PhiApi {}
//	invalid: // Mirrors the Phi backend's validation.
//	invalid: export const signal = 'ahra-signal: own-child'
//	invalid: export const home = 'https://www.phi.health'
//	invalid: AhraClient.ts
//
// What names a product is policy/ProductNames.json's, read through internal/text_rules/product_names: a product's
// words, case-sensitive and whole, as a name's words are cut, and its domains. A comment and a string are cut into
// tokens first, each read as a name is, whole only where no letter of any script touches it, so Vietnamese `Phiên`
// never reads as Phi. Nothing is masked: a backticked `PhiApi` in a doc comment is still the library naming a
// product, as a quoted one in a string is, and an example is neutralized rather than quoted. A string's escapes are
// blanked first, so `'\nPhi'` reads `Phi`. The generated-code marker
// is the one comment not read, as every comment rule leaves it.
//
// A name is judged where nexus/consistency-no-replaced-word judges one, through the same ownership
// (declared_name_ownership.go), so a reference or a member of an External type is never the library's to rename. A
// quoted key is a string, judged once as one. Every string, template text, regular expression and JSX text is read,
// import specifiers included, since a library importing a product's package names it. A file's name is read as the
// file-name rules read it, where the run hands the project root.
//
// A JSON file a program holds is data and is not read, told by its script kind. No file is skipped by its name,
// translations included. Copy a ruling still has to settle carries a declared off or a reasoned disable naming its
// task, never a carve-out in the rule. No fix: a neutral name is the author's to choose.
var BoundaryNoProductName = rule.Rule[ProjectRootOptions]{
	Name:             "nexus/boundary-no-product-name",
	NeedsTypeChecker: true,
	ProgramReads:     rule.ReadsCompilerOptions | rule.ReadsDefaultLibrary | rule.ReadsModuleResolution,
	TypeReach:        rule.TypeReachShapes,
	Run: func(ruleContext rule.Context, options rule.Given[ProjectRootOptions]) rule.Listeners {
		// A JSON file the program holds, imported under `resolveJsonModule`, is data, never the library's own
		// TypeScript source, so none of its keys or values is read: Nexus's HTML character references hold
		// `"Phi": "Φ"`, the entity's own name. It is told by its script kind, never by its name.
		if ruleContext.SourceFile != nil && ast.IsJsonSourceFile(ruleContext.SourceFile) {
			return nil
		}
		ownership := newDeclaredNameOwnership(ruleContext, ruleContext.FilePathFromRoot())
		judgeName := func(node *ast.Node) {
			// A quoted key is a string, read once by the string listener.
			if node.Kind == ast.KindStringLiteral {
				return
			}
			name := declaredNameText(node)
			finding, found := product_names.Policy.Find(name)
			if !found {
				return
			}
			property, declared := ownership.declares(node, name)
			if !declared || !ownership.confirms(node, property) {
				return
			}
			ruleContext.ReportRange(rule.TokenRange(ruleContext.SourceFile, node), rule.Message{
				Id: productNameInNameText.Id,
				Description: productNameInNameText.Render(map[string]string{
					"name":    name,
					"product": finding.Product.Product,
				}),
			})
		}
		listeners := declaredNameListeners(judgeName)
		judgeString := func(node *ast.Node) {
			reportProductNamesInText(
				ruleContext,
				rule.TokenRange(ruleContext.SourceFile, node),
				productNameInStringText,
				blankEscapes,
			)
		}
		for _, kind := range []ast.Kind{
			ast.KindStringLiteral,
			ast.KindNoSubstitutionTemplateLiteral,
			ast.KindTemplateHead,
			ast.KindTemplateMiddle,
			ast.KindTemplateTail,
			ast.KindRegularExpressionLiteral,
			ast.KindJsxText,
		} {
			listeners[kind] = judgeString
		}
		judgeComments := func(*ast.Node) { reportProductNamesInComments(ruleContext) }
		listeners[ast.KindSourceFile] = judgeComments

		settings, configured := options.Read()
		if !configured || ruleContext.SourceFile == nil {
			// No root was handed in, so a folder of someone else's inside the project cannot be told from the
			// checkout's own folders, as nexus/consistency-no-abbreviated-file-name declines then too.
			return listeners
		}
		fileName, words, judged := typeScriptFileNameWords(
			settings.ProjectRoot,
			ruleContext.SourceFile.FileName().AsString(),
		)
		if !judged {
			return listeners
		}
		finding, found := product_names.Policy.FindInWords(registeredRuleNames().WithoutRuleName(words))
		if !found {
			return listeners
		}
		listeners[ast.KindSourceFile] = func(node *ast.Node) {
			ruleContext.ReportRange(node.Loc.WithEnd(node.Loc.Pos()), rule.Message{
				Id: productNameInFileNameText.Id,
				Description: productNameInFileNameText.Render(map[string]string{
					"fileName": fileName,
					"product":  finding.Product.Product,
				}),
			})
			judgeComments(node)
		}
		return listeners
	},
}

// reportProductNamesInText reports each product the source text in textRange names, at the token or domain that names
// it. The raw text is read, so each finding's offset is its offset in the file; blank, when given, first blanks what
// is no prose there, keeping every offset.
func reportProductNamesInText(
	ruleContext rule.Context,
	textRange core.TextRange,
	message policy.MessageHandle,
	blank func(string) string,
) {
	text := ruleContext.SourceFile.Text()[textRange.Pos():textRange.End()]
	if blank != nil {
		text = blank(text)
	}
	for _, found := range product_names.Policy.FindInText(text) {
		start := textRange.Pos() + found.Offset
		ruleContext.ReportRange(core.NewTextRange(start, start+len(found.Text)), rule.Message{
			Id: message.Id,
			Description: message.Render(map[string]string{
				"text":    found.Text,
				"product": found.Product.Product,
			}),
		})
	}
}

// reportProductNamesInComments reports each product a comment names, through the comment reading
// nexus/consistency-no-shouting reads: its comment runs, the generated-code marker left out, and each comment's body
// without its delimiters. Nothing in a body is masked, since a quoted product
// name in a library's comment is still the library naming it.
func reportProductNamesInComments(ruleContext rule.Context) {
	if ruleContext.SourceFile == nil {
		return
	}
	for _, run := range commentRuns(ruleContext) {
		for _, comment := range run {
			body, bodyStart := commentBody(comment)
			start := comment.Range.Pos() + bodyStart
			reportProductNamesInText(ruleContext, core.NewTextRange(start, start+len(body)), productNameInCommentText,
				nil)
		}
	}
}

// blankEscapes is a string's or a regular expression's raw text with each escape blanked to spaces, one per byte, so
// `'\nPhi'` reads its word as `Phi` and never `nPhi`, and `/^ahra\s/` as `ahra`. An escape is a backslash and
// the character after it, a hexadecimal escape's two digits and a Unicode escape's four or its braced code point
// included. The text the escape stands for is never put back: what a string spells by escapes alone is not read.
func blankEscapes(text string) string {
	if !strings.Contains(text, "\\") {
		return text
	}
	blanked := []byte(text)
	for index := 0; index < len(blanked); index++ {
		if blanked[index] != '\\' || index+1 >= len(blanked) {
			continue
		}
		end := index + 2
		switch blanked[index+1] {
		case 'x':
			end = min(len(blanked), index+4)
		case 'u':
			if index+2 < len(blanked) && blanked[index+2] == '{' {
				closing := strings.IndexByte(text[index:], '}')
				if closing > 0 {
					end = index + closing + 1
				}
			} else {
				end = min(len(blanked), index+6)
			}
		}
		for position := index; position < end; position++ {
			blanked[position] = ' '
		}
		index = end - 1
	}
	return string(blanked)
}
