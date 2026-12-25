package javascript

import (
	"fmt"
	"strings"

	"github.com/system-inc/cohere/internal/format/doc"
	"github.com/system-inc/cohere/internal/format/printing"
)

// print/jsx.js, second half: the wrapping parentheses, attributes, expression containers, opening and
// closing elements and fragments, and the printJsx dispatch. printJsxElementInternal and
// printJsxChildren are in print_jsx_children.go.

// isNoWrapParent is upstream's isNoWrapParent, a createTypeCheckFunction.
func isNoWrapParent(node Node) bool {
	return node.Is(
		"ArrayExpression",
		"JSXAttribute",
		"JSXElement",
		"JSXExpressionContainer",
		"JSXFragment",
		"ExpressionStatement",
		"NewExpression",
		"CallExpression",
		"OptionalCallExpression",
		"ConditionalExpression",
		"JsExpressionRoot",
		"MatchExpressionCase",
	)
}

// maybeWrapJsxElementInParens is upstream's maybeWrapJsxElementInParens.
func maybeWrapJsxElementInParens(path *Path, elem Doc, options *Options) Doc {
	parent := parentOf(path)

	if isNoWrapParent(parent) {
		return elem
	}

	shouldBreak := shouldBreakJsxElement(path)
	needsParens := needsParentheses(path, options)

	var openParen Doc = emptyDoc
	var closeParen Doc = emptyDoc
	if !needsParens {
		openParen, closeParen = ifBreak(doc.Text("("), nil), ifBreak(doc.Text(")"), nil)
	}
	return groupWithIn(path, concatIn(path, openParen,
		indentIn(path, concatIn(path, softline, elem)),
		softline,
		closeParen,
	),
		doc.GroupOptions{ShouldBreak: shouldBreak},
	)
}

// shouldBreakJsxElement is upstream's shouldBreakJsxElement.
func shouldBreakJsxElement(path *Path) bool {
	isCallArgument := func(value PathValue, key string, _ int, _ bool) bool {
		node, _ := value.Node()
		return key == "arguments" && isCallExpression(node)
	}
	return path.Match(
		nil,
		keyIsType("body", "ArrowFunctionExpression"),
		isCallArgument,
	) &&
		// Babel
		(path.Match(
			nil,
			nil,
			nil,
			keyIsType("expression", "JSXExpressionContainer"),
		) ||
			// Estree
			path.Match(
				nil,
				nil,
				nil,
				keyIsType("expression", "ChainExpression"),
				keyIsType("expression", "JSXExpressionContainer"),
			))
}

// printJsxAttribute is upstream's printJsxAttribute. jsxSingleQuote is never set in our
// configurations, so the preferred quote is always the double quote.
func printJsxAttribute(path *Path, options *Options, print PrintFunction) Doc {
	current := node(path)
	parts := []Doc{print("name", nil)}

	if current.Child("value") != nil {
		var result Doc
		if isStringLiteral(current.Child("value")) {
			raw := getRaw(current.Child("value"))
			// Remove enclosing quotes and unescape
			// all quotes so we get an accurate preferred quote
			final := raw[1 : len(raw)-1]
			final = strings.ReplaceAll(final, "&apos;", "'")
			final = strings.ReplaceAll(final, "&quot;", `"`)
			quote := getPreferredQuote(final, false)
			if quote == `"` {
				final = strings.ReplaceAll(final, `"`, "&quot;")
			} else {
				final = strings.ReplaceAll(final, "'", "&apos;")
			}
			result = call(path, func(path *Path) Doc {
				return printing.PrintComments(
					path,
					doc.ReplaceEndOfLine(doc.Text(quote+final+quote), nil),
					options,
					nil,
				)
			}, "value")
		} else {
			result = print("value", nil)
		}
		parts = append(parts, doc.Text("="), result)
	}

	return concatIn(path, parts...)
}

