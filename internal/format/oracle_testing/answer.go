package oracle_testing

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/system-inc/cohere/internal/format/differential"
	"github.com/system-inc/cohere/internal/format/format_options"
	"github.com/system-inc/cohere/internal/json_value"
	"github.com/system-inc/cohere/internal/testing/recorded"
)

// fingerprintPattern is the shape of recorded.Fingerprint, which goldens once kept in place of the fork's text
// (#1mcvp3r, undone by #fje72wc). A golden holding one is refused, since a red against it could show only our
// side, never what changed.
var fingerprintPattern = regexp.MustCompile(`^[0-9a-f]{16}:(0|[1-9][0-9]*)$`)

// shownLength is how much of an output String quotes before it says how many bytes it left out.
const shownLength = 200

// Answer is one recorded answer, kept as the fork gave it: Output, the text it printed, Tree, the tree a test
// derives from what it printed, or Error, the error it gave. Pointers, so an empty output is an answer and not
// the absence of one. The zero Answer is no answer, the one an unrecorded key gets: it is neither a refusal nor
// any text.
type Answer struct {
	Output *string `json:"output,omitempty"`
	// Tree is nested JSON as Tree writes it, on one line of the golden: it reads in review without a string's
	// escapes, and costs a line an answer rather than a line a value. A failure indents it (TreeText).
	Tree  json.RawMessage `json:"tree,omitempty"`
	Error *string         `json:"error,omitempty"`
	// key is the answer's key in its golden, which a failure names beside the case the test names. An answer
	// read from anywhere else has none.
	key string
}

// Refused says the oracle gave an error rather than an output.
func (answer Answer) Refused() bool {
	return answer.Error != nil
}

// Is says the oracle printed exactly text: no error, and the output recorded is text, byte for byte.
func (answer Answer) Is(text string) bool {
	return answer.Output != nil && *answer.Output == text
}

// IsTree says the oracle's tree is exactly tree, as Tree writes it: no error, and the tree recorded, written by
// Tree, is tree byte for byte.
func (answer Answer) IsTree(tree string) bool {
	if answer.Tree == nil {
		return false
	}
	recorded, treeError := Tree(answer.Tree)
	return treeError == nil && recorded == tree
}

// KeptNode is a node the fork printed as written because a prettier-ignore came before it, which ours formats, since
// cohere reads prettier-ignore as an ordinary comment (#ft27ahs). Kept is the text the fork printed there, and
// Formatted the text ours prints in its place.
type KeptNode struct {
	Kept      string
	Formatted string
}

// Indentation is one level of indentation as a printer writes it under options, a tab or tabWidth spaces, for a
// KeptNode's Formatted text that holds a nested line.
func Indentation(options format_options.Options) string {
	if options.UseTabs {
		return "\t"
	}
	return strings.Repeat(" ", options.TabWidth)
}

// prettierIgnoreWords is the comment the fork honored before each node it kept as written.
const prettierIgnoreWords = "prettier-ignore"

// WithKeptNodesFormatted is the answer as ours prints it where the fork kept nodes as written after a prettier-ignore:
// each node's Kept replaced by its Formatted, the nodes in the order of the output. Each Kept is the first found
// after a prettier-ignore that follows the node before it, so every node a test names is one the fork kept after a
// prettier-ignore of its own, and everything else in the answer is compared as the fork printed it. A test lists a
// case's nodes by name, so no other difference hides behind them, and the key stays the fork's, so a failure still
// names the recorded answer. A node not found so, or an answer with no output, is an error, so a list naming a node
// the fork never kept fails.
func (answer Answer) WithKeptNodesFormatted(nodes []KeptNode) (Answer, error) {
	if answer.Output == nil {
		return answer, fmt.Errorf(
			"is listed as keeping nodes after a prettier-ignore (#ft27ahs), and the fork's answer is %s",
			answer,
		)
	}
	output := *answer.Output
	var builder strings.Builder
	cursor := 0
	for _, node := range nodes {
		ignoreAt := strings.Index(output[cursor:], prettierIgnoreWords)
		if ignoreAt < 0 {
			return answer, fmt.Errorf(
				"is listed as keeping %q after a prettier-ignore (#ft27ahs), and the fork's answer, %s, holds no "+
					"prettier-ignore after the node before it",
				node.Kept,
				answer,
			)
		}
		searchFrom := cursor + ignoreAt + len(prettierIgnoreWords)
		keptAt := strings.Index(output[searchFrom:], node.Kept)
		if node.Kept == "" || keptAt < 0 {
			return answer, fmt.Errorf(
				"is listed as keeping %q after a prettier-ignore (#ft27ahs), and the fork's answer, %s, holds no "+
					"such text after it",
				node.Kept,
				answer,
			)
		}
		builder.WriteString(output[cursor : searchFrom+keptAt])
		builder.WriteString(node.Formatted)
		cursor = searchFrom + keptAt + len(node.Kept)
	}
	builder.WriteString(output[cursor:])
	formatted := builder.String()
	return Answer{Output: &formatted, key: answer.key}, nil
}

