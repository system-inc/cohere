package adamic

import (
	"fmt"
	"slices"
	"strings"
)

// patternShapeLimit is the most shapes the decider expands a pattern into before refusing it.
const patternShapeLimit = 1024

// numberIntegerDigitLimit is the most digits before a decimal point that every string of them reads as a finite
// number: below 10^308, under the largest double, while 309 nines read as Infinity, which isValidNumberString
// refuses.
const numberIntegerDigitLimit = 308

/*
 * templatePatternRefusal decides whether an anchored regular expression proves a template literal type made of
 * `${number}` placeholders: whether every string the pattern matches is one tsc's checker takes as the template
 * (Adamic's ruling, `Adamic.md#narrowing.pattern-proves-template`). texts are the template's texts, as the checker
 * splits it, one more than its placeholders. It answers "" when the pattern proves the template, and otherwise the
 * reason it doesn't, or the construct it doesn't model, so it refuses whenever it can't be sure.
 *
 * The pattern is `^`, then what patternParser reads, then `$`, under no flag, `u` or `v`, under which `\d` is still
 * `[0-9]`. `g` and `y` refuse, since they make `test` stateful, and `m`, which lets a string carrying a line break
 * pass, as does every other flag.
 *
 * The language check mirrors the checker's own matcher, in libraries/typescript_go's relater.go:
 * inferFromLiteralPartsToTemplateLiteral finds the template's start and end texts, then each middle text at its
 * first occurrence left to right, and isValidTypeForTemplateLiteralPlaceholder judges each placeholder's slice
 * with isValidNumberString, whose jsnum.FromString is JavaScript's `Number(text)`, finite and not NaN. The pattern
 * is expanded into its shapes, one per choice of each optional part, every digit run in a shape at least one digit
 * long. A template text holding no digit can only fall in a shape's fixed text, never in a digit run, so every
 * string of one shape meets the matcher's texts at the same places, and the shape is decided once for all of them.
 * Every shape is some string's, so a shape the matcher refuses is a string the pattern matches and tsc doesn't take.
 */
