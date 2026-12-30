package regex_pattern

import (
	"unicode/utf8"

	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/regex_syntax"
)

// walker holds the position and the enclosing structure while scanning a pattern.
//
// Depth is tracked as counters rather than a stack because no caller asks which quantifier or which
// class, only whether it is inside one. A stack would be the right shape the moment something needs
// the enclosing node itself, and this is the seam where that change goes.
type walker struct {
	pattern  string
	flags    regex_syntax.RegexFlags
	callback func(Character) bool

	quantifierDepth int
	classDepth      int
	stopped         bool
}

// run scans the pattern top to bottom, returning false on malformed input or an early stop.
func (walker *walker) run() bool {
	index := 0
	for index < len(walker.pattern) {
		if walker.stopped {
			return false
		}

		switch walker.pattern[index] {
		case '\\':
			character, next, ok := walker.readEscape(index)
			if !ok {
				return false
			}
			// A class escape like \d matches a set rather than a character, so it has no single
			// value to report and is skipped rather than invented.
			if character == nil {
				index = walker.applyQuantifier(next)
				break
			}
			index = walker.emitAndQuantify(*character)
			if walker.stopped {
				return false
			}

		case '[':
			end, ok := regex_syntax.ClassEnd(walker.pattern, index, walker.flags)
			if !ok {
				return false
			}
			// A quantifier after a class governs the whole class, so its contents carry that depth
			// too. Every character inside a class already carries ClassDepth, so this only matters
			// to a caller reading the two separately.
			next, quantified := quantifierAt(walker.pattern, end)
			if quantified {
				walker.quantifierDepth++
			}
			walked := walker.walkClass(index, end)
			if quantified {
				walker.quantifierDepth--
			}
			if !walked {
				return false
			}
			index = next

		case '(':
			// Group structure carries no characters of its own, and its prologue is syntax rather
			// than content: the `?:`, `?=`, `?!` and `?<name>` forms would otherwise be emitted as
			// ordinary matched characters. A probe caught that, reporting the question mark and
			// colon of a non-capturing group as things the pattern matches.
			index = groupPrologueEnd(walker.pattern, index)

		case ')':
			index = walker.applyQuantifier(index + 1)

		case '|', '^', '$':
			// Alternation and anchors match positions rather than characters.
			index++

		case '.':
			index = walker.emitAndQuantify(Character{Value: '.', Kind: KindSymbol, Start: index, End: index + 1})
			if walker.stopped {
				return false
			}

		default:
			value, width := decodeRune(walker.pattern, index)
			index = walker.emitAndQuantify(Character{
				Value: value,
				Kind:  KindSymbol,
				Start: index,
				End:   index + width,
			})
			if walker.stopped {
				return false
			}
		}
	}
	return !walker.stopped
}

// emitAndQuantify reports a character under the depth of any quantifier governing it, and returns
// the index past both.
//
// The lookahead is what makes the depth right. A quantifier contains the element it repeats, so the
// character has to be emitted while that depth is raised, not before it is discovered.
func (walker *walker) emitAndQuantify(character Character) int {
	next, quantified := quantifierAt(walker.pattern, character.End)
	if quantified {
		walker.quantifierDepth++
	}
	emitted := walker.emit(character)
	if quantified {
		walker.quantifierDepth--
	}
	if !emitted {
		return character.End
	}
	return next
}

// groupPrologueEnd returns the index past a group's opening syntax.
//
// The bytes that say what kind of group this is are structure rather than content, so a walk
// reporting matched characters must step over them. Everything after the prologue is the group's
// body and is scanned by the ordinary loop.
func groupPrologueEnd(pattern string, index int) int {
	if index+1 >= len(pattern) || pattern[index+1] != '?' {
		return index + 1
	}
	if index+2 >= len(pattern) {
		return index + 2
	}

	switch pattern[index+2] {
	case ':', '=', '!':
		return index + 3
	case '<':
		// Lookbehind is three bytes of syntax; a named group runs to its closing angle bracket, and
		// the name is not matched text either.
		if index+3 < len(pattern) && (pattern[index+3] == '=' || pattern[index+3] == '!') {
			return index + 4
		}
		for scan := index + 3; scan < len(pattern); scan++ {
			if pattern[scan] == '>' {
				return scan + 1
			}
		}
		return len(pattern)
	}
	return index + 2
}

