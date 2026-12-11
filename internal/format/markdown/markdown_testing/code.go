package markdown_testing

import (
	"fmt"
	"strings"

	"github.com/system-inc/cohere/internal/format/markdown/mdast"
)

// CodeAsWritten says whether ours, formatted from input, holds the input's code as written where the fork's
// answer may hold its own, and returns the fork's text with our code put in place of the fork's. The input,
// the fork's text and ours must hold the same code nodes in the same order, and each of ours must keep what the
// input's wrote (writtenCode). What the caller compares next, the returned text against ours, is then the
// difference outside the code, which this rule does not excuse.
func CodeAsWritten(input string, fork string, ours string) (string, error) {
	writtenText, written, writtenError := codeNodes(input)
	if writtenError != nil {
		return "", fmt.Errorf("the input does not parse: %w", writtenError)
	}
	forkText, forked, forkError := codeNodes(fork)
	if forkError != nil {
		return "", fmt.Errorf("the fork's answer does not parse: %w", forkError)
	}
	oursText, printed, printedError := codeNodes(ours)
	if printedError != nil {
		return "", fmt.Errorf("ours does not parse: %w", printedError)
	}
	if len(written) != len(printed) || len(forked) != len(printed) {
		return "", fmt.Errorf(
			"the input holds %d code nodes, the fork's answer %d and ours %d, so they are not the same code",
			len(written),
			len(forked),
			len(printed),
		)
	}
	var withOurs strings.Builder
	forkOffset := 0
	for index, node := range printed {
		if written[index].NodeType != node.NodeType || forked[index].NodeType != node.NodeType {
			return "", fmt.Errorf(
				"code node %d is a %s in the input, a %s in the fork's answer and a %s in ours",
				index,
				written[index].NodeType,
				forked[index].NodeType,
				node.NodeType,
			)
		}
		if writtenCode(written[index], writtenText) != writtenCode(node, oursText) {
			return "", fmt.Errorf(
				"code node %d does not keep the input's code as written: the input's is\n%s\nand ours is\n%s",
				index,
				writtenCode(written[index], writtenText),
				writtenCode(node, oursText),
			)
		}
		withOurs.WriteString(forkText[forkOffset:forked[index].Position.Start.Offset])
		withOurs.WriteString(oursText[node.Position.Start.Offset:node.Position.End.Offset])
		forkOffset = forked[index].Position.End.Offset
	}
	withOurs.WriteString(forkText[forkOffset:])
	return withOurs.String(), nil
}

// codeNodeTypes are the nodes whose text the printer keeps as written: code blocks, inline code, math, html and
// liquid tags.
var codeNodeTypes = map[string]bool{"code": true, "inlineCode": true, "math": true, "html": true, "liquidNode": true}

// codeNodes is every code node in text's tree in document order, with the normalized text their offsets index.
func codeNodes(text string) (string, []*mdast.Node, error) {
	normalized, root, parseError := parse(text)
	if parseError != nil {
		return "", nil, parseError
	}
	var found []*mdast.Node
	var walk func(node *mdast.Node)
	walk = func(node *mdast.Node) {
		if codeNodeTypes[node.NodeType] {
			found = append(found, node)
			return
		}
		for _, child := range node.Children {
			walk(child)
		}
	}
	walk(root)
	return normalized, found, nil
}

// writtenCode is what a code node says, which the printer keeps as written: a code block's language, meta and
// text, math's meta and text, the text of html or a liquid tag, and an inline code span's text and the number of
// backticks it opened with in text.
func writtenCode(node *mdast.Node, text string) string {
	backticks := 0
	if node.NodeType == "inlineCode" {
		for offset := node.Position.Start.Offset; offset < len(text) && text[offset] == '`'; offset++ {
			backticks++
		}
	}
	return fmt.Sprintf(
		"%s lang %s meta %s value %q backticks %d",
		node.NodeType,
		optional(node.Lang),
		optional(node.Meta),
		node.Value,
		backticks,
	)
}

// optional is a field upstream can hold null: its string quoted, or null.
func optional(value *string) string {
	if value == nil {
		return "null"
	}
	return fmt.Sprintf("%q", *value)
}
