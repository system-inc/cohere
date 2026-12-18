// The expression and assignment half of the bailout walk: upstream's `lowerExpression`,
// `lowerAssignment`, `lowerObjectPropertyKey`, `lowerJsxElement` and `isReorderableExpression`.
package high_level_intermediate_representation

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
)

// logicalAssignmentOperators are the assignment operators upstream's `AssignmentExpression` case has no
// binary operator for, spelled as its reason prints them.
var logicalAssignmentOperators = map[ast.Kind]string{
	ast.KindAmpersandAmpersandEqualsToken: "&&=",
	ast.KindBarBarEqualsToken:             "||=",
	ast.KindQuestionQuestionEqualsToken:   "??=",
}

// visitExpression is `lowerExpression`. A construct upstream refuses is not entered, because upstream
// returns an unsupported node for it without lowering what it holds.
func (walk *bailoutWalk) visitExpression(node *ast.Node) {
	if node == nil || walk.stopped() {
		return
	}
	switch node.Kind {
	case ast.KindParenthesizedExpression:
		// Babel drops parentheses, so there is no node for them upstream.
		walk.visitExpression(node.AsParenthesizedExpression().Expression)
		return

	case ast.KindIdentifier:
		walk.visitIdentifierReference(node)

	case ast.KindBigIntLiteral, ast.KindThisKeyword, ast.KindYieldExpression, ast.KindTypeAssertionExpression,
		ast.KindClassExpression:
		// None of these has a case in `lowerExpression`, so each reaches its default.
		walk.lower("(BuildHIR::lowerExpression) Handle "+babelType(node)+" expressions", node)
		return

	case ast.KindObjectLiteralExpression:
		walk.visitObjectLiteral(node)

	case ast.KindArrayLiteralExpression:
		for _, element := range node.AsArrayLiteralExpression().Elements.Nodes {
			walk.visitExpression(spreadOperand(element))
		}

	case ast.KindNewExpression:
		expression := node.AsNewExpression()
		walk.visitExpression(expression.Expression)
		walk.visitArguments(expression.Arguments)

	case ast.KindCallExpression:
		if ast.IsOptionalChain(node) && ast.IsOutermostOptionalChain(node) {
			walk.visitOptionalChain(node)
			return
		}
		walk.visitCall(node)

	case ast.KindPropertyAccessExpression, ast.KindElementAccessExpression, ast.KindNonNullExpression:
		if ast.IsOptionalChain(node) && ast.IsOutermostOptionalChain(node) {
			walk.visitOptionalChain(node)
			return
		}
		walk.visitMemberParts(node)

	case ast.KindBinaryExpression:
		walk.visitBinary(node)
		return

	case ast.KindConditionalExpression:
		expression := node.AsConditionalExpression()
		walk.checkTestBlock(expression.Condition, "ternary", node)
		walk.valueBlock(node, todoValueBlockInTry, func() {
			walk.visitExpression(expression.Condition)
			walk.visitExpression(expression.WhenTrue)
			walk.visitExpression(expression.WhenFalse)
		})
		return

	case ast.KindPrefixUnaryExpression:
		expression := node.AsPrefixUnaryExpression()
		if expression.Operator == ast.KindPlusPlusToken || expression.Operator == ast.KindMinusMinusToken {
			walk.visitUpdate(node, expression.Operand)
		} else {
			walk.visitExpression(expression.Operand)
		}

	case ast.KindPostfixUnaryExpression:
		walk.visitUpdate(node, node.AsPostfixUnaryExpression().Operand)

	case ast.KindTypeOfExpression, ast.KindVoidExpression, ast.KindDeleteExpression, ast.KindAwaitExpression,
		ast.KindAsExpression, ast.KindSatisfiesExpression, ast.KindExpressionWithTypeArguments, ast.KindSpreadElement:
		walk.visitExpression(node.Expression())

	case ast.KindTemplateExpression:
		for _, span := range node.AsTemplateExpression().TemplateSpans.Nodes {
			walk.visitExpression(span.AsTemplateSpan().Expression)
		}

	case ast.KindTaggedTemplateExpression:
		expression := node.AsTaggedTemplateExpression()
		if expression.Template.Kind == ast.KindTemplateExpression {
			walk.lower(todoTaggedInterpolation, node)
			return
		}
		if !walk.cookedMatchesRaw(expression.Template) {
			walk.lower(todoTaggedCooked, node)
			return
		}
		walk.visitExpression(expression.Tag)

	case ast.KindFunctionExpression, ast.KindArrowFunction:
		walk.loweredFunctionExpression(node)
		walk.visitFunction(node)

	case ast.KindMetaProperty:
		if node.AsMetaProperty().KeywordToken != ast.KindImportKeyword {
			walk.lower(todoMetaProperty, node)
			return
		}

	case ast.KindJsxElement, ast.KindJsxSelfClosingElement:
		walk.visitJsxElement(node)

	case ast.KindJsxFragment:
		walk.visitJsxChildren(node.AsJsxFragment().Children)
	}
	walk.pushed()
}