// emit reports one character, filling in the depths the walker is currently inside.
func (walker *walker) emit(character Character) bool {
	character.QuantifierDepth = walker.quantifierDepth
	character.ClassDepth = walker.classDepth
	if !walker.callback(character) {
		walker.stopped = true
		return false
	}
	return true
}

// quantifierAt reports the index past a quantifier at this position, or false when none is there.
//
// A quantifier is looked for before the element it governs is emitted rather than consumed after,
// which is the opposite of how it reads. The reason is that a quantifier node *contains* the
// element it repeats, so the repeated character is inside it and has to carry that depth.
//
// This was wrong in the first draft and a probe is what said so: a pattern of two spaces followed
// by a plus reported both spaces at depth zero, which is exactly the case upstream passes and this
// package exists to let a caller skip. Reasoning about which came first produced a confident
// argument for the wrong answer.
func quantifierAt(pattern string, index int) (int, bool) {
	if index >= len(pattern) {
		return index, false
	}
	// The index past the quantifier, once it is read.
	var past int
	switch pattern[index] {
	case '*', '+', '?':
		past = index + 1
	case '{':
		end, ok := braceQuantifierEnd(pattern, index)
		if !ok {
			return index, false
		}
		past = end
	default:
		return index, false
	}
	// A lazy quantifier's question mark is part of the quantifier rather than another one.
	//
	// Consuming it here changes no output: a later scan would read the same byte as a quantifier
	// governing nothing and step past it, so a sweep finds this line deletable. It stays because
	// the alternative is a walk that is right by coincidence, and a reader asking whether lazy
	// quantifiers are handled should find the answer here rather than infer it from elsewhere.
	if past < len(pattern) && pattern[past] == '?' {
		past++
	}
	return past, true
}

// applyQuantifier consumes a quantifier following the element that just ended, and reports the
// index past it.
//
// The quantifier is consumed rather than walked into because its braces hold digits that are not
// characters the pattern matches. Missing that is what would make a two-space run followed by a
// counted quantifier read as two spaces followed by a literal digit.
func (walker *walker) applyQuantifier(index int) int {
	if index >= len(walker.pattern) {
		return index
	}
	// The index past the quantifier, once it is read.
	var past int
	switch walker.pattern[index] {
	case '*', '+', '?':
		past = index + 1
	case '{':
		end, ok := braceQuantifierEnd(walker.pattern, index)
		if !ok {
			// A lone brace is a literal in a pattern, and it was already emitted as one by the
			// default branch. Returning the index unchanged lets the loop move past it.
			return index
		}
		past = end
	default:
		return index
	}
	// A lazy quantifier's question mark is part of the quantifier rather than another one.
	if past < len(walker.pattern) && walker.pattern[past] == '?' {
		past++
	}
	return past
}

// walkClass reports the characters inside a class body, with the class depth raised.
//
// The body is re-parsed by regex_syntax rather than scanned here, so the two packages cannot
// disagree about what a class contains. Same argument as using the shared pattern-and-flags split
// rather than a second copy: a class body has enough edge cases that two implementations drift.
func (walker *walker) walkClass(start int, end int) bool {
	walker.classDepth++
	defer func() { walker.classDepth-- }()

	elements, _, ok := regex_syntax.ParseRegexCharacterClassWithEnd(walker.pattern, start, end, walker.flags)
	if !ok {
		return false
	}

	for _, element := range elements {
		switch element.Kind {
		case regex_syntax.RegexCharacterSingle:
			character := Character{
				Value: uint32(element.Value),
				Kind:  walker.kindFromSource(element.Start, element.End),
				Start: element.Start,
				End:   element.End,
			}
			if !walker.emit(character) {
				return false
			}

		case regex_syntax.RegexCharacterRange:
			// A range's lower endpoint is a written character and a caller asking about spelling
			// wants it. The characters the range covers between its endpoints were never written
			// down and are not reported. The upper endpoint rides along as Maximum, with its own
			// spelling, since no-control-regex judges each endpoint by how it was written and allows
			// a range only when every control character it covers is allowed.
			lower := Character{
				Value:        uint32(element.Value),
				Maximum:      uint32(element.Maximum),
				MaximumKind:  walker.kindFromSource(element.MaximumStart, element.End),
				MaximumStart: element.MaximumStart,
				IsRange:      true,
				// The lower endpoint ends at the hyphen before the upper one. Reading its kind from the
				// whole range would call a `\0` endpoint octal, since a null is `\0` with nothing after.
				Kind:  walker.kindFromSource(element.Start, element.MaximumStart-1),
				Start: element.Start,
				End:   element.End,
			}
			if !walker.emit(lower) {
				return false
			}
		}
	}

	return true
}

