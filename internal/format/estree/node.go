// Package estree is the ESTree tree Prettier's JavaScript printer reads, built from typescript-go's AST.
//
// Prettier formats TypeScript through a pipeline of three stages: the TypeScript parser, then
// typescript-estree's converter, then the printer. cohere already holds the first stage's output, so
// this package is the second stage ported to Go (convert.go follows typescript-estree's convert.js
// case for case) plus Prettier's own parse postprocess, and the printer reads what it produces.
//
// # Why the node is dynamic
//
// Prettier's printer reaches into nodes by property name, constantly and generically: path.call(print,
// "callee"), a visitor-key walk for comment attachment, `node[key]` comparisons between siblings. A
// struct per ESTree type would make every one of those a switch. So a Node is a type name, a range,
// and an ordered list of named properties, and the printer port reads like its source:
//
//	node.callee.type === "Identifier"     node.Child("callee").Is("Identifier")
//
// Every accessor is nil-safe on a nil *Node, because the JavaScript it ports leans on optional
// chaining everywhere and a nil dereference would turn `undefined` into a crash.
//
// # Offsets are bytes
//
// Ranges are byte offsets into the UTF-8 source, where Prettier's are UTF-16 indexes. The difference
// is invisible as long as every text operation agrees on the unit, and here they all do: slicing,
// searching for newlines, and skipping whitespace all walk bytes, decoding a rune only where a
// multi-byte character can be whitespace or a line terminator. Width is measured on the text itself,
// never derived from offsets.
package estree

import "github.com/system-inc/cohere/internal/format/printing"

// Node is one ESTree node, or one comment: comments are {type: "Line" | "Block", value} objects in
// Prettier and travel through the same paths, so they are Nodes too.
//
// Comment bookkeeping (node.comments, comment.leading, comment.printed) is the shared print core's
// CommentFields, embedded so the core reads and writes it the same way for every language. The core
// keys its caches on node identity, which is why a Node is always used through a pointer.
type Node struct {
	nodeType string
	Range    [2]int

	properties []property

	printing.CommentFields[*Node]

	// Parenthesized is Prettier's node.extra.parenthesized, set when the parser saw redundant parentheses.
	Parenthesized bool

	// ContentEnd is Prettier's node.__contentEnd, the end before a trailing semicolon, when HasContentEnd.
	ContentEnd    int
	HasContentEnd bool
}

type property struct {
	key   string
	value Value
}

func (*Node) isValue() {}

// New makes a node with its properties in the order given.
//
// The properties are allocated at their final length, rather than grown one Set at a time: growing them
// was 3.5M of the conversion's 11.9M allocations on a project of 3,926 program files (#k8cht0w). The slice is only
// read, so a caller's literal stays on its stack.
func New(nodeType string, start int, end int, properties []Property) *Node {
	node := &Node{nodeType: nodeType, Range: [2]int{start, end}, properties: make([]property, 0, len(properties))}
	for _, given := range properties {
		node.Set(given.Key, given.Value)
	}
	return node
}

// Is reports whether the node exists and has one of the types.
func (node *Node) Is(types ...string) bool {
	if node == nil {
		return false
	}
	for _, nodeType := range types {
		if node.nodeType == nodeType {
			return true
		}
	}
	return false
}

// Type is node.type, or "" for a missing node.
func (node *Node) Type() string {
	if node == nil {
		return ""
	}
	return node.nodeType
}

// SetType replaces node.type, which Prettier's postprocess and printers do in place.
func (node *Node) SetType(nodeType string) { node.nodeType = nodeType }

// Get is node[key]: the property's value, or nil when it is absent.
func (node *Node) Get(key string) Value {
	if node == nil {
		return nil
	}
	for index := range node.properties {
		if node.properties[index].key == key {
			return node.properties[index].value
		}
	}
	return nil
}

// Field is node[name] for the shared print core. "comments" is the attached comments, which live in
// CommentFields rather than among the properties.
//
// The core navigates only to children, lists of them, and css's url() string among a paren group's groups,
// so a string is a leaf and any other value reads as missing, which no printer reaches: the core asks only
// for visitor keys, "comments" and the children a printer names.
func (node *Node) Field(name string) printing.Value[*Node] {
	if name == "comments" {
		if node == nil || len(node.Comments) == 0 {
			return printing.Value[*Node]{}
		}
		return printing.ListValue(node.Comments)
	}
	switch typed := node.Get(name).(type) {
	case *Node:
		return printing.NodeValue(typed)
	case Nodes:
		return printing.ListValue([]*Node(typed))
	case Values:
		// A nil list stays nil, which the core reads as nothing, as it read the nil slice.
		var values []printing.Value[*Node]
		if typed != nil {
			values = make([]printing.Value[*Node], len(typed))
		}
		for index, element := range typed {
			switch typedElement := element.(type) {
			case *Node:
				values[index] = printing.NodeValue(typedElement)
			case String:
				values[index] = printing.LeafValue[*Node](string(typedElement))
			default:
				// Only a node or a string is an element the core reads; any other element stays missing.
			}
		}
		return printing.MixedListValue(values)
	case String:
		return printing.LeafValue[*Node](string(typed))
	default:
		// The core reads no flag, number, record, regex or template value, so each reads as missing.
	}
	return printing.Value[*Node]{}
}

