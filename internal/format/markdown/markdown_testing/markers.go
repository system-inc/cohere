// Package markdown_testing holds the one rule by which a markdown output may differ from the fork's recorded
// answer, so the markdown package's tests and native's judge it the same way.
//
// The printer keeps emphasis and strong markers as the source wrote them (#ztfxyw0), where the fork prints
// emphasis with `_`, or `*` where the text around it demands, and strong always with `**`. Both markers mean the
// same thing in markdown, so the fork's choice buys nothing and rewrites text kept verbatim. A case where ours
// now differs from the fork's answer is listed by its test, and only such a case, so no other difference hides
// behind this one.
package markdown_testing

import (
	"errors"
	"fmt"
	"strings"

	"github.com/system-inc/cohere/internal/format/arena"
	"github.com/system-inc/cohere/internal/format/markdown/mdast"
	"github.com/system-inc/cohere/internal/format/oracle_testing"
)

// Compare holds ours, what our printer gave for input, to the fork's recorded answer. A case that keepsMarkers
// does not name must match the answer byte for byte, as every recorded comparison does. A case it names must
// differ from the answer by markers alone (MarkersSwapped) and keep the input's markers on the same emphasis and
// strong (MarkersAsWritten); one that matches the answer again fails as stale, so the list only shrinks.
func Compare(answer oracle_testing.Answer, input string, ours string, keepsMarkers bool) error {
	if !keepsMarkers {
		if answer.Is(ours) {
			return nil
		}
		return errors.New(answer.Against(ours))
	}
	if answer.Is(ours) {
		return errors.New(
			"is listed as keeping markers the fork rewrites (#ztfxyw0), and ours now prints the fork's answer, " +
				"so take it off the list",
		)
	}
	if answer.Output == nil {
		return errors.New(answer.Against(ours))
	}
	if swappedError := MarkersSwapped(*answer.Output, ours); swappedError != nil {
		return fmt.Errorf("%w, and %s", swappedError, answer.Against(ours))
	}
	return MarkersAsWritten(input, ours)
}

// MarkersSwapped says whether ours differs from the fork's text only by `*` and `_` traded byte for byte: the
// same length, and at every byte where they differ one holds `*` and the other `_`. Any other difference is the
// printer's to explain, not this rule's.
func MarkersSwapped(fork string, ours string) error {
	if len(fork) != len(ours) {
		return fmt.Errorf(
			"ours is %d bytes and the fork's %d, so it differs by more than markers",
			len(ours),
			len(fork),
		)
	}
	for index := range len(fork) {
		if fork[index] == ours[index] {
			continue
		}
		if (fork[index] == '*' && ours[index] == '_') || (fork[index] == '_' && ours[index] == '*') {
			continue
		}
		return fmt.Errorf(
			"at byte %d ours holds %q and the fork's %q, which is no marker traded for the other",
			index,
			ours[index],
			fork[index],
		)
	}
	return nil
}

// MarkersAsWritten says whether ours, formatted from input, parses to the same emphasis and strong, nested the
// same way, each opened with the marker the input used. That is the claim the printer makes: the source's marker
// written back beside the same text means what it meant there.
func MarkersAsWritten(input string, ours string) error {
	written, writtenError := markers(input)
	if writtenError != nil {
		return fmt.Errorf("the input does not parse: %w", writtenError)
	}
	printed, printedError := markers(ours)
	if printedError != nil {
		return fmt.Errorf("ours does not parse: %w", printedError)
	}
	if strings.Join(written, "\n") != strings.Join(printed, "\n") {
		return fmt.Errorf(
			"ours does not keep the input's emphasis and strong as written: the input's are\n%s\nand ours are\n%s",
			strings.Join(written, "\n"),
			strings.Join(printed, "\n"),
		)
	}
	return nil
}

// markers is every emphasis and strong in text's tree in document order, each as its type, how many emphasis
// and strong hold it, and the marker it opened with. text is normalized as native.Formatter normalizes a file
// before any printer: a byte order mark removed and line endings made \n.
func markers(text string) ([]string, error) {
	normalized := strings.TrimPrefix(text, "\ufeff")
	normalized = strings.ReplaceAll(normalized, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	root, parseError := mdast.ParseMarkdown(normalized, &arena.Arena[mdast.Node]{})
	if parseError != nil {
		return nil, parseError
	}
	var found []string
	var walk func(node *mdast.Node, depth int)
	walk = func(node *mdast.Node, depth int) {
		childDepth := depth
		width := 0
		switch node.NodeType {
		case "emphasis":
			width = 1
		case "strong":
			width = 2
		}
		if width > 0 {
			start := node.Position.Start.Offset
			found = append(found, fmt.Sprintf(
				"%s%s %s",
				strings.Repeat("  ", depth),
				node.NodeType,
				normalized[start:min(start+width, len(normalized))],
			))
			childDepth = depth + 1
		}
		for _, child := range node.Children {
			walk(child, childDepth)
		}
	}
	walk(root, 0)
	return found, nil
}
