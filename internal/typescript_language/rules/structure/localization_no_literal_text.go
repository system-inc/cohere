package structure

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/system-inc/cohere/internal/text"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/jsx"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/property"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/test_material"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
	"github.com/system-inc/cohere/policy"
)

// notificationsModule is the module Structure declares its notifications provider in, as every file imports it.
const notificationsModule = "@structure/source/components/notifications/NotificationsProvider"

// addNotificationName is the member of that provider's context that shows a notification, handed the notification's
// properties as an object.
const addNotificationName = "addNotification"

// localizationNoLiteralTextNames are the attribute and property names whose value a person reads, the rule's own,
// which the `names` option extends.
var localizationNoLiteralTextNames = []string{
	"title",
	"label",
	"content",
	"description",
	"placeholder",
	"alt",
	"aria-label",
	"tooltip",
	"heading",
	"buttonText",
	"emptyMessage",
}

// LocalizationNoLiteralTextOptions extends the names the rule reads.
type LocalizationNoLiteralTextOptions struct {
	// Names are more attribute and property names whose value a person reads, judged as the rule's own are: as a JSX
	// attribute, and as a key of the object handed to Structure's addNotification.
	Names []string `json:"names"`
}

// decodeLocalizationNoLiteralTextOptions is the rule's options as the config wrote them, refused where a name is
// empty or holds whitespace, since neither is an attribute or a key anyone writes, so a config listing one fails to
// load naming the entry rather than reading nothing more.
func decodeLocalizationNoLiteralTextOptions(raw []byte) (LocalizationNoLiteralTextOptions, error) {
	decoded, decodeError := rule.DecodeOptionsInto[LocalizationNoLiteralTextOptions]()(raw)
	if decodeError != nil {
		return decoded, decodeError
	}
	for index, name := range decoded.Names {
		if name == "" || strings.IndexFunc(name, text.IsWhitespace) >= 0 {
			return decoded, fmt.Errorf(
				"names[%d] is %q, which is no attribute or property name: each entry is a name written as a JSX "+
					"attribute or an object's key, with no whitespace",
				index,
				name,
			)
		}
	}
	return decoded, nil
}

// The rule's messages, one handle per id, whose wording lives in
// `policy/messages/typescript/localization-no-literal-text.json`.
var (
	localizationNoLiteralTextChildText = policy.MessageOf(
		"structure/localization-no-literal-text",
		"literalChild",
	)
	localizationNoLiteralTextAttributeText = policy.MessageOf(
		"structure/localization-no-literal-text",
		"literalAttribute",
	)
	localizationNoLiteralTextNotificationText = policy.MessageOf(
		"structure/localization-no-literal-text",
		"literalNotification",
	)
)

