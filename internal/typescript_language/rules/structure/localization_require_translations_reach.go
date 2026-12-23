package structure

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
	"github.com/system-inc/cohere/policy"
)

// useTranslationsModule is the module Structure declares its translations hook in, as every file imports it.
const useTranslationsModule = "@structure/source/localization/hooks/useTranslations"

// useTranslationsName is the hook that module declares, which reads the locale's words into the shape of a
// translations object's defaults.
const useTranslationsName = "useTranslations"

// translationsBindingName is the one name a useTranslations result is bound to.
const translationsBindingName = "translations"

// transparentExpressions are the wrappers that leave a value as it was: parentheses, `as`, `satisfies` and `!`.
const transparentExpressions = ast.OEKParentheses | ast.OEKAssertions

// The rule's messages, one handle per id, whose wording lives in
// `policy/messages/typescript/localization-require-translations-reach.json`.
var (
	localizationRequireTranslationsReachNotNamedText = policy.MessageOf(
		"structure/localization-require-translations-reach",
		"translationsNotNamed",
	)
	localizationRequireTranslationsReachNotBoundText = policy.MessageOf(
		"structure/localization-require-translations-reach",
		"translationsNotBound",
	)
	localizationRequireTranslationsReachAliasedText = policy.MessageOf(
		"structure/localization-require-translations-reach",
		"translationsAliased",
	)
	localizationRequireTranslationsReachSectionAliasedText = policy.MessageOf(
		"structure/localization-require-translations-reach",
		"sectionAliased",
	)
)

// localizationRequireTranslationsReachMessage is a finding under one of the rule's messages, naming the binding, or
// naming nothing where the result has no binding to name.
func localizationRequireTranslationsReachMessage(text policy.MessageHandle, name string) rule.Message {
	var values map[string]string
	if name != "" {
		values = map[string]string{"name": name}
	}
	return rule.Message{Id: text.Id, Description: text.Render(values)}
}

// LocalizationRequireTranslationsReach holds Structure's one spelling for reading words: a useTranslations result is
// bound to `translations`, and each word is read from it by reach, `translations.<Section>.<key>`.
//
//	valid:   const translations = useTranslations(PageTranslations);   title={translations.Page.title}
//	invalid: const words = useTranslations(PageTranslations);          bound to another name
//	invalid: const { Page } = useTranslations(PageTranslations);       never bound to translations
//	invalid: const pageTranslations = translations.Page;               a section aliased
//
// A word read by reach carries its provenance: any line that shows it says which section and key it comes from, and
// a search for the key finds every place it is shown. A section bound to a shorter name, `tableTranslations`, loses
// that, and two spellings for the same read then drift apart.
//
// # By symbol
//
// A call is Structure's hook when its callee resolves, through an import's alias when it is one, to a function named
// useTranslations declared in the file the program's `paths` map `@structure/source/localization/hooks/useTranslations`
// to. A project that doesn't map it has no such hook and is not judged, and a look-alike of the same name declared
// anywhere else is a call like any other. A read is of the result when its root identifier resolves to a variable
// whose initializer is that call, so a shadowing parameter of the same name is not the result.
//
// # What is reported
//
//   - the call bound to a name other than `translations`, on the name;
//   - the call read without a name of its own, destructured or reached into inline, on the call;
//   - a variable holding the result itself under another name, on that name;
//   - a variable, or one element of a destructuring, holding a section: a value reached from the result whose type is
//     an object rather than a word. A word bound to a name of its own is not a section and is left alone, and so is
//     a section handed to a call or a property, since that names no second spelling in this scope.
//
// Each wrapper that leaves a value as it was, parentheses, `as`, `satisfies` and `!`, is read through on both sides.
//
// # Known limits
//
// A file that never writes `useTranslations` is declined before a node is visited, since every route to the hook, a
// renamed import and a namespace import included, writes the name. A module that re-exports the hook under another
// name is missed by that, and fails open. Only a variable's declaration is judged, so an assignment to an existing
// `let` is not. Structure's server-side getTranslations is not judged: the ask named the hook.
//
// # No fix
//
// A rename reaches every line that reads the binding, and an alias's reads each become a longer reach, so the author
// makes the change.
var LocalizationRequireTranslationsReach = rule.Rule[rule.NoOptions]{
	Name: "structure/localization-require-translations-reach",

	// The hook is known by the function a call resolves to, and a section by the type a reach answers.
	NeedsTypeChecker: true,
	// The hook's declaration must sit in the file the program's `paths`, a compiler option, map its module to.
	ProgramReads: rule.ReadsCompilerOptions,
	TypeReach:    rule.TypeReachShapes,

	// A file that never writes the hook's name is declined.
	NoListener: rule.NoListenerDeclinesIrrelevantFiles,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.Program == nil || ruleContext.SourceFile == nil {
			return nil
		}
		if !strings.Contains(ruleContext.SourceFile.Text(), useTranslationsName) {
			return nil
		}
		return rule.Listeners{
			ast.KindCallExpression: func(node *ast.Node) {
				localizationRequireTranslationsReachCheckCall(ruleContext, node)
			},
			ast.KindVariableDeclaration: func(node *ast.Node) {
				localizationRequireTranslationsReachCheckAlias(ruleContext, node)
			},
		}
	},
}

