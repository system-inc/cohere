// Package markdown_testing holds the rules by which a markdown output may differ from the fork's recorded answer,
// so the markdown package's tests and native's judge it the same way.
//
// The printer keeps emphasis and strong markers as the source wrote them (#ztfxyw0), where the fork prints
// emphasis with `_`, or `*` where the text around it demands, and strong always with `**`. Both markers mean the
// same thing in markdown, so the fork's choice buys nothing and rewrites text kept verbatim.
//
// The printer keeps code as the source wrote it (#jpejr6y), where the fork formats a fenced code block as its
// language, trims the spaces and tabs a line of code ends in, and shortens an inline code span's backticks, which can
// pair them with a lone backtick before it. Code's characters are what the document says, so the formatter may change
// how the markdown around it is written, never the code.
//
// The printer keeps a run of spaces or tabs within a line of prose, and the indentation of a paragraph's line, as the
// source wrote them (#jpejr6y), where the fork prints every run as one space and starts every line at the
// paragraph's column. Prose is read as raw text too, and there its spacing is part of what it says.
//
// The printer reads `<!-- prettier-ignore -->` and its -start and -end as ordinary html (#ft27ahs), so it formats
// the blocks after them, where the fork prints those blocks as written.
//
// A case where ours differs from the fork's answer by one of these is listed by its test with the departures it
// takes, and only such a case, so no other difference hides behind one.
package markdown_testing

import (
	"errors"
	"fmt"
	"strings"

	"github.com/system-inc/cohere/internal/format/arena"
	"github.com/system-inc/cohere/internal/format/markdown/mdast"
	"github.com/system-inc/cohere/internal/format/oracle_testing"
)

// Departures are the ways one case's output may differ from the fork's recorded answer, each a rule of ours the
// fork does not share. The zero value is none: the output must be the answer byte for byte.
type Departures struct {
	// KeepsMarkers is emphasis and strong opened with the source's own marker (#ztfxyw0).
	KeepsMarkers bool
	// KeepsCode is code printed with the source's own text (#jpejr6y).
	KeepsCode bool
	// KeepsSpacing is a run of spaces or tabs within a line of prose, and a paragraph line's indentation, printed as
	// the source wrote them (#jpejr6y).
	KeepsSpacing bool
	// KeptNodes are the blocks the fork kept as written after a prettier-ignore, which ours formats (#ft27ahs),
	// each put as ours prints it (oracle_testing.Answer.WithKeptNodesFormatted) before the other departures are
	// weighed.
	KeptNodes []oracle_testing.KeptNode
}

// Compare holds ours, what our printer gave for input, to the fork's recorded answer. A case with no departures
// must match the answer byte for byte, as every recorded comparison does. A case that keeps code must hold the
// input's code where the fork's answer holds its own (CodeAsWritten), and match the answer everywhere else once
// that code is put in the answer's place. A case that keeps spacing must keep the input's prose as written and
// differ from that only in its runs of spaces and tabs (SpacingAsWritten), which are then made one space on both
// sides. A case that keeps markers must then differ by markers alone (MarkersSwapped) and keep the input's markers
// on the same emphasis and strong (MarkersAsWritten). A case whose fork answer keeps blocks after a prettier-ignore
// is weighed against the answer with those blocks as ours prints them (oracle_testing.Answer.WithKeptNodesFormatted)
// before any of that. A departure that changes nothing fails as stale, so the lists only shrink.
func Compare(answer oracle_testing.Answer, input string, ours string, departures Departures) error {
	if len(departures.KeptNodes) > 0 {
		withKeptNodesFormatted, keptError := answer.WithKeptNodesFormatted(departures.KeptNodes)
		if keptError != nil {
			return keptError
		}
		remaining := departures
		remaining.KeptNodes = nil
		return Compare(withKeptNodesFormatted, input, ours, remaining)
	}
	if !departures.KeepsMarkers && !departures.KeepsCode && !departures.KeepsSpacing {
		if answer.Is(ours) {
			return nil
		}
		return errors.New(answer.Against(ours))
	}
	if answer.Output == nil {
		return errors.New(answer.Against(ours))
	}
	fork, compared := *answer.Output, ours
	if departures.KeepsCode {
		withOurCode, codeError := CodeAsWritten(input, fork, ours)
		if codeError != nil {
			return fmt.Errorf("%w, and %s", codeError, answer.Against(ours))
		}
		if withOurCode == fork {
			return errors.New(
				"is listed as keeping code the fork rewrites (#jpejr6y), and ours prints the fork's code, " +
					"so take it off the list",
			)
		}
		fork = withOurCode
	}
	if departures.KeepsSpacing {
		forkSpaced, oursSpaced, spacingError := SpacingAsWritten(input, fork, ours)
		if spacingError != nil {
			return fmt.Errorf("%w, and %s", spacingError, answer.Against(ours))
		}
		fork, compared = forkSpaced, oursSpaced
	}
	if !departures.KeepsMarkers {
		if fork == compared {
			return nil
		}
		return fmt.Errorf(
			"differs from the fork's answer beyond the code and spacing it keeps as written: with those set aside, %s",
			oracle_testing.Answer{Output: &fork}.Against(compared),
		)
	}
	if fork == compared {
		return errors.New(
			"is listed as keeping markers the fork rewrites (#ztfxyw0), and ours now prints the fork's answer, " +
				"so take it off the list",
		)
	}
	if swappedError := MarkersSwapped(fork, compared); swappedError != nil {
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
// and strong hold it, and the marker it opened with.
func markers(text string) ([]string, error) {
	normalized, root, parseError := parse(text)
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

// parse is text's tree, and the text it was parsed from: text normalized as native.Formatter normalizes a file
// before any printer, a byte order mark removed and line endings made \n, which the tree's offsets index.
func parse(text string) (string, *mdast.Node, error) {
	normalized := strings.TrimPrefix(text, "\ufeff")
	normalized = strings.ReplaceAll(normalized, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	root, parseError := mdast.ParseMarkdown(normalized, &arena.Arena[mdast.Node]{})
	return normalized, root, parseError
}
