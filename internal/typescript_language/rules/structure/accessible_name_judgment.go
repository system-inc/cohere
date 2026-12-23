package structure

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/jsx"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
)

// accessibleNameJudgment judges the controls of one file.
type accessibleNameJudgment struct {
	ruleContext rule.Context
	// program is the rule's own view of it, handed in so the rule that declares the read is the one that makes it.
	program    rule.Program
	components []AccessibleNameComponent
	reader     accessibleWordsReader
	// known is what each component's name in this file was found to be, since a page draws the same one many times.
	known map[*ast.Symbol]knownComponent
}

// knownComponent is the listed component a name was found to be, or that it is none.
type knownComponent struct {
	component AccessibleNameComponent
	isListed  bool
}

// check judges one element, given the node that writes its tag and attributes.
func (judgment accessibleNameJudgment) check(opening *ast.Node) {
	tagName, attributes := jsx.ElementParts(opening)
	component, isControl := judgment.controlOf(opening)
	if !isControl {
		return
	}
	if hasSpreadAttribute(attributes) || ariaHiddenOf(attributes) != ariaHiddenNever {
		return
	}
	element := opening
	if opening.Kind == ast.KindJsxOpeningElement {
		element = opening.Parent
	}
	if attributeNamed(attributes, "asChild") != nil && judgment.holdsControl(element) {
		return
	}
	words := max(judgment.nameOf(attributes, component, element), judgment.reader.children(element))
	if parent := element.Parent; parent != nil && parent.Kind == ast.KindJsxElement {
		parentTagName, parentAttributes := jsx.ElementParts(openingOf(parent))
		if attributeNamed(parentAttributes, "asChild") != nil {
			if hasSpreadAttribute(parentAttributes) {
				return
			}
			parentComponent, _ := judgment.componentOf(parentTagName)
			words = max(words, judgment.nameOf(parentAttributes, parentComponent, element))
		}
	}
	if !jsx.IsIntrinsicElementNamed(tagName, "a") &&
		(attributeNamed(attributes, "id") != nil || isInsideLabel(element)) {
		words = max(words, accessibleWordsUnknown)
	}
	switch words {
	case accessibleWordsUnknown:
		judgment.ruleContext.Note(accessibleNameUnknownNote)
	case accessibleWordsNone:
		nameProperties := component.NameProperties
		if component.nameNeedsEmpty && whileEmpty(element, accessibleWordsSaid) != accessibleWordsSaid {
			// None of them would name it as it is written.
			nameProperties = nil
		}
		judgment.ruleContext.ReportNode(tagName, accessibleNameMessage(
			judgment.ruleContext.NodeText(tagName),
			nameProperties,
		))
	}
}

// controlOf says whether an element is a button or a link, and which listed component it is where it is one.
func (judgment accessibleNameJudgment) controlOf(opening *ast.Node) (AccessibleNameComponent, bool) {
	tagName, attributes := jsx.ElementParts(opening)
	if tagName == nil {
		return AccessibleNameComponent{}, false
	}
	if jsx.IsIntrinsicElementNamed(tagName, "a") {
		return AccessibleNameComponent{}, attributeNamed(attributes, "href") != nil
	}
	if jsx.IsIntrinsicElementNamed(tagName, "button") {
		return AccessibleNameComponent{}, true
	}
	return judgment.componentOf(tagName)
}

// holdsControl says whether one of an element's own children is a control, which is then judged itself.
func (judgment accessibleNameJudgment) holdsControl(element *ast.Node) bool {
	for _, child := range elementChildren(element) {
		if _, isControl := judgment.controlOf(openingOf(child)); isControl {
			return true
		}
	}
	return false
}

// nameOf is the name attributes give the element they are drawn on: one of the three that name any element, or one of
// the component's own.
func (judgment accessibleNameJudgment) nameOf(
	attributes *ast.Node,
	component AccessibleNameComponent,
	element *ast.Node,
) accessibleWords {
	own := judgment.reader.attributes(attributes, component.NameProperties)
	if component.nameNeedsEmpty {
		own = whileEmpty(element, own)
	}
	return max(judgment.reader.attributes(attributes, accessibleNameAttributes), own)
}

// whileEmpty is what a property says where it names an element only while nothing is inside it: all it says where
// nothing is written there, none where an element or text is, and no more than unknown where a value is, which may draw
// nothing, or where the element draws its child in its place.
func whileEmpty(element *ast.Node, words accessibleWords) accessibleWords {
	_, attributes := jsx.ElementParts(openingOf(element))
	if attributeNamed(attributes, "asChild") != nil || attributeNamed(attributes, "children") != nil {
		return min(words, accessibleWordsUnknown)
	}
	said := words
	for _, child := range elementChildren(element) {
		switch {
		case child.Kind == ast.KindJsxText && child.AsJsxText().ContainsOnlyTriviaWhiteSpaces:
		case child.Kind == ast.KindJsxExpression:
			said = min(said, accessibleWordsUnknown)
		default:
			return accessibleWordsNone
		}
	}
	return said
}