// CommentData is the shared print core's access to the comment bookkeeping.
func (node *Node) CommentData() *printing.CommentFields[*Node] { return &node.CommentFields }

// Has is `key in node`: whether the property exists, even with a nil value.
func (node *Node) Has(key string) bool {
	if node == nil {
		return false
	}
	for index := range node.properties {
		if node.properties[index].key == key {
			return true
		}
	}
	return false
}

// Set writes node[key], appending a new property at the end the way JavaScript does.
func (node *Node) Set(key string, value Value) {
	// A typed nil stored in an interface is not == nil, which would make a missing child look present.
	stored := value
	switch typed := value.(type) {
	case *Node:
		if typed == nil {
			stored = nil
		}
	case *TemplateValue:
		if typed == nil {
			stored = nil
		}
	case Boolean, Integer, Nodes, Number, Record, *Regex, String, Values:
		// No scalar can be nil, a nil array or record is still present, and a regex is never built nil.
	}
	for index := range node.properties {
		if node.properties[index].key == key {
			node.properties[index].value = stored
			return
		}
	}
	node.properties = append(node.properties, property{key: key, value: stored})
}

// Delete removes node[key].
func (node *Node) Delete(key string) {
	for index := range node.properties {
		if node.properties[index].key == key {
			node.properties = append(node.properties[:index], node.properties[index+1:]...)
			return
		}
	}
}

// Keys are the property names in insertion order.
func (node *Node) Keys() []string {
	if node == nil {
		return nil
	}
	keys := make([]string, len(node.properties))
	for index, property := range node.properties {
		keys[index] = property.key
	}
	return keys
}

// Child is node[key] when it is a node.
func (node *Node) Child(key string) *Node {
	child, _ := node.Get(key).(*Node)
	return child
}

// List is node[key] when it is an array of nodes. Elements may be nil, as array holes are.
func (node *Node) List(key string) []*Node {
	list, _ := node.Get(key).(Nodes)
	return list
}

// String is node[key] when it is a string.
func (node *Node) String(key string) string {
	text, _ := node.Get(key).(String)
	return string(text)
}

// Bool is node[key] when it is a boolean, JavaScript's `node.key === true`.
func (node *Node) Bool(key string) bool {
	value, _ := node.Get(key).(Boolean)
	return bool(value)
}

// Truthy is JavaScript's truthiness of node[key].
func (node *Node) Truthy(key string) bool {
	return IsTruthy(node.Get(key))
}

// IsTruthy is JavaScript's truthiness for the values a node holds. An array and an object are truthy
// empty or nil, as JavaScript's are.
func IsTruthy(value Value) bool {
	switch typed := value.(type) {
	case nil:
		return false
	case Boolean:
		return bool(typed)
	case String:
		return typed != ""
	case Number:
		return typed != 0 && typed == typed
	case Integer:
		return typed != 0
	case *Node:
		return typed != nil
	default:
		return true
	}
}

// Start is the node's range start, before Prettier's decorator adjustment (see LocStart).
func (node *Node) Start() int { return node.Range[0] }

// End is the node's range end.
func (node *Node) End() int { return node.Range[1] }

// VisitorKeys is Prettier's getVisitorKeys(node): the properties that hold child nodes, in order.
func VisitorKeys(node *Node) []string {
	return visitorKeys[node.nodeType]
}

// HasVisitorKeys reports whether Prettier knows the type at all.
func HasVisitorKeys(nodeType string) bool {
	_, known := visitorKeys[nodeType]
	return known
}

// ChildNodes are the node's children in visitor-key order, flattening arrays and skipping holes.
func ChildNodes(node *Node) []*Node {
	var children []*Node
	for _, key := range VisitorKeys(node) {
		switch value := node.Get(key).(type) {
		case *Node:
			children = append(children, value)
		case Nodes:
			for _, child := range value {
				if child != nil {
					children = append(children, child)
				}
			}
		case Boolean, Integer, Number, Record, *Regex, String, *TemplateValue, Values:
			// A scalar, a regex or a template value holds no node, and css's lists and records are not walked here.
		}
	}
	return children
}