// kindFromSource reads how a character was spelled from the source text covering it.
//
// The kind cannot be derived from the value: a null character can be written four ways and the rule
// that cares about this reports three of them and not the fourth. So spelling is read from the
// bytes rather than inferred from what they mean.
func (walker *walker) kindFromSource(start int, end int) CharacterKind {
	if start < 0 || end > len(walker.pattern) || end-start < 1 {
		return KindSymbol
	}
	text := walker.pattern[start:end]
	if text[0] != '\\' || len(text) < 2 {
		return KindSymbol
	}

	switch text[1] {
	case 'x':
		return KindHexadecimalEscape
	case 'u':
		return KindUnicodeEscape
	case 'c':
		return KindControlLetter
	case 'n', 'r', 't', 'v', 'f', 'b':
		return KindSingleEscape
	case '0':
		// A bare zero escape is the null escape only when no digit follows. With a digit it is a
		// legacy octal escape, and the two are different kinds to the one rule that reads them.
		if len(text) == 2 {
			return KindNull
		}
		return KindOctal
	}
	if text[1] >= '1' && text[1] <= '9' {
		return KindOctal
	}
	return KindIdentityEscape
}

// readEscape reads a backslash escape outside a character class.
//
// It returns a nil character for an escape matching a set rather than a single character, and for a
// named backreference, since neither has one value to report.
func (walker *walker) readEscape(index int) (*Character, int, bool) {
	step, ok := regex_syntax.SkipPatternEscape(walker.pattern, index, walker.flags)
	if !ok {
		return nil, index, false
	}
	end := index + step
	if end > len(walker.pattern) {
		return nil, index, false
	}

	// A legacy octal escape can run to three digits, and the shared scanner stops at one.
	//
	// That is correct for what it does: it decides where a character class ends, and for that
	// question a digit escape is two bytes whatever follows it. Reading the character is this
	// package's job, so the span is extended here rather than by changing a scanner four other
	// callers depend on. Without this, `\101` reports the letter A followed by two stray digits.
	end = extendOctalEscape(walker.pattern, index, end)

	text := walker.pattern[index:end]
	if len(text) < 2 {
		return nil, end, true
	}

	switch text[1] {
	case 'd', 'D', 's', 'S', 'w', 'W', 'p', 'P', 'k', 'q':
		// Set escapes and named backreferences match more than one character, or none.
		return nil, end, true
	case 'b', 'B':
		// Outside a character class both word-boundary escapes match a position rather than a
		// character. Inside one, the lowercase form means backspace instead, and that reading is
		// reached through walkClass rather than here.
		//
		// The order matters and is the whole of this case: the named-escape table also holds `b`,
		// so a kind lookup that ran first would call this a backspace and report a character the
		// pattern never matches.
		return nil, end, true
	}

	kind := walker.kindFromSource(index, end)
	value, ok := escapeValue(text, kind)
	if !ok {
		return nil, end, true
	}

	character := Character{Value: value, Kind: kind, Start: index, End: end}
	return &character, end, true
}

// decodeRune reads one rune and its width, falling back to a single byte on invalid input rather
// than stalling the walk.
func decodeRune(text string, index int) (uint32, int) {
	value, width := utf8.DecodeRuneInString(text[index:])
	if width == 0 {
		return uint32(text[index]), 1
	}
	return uint32(value), width
}