// visitIdentifierReference lowers a read of a name. A local named `fbt` throws in `resolveBinding`.
func (walk *bailoutWalk) visitIdentifierReference(node *ast.Node) {
	if node.Text() == "fbt" && walk.isLocal(symbolAt(walk.typeChecker, node)) {
		walk.throw(todoFbtLocal, node)
	}
}

// visitDeclaredName lowers a binding this function declares, which `resolveBinding` resolves too.
func (walk *bailoutWalk) visitDeclaredName(node *ast.Node) {
	if node.Text() == "fbt" {
		walk.throw(todoFbtLocal, node)
	}
}

func (walk *bailoutWalk) visitArguments(arguments *ast.NodeList) {
	if arguments == nil {
		return
	}
	for _, argument := range arguments.Nodes {
		walk.visitExpression(spreadOperand(argument))
	}
}

// visitCall is the `CallExpression` case. `import(...)` is a call whose callee is Babel's `Import`
// node, which `lowerExpression` has no case for.
func (walk *bailoutWalk) visitCall(node *ast.Node) {
	expression := node.AsCallExpression()
	callee := ast.SkipParentheses(expression.Expression)
	switch {
	case callee.Kind == ast.KindImportKeyword:
		walk.lower("(BuildHIR::lowerExpression) Handle Import expressions", callee)
	case callee.Kind == ast.KindSuperKeyword:
	case isMemberExpression(callee):
		walk.visitMemberParts(callee)
	default:
		walk.visitExpression(callee)
	}
	walk.visitArguments(expression.Arguments)
}

// visitMemberParts lowers a member access's object and, when computed, its property. A numeric
// property is a literal key, as `lowerMemberExpression` reads it.
func (walk *bailoutWalk) visitMemberParts(node *ast.Node) {
	switch node.Kind {
	case ast.KindCallExpression:
		walk.visitCall(node)
	case ast.KindPropertyAccessExpression, ast.KindNonNullExpression:
		walk.visitExpression(node.Expression())
	case ast.KindElementAccessExpression:
		access := node.AsElementAccessExpression()
		walk.visitExpression(access.Expression)
		if argument := ast.SkipParentheses(access.ArgumentExpression); argument.Kind != ast.KindNumericLiteral {
			walk.visitExpression(argument)
		}
	}
}

// visitOptionalChain lowers a chain holding `?.`, a value block per link whose test is the expression
// before the `?.`.
func (walk *bailoutWalk) visitOptionalChain(node *ast.Node) {
	for link := node; link != nil && ast.IsOptionalChain(link); link = link.Expression() {
		if link.QuestionDotToken() != nil {
			walk.checkTestBlock(link.Expression(), "optional", link)
		}
	}
	walk.valueBlock(node, "", func() {
		walk.visitMemberParts(node)
	})
	walk.pushed()
}

// visitBinary is the `BinaryExpression`, `LogicalExpression`, `SequenceExpression` and
// `AssignmentExpression` cases, which TypeScript spells as one kind.
func (walk *bailoutWalk) visitBinary(node *ast.Node) {
	expression := node.AsBinaryExpression()
	operator := expression.OperatorToken.Kind
	switch {
	case operator == ast.KindCommaToken:
		walk.valueBlock(node, todoValueBlockInTry, func() {
			walk.visitExpression(expression.Left)
			walk.visitExpression(expression.Right)
		})
	case ast.IsLogicalOrCoalescingBinaryOperator(operator):
		walk.checkTestBlock(expression.Left, "logical", node)
		walk.valueBlock(node, todoValueBlockInTry, func() {
			walk.visitExpression(expression.Left)
			walk.visitExpression(expression.Right)
		})
	case operator == ast.KindEqualsToken:
		walk.visitExpression(expression.Right)
		walk.visitAssignmentTarget(expression.Left)
	case logicalAssignmentOperators[operator] != "":
		walk.lower("(BuildHIR::lowerExpression) Handle "+logicalAssignmentOperators[operator]+
			" operators in AssignmentExpression", node)
		return
	case ast.IsAssignmentOperator(operator):
		target := ast.SkipParentheses(expression.Left)
		if target.Kind == ast.KindIdentifier {
			walk.visitIdentifierReference(target)
		} else if isMemberExpression(target) {
			walk.visitMemberParts(target)
		}
		walk.visitExpression(expression.Right)
	default:
		// `#field in object` reads a private name, which only a class body can write.
		if expression.Left.Kind != ast.KindPrivateIdentifier {
			walk.visitExpression(expression.Left)
		}
		walk.visitExpression(expression.Right)
	}
	walk.pushed()
}

