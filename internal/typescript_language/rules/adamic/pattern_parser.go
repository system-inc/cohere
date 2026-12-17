package adamic

import (
	"fmt"
	"strconv"
	"strings"
)

// patternAtomKind is what one parsed piece of a pattern is.
type patternAtomKind int

const (
	// patternLiteral is one literal character that isn't a digit; a literal digit is read as patternDigits.
	patternLiteral patternAtomKind = iota
	// patternDigits is a run of digits, from a count of `\d`, a digit class or a literal digit.
	patternDigits
	// patternOptional is a sequence that is there or isn't.
	patternOptional
)

// unboundedCount is a run's maximum when its count sets none, as `+`, `*` and `{n,}` do.
const unboundedCount = -1

// patternCountLimit is the largest count the parser reads, so a sum of counts can't overflow.
const patternCountLimit = 100000

// patternSyntaxCharacters are the characters an identity escape may name under every flag: the syntax characters,
// and `/`, which a literal must escape.
const patternSyntaxCharacters = `^$\.*+?()[]{}|/`

// patternAtom is one piece of a parsed pattern.
type patternAtom struct {
	kind patternAtomKind
	// literal is a patternLiteral's character.
	literal byte
	// minimum and maximum are a patternDigits run's count, maximum unboundedCount for none.
	minimum int
	maximum int
	// optional is a patternOptional's sequence.
	optional []patternAtom
}

/*
 * patternParser reads a pattern between its anchors in the grammar templatePatternRefusal decides, refusing at the
 * first construct outside it, with the construct named: literal printable ASCII characters, a syntax character
 * escaped, `\d` and character classes of digits, digit ranges and `\d` only, each with a count (`?`, `*`, `+`, `{n}`,
 * `{n,}`, `{n,m}`), a literal character made optional by `?`, and groups (`(...)`, `(?:...)`) once or optional.
 * Every pattern it reads means the same under no flag, `u` and `v`.
 */
type patternParser struct {
	text  string
	index int
}

// sequence reads atoms up to the end of the text, or up to a group's `)` when inGroup, which it leaves unread.
func (parser *patternParser) sequence(inGroup bool) ([]patternAtom, string) {
	var atoms []patternAtom
	for parser.index < len(parser.text) {
		character := parser.text[parser.index]
		var atom patternAtom
		switch character {
		case ')':
			if inGroup {
				return atoms, ""
			}
			return nil, "the pattern holds a `)` with no group to close"
		case '|':
			return nil, "the pattern holds an alternation `|`"
		case '(':
			group, reason := parser.group()
			if reason != "" {
				return nil, reason
			}
			atoms = append(atoms, group...)
			continue
		case '[':
			if reason := parser.digitClass(); reason != "" {
				return nil, reason
			}
			atom = patternAtom{kind: patternDigits, minimum: 1, maximum: 1}
		case '\\':
			escaped, reason := parser.escape()
			if reason != "" {
				return nil, reason
			}
			atom = escaped
		case '.':
			return nil, "the pattern holds `.`, which matches any character"
		case '^', '$':
			return nil, fmt.Sprintf("the pattern holds `%c` inside it", character)
		case '*', '+', '?', '{', '}', ']':
			return nil, fmt.Sprintf("the pattern holds a `%c` the decider doesn't read", character)
		default:
			if character < 0x20 || character > 0x7e {
				return nil, "the pattern holds a character outside printable ASCII"
			}
			parser.index++
			atom = literalAtom(character)
		}
		counted, reason := parser.counted(atom)
		if reason != "" {
			return nil, reason
		}
		atoms = append(atoms, counted)
	}
	if inGroup {
		return nil, "the pattern holds a group with no `)`"
	}
	return atoms, ""
}

// group reads a group from its `(`: its sequence spliced in when it has no count, or one optional atom for `?`.
func (parser *patternParser) group() ([]patternAtom, string) {
	parser.index++
	if strings.HasPrefix(parser.text[parser.index:], "?") {
		if !strings.HasPrefix(parser.text[parser.index:], "?:") {
			return nil, "the pattern holds a lookaround or a named group"
		}
		parser.index += 2
	}
	inner, reason := parser.sequence(true)
	if reason != "" {
		return nil, reason
	}
	parser.index++
	minimum, maximum, present, countReason := parser.count()
	switch {
	case countReason != "":
		return nil, countReason
	case !present:
		return inner, ""
	case minimum == 0 && maximum == 1:
		return []patternAtom{{kind: patternOptional, optional: inner}}, ""
	}
	return nil, "the pattern repeats a group by a count other than `?`"
}