// localizationRequireTranslationsReachCheckCall reports a call to Structure's hook whose result is not bound to
// `translations`.
func localizationRequireTranslationsReachCheckCall(ruleContext rule.Context, call *ast.Node) {
	if !isStructureUseTranslationsCall(ruleContext, call) {
		return
	}
	held := call
	for held.Parent != nil && ast.IsOuterExpression(held.Parent, transparentExpressions) {
		held = held.Parent
	}
	declaration := held.Parent
	if declaration == nil || declaration.Kind != ast.KindVariableDeclaration ||
		declaration.AsVariableDeclaration().Initializer != held || !ast.IsIdentifier(declaration.Name()) {
		ruleContext.ReportNode(call, localizationRequireTranslationsReachMessage(
			localizationRequireTranslationsReachNotBoundText,
			"",
		))
		return
	}
	if declaration.Name().Text() != translationsBindingName {
		ruleContext.ReportNode(declaration.Name(), localizationRequireTranslationsReachMessage(
			localizationRequireTranslationsReachNotNamedText,
			declaration.Name().Text(),
		))
	}
}

// localizationRequireTranslationsReachCheckAlias reports a variable that holds the useTranslations result under
// another name, or a section of it.
func localizationRequireTranslationsReachCheckAlias(ruleContext rule.Context, declaration *ast.Node) {
	initializer := declaration.AsVariableDeclaration().Initializer
	if initializer == nil {
		return
	}
	reach := ast.SkipOuterExpressions(initializer, transparentExpressions)
	root, depth := reach, 0
	for ast.IsAccessExpression(root) {
		root = ast.SkipOuterExpressions(root.Expression(), transparentExpressions)
		depth++
	}
	if !ast.IsIdentifier(root) || !isTranslationsResult(ruleContext, root) {
		return
	}
	name := declaration.Name()
	if ast.IsIdentifier(name) {
		switch {
		case depth == 0:
			ruleContext.ReportNode(name, localizationRequireTranslationsReachMessage(
				localizationRequireTranslationsReachAliasedText,
				name.Text(),
			))
		case isTranslationsSection(ruleContext, reach):
			ruleContext.ReportNode(name, localizationRequireTranslationsReachMessage(
				localizationRequireTranslationsReachSectionAliasedText,
				name.Text(),
			))
		}
		return
	}
	if name == nil || !ast.IsBindingPattern(name) {
		return
	}
	for _, element := range name.AsBindingPattern().Elements.Nodes {
		elementName := element.Name()
		if elementName == nil || !ast.IsIdentifier(elementName) {
			continue
		}
		if isTranslationsSection(ruleContext, elementName) {
			ruleContext.ReportNode(elementName, localizationRequireTranslationsReachMessage(
				localizationRequireTranslationsReachSectionAliasedText,
				elementName.Text(),
			))
		}
	}
}

// isStructureUseTranslationsCall says whether a call's callee resolves, through an import's alias when it is one, to
// the function Structure declares as useTranslations in the file the program's `paths` map its module to.
func isStructureUseTranslationsCall(ruleContext rule.Context, call *ast.Node) bool {
	if call == nil || call.Kind != ast.KindCallExpression {
		return false
	}
	callee := ast.SkipOuterExpressions(call.AsCallExpression().Expression, transparentExpressions)
	switch {
	case ast.IsIdentifier(callee):
	case callee.Kind == ast.KindPropertyAccessExpression:
		callee = callee.Name()
	default:
		return false
	}
	symbol := ruleContext.TypeChecker.GetSymbolAtLocation(callee)
	if symbol != nil && symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		symbol = checker.SkipAlias(symbol, ruleContext.TypeChecker)
	}
	if symbol == nil || symbol.Name() != useTranslationsName {
		return false
	}
	for _, declaration := range symbol.Declarations() {
		if declaration.Kind == ast.KindFunctionDeclaration &&
			mapped_module.IsDeclaredIn(ruleContext.Program, useTranslationsModule, declaration) {
			return true
		}
	}
	return false
}

// isTranslationsResult says whether an identifier resolves to a variable whose initializer is a call to Structure's
// useTranslations, read through the wrappers that leave a value as it was.
func isTranslationsResult(ruleContext rule.Context, identifier *ast.Node) bool {
	symbol := ruleContext.TypeChecker.GetSymbolAtLocation(identifier)
	if symbol == nil || symbol.ValueDeclaration() == nil ||
		symbol.ValueDeclaration().Kind != ast.KindVariableDeclaration {
		return false
	}
	initializer := symbol.ValueDeclaration().AsVariableDeclaration().Initializer
	if initializer == nil {
		return false
	}
	return isStructureUseTranslationsCall(ruleContext, ast.SkipOuterExpressions(initializer, transparentExpressions))
}

// isTranslationsSection says whether a value reached from the translations result is a section, an object of words,
// rather than a word: its type is an object. A word is a string or a string branded as a template, neither of which
// is an object type.
func isTranslationsSection(ruleContext rule.Context, node *ast.Node) bool {
	return type_checking.IsObjectType(ruleContext.TypeChecker.GetTypeAtLocation(node))
}