// visitUpdate is the `UpdateExpression` case.
//
// A property is updated through its object. A binding is refused when it is a context variable, the
// set `FindContextIdentifiers` built, and when it is not this function's own: `lowerIdentifierForAssignment`
// calls a binding from outside the compiled function a global. A cast or non-null target never gets
// here, because `FindContextIdentifiers` throws on it first.
func (walk *bailoutWalk) visitUpdate(node *ast.Node, operand *ast.Node) {
	target := ast.SkipParentheses(operand)
	if isMemberExpression(target) {
		walk.visitMemberParts(target)
		return
	}
	if target.Kind != ast.KindIdentifier {
		return
	}
	symbol := symbolAt(walk.typeChecker, target)
	switch {
	case !walk.isLocal(symbol):
		walk.lower(todoUpdateGlobal, node)
	case walk.context[symbol]:
		walk.lower(todoUpdateCaptured, node)
	default:
		walk.visitIdentifierReference(target)
	}
}

// visitObjectLiteral is the `ObjectExpression` case. A property whose key upstream cannot lower is
// skipped whole, value included. A method is lowered before its key is.
func (walk *bailoutWalk) visitObjectLiteral(node *ast.Node) {
	for _, property := range node.AsObjectLiteralExpression().Properties.Nodes {
		if walk.stopped() {
			return
		}
		switch property.Kind {
		case ast.KindPropertyAssignment:
			if walk.lowerObjectKey(property.Name()) {
				walk.visitExpression(property.Initializer())
			}
		case ast.KindShorthandPropertyAssignment:
			walk.visitIdentifierReference(property.Name())
		case ast.KindSpreadAssignment:
			walk.visitExpression(property.AsSpreadAssignment().Expression)
		case ast.KindMethodDeclaration:
			walk.visitFunction(property)
			walk.lowerObjectKey(property.Name())
		case ast.KindGetAccessor:
			walk.lower("(BuildHIR::lowerExpression) Handle get functions in ObjectExpression", property)
		case ast.KindSetAccessor:
			walk.lower("(BuildHIR::lowerExpression) Handle set functions in ObjectExpression", property)
		}
	}
}

// lowerObjectKey is `lowerObjectPropertyKey`, reporting whether the key lowered.
//
// A string key passes even when computed, because Babel's string-literal test comes first. Any other
// computed key passes only as a name or a property read; a number, a call, a template, a cast or an
// optional read is refused.
func (walk *bailoutWalk) lowerObjectKey(name *ast.Node) bool {
	switch name.Kind {
	case ast.KindStringLiteral, ast.KindIdentifier, ast.KindNumericLiteral:
		return true
	case ast.KindComputedPropertyName:
		key := ast.SkipParentheses(name.AsComputedPropertyName().Expression)
		if key.Kind == ast.KindStringLiteral {
			return true
		}
		if key.Kind == ast.KindIdentifier || isMemberExpression(key) {
			walk.visitExpression(key)
			return true
		}
		walk.lower("(BuildHIR::lowerExpression) Expected Identifier, got "+babelType(key)+
			" key in ObjectExpression", key)
		return false
	}
	walk.lower("(BuildHIR::lowerExpression) Expected Identifier, got "+babelType(name)+" key in ObjectExpression", name)
	return false
}

// visitBindingTarget lowers a declared binding: a variable, a parameter, a catch binding or a loop
// head. defaultValue is a parameter's default, which Babel spells as an `AssignmentPattern`.
func (walk *bailoutWalk) visitBindingTarget(name *ast.Node, defaultValue *ast.Node, owner *ast.Node) {
	if name == nil || walk.stopped() {
		return
	}
	if defaultValue != nil {
		walk.visitDefault(defaultValue, owner)
	}
	switch name.Kind {
	case ast.KindIdentifier:
		walk.visitDeclaredName(name)
	case ast.KindObjectBindingPattern:
		for _, element := range name.AsBindingPattern().Elements.Nodes {
			binding := element.AsBindingElement()
			if binding.DotDotDotToken != nil {
				walk.visitBindingTarget(binding.Name(), nil, element)
				continue
			}
			if binding.PropertyName != nil {
				if binding.PropertyName.Kind == ast.KindComputedPropertyName {
					walk.lower(todoComputedInPattern, element)
					continue
				}
				if !walk.lowerObjectKey(binding.PropertyName) {
					continue
				}
			}
			walk.visitBindingTarget(binding.Name(), binding.Initializer, element)
		}
	case ast.KindArrayBindingPattern:
		for _, element := range name.AsBindingPattern().Elements.Nodes {
			if element.Kind != ast.KindBindingElement {
				continue
			}
			binding := element.AsBindingElement()
			walk.visitBindingTarget(binding.Name(), binding.Initializer, element)
		}
	}
	walk.pushed()
}