// LocalizationNoLiteralText refuses English written into a place a person reads, in a TSX file of a project that
// reads its words through Structure's translations.
//
//	valid:   <h1>{translations.Page.title}</h1>
//	valid:   <Card title={untranslated('Stripe')} />                 a brand, the same in every language
//	valid:   <span>{count} / {total}</span>                          no letters
//	invalid: <h1>Welcome</h1>
//	invalid: <Input placeholder="Search" />
//	invalid: notifications.addNotification({ title: 'Saved' })
//
// # Positions
//
//   - JSX text children, and an expression container among an element's children, except an intrinsic `<script>`'s
//     or `<style>`'s and those of Next's script component, imported by default from `next/script`, whose children
//     are code a page runs;
//   - a JSX attribute named in the rule's list, title, label, content, description, placeholder, alt, aria-label,
//     tooltip, heading, buttonText and emptyMessage, which the `names` option extends, on an element or a
//     component alike;
//   - a key of the same list in the object literal handed to Structure's addNotification, known by symbol: the
//     callee resolves to the member of that name declared in the file the program's `paths` map
//     `@structure/source/components/notifications/NotificationsProvider` to. Structure declares no dialog entry
//     point that takes an object, since a dialog is a component whose attributes are read as any element's are.
//
// # What a position's value is read as
//
// A string literal, a template literal with no substitutions, and a template literal whose own text has a letter
// are reported where they hold a letter. The value is read through what leaves a word in place: parentheses, `as`,
// `satisfies` and `!`, both branches of a conditional, both sides of `||`, `??` and `+`, the right side of `&&`,
// and each substitution of a template. Anything else is not a literal, so it is not this rule's to judge: a read
// from a useTranslations result by reach, `translations.Page.title`; a call, Nexus's `untranslated('Stripe')` for a
// brand or a code name among them; an identifier; an element. A call is never read into, since what it answers is
// not its arguments: `value.toLocaleString('en-US')` and `name.replace('Icon', 'Glyph')` hold letters that are code.
//
// JSX text and a JSX attribute's string are read decoded, as JSX renders them, so `&nbsp;` and `&middot;` are no
// letters and `&eacute;` is one. A string with no letter, `/`, `·`, `%` or `100`, is said the same in every
// language and is left alone.
//
// # Which programs
//
// Only a program that reads its words through Structure: one whose `paths` map
// `@structure/source/localization/hooks/useTranslations` to a file in the program. A project without it has no
// translations to read a word from, and isn't judged. Only `.tsx` and `.jsx` files hold the positions.
//
// Test material, by test_material.IsTestMaterial, the one notion every rule asks, isn't judged: a test
// (`Slot.Test.tsx`, a tier's `Dialog.WebBrowser.Test.tsx`), a web browser test's scenes file
// (`Dialog.WebBrowser.Scenes.tsx`), and any file in a `tests` folder below the project root (#bkzsp8p, Kirk, Dec 18).
// Its JSX is a fixture the test runner renders and the test asserts on, and no person reads it.
//
// # Not a port of react/jsx-no-literals
//
// That rule reads JSX text and string literals in JSX, and has no attribute list, no notification position and no
// notion of a word read from translations. This one is a rule of our own.
//
// # No fix
//
// A word needs a key and a translation in every locale, which only a person writes.
var LocalizationNoLiteralText = rule.Rule[LocalizationNoLiteralTextOptions]{
	Name: "structure/localization-no-literal-text",

	// The notification position is known by the member a call resolves to.
	NeedsTypeChecker: true,
	// Whether the program reads words through Structure is where its `paths` map the hook, a compiler option, and
	// whether a file sits there, a read of the program's other files. The notification member's declaration must sit
	// in the file the `paths` map its module to, which is compiler options alone.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsOtherFiles,
	ProgramFingerprint: localizationNoLiteralTextFingerprint,
	TypeReach:          rule.TypeReachShapes,

	// A file that holds no JSX, and every file of a program that doesn't read words through Structure, is declined.
	NoListener: rule.NoListenerDeclinesIrrelevantFiles,

	Run: func(ruleContext rule.Context, options rule.Given[LocalizationNoLiteralTextOptions]) rule.Listeners {
		names := slices.Clone(localizationNoLiteralTextNames)
		if settings, hasSettings := options.Read(); hasSettings {
			names = append(names, settings.Names...)
		}
		if ruleContext.SourceFile == nil || ruleContext.Program == nil {
			return nil
		}
		// Test material's JSX is a fixture the runner renders and the test asserts on, and no person reads it, so it
		// costs its path test and nothing more.
		if test_material.IsTestMaterial(
			ruleContext.SourceFile.FileName().AsString(),
			ruleContext.FilePathFromRoot(),
			ruleContext.TestsRoutes(),
		) {
			return nil
		}
		if !FileContextFor(ruleContext.SourceFile.FileName().AsString(), ruleContext.FilePathFromRoot()).IsReactFile {
			return nil
		}
		if !mapped_module.ProgramHas(ruleContext.Program, useTranslationsModule) {
			return nil
		}
		scriptNames := localizationNoLiteralTextScriptNames(ruleContext.SourceFile)
		return rule.Listeners{
			ast.KindJsxText: func(node *ast.Node) {
				if isScriptChild(node, scriptNames) {
					return
				}
				localizationNoLiteralTextCheckJsxText(ruleContext, node)
			},
			ast.KindJsxExpression: func(node *ast.Node) {
				if node.Parent == nil ||
					(node.Parent.Kind != ast.KindJsxElement && node.Parent.Kind != ast.KindJsxFragment) {
					return
				}
				if isScriptChild(node, scriptNames) {
					return
				}
				localizationNoLiteralTextCheckValue(ruleContext, node.AsJsxExpression().Expression,
					localizationNoLiteralTextMessage(localizationNoLiteralTextChildText, ""))
			},
			ast.KindJsxAttribute: func(node *ast.Node) {
				localizationNoLiteralTextCheckAttribute(ruleContext, node, names)
			},
			ast.KindCallExpression: func(node *ast.Node) {
				localizationNoLiteralTextCheckNotification(ruleContext, node, names)
			},
		}
	},
}

