package structure

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/system-inc/cohere/internal/text"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/jsx"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// accessibleWords is what a piece of JSX gives a screen reader to say. The order is by how much is known to be said,
// so what several pieces side by side say is the greatest of them.
type accessibleWords uint8

const (
	// accessibleWordsNone is nothing to say: an icon, an empty element, `null`.
	accessibleWordsNone accessibleWords = iota
	// accessibleWordsUnknown may be words and may be none: a component of its own, a caller's children, words in one
	// branch of a condition.
	accessibleWordsUnknown
	// accessibleWordsSaid is words whenever the piece is drawn.
	accessibleWordsSaid
)

// ariaHidden is whether an element's `aria-hidden` hides it from a screen reader.
type ariaHidden uint8

const (
	ariaHiddenNever ariaHidden = iota
	// ariaHiddenSometimes is a value read when the element is drawn.
	ariaHiddenSometimes
	ariaHiddenAlways
)

// accessibleNameAttributes are the attributes that name any element they are written on.
var accessibleNameAttributes = []string{"aria-label", "aria-labelledby", "title"}

// accessibleContentNameAttributes are the attributes that give an element inside a control words of its own: the three
// that name any element, and `alt`, which an image says in its place.
var accessibleContentNameAttributes = append([]string{"alt"}, accessibleNameAttributes...)

// selfDrawnElements are the elements that show something other than their children, so having none says nothing of
// what they hold.
var selfDrawnElements = map[string]bool{
	"embed":    true,
	"iframe":   true,
	"input":    true,
	"object":   true,
	"select":   true,
	"textarea": true,
}

// accessibleWordsReader reads what JSX says to a screen reader, by the types of the values in it.
type accessibleWordsReader struct {
	typeChecker *checker.Checker
}

// inEitherBranch is what a value that is one of two pieces says: what both say, and unknown where they differ.
func inEitherBranch(first accessibleWords, second accessibleWords) accessibleWords {
	if first == second {
		return first
	}
	return accessibleWordsUnknown
}

// wordsOfText is what written text says once JSX has decoded it, so `&nbsp;` alone says nothing.
func wordsOfText(written string) accessibleWords {
	if text.TrimWhitespace(text.UnescapeStringLiteralText(written)) == "" {
		return accessibleWordsNone
	}
	return accessibleWordsSaid
}

// attributes is what the attributes of these names say, on the element that writes them.
func (reader accessibleWordsReader) attributes(attributes *ast.Node, names []string) accessibleWords {
	words := accessibleWordsNone
	for _, name := range names {
		if attribute := attributeNamed(attributes, name); attribute != nil {
			words = max(words, reader.attributeValue(attribute))
		}
	}
	return words
}

// attributeValue is what an attribute's value says where it is said only as text: a string says words, and an element
// says none, since an attribute like `aria-label`, or a tip that names a button, takes nothing from one.
func (reader accessibleWordsReader) attributeValue(attribute *ast.Node) accessibleWords {
	initializer := attribute.AsJsxAttribute().Initializer
	switch {
	case initializer == nil:
		return accessibleWordsNone
	case initializer.Kind == ast.KindStringLiteral:
		return wordsOfText(initializer.Text())
	case initializer.Kind != ast.KindJsxExpression || initializer.AsJsxExpression().Expression == nil:
		return accessibleWordsNone
	}
	return reader.typed(
		reader.typeChecker.GetTypeAtLocation(initializer.AsJsxExpression().Expression),
		accessibleWordsNone,
	)
}

// children is what an element's children say, or its `children` attribute where it writes no children.
func (reader accessibleWordsReader) children(element *ast.Node) accessibleWords {
	words := accessibleWordsNone
	for _, child := range elementChildren(element) {
		words = max(words, reader.child(child))
	}
	_, attributes := jsx.ElementParts(openingOf(element))
	if attributeNamed(attributes, "dangerouslySetInnerHTML") != nil {
		words = max(words, accessibleWordsUnknown)
	}
	if children := attributeNamed(attributes, "children"); children != nil {
		if initializer := children.AsJsxAttribute().Initializer; initializer != nil {
			words = max(words, reader.child(initializer))
		}
	}
	return words
}

// child is what one child says.
func (reader accessibleWordsReader) child(node *ast.Node) accessibleWords {
	switch node.Kind {
	case ast.KindJsxText:
		return wordsOfText(node.AsJsxText().Text)
	case ast.KindStringLiteral:
		// The value of a `children` attribute, which JSX decodes as it does its text.
		return wordsOfText(node.Text())
	case ast.KindJsxExpression:
		expression := node.AsJsxExpression()
		switch {
		case expression.Expression == nil:
			return accessibleWordsNone
		case expression.DotDotDotToken != nil:
			return accessibleWordsUnknown
		}
		return reader.expression(expression.Expression)
	}
	return reader.expression(node)
}