// visitAssignmentTarget is `lowerAssignment` for a reassignment, whose patterns TypeScript spells as
// object and array literals.
func (walk *bailoutWalk) visitAssignmentTarget(node *ast.Node) {
	if node == nil || walk.stopped() {
		return
	}
	target := ast.SkipParentheses(node)
	switch {
	case target.Kind == ast.KindIdentifier:
		walk.visitIdentifierReference(target)
	case isMemberExpression(target):
		walk.visitMemberParts(target)
	case target.Kind == ast.KindObjectLiteralExpression:
		for _, property := range target.AsObjectLiteralExpression().Properties.Nodes {
			switch property.Kind {
			case ast.KindSpreadAssignment:
				rest := ast.SkipParentheses(property.AsSpreadAssignment().Expression)
				if rest.Kind != ast.KindIdentifier {
					walk.lower("(BuildHIR::lowerAssignment) Handle "+babelType(rest)+
						" rest element in ObjectPattern", rest)
					continue
				}
				walk.visitIdentifierReference(rest)
			case ast.KindPropertyAssignment:
				if property.Name().Kind == ast.KindComputedPropertyName {
					walk.lower(todoComputedInPattern, property)
					continue
				}
				if walk.lowerObjectKey(property.Name()) {
					walk.visitAssignmentElement(property.Initializer())
				}
			case ast.KindShorthandPropertyAssignment:
				shorthand := property.AsShorthandPropertyAssignment()
				if shorthand.ObjectAssignmentInitializer != nil {
					walk.visitDefault(shorthand.ObjectAssignmentInitializer, property)
				}
				walk.visitIdentifierReference(property.Name())
			}
		}
	case target.Kind == ast.KindArrayLiteralExpression:
		for _, element := range target.AsArrayLiteralExpression().Elements.Nodes {
			if element.Kind != ast.KindOmittedExpression {
				walk.visitAssignmentElement(spreadOperand(element))
			}
		}
	default:
		walk.lower("(BuildHIR::lowerAssignment) Handle "+babelType(target)+" assignments", target)
		return
	}
	walk.pushed()
}

// visitAssignmentElement lowers one element of an assignment pattern, whose default TypeScript spells
// as an assignment.
func (walk *bailoutWalk) visitAssignmentElement(element *ast.Node) {
	if element.Kind == ast.KindBinaryExpression {
		if expression := element.AsBinaryExpression(); expression.OperatorToken.Kind == ast.KindEqualsToken {
			walk.visitDefault(expression.Right, element)
			walk.visitAssignmentTarget(expression.Left)
			return
		}
	}
	walk.visitAssignmentTarget(element)
}

// visitDefault is the `AssignmentPattern` case: a default lowers through `lowerReorderableExpression`
// inside a ternary value block.
func (walk *bailoutWalk) visitDefault(value *ast.Node, owner *ast.Node) {
	walk.checkReorderable(value, true)
	walk.valueBlock(owner, todoDefaultInTry, func() {
		walk.visitExpression(value)
	})
}

// visitJsxElement is the `JSXElement` case: the tag, the attributes, the fbt check, then the children.
func (walk *bailoutWalk) visitJsxElement(node *ast.Node) {
	opening := node
	if node.Kind == ast.KindJsxElement {
		opening = node.AsJsxElement().OpeningElement
	}
	tagName, attributes := jsxOpeningParts(opening)
	walk.visitJsxTag(tagName)

	if attributes != nil {
		for _, attribute := range attributes.AsJsxAttributes().Properties.Nodes {
			if attribute.Kind == ast.KindJsxSpreadAttribute {
				walk.visitExpression(attribute.Expression())
				continue
			}
			value := attribute.Initializer()
			if value == nil {
				continue
			}
			switch value.Kind {
			case ast.KindJsxExpression:
				walk.visitExpression(value.Expression())
			case ast.KindJsxElement, ast.KindJsxSelfClosingElement:
				walk.visitExpression(value)
			case ast.KindJsxFragment:
				walk.lower("(BuildHIR::lowerExpression) Handle JSXFragment attribute values in JSXElement", value)
			}
		}
	}

	if tagName != nil && tagName.Kind == ast.KindIdentifier && (tagName.Text() == "fbt" || tagName.Text() == "fbs") {
		walk.checkFbt(node, tagName)
	}
	if node.Kind == ast.KindJsxElement {
		walk.visitJsxChildren(node.AsJsxElement().Children)
	}
}