// printJsxExpressionContainer is upstream's printJsxExpressionContainer.
func printJsxExpressionContainer(path *Path, options *Options, print PrintFunction) Doc {
	current := node(path)

	var shouldInline func(node Node, parent Node) bool
	shouldInline = func(node Node, parent Node) bool {
		return node.Is("JSXEmptyExpression") ||
			(!hasAnyComment(node) &&
				(isArrayExpression(node) ||
					isObjectExpression(node) ||
					node.Is("ArrowFunctionExpression") ||
					(node.Is("AwaitExpression") &&
						(shouldInline(node.Child("argument"), node) ||
							node.Child("argument").Is("JSXElement"))) ||
					isCallExpression(stripChainElementWrappers(node)) ||
					node.Is("FunctionExpression") ||
					node.Is("TemplateLiteral") ||
					node.Is("TaggedTemplateExpression") ||
					node.Is("DoExpression") ||
					(isJsxElement(parent) &&
						(node.Is("ConditionalExpression") || isBinaryish(node)))))
	}

	if shouldInline(current.Child("expression"), parentOf(path)) {
		return groupIn(path, concatIn(path, doc.Text("{"), print("expression", nil), lineSuffixBoundary, doc.Text("}")))
	}

	return groupIn(path, concatIn(path, doc.Text("{"),
		indentIn(path, concatIn(path, softline, print("expression", nil))),
		softline,
		lineSuffixBoundary,
		doc.Text("}"),
	))
}

// printJsxOpeningElement is upstream's printJsxOpeningElement. singleAttributePerLine is never set in
// our configurations, so attributeLine is always line.
func printJsxOpeningElement(path *Path, options *Options, print PrintFunction) Doc {
	current := node(path)
	attributes := current.List("attributes")

	nameHasComments := hasAnyComment(current.Child("name")) || hasAnyComment(current.Child("typeArguments")) ||
		partHasLineComment(current.Child("name"))

	// Don't break self-closing elements with no attributes and no comments
	if current.Bool("selfClosing") && len(attributes) == 0 && !nameHasComments {
		return concatIn(path, doc.Text("<"), print("name", nil), print("typeArguments", nil), doc.Text(" />"))
	}

	// don't break up opening elements with a single long text attribute
	if len(attributes) == 1 &&
		isStringLiteral(attributes[0].Child("value")) &&
		!strings.Contains(attributes[0].Child("value").String("value"), "\n") &&
		// We should break for the following cases:
		// <div
		//   // comment
		//   attr="value"
		// >
		// <div
		//   attr="value"
		//   // comment
		// >
		!nameHasComments &&
		!hasAnyComment(attributes[0]) {
		parts := []Doc{
			doc.Text("<"),
			print("name", nil),
			print("typeArguments", nil),
			doc.Text(" "),
		}
		parts = append(parts, printAll(path, print, "attributes")...)
		parts = append(parts, commentEndsInTag(path))
		if current.Bool("selfClosing") {
			parts = append(parts, doc.Text(" />"))
		} else {
			parts = append(parts, doc.Text(">"))
		}
		return groupIn(path, concatIn(path, parts...))
	}

	// We should print the opening element expanded if any prop value is a
	// string literal with newlines
	shouldBreak := false
	for _, attribute := range attributes {
		if isStringLiteral(attribute.Child("value")) &&
			strings.Contains(attribute.Child("value").String("value"), "\n") {
			shouldBreak = true
			break
		}
	}

	attributeLine := line

	parts := []Doc{
		doc.Text("<"),
		printJsxOpeningName(path, print),
		print("typeArguments", nil),
		indentIn(path, doc.Concat(mapPath(path, func(path *Path, _ int) Doc {
			var separator Doc
			if path.IsFirst() {
				separator = attributeLine
			} else if isNextLineEmptyAfter(previousOf(path), options) {
				separator = concatIn(path, hardline, hardline)
			} else {
				separator = attributeLine
			}
			return concatIn(path, separator, print("", nil))
		}, "attributes")),
		),
	}
	parts = append(parts, printEndOfOpeningTag(current, options, nameHasComments)...)
	return groupWithIn(path, concatIn(path, parts...), doc.GroupOptions{ShouldBreak: shouldBreak})
}

// @system-inc: printJsxOpeningName is an opening tag's name, kept apart from the `<` when a comment comes first
// (#rp7bh3g), as upstream keeps a closing tag's from its `</`. Upstream prints the comment right after the `<`, where
// `</` opens a closing tag instead, so the file no longer parses.
func printJsxOpeningName(path *Path, print PrintFunction) Doc {
	name, printed := node(path).Child("name"), print("name", nil)
	if hasComment(name, commentLeading|commentLine, nil) {
		return indentIn(path, concatIn(path, hardline, printed))
	}
	if hasComment(name, commentLeading|commentBlock, nil) {
		return concatIn(path, doc.Text(" "), printed)
	}
	return printed
}

