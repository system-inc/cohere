package estree

import (
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	ecmascripttext "github.com/system-inc/cohere/internal/text"
)

type jsonReader struct {
	text        string
	position    int
	comments    []*Node
	triviaError error
}

func (reader *jsonReader) errorf(format string, arguments ...any) error {
	return fmt.Errorf("%s%s", reader.linePrefix(), fmt.Sprintf(format, arguments...))
}

// linePrefix is what errorf says before a refusal's own words: the language, and the line the reader is at.
func (reader *jsonReader) linePrefix() string {
	return fmt.Sprintf("json: line %d: ", strings.Count(reader.text[:reader.position], "\n")+1)
}

// reasonOf is a refusal's own words, for a report that names the line and the file itself.
func (reader *jsonReader) reasonOf(refusal error) string {
	return strings.TrimPrefix(strings.TrimPrefix(refusal.Error(), reader.linePrefix()), "json: ")
}

// skipTrivia skips whitespace and comments, collecting the comments.
func (reader *jsonReader) skipTrivia() {
	text := reader.text
	for reader.position < len(text) {
		start := reader.position
		switch {
		case strings.HasPrefix(text[start:], "//"):
			end := start + 2
			for end < len(text) && ecmascripttext.LineTerminatorSize(text, end) == 0 {
				end++
			}
			reader.comments = append(reader.comments, New("Line", start, end, []Property{
				{"value", String(text[start+2 : end])},
			}))
			reader.position = end
		case strings.HasPrefix(text[start:], "/*"):
			closing := strings.Index(text[start+2:], "*/")
			if closing < 0 {
				reader.triviaError = reader.errorf("unterminated comment")
				reader.position = len(text)
				return
			}
			end := start + 2 + closing + 2
			reader.comments = append(reader.comments, New("Block", start, end, []Property{
				{"value", String(text[start+2 : end-2])},
			}))
			reader.position = end
		default:
			size := ecmascripttext.WhitespaceSize(text, start)
			if size == 0 {
				return
			}
			reader.position += size
		}
	}
}

// expect skips trivia and consumes one punctuator.
func (reader *jsonReader) expect(punctuator byte) error {
	reader.skipTrivia()
	if reader.triviaError != nil {
		return reader.triviaError
	}
	if reader.position >= len(reader.text) || reader.text[reader.position] != punctuator {
		return reader.errorf("expected %q", punctuator)
	}
	reader.position++
	return nil
}

// peek skips trivia and returns the next byte, or 0 at the end.
func (reader *jsonReader) peek() byte {
	reader.skipTrivia()
	if reader.position >= len(reader.text) {
		return 0
	}
	return reader.text[reader.position]
}

// parseValue reads one value after trivia: assertJsonNode's accepted node types.
func (reader *jsonReader) parseValue() (*Node, error) {
	character := reader.peek()
	if reader.triviaError != nil {
		return nil, reader.triviaError
	}
	switch {
	case character == '{':
		return reader.parseObject()
	case character == '[':
		return reader.parseArray()
	case character == '"' || character == '\'':
		return reader.parseString()
	case character == '`':
		return reader.parseTemplate()
	case character == '+' || character == '-':
		start := reader.position
		reader.position++
		argument, parseValueError := reader.parseValue()
		if parseValueError != nil {
			return nil, parseValueError
		}
		// assertJsonNode: a sign only before a number, Infinity or NaN.
		if !argument.Is("NumericLiteral") &&
			!(argument.Is("Identifier") &&
				(argument.String("name") == "Infinity" || argument.String("name") == "NaN")) {
			return nil, reader.errorf("Operator '%c' before '%s' is not allowed in JSON", character, argument.Type())
		}
		return New("UnaryExpression", start, argument.End(), []Property{
			{"operator", String(string(character))},
			{"prefix", Boolean(true)},
			{"argument", argument},
		}), nil
	case character == '.' || character >= '0' && character <= '9':
		return reader.parseNumber()
	}
	start := reader.position
	name := reader.readIdentifierName()
	switch name {
	case "":
		return nil, reader.errorf("unexpected %q", reader.text[start:min(start+10, len(reader.text))])
	case "true", "false":
		return New("BooleanLiteral", start, reader.position, []Property{{"value", Boolean(name == "true")}}), nil
	case "null":
		return New("NullLiteral", start, reader.position, nil), nil
	case "Infinity", "NaN", "undefined":
		return New("Identifier", start, reader.position, []Property{{"name", String(name)}}), nil
	}
	return nil, reader.errorf("Identifier '%s' is not allowed in JSON", name)
}