// visitJsxTag is `lowerJsxElementName`: a capitalized name and the object of a dotted tag are reads of
// a binding, and a lowercase name is a built-in tag.
func (walk *bailoutWalk) visitJsxTag(tagName *ast.Node) {
	if tagName == nil {
		return
	}
	switch tagName.Kind {
	case ast.KindIdentifier:
		if text := tagName.Text(); text != "" && text[0] >= 'A' && text[0] <= 'Z' {
			walk.visitIdentifierReference(tagName)
		}
	case ast.KindPropertyAccessExpression:
		object := tagName
		for object.Kind == ast.KindPropertyAccessExpression {
			object = object.Expression()
		}
		if object.Kind == ast.KindIdentifier {
			walk.visitIdentifierReference(object)
		}
	}
}

// visitJsxChildren is `lowerJsxElement` over each child. A spread child is Babel's `JSXSpreadChild`,
// which it has no case for.
func (walk *bailoutWalk) visitJsxChildren(children *ast.NodeList) {
	if children == nil {
		return
	}
	for _, child := range children.Nodes {
		if child.Kind != ast.KindJsxExpression {
			if child.Kind != ast.KindJsxText {
				walk.visitExpression(child)
			}
			continue
		}
		expression := child.AsJsxExpression()
		if expression.DotDotDotToken != nil {
			walk.lower("(BuildHIR::lowerJsxElement) Unhandled JsxElement, got: JSXSpreadChild", child)
			continue
		}
		walk.visitExpression(expression.Expression)
	}
}

// checkFbt is the fbt check of the `JSXElement` case.
//
// Only a built-in `<fbt>` or `<fbs>` is one: a local binding of that name throws in `resolveBinding`
// first. Within the element, closing tags aside, more than one `<fbt:enum>`, `<fbt:plural>` or
// `<fbt:pronoun>`, as a tag or an attribute name, throws.
func (walk *bailoutWalk) checkFbt(node *ast.Node, tagName *ast.Node) {
	if walk.isLocal(symbolAt(walk.typeChecker, tagName)) {
		if tagName.Text() == "fbt" {
			walk.throw(todoFbtLocal, tagName)
		}
		return
	}
	counts := map[string]int{}
	var visit func(current *ast.Node)
	visit = func(current *ast.Node) {
		if current.Kind == ast.KindJsxClosingElement {
			return
		}
		if current.Kind == ast.KindJsxNamespacedName {
			namespaced := current.AsJsxNamespacedName()
			if namespaced.Namespace.Text() == tagName.Text() {
				counts[current.Name().Text()]++
			}
		}
		current.ForEachChild(func(child *ast.Node) bool {
			visit(child)
			return false
		})
	}
	node.ForEachChild(func(child *ast.Node) bool {
		visit(child)
		return false
	})
	for _, name := range []string{"enum", "plural", "pronoun"} {
		if counts[name] > 1 {
			walk.throw(todoFbtDuplicate, node)
			return
		}
	}
}

// valueBlock lowers a construct upstream builds as a value block: a ternary, a logical, a sequence, an
// optional chain, or a destructuring default.
//
// Its blocks are successors of the block it starts in, and its continuation follows them, so a used
// block stays used and a block kept only as a fallthrough leaves the rest dropped.
func (walk *bailoutWalk) valueBlock(node *ast.Node, rootReason string, body func()) {
	frame := walk.frame
	walk.valueBlockInTry(node, rootReason)
	from := frame.reach
	frame.reach = successorOf(from)
	body()
	frame.reach = successorOf(from)
}