// String is the answer as a failure names it: what kind of answer, and its text, an output's or a tree's cut
// short past shownLength bytes.
func (answer Answer) String() string {
	switch {
	case answer.Refused():
		return "a refusal, " + *answer.Error
	case answer.Output != nil:
		return "an output, " + shown(*answer.Output)
	case answer.Tree != nil:
		return "a tree, " + shown(string(answer.Tree))
	}
	return "no answer"
}

// shown is text quoted, cut short past shownLength bytes with how many it left out.
func shown(text string) string {
	if len(text) > shownLength {
		return fmt.Sprintf("%q and %d bytes more", text[:shownLength], len(text)-shownLength)
	}
	return fmt.Sprintf("%q", text)
}

// Against is a failure's account of ours beside the answer: the answer's key, and differential.Beside's account
// of the fork's text and ours, the first line where they part, the lines around it on each side, and both texts
// whole, so a person sees the case, the line that moved, and everything around it.
func (answer Answer) Against(ours string) string {
	var builder strings.Builder
	builder.WriteString("the fork's answer")
	if answer.key != "" {
		builder.WriteString(" " + answer.key)
	}
	switch {
	case answer.Refused():
		fmt.Fprintf(&builder, " is a refusal, %s, and ours printed:\n%s", *answer.Error, ours)
	case answer.Output == nil:
		fmt.Fprintf(&builder, " was never recorded, and ours printed:\n%s", ours)
	default:
		fmt.Fprintf(
			&builder,
			" (want) and ours (got) part at %s",
			differential.Beside("the fork's", *answer.Output, "ours", ours),
		)
	}
	return builder.String()
}

// AgainstTree is Against for a tree, ours as Tree writes it: both trees are indented by TreeText first, one value
// a line, so the first line where they part is the node that moved.
func (answer Answer) AgainstTree(ours string) string {
	oursIndented := TreeText(json.RawMessage(ours))
	var builder strings.Builder
	builder.WriteString("the fork's answer")
	if answer.key != "" {
		builder.WriteString(" " + answer.key)
	}
	switch {
	case answer.Refused():
		fmt.Fprintf(&builder, " is a refusal, %s, and ours is the tree:\n%s", *answer.Error, oursIndented)
	case answer.Output != nil:
		fmt.Fprintf(&builder, " is an output, not a tree, and ours is the tree:\n%s", oursIndented)
	case answer.Tree == nil:
		fmt.Fprintf(&builder, " was never recorded, and ours is the tree:\n%s", oursIndented)
	default:
		fmt.Fprintf(
			&builder,
			" (want) and ours (got) part at %s",
			differential.Beside("the fork's", TreeText(answer.Tree), "ours", oursIndented),
		)
	}
	return builder.String()
}

// validate refuses an answer that is not exactly one of an output, a tree and an error, an error with no text,
// and an answer that holds a fingerprint where the fork's text belongs.
func (answer Answer) validate() error {
	held := 0
	for _, holds := range []bool{answer.Output != nil, answer.Tree != nil, answer.Error != nil} {
		if holds {
			held++
		}
	}
	switch {
	case held > 1:
		return errors.New("holds more than one of an output, a tree and an error")
	case held == 0:
		return errors.New("holds neither an output, a tree nor an error")
	case answer.Error != nil && *answer.Error == "":
		return errors.New("holds an error with no text, and a refusal keeps the fork's words")
	case answer.Output != nil && fingerprintPattern.MatchString(*answer.Output):
		return fmt.Errorf("holds a fingerprint, %s, where the fork's output belongs", *answer.Output)
	case answer.Error != nil && fingerprintPattern.MatchString(*answer.Error):
		return fmt.Errorf("holds a fingerprint, %s, where the fork's error belongs", *answer.Error)
	}
	return nil
}

// Tree is value as a golden keeps a tree the fork answered, and as a test compares one: the value
// recorded.CanonicalJson writes, so keys are sorted and every number is its float64, on one line, with <, > and
// & left as they are. One line a tree keeps a golden's bytes to its values; a failure shows the tree indented
// (TreeText), where the line diff has a node to point at.
func Tree[Value any](value Value) (string, error) {
	return canonicalTree(value, "")
}

// TreeText is value as a failure shows a tree: Tree's value, one value a line, indented a space a level, so the
// first line where two trees part lands on the node that moved. A value that does not encode as JSON is said so,
// in words no tree's text can be, so a comparison of two TreeTexts still fails on it.
func TreeText[Value any](value Value) string {
	text, treeError := canonicalTree(value, " ")
	if treeError != nil {
		return fmt.Sprintf("a tree that does not encode as JSON: %v", treeError)
	}
	return text
}

// canonicalTree is value as recorded.CanonicalJson writes it, with <, > and & left as they are, on one line when
// indent is empty and one value a line indented by indent a level otherwise.
func canonicalTree[Value any](value Value, indent string) (string, error) {
	canonical, canonicalError := recorded.CanonicalJson(value)
	if canonicalError != nil {
		return "", canonicalError
	}
	parsed, parseError := json_value.Parse([]byte(canonical))
	if parseError != nil {
		return "", parseError
	}
	var encoded bytes.Buffer
	encoder := json.NewEncoder(&encoded)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", indent)
	if encodeError := encoder.Encode(parsed); encodeError != nil {
		return "", encodeError
	}
	return strings.TrimSuffix(encoded.String(), "\n"), nil
}