func templatePatternRefusal(pattern string, flags string, texts []string) string {
	for _, flag := range flags {
		switch flag {
		case 'u', 'v':
		case 'g', 'y':
			return fmt.Sprintf("the flag `%c` makes `test` stateful, so its answer depends on the call before it", flag)
		case 'm':
			return "the flag `m` lets `^` and `$` meet at a line break, so a string carrying a newline passes"
		default:
			return fmt.Sprintf("the flag `%c` is one the decider doesn't model", flag)
		}
	}
	if !strings.HasPrefix(pattern, "^") {
		return "the pattern isn't anchored at its start by `^`"
	}
	inner, anchored := strings.CutSuffix(pattern[1:], "$")
	// A `$` after an odd run of backslashes is escaped, a literal dollar sign rather than the end.
	if !anchored || (len(inner)-len(strings.TrimRight(inner, `\`)))%2 == 1 {
		return "the pattern isn't anchored at its end by `$`"
	}
	for index, text := range texts {
		if strings.ContainsAny(text, "0123456789") {
			return fmt.Sprintf("the template's text '%s' holds a digit, which the decider doesn't model", text)
		}
		if text == "" && index > 0 && index < len(texts)-1 {
			return "the template sets two placeholders side by side, which the decider doesn't model"
		}
	}
	parser := patternParser{text: inner}
	atoms, reason := parser.sequence(false)
	if reason != "" {
		return reason
	}
	shapes, expanded := patternShapes(atoms)
	if !expanded {
		return fmt.Sprintf("the pattern has more than %d shapes to decide", patternShapeLimit)
	}
	for _, shape := range shapes {
		if shapeReason := templateShapeRefusal(shape, texts); shapeReason != "" {
			return shapeReason
		}
	}
	return ""
}

// patternSegment is one part of a shape: fixed text with no digit in it, or a run of digits at least one long.
type patternSegment struct {
	text    string
	digits  bool
	minimum int
	maximum int
}

// patternShapes is every shape the pattern's strings take, one per choice of each optional part and of each digit
// run that may be empty, and false when there would be more than patternShapeLimit.
func patternShapes(atoms []patternAtom) ([][]patternSegment, bool) {
	choices, expanded := patternChoices(atoms)
	if !expanded {
		return nil, false
	}
	var shapes [][]patternSegment
	for _, choice := range choices {
		var segments []patternSegment
		for _, atom := range choice {
			if atom.kind == patternLiteral {
				segments = append(segments, patternSegment{text: string(atom.literal)})
			} else {
				segments = append(segments, patternSegment{digits: true, minimum: atom.minimum, maximum: atom.maximum})
			}
		}
		shapes = appendNonEmptyShapes(shapes, joinedSegments(segments))
		if len(shapes) > patternShapeLimit {
			return nil, false
		}
	}
	return shapes, true
}

// patternChoices is atoms with each optional part taken or left, every way, and false past patternShapeLimit.
func patternChoices(atoms []patternAtom) ([][]patternAtom, bool) {
	choices := [][]patternAtom{nil}
	for _, atom := range atoms {
		if atom.kind != patternOptional {
			for index := range choices {
				choices[index] = append(slices.Clip(choices[index]), atom)
			}
			continue
		}
		inner, expanded := patternChoices(atom.optional)
		if !expanded || len(choices)*(len(inner)+1) > patternShapeLimit {
			return nil, false
		}
		var next [][]patternAtom
		for _, choice := range choices {
			next = append(next, choice)
			for _, taken := range inner {
				next = append(next, slices.Concat(choice, taken))
			}
		}
		choices = next
	}
	return choices, true
}

// appendNonEmptyShapes is shapes with shape appended, split first at its first digit run that may be empty into the
// shape without it and the shape with it at least one digit long, until no run may be empty.
func appendNonEmptyShapes(shapes [][]patternSegment, shape []patternSegment) [][]patternSegment {
	for index, segment := range shape {
		if !segment.digits || segment.minimum > 0 {
			continue
		}
		grown := appendNonEmptyShapes(shapes, joinedSegments(slices.Concat(shape[:index], shape[index+1:])))
		if segment.maximum == 0 || len(grown) > patternShapeLimit {
			return grown
		}
		with := slices.Clone(shape)
		with[index].minimum = 1
		return appendNonEmptyShapes(grown, with)
	}
	return append(shapes, shape)
}

// joinedSegments merges neighboring texts and neighboring digit runs, and drops empty texts.
func joinedSegments(segments []patternSegment) []patternSegment {
	var joined []patternSegment
	for _, segment := range segments {
		if !segment.digits && segment.text == "" {
			continue
		}
		last := len(joined) - 1
		switch {
		case last >= 0 && !segment.digits && !joined[last].digits:
			joined[last].text += segment.text
		case last >= 0 && segment.digits && joined[last].digits:
			joined[last].minimum += segment.minimum
			if joined[last].maximum == unboundedCount || segment.maximum == unboundedCount {
				joined[last].maximum = unboundedCount
			} else {
				joined[last].maximum += segment.maximum
			}
		default:
			joined = append(joined, segment)
		}
	}
	return joined
}

// templateShapeRefusal runs the checker's matcher, inferFromLiteralPartsToTemplateLiteral, over one shape: the
// start and end texts at the ends, each middle text at its first occurrence after the last, and every placeholder's
// slice judged as a number.
func templateShapeRefusal(shape []patternSegment, texts []string) string {
	start, end := texts[0], texts[len(texts)-1]
	middle := slices.Clone(shape)
	if start != "" {
		if len(middle) == 0 || middle[0].digits || !strings.HasPrefix(middle[0].text, start) {
			return fmt.Sprintf("a string it matches can begin without the template's start text '%s'", start)
		}
		middle[0].text = middle[0].text[len(start):]
		middle = joinedSegments(middle)
	}
	if end != "" {
		last := len(middle) - 1
		if last < 0 || middle[last].digits || !strings.HasSuffix(middle[last].text, end) {
			return fmt.Sprintf("a string it matches can end without the template's end text '%s'", end)
		}
		middle[last].text = middle[last].text[:len(middle[last].text)-len(end)]
		middle = joinedSegments(middle)
	}
	index, offset := 0, 0
	for _, delimiter := range texts[1 : len(texts)-1] {
		found := false
		for candidate := index; candidate < len(middle) && !found; candidate++ {
			if middle[candidate].digits {
				continue
			}
			from := 0
			if candidate == index {
				from = offset
			}
			at := strings.Index(middle[candidate].text[from:], delimiter)
			if at < 0 {
				continue
			}
			if reason := numberSliceRefusal(shapeSlice(middle, index, offset, candidate, from+at)); reason != "" {
				return reason
			}
			index, offset, found = candidate, from+at+len(delimiter), true
		}
		if !found {
			return fmt.Sprintf(
				"a string it matches can lack the template's text '%s' where tsc's matcher looks for it",
				delimiter,
			)
		}
	}
	return numberSliceRefusal(shapeSlice(middle, index, offset, len(middle), 0))
}

// shapeSlice is the part of shape from offset in segment from to offset in segment to, a text segment, or to the
// end when to is len(shape).
func shapeSlice(shape []patternSegment, from int, fromOffset int, to int, toOffset int) []patternSegment {
	var slice []patternSegment
	for index := from; index < len(shape) && index <= to; index++ {
		segment := shape[index]
		if segment.digits {
			if index < to {
				slice = append(slice, segment)
			}
			continue
		}
		low, high := 0, len(segment.text)
		if index == from {
			low = fromOffset
		}
		if index == to {
			high = toOffset
		}
		if low < high {
			slice = append(slice, patternSegment{text: segment.text[low:high]})
		}
	}
	return slice
}

// numberSliceRefusal judges one placeholder's slice as isValidNumberString would every string of it: digits with
// at most a leading sign and one decimal point, `5`, `-5`, `5.`, `5.25` or `.25`, and no more than
// numberIntegerDigitLimit digits before the point. Any other slice is refused, even one whose strings tsc may read
// as a number, as `0x1F` or ` 5`, since the decider doesn't model them.
func numberSliceRefusal(slice []patternSegment) string {
	if len(slice) == 0 {
		return "a string it matches can leave a `${number}` placeholder empty, which tsc doesn't read as a number"
	}
	unsigned := slice
	if !slice[0].digits && (slice[0].text[0] == '+' || slice[0].text[0] == '-') {
		unsigned = slices.Clone(slice)
		unsigned[0].text = unsigned[0].text[1:]
		unsigned = joinedSegments(unsigned)
	}
	switch {
	case len(unsigned) > 0 && unsigned[0].digits:
		if unsigned[0].maximum == unboundedCount || unsigned[0].maximum > numberIntegerDigitLimit {
			return fmt.Sprintf(
				"a `${number}` placeholder can take more than %d digits before its decimal point, "+
					"which tsc reads as Infinity rather than a number",
				numberIntegerDigitLimit,
			)
		}
		fraction := unsigned[1:]
		if len(fraction) == 0 ||
			fraction[0].text == "." && (len(fraction) == 1 || len(fraction) == 2 && fraction[1].digits) {
			return ""
		}
	case len(unsigned) == 2 && unsigned[0].text == "." && unsigned[1].digits:
		return ""
	}
	return "a `${number}` placeholder can take text other than digits with a sign and a decimal point, " +
		"which the decider doesn't model"
}