// valueBlockInTry is what a value block, or a loop whose test or head is one, raises inside a `try` body.
//
// There every instruction ends its block with a `maybe-throw`, and `BuildReactiveFunction` throws
// `Support value blocks ... within a try/catch statement` on meeting one where it expects the value
// block's own terminal. That holds as stated in a function nested in the compiled one. In the compiled
// function itself two passes run first and change the answer, so rootReason is what the construct raises
// there. `pruneMaybeThrows` drops the `maybe-throw` after an instruction that cannot throw, which turns a
// destructuring default's into todoDefaultInTry. `dropManualMemoization` meets an optional chain's first
// and raises an `Invariant`. A `while` or `do...while` loop raises an `Invariant` in `pruneMaybeThrows`
// for some shapes and the `Todo` for others, decided by how the pass remaps the predecessors of the
// loop's phis, which this walk does not model. An empty rootReason is one of those, recorded as an
// `Invariant` shape for the undecided case.
func (walk *bailoutWalk) valueBlockInTry(node *ast.Node, rootReason string) {
	frame := walk.frame
	if len(frame.handlers) == 0 {
		return
	}
	reason := rootReason
	if frame.nested {
		reason = todoValueBlockInTry
	}
	if reason != "" {
		walk.reactiveTodo(reason, node)
		return
	}
	if node.Kind == ast.KindWhileStatement || node.Kind == ast.KindDoStatement {
		walk.invariant(invariantLoopInTry, node)
		return
	}
	walk.invariant(invariantOptionalInTry, node)
}

// checkTestBlock is the check `BuildReactiveFunction` makes of a ternary's, a logical's or an optional
// link's test: that the block the test finishes in ends in its branch.
//
// `visitValueBlock` follows the first value block in the test to its fallthrough and returns that
// block, not the last. So a test holding two value blocks one after the other, as in
// `(a ? 1 : 2) + (b ? 3 : 4) || c`, returns a block that ends in the second one's terminal, and the
// check throws naming that second kind.
func (walk *bailoutWalk) checkTestBlock(test *ast.Node, kind string, node *ast.Node) {
	if constructs := topValueBlocks(test); len(constructs) >= 2 {
		walk.reactiveTodo("Unexpected terminal kind `"+constructs[1]+"` for "+kind+" test block", node)
	}
}

// topValueBlocks lists, in evaluation order, the value blocks an expression starts in the block it is
// lowered into, not counting the ones nested inside them, which lower into their own blocks.
func topValueBlocks(node *ast.Node) []string {
	var kinds []string
	var visit func(current *ast.Node)
	visit = func(current *ast.Node) {
		if current == nil {
			return
		}
		if kind := valueBlockKind(current); kind != "" {
			kinds = append(kinds, kind)
			return
		}
		if ast.IsFunctionLike(current) || current.Kind == ast.KindClassExpression {
			return
		}
		current.ForEachChild(func(child *ast.Node) bool {
			visit(child)
			return false
		})
	}
	visit(node)
	return kinds
}

// valueBlockKind names the terminal a construct lowers to, or nothing for one that lowers in line.
func valueBlockKind(node *ast.Node) string {
	switch node.Kind {
	case ast.KindConditionalExpression:
		return "ternary"
	case ast.KindBinaryExpression:
		operator := node.AsBinaryExpression().OperatorToken.Kind
		if ast.IsLogicalOrCoalescingBinaryOperator(operator) {
			return "logical"
		}
		if operator == ast.KindCommaToken {
			return "sequence"
		}
	}
	if ast.IsOptionalChain(node) {
		return "optional"
	}
	return ""
}

// checkReorderable is `lowerReorderableExpression`, which a `case` test and a destructuring default go
// through.
func (walk *bailoutWalk) checkReorderable(node *ast.Node, allowLocalIdentifiers bool) {
	if !walk.isReorderable(node, allowLocalIdentifiers) {
		walk.lower("(BuildHIR::node.lowerReorderableExpression) Expression type `"+babelType(node)+
			"` cannot be safely reordered", node)
	}
}