// @system-inc: partHasLineComment is whether a part of a dotted or namespaced name has a line comment, `<a. // note`,
// which must end its line inside the tag as one on the whole name does (#rp7bh3g). Upstream asks the whole name alone.
func partHasLineComment(name Node) bool {
	for _, key := range []string{"object", "property", "namespace", "name"} {
		if part := name.Child(key); part != nil &&
			(hasComment(part, commentLine, nil) || partHasLineComment(part)) {
			return true
		}
	}
	return false
}

// @system-inc: commentEndsInTag goes before a tag's `>` where the page's text can follow it, and ends the line there
// when a line comment is still waiting for its line to end (#rp7bh3g). Upstream prints the `>` first and the comment
// after it, among the element's children, where it's no comment but words on the page. A tag code follows is left as
// upstream prints it, the comment after the statement.
func commentEndsInTag(path *Path) Doc {
	if tag := node(path); tag.Is("JSXOpeningElement") && !tag.Bool("selfClosing") {
		return lineSuffixBoundary
	}
	if element, isPresent := path.GetParentNode(1); isPresent && element.Is("JSXElement", "JSXFragment") {
		return lineSuffixBoundary
	}
	return emptyDoc
}

// printEndOfOpeningTag is upstream's printEndOfOpeningTag; it returns the array upstream spreads.
func printEndOfOpeningTag(node Node, options *Options, nameHasComments bool) []Doc {
	if node.Bool("selfClosing") {
		return []Doc{line, doc.Text("/>")}
	}
	bracketSameLine := shouldPrintBracketSameLine(
		node,
		options,
		nameHasComments,
	)
	if bracketSameLine {
		// @system-inc: a line comment inside the name ends its line first (see commentEndsInTag). Below, the softline
		// ends it, since a line comment breaks the group around it.
		return []Doc{lineSuffixBoundary, doc.Text(">")}
	}
	return []Doc{softline, doc.Text(">")}
}

// shouldPrintBracketSameLine is upstream's shouldPrintBracketSameLine. The deprecated
// jsxBracketSameLine is not an option our configurations can set, so only bracketSameLine is read.
func shouldPrintBracketSameLine(node Node, options *Options, nameHasComments bool) bool {
	attributes := node.List("attributes")
	lastAttrHasTrailingComments := len(attributes) > 0 &&
		hasComment(attributes[len(attributes)-1], commentTrailing, nil)
	// Simple tags (no attributes and no comment in tag name) should be
	// kept unbroken regardless of `bracketSameLine`.
	// jsxBracketSameLine is deprecated in favour of bracketSameLine,
	// but is still needed for backwards compatibility.
	return (len(attributes) == 0 && !nameHasComments) ||
		(settingsOf(options).BracketSameLine &&
			// We should print the bracket in a new line for the following cases:
			// <div
			//   // comment
			// >
			// <div
			//   attr // comment
			// >
			(!nameHasComments || len(attributes) > 0) &&
			!lastAttrHasTrailingComments)
}

// printJsxClosingElement is upstream's printJsxClosingElement.
func printJsxClosingElement(path *Path, options *Options, print PrintFunction) Doc {
	current := node(path)
	parts := []Doc{doc.Text("</")}

	printed := print("name", nil)
	if hasComment(current.Child("name"), commentLeading|commentLine, nil) {
		parts = append(parts, indentIn(path, concatIn(path, hardline, printed)), hardline)
	} else if hasComment(current.Child("name"), commentLeading|commentBlock, nil) {
		parts = append(parts, doc.Text(" "), printed)
	} else {
		parts = append(parts, printed)
	}

	parts = append(parts, commentEndsInTag(path), doc.Text(">"))

	return concatIn(path, parts...)
}

// printJsxOpeningClosingFragment is upstream's printJsxOpeningClosingFragment.
func printJsxOpeningClosingFragment(path *Path, options *Options) Doc {
	current := node(path)
	nodeHasComment := hasAnyComment(current)
	hasOwnLineComment := hasComment(current, commentLine, nil)
	isOpeningFragment := current.Is("JSXOpeningFragment")

	open := "</"
	if isOpeningFragment {
		open = "<"
	}
	var leading Doc = emptyDoc
	if hasOwnLineComment {
		leading = hardline
	} else if nodeHasComment {
		// @system-inc: a space in an opening fragment too, for the reason printJsxOpeningName gives (#rp7bh3g).
		leading = doc.Text(" ")
	}
	var trailing Doc = emptyDoc
	if hasOwnLineComment {
		trailing = hardline
	}
	return concatIn(path, textDoc(open),
		indentIn(path, concatIn(path, leading,
			printing.PrintDanglingComments(path, options, printing.DanglingOptions[Node]{}),
		)),
		trailing,
		doc.Text(">"),
	)
}