func (reader *jsonReader) parseObject() (*Node, error) {
	start := reader.position
	reader.position++
	properties := Nodes{}
	for {
		character := reader.peek()
		if reader.triviaError != nil {
			return nil, reader.triviaError
		}
		if character == '}' {
			reader.position++
			break
		}
		property, parsePropertyError := reader.parseProperty()
		if parsePropertyError != nil {
			return nil, parsePropertyError
		}
		properties = append(properties, property)
		if reader.peek() == ',' {
			reader.position++
			continue
		}
		if expectError := reader.expect('}'); expectError != nil {
			return nil, expectError
		}
		break
	}
	return New("ObjectExpression", start, reader.position, []Property{{"properties", properties}}), nil
}

// parseProperty reads `key: value`. A computed, shorthand or method property is refused, as
// assertJsonNode refuses them.
func (reader *jsonReader) parseProperty() (*Node, error) {
	character := reader.peek()
	start := reader.position
	var key *Node
	var keyError error
	switch {
	case character == '"' || character == '\'':
		key, keyError = reader.parseString()
	case character == '.' || character >= '0' && character <= '9':
		key, keyError = reader.parseNumber()
	case character == '[':
		return nil, reader.errorf("Computed key is not allowed in JSON")
	default:
		name := reader.readIdentifierName()
		if name == "" {
			return nil, reader.errorf("unexpected %q", reader.text[start:min(start+10, len(reader.text))])
		}
		key = New("Identifier", start, reader.position, []Property{{"name", String(name)}})
	}
	if keyError != nil {
		return nil, keyError
	}
	if reader.peek() != ':' {
		return nil, reader.errorf("Shorthand property is not allowed in JSON")
	}
	reader.position++
	value, parseValueError := reader.parseValue()
	if parseValueError != nil {
		return nil, parseValueError
	}
	return New("ObjectProperty", start, value.End(), []Property{
		{"method", Boolean(false)},
		{"key", key},
		{"computed", Boolean(false)},
		{"shorthand", Boolean(false)},
		{"value", value},
	}), nil
}

func (reader *jsonReader) parseArray() (*Node, error) {
	start := reader.position
	reader.position++
	elements := Nodes{}
	for {
		character := reader.peek()
		if reader.triviaError != nil {
			return nil, reader.triviaError
		}
		if character == ']' {
			reader.position++
			break
		}
		// A hole, `[1, , 2]`: Babel's null element, which assertJsonNode skips.
		if character == ',' {
			reader.position++
			elements = append(elements, nil)
			continue
		}
		element, parseValueError := reader.parseValue()
		if parseValueError != nil {
			return nil, parseValueError
		}
		elements = append(elements, element)
		if reader.peek() == ',' {
			reader.position++
			continue
		}
		if expectError := reader.expect(']'); expectError != nil {
			return nil, expectError
		}
		break
	}
	return New("ArrayExpression", start, reader.position, []Property{{"elements", elements}}), nil
}

// parseString reads a single or double quoted string, keeping its raw text and decoding its value.
func (reader *jsonReader) parseString() (*Node, error) {
	text := reader.text
	start := reader.position
	quote := text[start]
	position := start + 1
	for position < len(text) && text[position] != quote {
		if text[position] == '\\' {
			position++
		} else if text[position] == '\n' || text[position] == '\r' {
			return nil, reader.errorf("unterminated string")
		}
		position++
	}
	if position >= len(text) {
		return nil, reader.errorf("unterminated string")
	}
	reader.position = position + 1
	raw := text[start:reader.position]
	value, decodeJavaScriptStringError := decodeJavaScriptString(raw[1 : len(raw)-1])
	if decodeJavaScriptStringError != nil {
		return nil, reader.errorf("%v", decodeJavaScriptStringError)
	}
	return New("StringLiteral", start, reader.position, []Property{{"value", String(value)}, {"raw", String(raw)}}), nil
}