// isReorderable is `isReorderableExpression`.
//
// The list is upstream's and narrower than it looks: a template, any binary arithmetic, `typeof`, a
// `satisfies`, a `new`, a function expression and a read of a local's property are all refused. An
// arrow is accepted only with an empty block body or a body reading no local.
func (walk *bailoutWalk) isReorderable(node *ast.Node, allowLocalIdentifiers bool) bool {
	expression := ast.SkipParentheses(node)
	switch expression.Kind {
	case ast.KindIdentifier:
		if walk.isLocal(symbolAt(walk.typeChecker, expression)) {
			return allowLocalIdentifiers
		}
		return true
	case ast.KindExpressionWithTypeArguments, ast.KindAsExpression, ast.KindNonNullExpression:
		if ast.IsOptionalChain(expression) {
			return false
		}
		return walk.isReorderable(expression.Expression(), allowLocalIdentifiers)
	case ast.KindRegularExpressionLiteral, ast.KindStringLiteral, ast.KindNumericLiteral, ast.KindNullKeyword,
		ast.KindTrueKeyword, ast.KindFalseKeyword, ast.KindBigIntLiteral:
		return true
	case ast.KindPrefixUnaryExpression:
		unary := expression.AsPrefixUnaryExpression()
		switch unary.Operator {
		case ast.KindExclamationToken, ast.KindPlusToken, ast.KindMinusToken:
			return walk.isReorderable(unary.Operand, allowLocalIdentifiers)
		}
		return false
	case ast.KindBinaryExpression:
		binary := expression.AsBinaryExpression()
		return ast.IsLogicalOrCoalescingBinaryOperator(binary.OperatorToken.Kind) &&
			walk.isReorderable(binary.Left, allowLocalIdentifiers) &&
			walk.isReorderable(binary.Right, allowLocalIdentifiers)
	case ast.KindConditionalExpression:
		conditional := expression.AsConditionalExpression()
		return walk.isReorderable(conditional.Condition, allowLocalIdentifiers) &&
			walk.isReorderable(conditional.WhenTrue, allowLocalIdentifiers) &&
			walk.isReorderable(conditional.WhenFalse, allowLocalIdentifiers)
	case ast.KindArrayLiteralExpression:
		for _, element := range expression.AsArrayLiteralExpression().Elements.Nodes {
			if element.Kind == ast.KindSpreadElement || element.Kind == ast.KindOmittedExpression ||
				!walk.isReorderable(element, allowLocalIdentifiers) {
				return false
			}
		}
		return true
	case ast.KindObjectLiteralExpression:
		for _, property := range expression.AsObjectLiteralExpression().Properties.Nodes {
			switch property.Kind {
			case ast.KindPropertyAssignment:
				if property.Name().Kind == ast.KindComputedPropertyName ||
					!walk.isReorderable(property.Initializer(), allowLocalIdentifiers) {
					return false
				}
			case ast.KindShorthandPropertyAssignment:
				if !walk.isReorderable(property.Name(), allowLocalIdentifiers) {
					return false
				}
			default:
				return false
			}
		}
		return true
	case ast.KindPropertyAccessExpression, ast.KindElementAccessExpression:
		if ast.IsOptionalChain(expression) {
			return false
		}
		inner := expression
		for isMemberExpression(inner) {
			inner = ast.SkipParentheses(inner.Expression())
		}
		return inner.Kind == ast.KindIdentifier && !walk.isLocal(symbolAt(walk.typeChecker, inner))
	case ast.KindArrowFunction:
		body := expression.Body()
		if body.Kind == ast.KindBlock {
			return len(body.AsBlock().Statements.Nodes) == 0
		}
		return walk.isReorderable(body, false)
	case ast.KindCallExpression:
		if ast.IsOptionalChain(expression) {
			return false
		}
		call := expression.AsCallExpression()
		if !walk.isReorderable(call.Expression, allowLocalIdentifiers) {
			return false
		}
		for _, argument := range call.Arguments.Nodes {
			if argument.Kind == ast.KindSpreadElement || !walk.isReorderable(argument, allowLocalIdentifiers) {
				return false
			}
		}
		return true
	}
	return false
}

// cookedMatchesRaw reports whether a tagged template's text reads the same cooked and raw, which
// upstream requires. An invalid escape has no cooked value at all.
//
// The raw value is the source between the backticks with line terminators normalized to `\n`, as the
// language defines it.
func (walk *bailoutWalk) cookedMatchesRaw(template *ast.Node) bool {
	if template.AsNoSubstitutionTemplateLiteral().TemplateFlags&ast.TokenFlagsContainsInvalidEscape != 0 {
		return false
	}
	span := tokenRange(walk.sourceFile, template)
	text := walk.sourceFile.Text()
	if span.Pos()+1 > span.End()-1 || span.End() > len(text) {
		return false
	}
	raw := text[span.Pos()+1 : span.End()-1]
	raw = strings.ReplaceAll(strings.ReplaceAll(raw, "\r\n", "\n"), "\r", "\n")
	return raw == template.Text()
}

// isLocal reports whether a binding belongs to the compiled function. Anything else, a module-level
// binding, an import or a true global, is what upstream's `resolveIdentifier` calls not an
// `Identifier`.
func (walk *bailoutWalk) isLocal(symbol *ast.Symbol) bool {
	return declaredWithin(symbol, walk.root)
}

// declaredWithin reports whether a binding is declared inside a function: in its parameters, its body,
// or as the name of a function expression, which binds in the function's own scope. A function
// declaration's own name binds in the scope around it.
func declaredWithin(symbol *ast.Symbol, function *ast.Node) bool {
	if symbol == nil || function == nil {
		return false
	}
	sourceFile := ast.GetSourceFileOfNode(function)
	for _, declaration := range symbol.Declarations() {
		if declaration == function && function.Kind == ast.KindFunctionDeclaration {
			continue
		}
		if ast.GetSourceFileOfNode(declaration) != sourceFile {
			continue
		}
		if declaration.Pos() >= function.Pos() && declaration.End() <= function.End() {
			return true
		}
	}
	return false
}

