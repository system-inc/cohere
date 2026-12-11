package markdown_testing

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/format/markdown/mdast"
)

var (
	// spaceRun is a run of spaces and tabs, which never crosses a line.
	spaceRun = regexp.MustCompile(`[ \t]+`)
	// lineStartSpace is the one space a line's indentation is left as once its runs are made one space.
	lineStartSpace = regexp.MustCompile(`(?m)^ `)
	// lineBreakRun is a run of whitespace holding a line break, which proseWrap may join or move.
	lineBreakRun = regexp.MustCompile(`[ \t]*\n[ \t\n]*`)
)

// SpacingAsWritten says whether ours, formatted from input, keeps the input's prose text as written (ProseAsWritten)
// and differs from the fork's text in its runs of spaces and tabs, within a line or indenting it, and returns both
// with every such run made one space and no line starting with one, for the caller to compare what remains. A fork's
// text whose runs ours already prints fails as stale.
func SpacingAsWritten(input string, fork string, ours string) (string, string, error) {
	if proseError := ProseAsWritten(input, ours); proseError != nil {
		return "", "", proseError
	}
	if slices.Equal(spaceRun.FindAllString(fork, -1), spaceRun.FindAllString(ours, -1)) {
		return "", "", fmt.Errorf(
			"is listed as keeping spacing the fork rewrites (#jpejr6y), and ours prints the fork's spacing, " +
				"so take it off the list",
		)
	}
	return lineStartSpace.ReplaceAllString(spaceRun.ReplaceAllString(fork, " "), ""),
		lineStartSpace.ReplaceAllString(spaceRun.ReplaceAllString(ours, " "), ""),
		nil
}

// ProseAsWritten says whether ours, formatted from input, holds the input's prose text as written (proseText): the
// same text in the same nodes, each run of spaces and tabs within a line as the input wrote it.
func ProseAsWritten(input string, ours string) error {
	written, writtenError := proseText(input)
	if writtenError != nil {
		return fmt.Errorf("the input does not parse: %w", writtenError)
	}
	printed, printedError := proseText(ours)
	if printedError != nil {
		return fmt.Errorf("ours does not parse: %w", printedError)
	}
	if written != printed {
		return fmt.Errorf("ours does not keep the input's prose as written: the input's is\n%q\nand ours is\n%q",
			written, printed)
	}
	return nil
}

// proseText is the text of every text node in text's tree in document order, a marker between nodes so that text
// moved into another node reads differently, with each run of whitespace that holds a line break made one space.
func proseText(text string) (string, error) {
	_, root, parseError := parse(text)
	if parseError != nil {
		return "", parseError
	}
	var builder strings.Builder
	var walk func(node *mdast.Node)
	walk = func(node *mdast.Node) {
		if node.NodeType == "text" {
			builder.WriteString(lineBreakRun.ReplaceAllString(node.Value, " "))
			return
		}
		builder.WriteString("\x00" + node.NodeType + "\x00")
		for _, child := range node.Children {
			walk(child)
		}
	}
	walk(root)
	return builder.String(), nil
}