// expression is what a value drawn as a child says: an element by what it holds, a condition by its branches, and
// anything else by its type.
func (reader accessibleWordsReader) expression(written *ast.Node) accessibleWords {
	node := ast.SkipOuterExpressions(written, transparentExpressions)
	switch node.Kind {
	case ast.KindJsxElement, ast.KindJsxSelfClosingElement:
		return reader.element(node)
	case ast.KindJsxFragment:
		return reader.children(node)
	case ast.KindConditionalExpression:
		conditional := node.AsConditionalExpression()
		return inEitherBranch(reader.expression(conditional.WhenTrue), reader.expression(conditional.WhenFalse))
	case ast.KindBinaryExpression:
		binary := node.AsBinaryExpression()
		switch binary.OperatorToken.Kind {
		case ast.KindAmpersandAmpersandToken:
			// Where the left side is false nothing is drawn.
			return inEitherBranch(accessibleWordsNone, reader.expression(binary.Right))
		case ast.KindBarBarToken, ast.KindQuestionQuestionToken:
			return inEitherBranch(reader.present(binary.Left), reader.expression(binary.Right))
		}
	}
	return reader.typed(reader.typeChecker.GetTypeAtLocation(node), accessibleWordsUnknown)
}

// present is what the left side of `||` or `??` says where it is the side drawn, which is never null or undefined.
func (reader accessibleWordsReader) present(written *ast.Node) accessibleWords {
	node := ast.SkipOuterExpressions(written, transparentExpressions)
	if node.Kind == ast.KindJsxElement || node.Kind == ast.KindJsxSelfClosingElement {
		return reader.element(node)
	}
	return reader.typed(
		reader.typeChecker.GetNonNullableType(reader.typeChecker.GetTypeAtLocation(node)),
		accessibleWordsUnknown,
	)
}

// typed is what a value of a type says. A string or a number is words, and null, undefined and a boolean draw nothing.
// objects is what an object says, which the place it is written decides: an element among children may hold words, and
// one in an attribute that is said as text says none.
func (reader accessibleWordsReader) typed(subject *checker.Type, objects accessibleWords) accessibleWords {
	if subject == nil {
		return accessibleWordsUnknown
	}
	words, isFirst := accessibleWordsUnknown, true
	for part := range type_checking.UnionTypePartsSequence(subject) {
		partWords := reader.typePart(part, objects)
		if isFirst {
			words, isFirst = partWords, false
			continue
		}
		words = inEitherBranch(words, partWords)
	}
	return words
}

// typePart is what a value of one member of a union says.
func (reader accessibleWordsReader) typePart(part *checker.Type, objects accessibleWords) accessibleWords {
	flags := checker.FlagsOfType(part)
	switch {
	case flags&checker.TypeFlagsStringLiteral != 0:
		if value, isString := part.AsLiteralType().Value().(string); isString && text.TrimWhitespace(value) == "" {
			return accessibleWordsNone
		}
		return accessibleWordsSaid
	case flags&(checker.TypeFlagsStringLike|checker.TypeFlagsNumberLike|checker.TypeFlagsBigIntLike) != 0:
		return accessibleWordsSaid
	case flags&(checker.TypeFlagsNull|checker.TypeFlagsVoidLike|checker.TypeFlagsBooleanLike|
		checker.TypeFlagsNever) != 0:
		return accessibleWordsNone
	case flags&checker.TypeFlagsIntersection != 0:
		// A branded string, `string & { ... }`, is a string.
		for _, member := range part.Types() {
			if checker.FlagsOfType(member)&checker.TypeFlagsStringLike != 0 {
				return accessibleWordsSaid
			}
		}
		return objects
	case flags&checker.TypeFlagsInstantiable != 0:
		constraint := checker.CheckerGetBaseConstraintOfType(reader.typeChecker, part)
		if constraint == nil || constraint == part {
			return accessibleWordsUnknown
		}
		return reader.typed(constraint, objects)
	case flags&checker.TypeFlagsObject != 0:
		return objects
	}
	return accessibleWordsUnknown
}

// element is what an element says inside a control: its own name, or what it holds. An element hidden from a screen
// reader says nothing.
func (reader accessibleWordsReader) element(node *ast.Node) accessibleWords {
	tagName, attributes := jsx.ElementParts(openingOf(node))
	hidden := ariaHiddenOf(attributes)
	if hidden == ariaHiddenAlways {
		return accessibleWordsNone
	}
	words := max(reader.attributes(attributes, accessibleContentNameAttributes), reader.children(node))
	if words != accessibleWordsSaid && hasSpreadAttribute(attributes) {
		// The spread may bring a name or children.
		words = accessibleWordsUnknown
	}
	switch {
	case words == accessibleWordsSaid && hidden == ariaHiddenSometimes:
		return accessibleWordsUnknown
	case words != accessibleWordsNone:
		return words
	case isIntrinsicTagName(tagName):
		if selfDrawnElements[tagName.Text()] {
			return accessibleWordsUnknown
		}
		return accessibleWordsNone
	case reader.drawsPicture(tagName, attributes):
		return accessibleWordsNone
	}
	// What a component draws is its own, and it may be words.
	return accessibleWordsUnknown
}