// isMemberExpression reports whether a node is Babel's `MemberExpression`: a property read that is
// not part of an optional chain, which Babel calls `OptionalMemberExpression`.
func isMemberExpression(node *ast.Node) bool {
	return (node.Kind == ast.KindPropertyAccessExpression || node.Kind == ast.KindElementAccessExpression) &&
		!ast.IsOptionalChain(node)
}

// spreadOperand is the operand of a spread element, or the element itself.
func spreadOperand(node *ast.Node) *ast.Node {
	if node.Kind == ast.KindSpreadElement {
		return node.AsSpreadElement().Expression
	}
	return node
}

// babelType names a TypeScript node by the Babel node type upstream's reason texts print.
func babelType(node *ast.Node) string {
	expression := ast.SkipParentheses(node)
	switch expression.Kind {
	case ast.KindIdentifier:
		return "Identifier"
	case ast.KindPropertyAccessExpression, ast.KindElementAccessExpression:
		if ast.IsOptionalChain(expression) {
			return "OptionalMemberExpression"
		}
		return "MemberExpression"
	case ast.KindCallExpression:
		if ast.IsOptionalChain(expression) {
			return "OptionalCallExpression"
		}
		return "CallExpression"
	case ast.KindNewExpression:
		return "NewExpression"
	case ast.KindStringLiteral:
		return "StringLiteral"
	case ast.KindNumericLiteral:
		return "NumericLiteral"
	case ast.KindBigIntLiteral:
		return "BigIntLiteral"
	case ast.KindTrueKeyword, ast.KindFalseKeyword:
		return "BooleanLiteral"
	case ast.KindNullKeyword:
		return "NullLiteral"
	case ast.KindRegularExpressionLiteral:
		return "RegExpLiteral"
	case ast.KindNoSubstitutionTemplateLiteral, ast.KindTemplateExpression:
		return "TemplateLiteral"
	case ast.KindTaggedTemplateExpression:
		return "TaggedTemplateExpression"
	case ast.KindArrowFunction:
		return "ArrowFunctionExpression"
	case ast.KindFunctionExpression:
		return "FunctionExpression"
	case ast.KindClassExpression:
		return "ClassExpression"
	case ast.KindObjectLiteralExpression:
		return "ObjectExpression"
	case ast.KindArrayLiteralExpression:
		return "ArrayExpression"
	case ast.KindConditionalExpression:
		return "ConditionalExpression"
	case ast.KindBinaryExpression:
		operator := expression.AsBinaryExpression().OperatorToken.Kind
		switch {
		case ast.IsLogicalOrCoalescingBinaryOperator(operator):
			return "LogicalExpression"
		case operator == ast.KindCommaToken:
			return "SequenceExpression"
		case ast.IsAssignmentOperator(operator):
			return "AssignmentExpression"
		}
		return "BinaryExpression"
	case ast.KindPrefixUnaryExpression:
		operator := expression.AsPrefixUnaryExpression().Operator
		if operator == ast.KindPlusPlusToken || operator == ast.KindMinusMinusToken {
			return "UpdateExpression"
		}
		return "UnaryExpression"
	case ast.KindPostfixUnaryExpression:
		return "UpdateExpression"
	case ast.KindTypeOfExpression, ast.KindVoidExpression, ast.KindDeleteExpression:
		return "UnaryExpression"
	case ast.KindAwaitExpression:
		return "AwaitExpression"
	case ast.KindYieldExpression:
		return "YieldExpression"
	case ast.KindAsExpression:
		return "TSAsExpression"
	case ast.KindSatisfiesExpression:
		return "TSSatisfiesExpression"
	case ast.KindNonNullExpression:
		return "TSNonNullExpression"
	case ast.KindTypeAssertionExpression:
		return "TSTypeAssertion"
	case ast.KindExpressionWithTypeArguments:
		return "TSInstantiationExpression"
	case ast.KindMetaProperty:
		return "MetaProperty"
	case ast.KindThisKeyword:
		return "ThisExpression"
	case ast.KindSuperKeyword:
		return "Super"
	case ast.KindImportKeyword:
		return "Import"
	case ast.KindJsxElement, ast.KindJsxSelfClosingElement:
		return "JSXElement"
	case ast.KindJsxFragment:
		return "JSXFragment"
	case ast.KindSpreadElement:
		return "SpreadElement"
	}
	return expression.Kind.String()
}