// isInsideLabel says whether an element sits inside a `label`, whose words name the control it holds.
func isInsideLabel(element *ast.Node) bool {
	for ancestor := element.Parent; ancestor != nil; ancestor = ancestor.Parent {
		if ancestor.Kind == ast.KindJsxElement {
			if tagName, _ := jsx.ElementParts(openingOf(ancestor)); jsx.IsIntrinsicElementNamed(tagName, "label") {
				return true
			}
		}
	}
	return false
}

// componentOf is the listed component a tag names, by the module and export its symbol comes from.
func (judgment accessibleNameJudgment) componentOf(tagName *ast.Node) (AccessibleNameComponent, bool) {
	if isIntrinsicTagName(tagName) {
		return AccessibleNameComponent{}, false
	}
	symbol := judgment.ruleContext.TypeChecker.GetSymbolAtLocation(tagName)
	if symbol == nil || tagName.Kind != ast.KindIdentifier {
		return judgment.findComponent(tagName, symbol)
	}
	known, isKnown := judgment.known[symbol]
	if !isKnown {
		known.component, known.isListed = judgment.findComponent(tagName, symbol)
		judgment.known[symbol] = known
	}
	return known.component, known.isListed
}

// findComponent looks a tag and its symbol up among the listed components. The chain of imports is walked once for all
// of them, since a page draws many components and few of them are listed.
func (judgment accessibleNameJudgment) findComponent(
	tagName *ast.Node,
	symbol *ast.Symbol,
) (AccessibleNameComponent, bool) {
	typeChecker := judgment.ruleContext.TypeChecker
	module, name := rule.ExportMatching(typeChecker, tagName, func(module string, name string) bool {
		return slices.ContainsFunc(judgment.components, func(component AccessibleNameComponent) bool {
			return component.Module == module && component.Export == name
		})
	})
	declared := symbol
	if symbol != nil && symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		declared = checker.SkipAlias(symbol, typeChecker)
	}
	for _, component := range judgment.components {
		if component.Module == module && component.Export == name || judgment.isDeclaredAs(declared, component) {
			return component, true
		}
	}
	return AccessibleNameComponent{}, false
}

// isDeclaredAs says whether a tag's symbol is a listed component where the module is reached by another spelling, a
// relative import beside it or the module's own file. The two are compared by the declaration they share, since a
// module can export a component under another name than its own, as `export default` does.
func (judgment accessibleNameJudgment) isDeclaredAs(symbol *ast.Symbol, component AccessibleNameComponent) bool {
	if symbol == nil {
		return false
	}
	declaration := symbol.ValueDeclaration()
	if !mapped_module.IsDeclaredIn(judgment.program, component.Module, declaration) {
		return false
	}
	module := judgment.ruleContext.TypeChecker.GetSymbolOfDeclaration(ast.GetSourceFileOfNode(declaration).AsNode())
	exported := judgment.exportedValue(module, component.Export)
	return exported != nil && exported.ValueDeclaration() == declaration
}

// noteMissingExports counts each component whose module this file imports, or is, and that exports no such component.
func (judgment accessibleNameJudgment) noteMissingExports() {
	for _, component := range judgment.components {
		module := judgment.moduleHere(component.Module)
		if module != nil && judgment.exportedValue(module, component.Export) == nil {
			judgment.ruleContext.Note(accessibleNameNoExportNote(component))
		}
	}
}

// moduleHere is the module of a name as this file sees it: the one it imports by that name, or the file itself, and
// nil where it is neither.
func (judgment accessibleNameJudgment) moduleHere(moduleName string) *ast.Symbol {
	sourceFile := judgment.ruleContext.SourceFile
	for _, specifier := range sourceFile.Imports() {
		if specifier.Text() == moduleName {
			return judgment.ruleContext.TypeChecker.GetSymbolAtLocation(specifier)
		}
	}
	if mapped_module.IsDeclaredIn(judgment.program, moduleName, sourceFile.AsNode()) {
		return judgment.ruleContext.TypeChecker.GetSymbolOfDeclaration(sourceFile.AsNode())
	}
	return nil
}

// exportedValue is the value a module exports under a name, followed through any alias, and nil where it exports none,
// since a type of the name is no component.
func (judgment accessibleNameJudgment) exportedValue(module *ast.Symbol, name string) *ast.Symbol {
	if module == nil {
		return nil
	}
	exported := judgment.ruleContext.TypeChecker.TryGetMemberInModuleExports(name, module)
	if exported != nil && exported.Flags()&ast.SymbolFlagsAlias != 0 {
		exported = checker.SkipAlias(exported, judgment.ruleContext.TypeChecker)
	}
	if exported == nil || exported.Flags()&ast.SymbolFlagsValue == 0 {
		return nil
	}
	return exported
}