// digitClass reads a character class from its `[`, which may hold only digits, digit ranges and `\d`.
func (parser *patternParser) digitClass() string {
	parser.index++
	if strings.HasPrefix(parser.text[parser.index:], "^") {
		return "the pattern holds a negated character class"
	}
	members := 0
	for parser.index < len(parser.text) {
		rest := parser.text[parser.index:]
		switch {
		case rest[0] == ']':
			parser.index++
			if members == 0 {
				return "the pattern holds an empty character class, which matches nothing"
			}
			return ""
		case strings.HasPrefix(rest, `\d`):
			parser.index += 2
		case isDigit(rest[0]) && len(rest) >= 3 && rest[1] == '-' && isDigit(rest[2]):
			if rest[2] < rest[0] {
				return "the pattern holds a class range out of order"
			}
			parser.index += 3
		case isDigit(rest[0]):
			parser.index++
		default:
			return "the pattern holds a character class with more than digits in it"
		}
		members++
	}
	return "the pattern holds a character class with no `]`"
}

// escape reads an escape from its backslash: `\d`, or a syntax character written as itself.
func (parser *patternParser) escape() (patternAtom, string) {
	parser.index++
	if parser.index == len(parser.text) {
		return patternAtom{}, "the pattern ends in a lone backslash"
	}
	escaped := parser.text[parser.index]
	parser.index++
	switch {
	case escaped == 'd':
		return patternAtom{kind: patternDigits, minimum: 1, maximum: 1}, ""
	case strings.IndexByte(patternSyntaxCharacters, escaped) >= 0:
		return literalAtom(escaped), ""
	case escaped >= '1' && escaped <= '9':
		return patternAtom{}, "the pattern holds a backreference"
	}
	return patternAtom{}, fmt.Sprintf("the pattern holds the escape `\\%c`, which the decider doesn't model", escaped)
}

// counted applies the count after atom, if any: a digit run takes any, a literal only `?`.
func (parser *patternParser) counted(atom patternAtom) (patternAtom, string) {
	minimum, maximum, present, reason := parser.count()
	switch {
	case reason != "":
		return patternAtom{}, reason
	case !present:
		return atom, ""
	case atom.kind == patternDigits:
		return patternAtom{kind: patternDigits, minimum: minimum, maximum: maximum}, ""
	case minimum == 0 && maximum == 1:
		return patternAtom{kind: patternOptional, optional: []patternAtom{atom}}, ""
	}
	return patternAtom{}, "the pattern repeats a literal character by a count other than `?`"
}

// count reads a count at the parser's place, saying whether one is there.
func (parser *patternParser) count() (int, int, bool, string) {
	if parser.index == len(parser.text) {
		return 0, 0, false, ""
	}
	minimum, maximum := 0, 0
	switch parser.text[parser.index] {
	case '?':
		minimum, maximum = 0, 1
		parser.index++
	case '*':
		minimum, maximum = 0, unboundedCount
		parser.index++
	case '+':
		minimum, maximum = 1, unboundedCount
		parser.index++
	case '{':
		closing := strings.IndexByte(parser.text[parser.index:], '}')
		if closing < 0 {
			return 0, 0, false, "the pattern holds a `{` that isn't a count"
		}
		body := parser.text[parser.index+1 : parser.index+closing]
		low, high, ranged := strings.Cut(body, ",")
		var reason string
		if minimum, reason = countBound(low); reason != "" {
			return 0, 0, false, reason
		}
		maximum = minimum
		if ranged {
			maximum = unboundedCount
			if high != "" {
				if maximum, reason = countBound(high); reason != "" {
					return 0, 0, false, reason
				}
				if maximum < minimum {
					return 0, 0, false, "the pattern holds a count whose bounds are out of order"
				}
			}
		}
		parser.index += closing + 1
	default:
		return 0, 0, false, ""
	}
	if strings.HasPrefix(parser.text[parser.index:], "?") {
		return 0, 0, false, "the pattern holds a lazy count, which the decider doesn't model"
	}
	return minimum, maximum, true, ""
}

// literalAtom is a literal character's atom: a digit is a run of one digit, so the shapes see every digit alike.
func literalAtom(character byte) patternAtom {
	if isDigit(character) {
		return patternAtom{kind: patternDigits, minimum: 1, maximum: 1}
	}
	return patternAtom{kind: patternLiteral, literal: character}
}

// countBound reads one bound of a `{n,m}` count, refusing anything but decimal digits within patternCountLimit.
func countBound(text string) (int, string) {
	if text == "" || strings.TrimLeft(text, "0123456789") != "" {
		return 0, "the pattern holds a `{` that isn't a count"
	}
	bound, parseError := strconv.Atoi(text)
	if parseError != nil || bound > patternCountLimit {
		return 0, "the pattern holds a count too large to decide"
	}
	return bound, ""
}

func isDigit(character byte) bool {
	return character >= '0' && character <= '9'
}
