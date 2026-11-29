package main

import (
	"strings"
	"unicode/utf8"

	"github.com/system-inc/cohere/internal/go_language/rules/consistency_no_long_line"
)

// goLiteral is one composite literal the table writes: on one line when it fits within the house's limit, and
// broken across lines when it does not, its fields a field to a line and its values filled across lines, each
// broken again when it is still too wide. gofmt keeps the breaks as written, so the generator's layout is the
// file's.
type goLiteral struct {
	// typeName opens the literal, `[]string` or `SuggestionList`, and is empty for an element whose type the
	// enclosing literal implies.
	typeName string
	// fields are the keyed elements, in order.
	fields []goField
	// values are the unkeyed elements, each already Go source, in order.
	values []string
}

// goField is one keyed element: its key, and its value, as Go source in text or, when text is empty, as a literal
// of its own.
type goField struct {
	key     string
	text    string
	literal goLiteral
}

// inline is the literal on one line.
func (literal goLiteral) inline() string {
	elements := make([]string, 0, len(literal.fields)+len(literal.values))
	for _, field := range literal.fields {
		value := field.text
		if value == "" {
			value = field.literal.inline()
		}
		elements = append(elements, field.key+": "+value)
	}
	elements = append(elements, literal.values...)
	return literal.typeName + "{" + strings.Join(elements, ", ") + "}"
}

// render is the literal as the table writes it at depth tabs of indentation, with lead columns of its line
// already taken before it opens. One that fits, with the comma or parenthesis after it, stays on one line.
func (literal goLiteral) render(depth int, lead int) string {
	inline := literal.inline()
	if lead+utf8.RuneCountInString(inline)+len(",") <= consistency_no_long_line.Limit ||
		(len(literal.fields) == 0 && len(literal.values) == 0) {
		return inline
	}
	inner := strings.Repeat("\t", depth+1)
	innerColumns := (depth + 1) * consistency_no_long_line.TabColumns
	var out strings.Builder
	out.WriteString(literal.typeName + "{\n")
	// gofmt aligns a run of keyed fields on the widest key, so each is measured at the widest.
	keyWidth := 0
	for _, field := range literal.fields {
		keyWidth = max(keyWidth, utf8.RuneCountInString(field.key))
	}
	for _, field := range literal.fields {
		value := field.text
		if value == "" {
			value = field.literal.render(depth+1, innerColumns+keyWidth+len(": "))
		}
		out.WriteString(inner + field.key + ": " + value + ",\n")
	}
	line := ""
	for _, value := range literal.values {
		// The indentation, the line so far, a space, the value and its comma.
		width := innerColumns + utf8.RuneCountInString(line) + len(" ") + utf8.RuneCountInString(value) + len(",")
		if line != "" && width > consistency_no_long_line.Limit {
			out.WriteString(inner + line + "\n")
			line = ""
		}
		if line != "" {
			line += " "
		}
		line += value + ","
	}
	if line != "" {
		out.WriteString(inner + line + "\n")
	}
	out.WriteString(strings.Repeat("\t", depth) + "}")
	return out.String()
}