// drawsPicture says whether a component is known to draw a picture and no words: one imported from an `.svg` file, one
// whose properties are an svg element's, or one whose properties are an image's, given an `alt` that says nothing.
func (reader accessibleWordsReader) drawsPicture(tagName *ast.Node, attributes *ast.Node) bool {
	symbol := reader.typeChecker.GetSymbolAtLocation(tagName)
	source, _, _ := strings.Cut(rule.ImportBindingOf(tagName, symbol).Source, "?")
	if strings.HasSuffix(source, ".svg") {
		return true
	}
	if reader.takesPropertiesOf(tagName, "SVGAttributes", "viewBox") {
		return true
	}
	return attributeNamed(attributes, "alt") != nil && reader.takesPropertiesOf(tagName, "ImgHTMLAttributes", "useMap")
}

// takesPropertiesOf says whether every component a tag can name takes the properties React declares for one kind of
// element, known by a property only that kind has, declared in the interface React declares it in. A library that
// builds its own properties from React's, as `Omit` does, keeps each property's declaration, so its components answer
// as one written with React's type does.
func (reader accessibleWordsReader) takesPropertiesOf(
	tagName *ast.Node,
	interfaceName string,
	propertyName string,
) bool {
	component := reader.typeChecker.GetTypeAtLocation(tagName)
	if component == nil {
		return false
	}
	for part := range type_checking.UnionTypePartsSequence(reader.typeChecker.GetNonNullableType(component)) {
		signatures := type_checking.GetCallSignatures(reader.typeChecker, part)
		if len(signatures) == 0 {
			return false
		}
		for _, signature := range signatures {
			parameters := signature.Parameters()
			if len(parameters) == 0 {
				return false
			}
			properties := reader.typeChecker.GetTypeOfSymbol(parameters[0])
			property := checker.CheckerGetPropertyOfType(reader.typeChecker, properties, propertyName)
			if !isDeclaredInInterface(property, interfaceName) {
				return false
			}
		}
	}
	return true
}

// isDeclaredInInterface says whether a property is declared in an interface of this name.
func isDeclaredInInterface(property *ast.Symbol, interfaceName string) bool {
	if property == nil {
		return false
	}
	for _, declaration := range property.Declarations() {
		owner := declaration.Parent
		if owner != nil && owner.Kind == ast.KindInterfaceDeclaration && owner.Name().Text() == interfaceName {
			return true
		}
	}
	return false
}

// openingOf is the node that writes an element's tag and attributes, which for a self-closing element is itself.
func openingOf(element *ast.Node) *ast.Node {
	if element.Kind == ast.KindJsxElement {
		return element.AsJsxElement().OpeningElement
	}
	return element
}

// elementChildren are the children an element or a fragment writes, none for a self-closing one.
func elementChildren(element *ast.Node) []*ast.Node {
	var children *ast.NodeList
	switch element.Kind {
	case ast.KindJsxElement:
		children = element.AsJsxElement().Children
	case ast.KindJsxFragment:
		children = element.AsJsxFragment().Children
	}
	if children == nil {
		return nil
	}
	return children.Nodes
}

// attributeNamed is the attribute an element writes under a name, or nil.
func attributeNamed(attributes *ast.Node, name string) *ast.Node {
	for _, property := range attributeNodes(attributes) {
		if written, isNamed := jsx.AttributeName(property); isNamed && written == name {
			return property
		}
	}
	return nil
}

// hasSpreadAttribute says whether an element spreads properties it doesn't name.
func hasSpreadAttribute(attributes *ast.Node) bool {
	for _, property := range attributeNodes(attributes) {
		if property.Kind == ast.KindJsxSpreadAttribute {
			return true
		}
	}
	return false
}

// attributeNodes are what an element writes between its tag and its end, attributes and spreads.
func attributeNodes(attributes *ast.Node) []*ast.Node {
	if attributes == nil || attributes.Kind != ast.KindJsxAttributes ||
		attributes.AsJsxAttributes().Properties == nil {
		return nil
	}
	return attributes.AsJsxAttributes().Properties.Nodes
}

// isIntrinsicTagName says whether a tag names an HTML or SVG element rather than a component.
func isIntrinsicTagName(tagName *ast.Node) bool {
	return tagName.Kind == ast.KindIdentifier && scanner.IsIntrinsicJsxName(tagName.Text())
}

// ariaHiddenOf reads an element's `aria-hidden`, which JSX writes bare, as a string or as a value.
func ariaHiddenOf(attributes *ast.Node) ariaHidden {
	attribute := attributeNamed(attributes, "aria-hidden")
	if attribute == nil {
		return ariaHiddenNever
	}
	value := attribute.AsJsxAttribute().Initializer
	if value != nil && value.Kind == ast.KindJsxExpression {
		value = value.AsJsxExpression().Expression
	}
	switch {
	case value == nil, value.Kind == ast.KindTrueKeyword:
		return ariaHiddenAlways
	case value.Kind == ast.KindFalseKeyword:
		return ariaHiddenNever
	case value.Kind == ast.KindStringLiteral && value.Text() == "true":
		return ariaHiddenAlways
	case value.Kind == ast.KindStringLiteral && value.Text() == "false":
		return ariaHiddenNever
	}
	return ariaHiddenSometimes
}
