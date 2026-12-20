package css

// src/language-css/parse/utilities.js: addTypePrefix and addMissingType.

import (
	"regexp"
	"strings"

	"github.com/system-inc/cohere/internal/format/estree"
)

// addTypePrefix prefixes every type in the tree that does not already start with prefix (and does
// not match skipPrefix), children first.
//
// upstream deletes node.parent on the way; the Go trees have no parent links. A node whose type is ""
// is one whose JavaScript type was undefined, which upstream leaves alone (typeof is not "string").
func addTypePrefix(value estree.Value, prefix string, skipPrefix *regexp.Regexp) estree.Value {
	switch node := value.(type) {
	case *estree.Node:
		if node == nil {
			return value
		}
		for _, key := range node.Keys() {
			addTypePrefix(node.Get(key), prefix, skipPrefix)
		}
		if node.Type() != "" &&
			!strings.HasPrefix(node.Type(), prefix) &&
			(skipPrefix == nil || !skipPrefix.MatchString(node.Type())) {
			node.SetType(prefix + node.Type())
		}
	case estree.Nodes:
		for _, child := range node {
			addTypePrefix(child, prefix, skipPrefix)
		}
	case estree.Record:
		// A plain object (raws, spaces, source) is walked too, and a "type" string in it would be
		// prefixed the same way; none of the libraries put one there.
		for key, child := range node {
			addTypePrefix(child, prefix, skipPrefix)
			if text, isString := child.(estree.String); key == "type" && isString &&
				!strings.HasPrefix(string(text), prefix) &&
				(skipPrefix == nil || !skipPrefix.MatchString(string(text))) {
				node[key] = estree.String(prefix) + text
			}
		}
	case estree.Values:
		for _, child := range node {
			addTypePrefix(child, prefix, skipPrefix)
		}
	case estree.Boolean, estree.Integer, estree.Number, *estree.Regex, estree.String, *estree.TemplateValue:
		// A scalar, a regex or a template value holds no node and no type to prefix.
	}
	return value
}

// addMissingType gives a node that has a truthy value and no type the type "unknown", children first.
func addMissingType(value estree.Value) estree.Value {
	switch node := value.(type) {
	case *estree.Node:
		if node == nil {
			return value
		}
		for _, key := range node.Keys() {
			addMissingType(node.Get(key))
		}
		if node.Truthy("value") && node.Type() == "" {
			node.SetType("unknown")
		}
	case estree.Nodes:
		for _, child := range node {
			addMissingType(child)
		}
	case estree.Boolean, estree.Integer, estree.Number, estree.Record, *estree.Regex, estree.String,
		*estree.TemplateValue, estree.Values:
		// A media query tree, the only one this runs on, holds its nodes in nodes and node lists alone.
	}
	return value
}

// The helpers below are the glue's reads of the JavaScript objects the libraries hand back: property
// access with typeof checks, which upstream writes inline.

// sourceOf is node.source when it is an object.
func sourceOf(node *estree.Node) estree.Record {
	source, _ := node.Get("source").(estree.Record)
	return source
}

// ensureSource is `node.source ??= {}`.
func ensureSource(node *estree.Node) estree.Record {
	source := sourceOf(node)
	if source == nil {
		source = estree.Record{}
		node.Set("source", source)
	}
	return source
}

// rawStringIn is node.raws[key] when node.raws is an object and the property a string. An absent raws
// reads as an empty object.
func rawStringIn(node *estree.Node, key string) (string, bool) {
	raws, _ := node.Get("raws").(estree.Record)
	text, isString := raws[key].(estree.String)
	return string(text), isString
}

// isRawTruthy is whether node.raws[key] is truthy, false when node.raws is not an object.
func isRawTruthy(node *estree.Node, key string) bool {
	raws, _ := node.Get("raws").(estree.Record)
	return estree.IsTruthy(raws[key])
}

// mapIn is object[key] when it is an object.
func mapIn(object estree.Record, key string) estree.Record {
	value, _ := object[key].(estree.Record)
	return value
}

// numberIn is object[key] when `typeof object[key] === "number"`. The libraries' offsets, lines and
// columns are Integers; a Number is accepted the same way.
func numberIn(object estree.Record, key string) (int, bool) {
	return toNumber(object[key])
}

// numberProperty is node[key] when it is a number.
func numberProperty(node *estree.Node, key string) (int, bool) {
	return toNumber(node.Get(key))
}

// integerProperty is node[key] as a number, 0 when it is not one.
func integerProperty(node *estree.Node, key string) int {
	number, _ := numberProperty(node, key)
	return number
}

func toNumber(value estree.Value) (int, bool) {
	switch number := value.(type) {
	case estree.Integer:
		return int(number), true
	case estree.Number:
		// NaN is a number to typeof. postcss-values-parser writes one as a paren's end column, which
		// loc.js never reads (a paren's end comes from its sourceIndex); 0 keeps Go's conversion defined.
		if number != number {
			return 0, true
		}
		return int(number), true
	default:
		// Only an integer or a number is a number to typeof; every other kind is not one.
	}
	return 0, false
}

// hasStringType is `typeof node.type === "string"`: "" is a type upstream left undefined.
func hasStringType(node *estree.Node) bool {
	return node != nil && node.Type() != ""
}

// objectChildren are the objects upstream's walks visit under one property: the node, or the nodes in
// the array, skipping holes and strings (a url() argument the value parser cannot handle is a string
// among the groups). Plain objects (raws, spaces) are left out: upstream walks into them too, but they
// hold no type, no source and no sourceIndex, so nothing happens there.
func objectChildren(value estree.Value) []*estree.Node {
	switch typed := value.(type) {
	case *estree.Node:
		if typed != nil {
			return []*estree.Node{typed}
		}
	case estree.Nodes:
		children := make([]*estree.Node, 0, len(typed))
		for _, child := range typed {
			if child != nil {
				children = append(children, child)
			}
		}
		return children
	case estree.Values:
		children := make([]*estree.Node, 0, len(typed))
		for _, child := range typed {
			if node, isNode := child.(*estree.Node); isNode && node != nil {
				children = append(children, node)
			}
		}
		return children
	case estree.Boolean, estree.Integer, estree.Number, estree.Record, *estree.Regex, estree.String,
		*estree.TemplateValue:
		// A scalar holds no object, and a plain object is left out for the reason given above.
	}
	return nil
}

// isEmptyArray is `Array.isArray(value) && value.length === 0`.
func isEmptyArray(value estree.Value) bool {
	switch typed := value.(type) {
	case estree.Nodes:
		return len(typed) == 0
	case estree.Values:
		return len(typed) == 0
	default:
		// Only nodes and values are arrays; every other kind is not one, so it is no empty array.
	}
	return false
}

// firstTruthyString is `a || b || ""` over values that are strings when truthy.
func firstTruthyString(values ...estree.Value) string {
	for _, value := range values {
		if text, isString := value.(estree.String); isString && text != "" {
			return string(text)
		}
	}
	return ""
}

// sliceJavaScript is text.slice(start, end): negative indexes count from the end, and both clamp.
func sliceJavaScript(text string, start int, end int) string {
	clamp := func(index int) int {
		position := index
		if position < 0 {
			position += len(text)
		}
		return max(0, min(position, len(text)))
	}
	clampedStart := clamp(start)
	clampedEnd := clamp(end)
	if clampedStart >= clampedEnd {
		return ""
	}
	return text[clampedStart:clampedEnd]
}

// asString is value as a Go string, and whether it is a String: upstream's `typeof value === "string"`.
func asString(value estree.Value) (string, bool) {
	text, isString := value.(estree.String)
	return string(text), isString
}