// parseTemplate reads a template literal with no expressions, the only kind assertJsonNode accepts.
func (reader *jsonReader) parseTemplate() (*Node, error) {
	text := reader.text
	start := reader.position
	position := start + 1
	for position < len(text) && text[position] != '`' {
		if text[position] == '\\' {
			position++
		} else if strings.HasPrefix(text[position:], "${") {
			return nil, reader.errorf("'TemplateLiteral' with expression is not allowed in JSON")
		}
		position++
	}
	if position >= len(text) {
		return nil, reader.errorf("unterminated template")
	}
	reader.position = position + 1
	raw := strings.ReplaceAll(strings.ReplaceAll(text[start+1:position], "\r\n", "\n"), "\r", "\n")
	cooked, decodeJavaScriptStringError := decodeJavaScriptString(raw)
	if decodeJavaScriptStringError != nil {
		return nil, reader.errorf("%v", decodeJavaScriptStringError)
	}
	element := New(
		"TemplateElement",
		start+1,
		position,
		[]Property{
			{"value", &TemplateValue{Cooked: &cooked, Raw: raw}},
			{"tail", Boolean(true)},
		},
	)
	return New("TemplateLiteral", start, reader.position, []Property{
		{"expressions", Nodes{}},
		{"quasis", Nodes{element}},
	}), nil
}

// parseNumber reads a numeric literal: decimal with fraction and exponent, or hexadecimal, octal and
// binary with their prefixes, numeric separators allowed where Babel allows them. Legacy octal (`017`) and
// bigint are refused.
func (reader *jsonReader) parseNumber() (*Node, error) {
	text := reader.text
	start := reader.position
	position := start
	isDigit := func(character byte) bool { return character >= '0' && character <= '9' || character == '_' }
	var value float64
	if position+1 < len(text) && text[position] == '0' && strings.ContainsRune("xXoObB", rune(text[position+1])) {
		base := map[byte]int{'x': 16, 'o': 8, 'b': 2}[text[position+1]|0x20]
		position += 2
		digitsStart := position
		for position < len(text) && (text[position] == '_' || digitValue(text[position]) < base) {
			position++
		}
		if !separatorsBetweenDigits(text, digitsStart, position, base) {
			return nil, reader.errorf("%s", unexpectedNumericSeparator)
		}
		digits := strings.ReplaceAll(text[digitsStart:position], "_", "")
		integer, ok := new(big.Int).SetString(digits, base)
		if !ok {
			return nil, reader.errorf("invalid number %q", text[start:position])
		}
		value, _ = new(big.Float).SetInt(integer).Float64()
	} else {
		for position < len(text) && isDigit(text[position]) {
			position++
		}
		if position < len(text) && text[position] == '.' {
			position++
			for position < len(text) && isDigit(text[position]) {
				position++
			}
		}
		if position < len(text) && (text[position] == 'e' || text[position] == 'E') {
			position++
			if position < len(text) && (text[position] == '+' || text[position] == '-') {
				position++
			}
			for position < len(text) && isDigit(text[position]) {
				position++
			}
		}
		if !separatorsBetweenDigits(text, start, position, 10) {
			return nil, reader.errorf("%s", unexpectedNumericSeparator)
		}
		literal := strings.ReplaceAll(text[start:position], "_", "")
		if len(literal) > 1 && literal[0] == '0' && literal[1] >= '0' && literal[1] <= '9' {
			return nil, reader.errorf("legacy octal literal %q", literal)
		}
		parsed, parseError := strconv.ParseFloat(literal, 64)
		if parseError != nil && !isRangeError(parseError) {
			return nil, reader.errorf("invalid number %q", literal)
		}
		value = parsed
	}
	if position < len(text) && (text[position] == 'n' || isIdentifierPart(text, position)) {
		return nil, reader.errorf("invalid number %q", text[start:position+1])
	}
	reader.position = position
	return New("NumericLiteral", start, position, []Property{
		{"value", Number(value)},
		{"raw", String(text[start:position])},
	}), nil
}

// readIdentifierName reads an IdentifierName at the position, or returns "" without moving.
func (reader *jsonReader) readIdentifierName() string {
	start := reader.position
	for reader.position < len(reader.text) {
		character, size := utf8.DecodeRuneInString(reader.text[reader.position:])
		isStart := character == '$' ||
			character == '_' ||
			unicode.IsLetter(character) ||
			unicode.Is(unicode.Nl, character)
		if reader.position == start && !isStart {
			break
		}
		if !isStart && !unicode.IsDigit(character) && !unicode.Is(unicode.Mn, character) &&
			!unicode.Is(unicode.Mc, character) && !unicode.Is(unicode.Pc, character) &&
			character != 0x200C && character != 0x200D {
			break
		}
		reader.position += size
	}
	return reader.text[start:reader.position]
}