// nextScriptModule is Next's script component's module, whose children are code a page runs, as a `<script>`'s are.
const nextScriptModule = "next/script"

// localizationNoLiteralTextScriptNames are the local names a file binds Next's script component to, each default
// import of `next/script`. The tag is read by that name, with no checker: a component's local name is an import's,
// and nothing in a JSX tag's scope shadows it.
func localizationNoLiteralTextScriptNames(sourceFile *ast.SourceFile) map[string]bool {
	names := map[string]bool{}
	for _, declaration := range imports.Declarations(sourceFile) {
		if name, imported := imports.LocalNameOfDefaultImport(declaration, nextScriptModule); imported {
			names[name] = true
		}
	}
	return names
}

// isScriptChild says whether a child sits directly in an element whose children are code rather than text a person
// reads: an intrinsic `<script>` or `<style>`, or Next's script component.
func isScriptChild(child *ast.Node, scriptNames map[string]bool) bool {
	element := child.Parent
	if element == nil || element.Kind != ast.KindJsxElement {
		return false
	}
	tagName, _ := jsx.ElementParts(element.AsJsxElement().OpeningElement)
	return jsx.IsIntrinsicElementNamed(tagName, "script") || jsx.IsIntrinsicElementNamed(tagName, "style") ||
		(ast.IsIdentifier(tagName) && scriptNames[tagName.Text()])
}

// localizationNoLiteralTextFingerprint is the rule's program fingerprint: the path of each file Structure's
// useTranslations module maps to, since whether one sits there is all the rule reads of it.
func localizationNoLiteralTextFingerprint(
	program rule.Program,
	_ rule.Given[LocalizationNoLiteralTextOptions],
) [sha256.Size]byte {
	return mapped_module.FilesFingerprint(program, []string{useTranslationsModule})
}

// localizationNoLiteralTextMessage is a finding under one of the rule's messages, naming the attribute or key, or
// naming nothing for a child.
func localizationNoLiteralTextMessage(text policy.MessageHandle, name string) rule.Message {
	var values map[string]string
	if name != "" {
		values = map[string]string{"name": name}
	}
	return rule.Message{Id: text.Id, Description: text.Render(values)}
}

// localizationNoLiteralTextCheckJsxText reports JSX text that holds a letter, on the text without the whitespace
// around it.
func localizationNoLiteralTextCheckJsxText(ruleContext rule.Context, node *ast.Node) {
	// JSX text carries its whitespace as text, so the node's own range is its raw text, entities uncooked, with no
	// trivia before it.
	start := node.Pos()
	raw := ruleContext.SourceFile.Text()[start:node.End()]
	if !holdsLetter(text.UnescapeStringLiteralText(raw)) {
		return
	}
	trimmedStart := len(raw) - len(strings.TrimLeftFunc(raw, text.IsWhitespace))
	trimmedEnd := len(strings.TrimRightFunc(raw, text.IsWhitespace))
	ruleContext.ReportRange(
		core.NewTextRange(start+trimmedStart, start+trimmedEnd),
		localizationNoLiteralTextMessage(localizationNoLiteralTextChildText, ""),
	)
}

// localizationNoLiteralTextCheckAttribute reports the value of a JSX attribute named in the list that holds a literal
// with a letter.
func localizationNoLiteralTextCheckAttribute(ruleContext rule.Context, attribute *ast.Node, names []string) {
	name, named := jsx.AttributeName(attribute)
	if !named || !slices.Contains(names, name) {
		return
	}
	initializer := attribute.AsJsxAttribute().Initializer
	if initializer == nil {
		return
	}
	message := localizationNoLiteralTextMessage(localizationNoLiteralTextAttributeText, name)
	switch initializer.Kind {
	case ast.KindStringLiteral:
		// JSX renders an attribute's string decoded, as it does JSX text.
		if holdsLetter(text.UnescapeStringLiteralText(initializer.Text())) {
			ruleContext.ReportNode(initializer, message)
		}
	case ast.KindJsxExpression:
		localizationNoLiteralTextCheckValue(ruleContext, initializer.AsJsxExpression().Expression, message)
	}
}