// printJsxElement is upstream's printJsxElement.
func printJsxElement(path *Path, options *Options, print PrintFunction) Doc {
	elem := printing.PrintComments(
		path,
		printJsxElementInternal(path, options, print),
		options,
		nil,
	)
	return maybeWrapJsxElementInParens(path, elem, options)
}

// printJsxEmptyExpression is upstream's printJsxEmptyExpression.
func printJsxEmptyExpression(path *Path, options *Options) Doc {
	current := node(path)
	requiresHardline := hasComment(current, commentLine, nil)

	var trailing Doc = emptyDoc
	if requiresHardline {
		trailing = hardline
	}
	return concatIn(
		path,
		printing.PrintDanglingComments(path, options, printing.DanglingOptions[Node]{Indent: requiresHardline}),
		trailing,
	)
}

// printJsxSpreadAttributeOrChild is upstream's printJsxSpreadAttributeOrChild:
// `JSXSpreadAttribute` and `JSXSpreadChild`.
func printJsxSpreadAttributeOrChild(path *Path, options *Options, print PrintFunction) Doc {
	current := node(path)
	name := "expression"
	if current.Is("JSXSpreadAttribute") {
		name = "argument"
	}
	return concatIn(path, doc.Text("{"),
		call(path, func(path *Path) Doc {
			printed := concatIn(path, doc.Text("..."), print("", nil))
			if !hasAnyComment(node(path)) {
				return printed
			}
			return concatIn(
				path,
				indentIn(path, concatIn(path, softline, printing.PrintComments(path, printed, options, nil))),
				softline,
			)
		}, name),
		doc.Text("}"),
	)
}

// printJsx is upstream's printJsx. It returns nil for a node that is not JSX, where upstream returns
// undefined, so the dispatch moves on to the TypeScript and ESTree printers.
func printJsx(path *Path, options *Options, print PrintFunction) Doc {
	current := node(path)

	// JSX nodes always starts with `JSX`
	if !strings.HasPrefix(current.Type(), "JSX") {
		return nil
	}

	switch current.Type() {
	case "JSXAttribute":
		return printJsxAttribute(path, options, print)
	case "JSXIdentifier":
		return doc.Text(current.String("name"))
	case "JSXNamespacedName":
		return join(doc.Text(":"), []Doc{print("namespace", nil), print("name", nil)})
	case "JSXMemberExpression":
		return join(doc.Text("."), []Doc{print("object", nil), print("property", nil)})
	case "JSXSpreadAttribute", "JSXSpreadChild":
		return printJsxSpreadAttributeOrChild(path, options, print)
	case "JSXExpressionContainer":
		return printJsxExpressionContainer(path, options, print)
	case "JSXFragment", "JSXElement":
		return printJsxElement(path, options, print)
	case "JSXOpeningElement":
		return printJsxOpeningElement(path, options, print)
	case "JSXClosingElement":
		return printJsxClosingElement(path, options, print)
	case "JSXOpeningFragment", "JSXClosingFragment":
		return printJsxOpeningClosingFragment(path, options /* , print*/)
	case "JSXEmptyExpression":
		return printJsxEmptyExpression(path, options /* , print*/)
	case "JSXText":
		/* c8 ignore next */
		// Invariant: the parser builds JSXText only as an element's or fragment's child, which printJsxElement
		// prints itself, as upstream assumes.
		panic("JSXText should be handled by JSXElement")
	default:
		/* c8 ignore next */
		// Invariant: the parser builds no JSX node type this switch misses, as Prettier's printer assumes.
		panic(fmt.Sprintf("unexpected node type %q in JSX", current.Type()))
	}
}

// isEmptyJsxElement is upstream's isEmptyJsxElement.
func isEmptyJsxElement(node Node) bool {
	children := node.List("children")
	if len(children) == 0 {
		return true
	}
	if len(children) > 1 {
		return false
	}

	// if there is one text child and does not contain any meaningful text
	// we can treat the element as empty.
	child := children[0]
	return child.Is("JSXText") && !isMeaningfulJsxText(child)
}

// isJsxWhitespaceExpression is upstream's isJsxWhitespaceExpression:
// detect an expression node representing `{" "}`.
func isJsxWhitespaceExpression(node Node) bool {
	return node.Is("JSXExpressionContainer") &&
		isStringLiteral(node.Child("expression")) &&
		node.Child("expression").String("value") == " " &&
		!hasAnyComment(node.Child("expression"))
}