// localizationNoLiteralTextCheckNotification reports each key in the list, in the object literal handed to Structure's
// addNotification, whose value holds a literal with a letter.
func localizationNoLiteralTextCheckNotification(ruleContext rule.Context, call *ast.Node, names []string) {
	if ruleContext.TypeChecker == nil {
		return
	}
	arguments := call.AsCallExpression().Arguments
	if arguments == nil || len(arguments.Nodes) == 0 {
		return
	}
	notification := ast.SkipOuterExpressions(arguments.Nodes[0], transparentExpressions)
	if notification == nil || notification.Kind != ast.KindObjectLiteralExpression {
		return
	}
	if !isStructureAddNotificationCall(ruleContext, call) {
		return
	}
	for _, member := range notification.AsObjectLiteralExpression().Properties.Nodes {
		if member.Kind != ast.KindPropertyAssignment {
			continue
		}
		key, hasKey := property.Name(member.Name(), property.Named|property.Quoted)
		if !hasKey || !slices.Contains(names, key) {
			continue
		}
		localizationNoLiteralTextCheckValue(ruleContext, member.AsPropertyAssignment().Initializer,
			localizationNoLiteralTextMessage(localizationNoLiteralTextNotificationText, key))
	}
}

// isStructureAddNotificationCall says whether a call's callee resolves to the member Structure's notifications
// provider declares as addNotification, in the file the program's `paths` map its module to.
func isStructureAddNotificationCall(ruleContext rule.Context, call *ast.Node) bool {
	callee := ast.SkipOuterExpressions(call.AsCallExpression().Expression, transparentExpressions)
	switch {
	case ast.IsIdentifier(callee):
	case callee.Kind == ast.KindPropertyAccessExpression:
		callee = callee.Name()
	default:
		return false
	}
	if callee.Text() != addNotificationName {
		// The member is called by its own name, `notifications.addNotification(...)`. A binding destructured from the
		// hook's result is a local of the file rather than the member, and react-hook-no-destructuring refuses it, so
		// it is not followed, and the name decides before the checker is asked.
		return false
	}
	symbol := ruleContext.TypeChecker.GetSymbolAtLocation(callee)
	if symbol != nil && symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		symbol = checker.SkipAlias(symbol, ruleContext.TypeChecker)
	}
	if symbol == nil || symbol.Name() != addNotificationName {
		return false
	}
	for _, declaration := range symbol.Declarations() {
		if mapped_module.IsDeclaredIn(ruleContext.Program, notificationsModule, declaration) {
			return true
		}
	}
	return false
}

// localizationNoLiteralTextCheckValue reports each literal with a letter that a position's value reads as, through
// what leaves a word in place.
func localizationNoLiteralTextCheckValue(ruleContext rule.Context, value *ast.Node, message rule.Message) {
	if value == nil {
		return
	}
	read := ast.SkipOuterExpressions(value, transparentExpressions)
	switch read.Kind {
	case ast.KindStringLiteral, ast.KindNoSubstitutionTemplateLiteral:
		if holdsLetter(read.Text()) {
			ruleContext.ReportNode(read, message)
		}
	case ast.KindTemplateExpression:
		template := read.AsTemplateExpression()
		templateText := template.Head.Text()
		for _, span := range template.TemplateSpans.Nodes {
			templateText += span.AsTemplateSpan().Literal.Text()
		}
		if holdsLetter(templateText) {
			ruleContext.ReportNode(read, message)
		}
		for _, span := range template.TemplateSpans.Nodes {
			localizationNoLiteralTextCheckValue(ruleContext, span.AsTemplateSpan().Expression, message)
		}
	case ast.KindConditionalExpression:
		conditional := read.AsConditionalExpression()
		localizationNoLiteralTextCheckValue(ruleContext, conditional.WhenTrue, message)
		localizationNoLiteralTextCheckValue(ruleContext, conditional.WhenFalse, message)
	case ast.KindBinaryExpression:
		binary := read.AsBinaryExpression()
		switch binary.OperatorToken.Kind {
		case ast.KindAmpersandAmpersandToken:
			localizationNoLiteralTextCheckValue(ruleContext, binary.Right, message)
		case ast.KindBarBarToken, ast.KindQuestionQuestionToken, ast.KindPlusToken:
			localizationNoLiteralTextCheckValue(ruleContext, binary.Left, message)
			localizationNoLiteralTextCheckValue(ruleContext, binary.Right, message)
		}
	}
}

// holdsLetter says whether a text holds a letter in any script, which is what makes it a word a language says its
// own way. Digits, punctuation, symbols and whitespace are said the same in every language.
func holdsLetter(value string) bool {
	return strings.IndexFunc(value, unicode.IsLetter) >= 0
}
