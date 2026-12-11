package markdown

import (
	"strings"

	"github.com/system-inc/cohere/internal/format/doc"
)

// src/language-markdown/print/whitespace.js.

var singleLineNodeTypes = map[string]bool{"tableCell": true, "link": true, "wikiLink": true}

// lineBreakBetweenTheseAndCjConvertsToSpace: a line break between a character from this set and CJ can
// be converted to a space. Includes only ASCII punctuation marks for now.
const lineBreakBetweenTheseAndCjConvertsToSpace = "!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~"

// convertsToSpaceAroundCj is the Set's has() of one UTF-16 unit; an empty value's unit is undefined.
func convertsToSpaceAroundCj(unit rune) bool {
	return unit >= 0 && unit < 0x80 && strings.ContainsRune(lineBreakBetweenTheseAndCjConvertsToSpace, unit)
}

// isInSentenceWithCjSpaces determines the preferred style of spacing between Chinese or Japanese and
// non-CJK characters in the parent sentence node: true if a space tends to be inserted between them.
func isInSentenceWithCjSpaces(path *astPath) bool {
	sentenceNode := parentNode(path)
	if sentenceNode.UsesCjSpaces == nil {
		spaces, empties := 0, 0
		children := sentenceNode.Children

		for index := 1; index < len(children)-1; index++ {
			node := children[index]
			if node.NodeType == "whitespace" && (node.Value == " " || node.Value == "") {
				previousKind := children[index-1].Kind
				nextKind := children[index+1].Kind
				if (previousKind == kindCjLetter && nextKind == kindNonCjk) ||
					(previousKind == kindNonCjk && nextKind == kindCjLetter) {
					if node.Value == " " {
						spaces++
					} else {
						empties++
					}
				}
			}
		}

		// Inject a property to cache the result.
		usesCjSpaces := spaces > empties
		sentenceNode.UsesCjSpaces = &usesCjSpaces
	}

	return *sentenceNode.UsesCjSpaces
}

// lineBreakCanBeConvertedToSpace checks whether the given "\n" node can be converted to a space.
// Chinese and Japanese don't use U+0020 Space to divide words, so line breaks shouldn't be replaced with
// spaces for those languages.
func lineBreakCanBeConvertedToSpace(path *astPath, isLink bool) bool {
	if isLink {
		return true
	}

	previous, next := previousNode(path), nextNode(path)

	// e.g. " \nletter"
	if previous == nil || next == nil {
		return true
	}

	previousKind := previous.Kind
	nextKind := next.Kind

	if
	// "\n" between non-CJK or Korean characters always can be converted to a space. Korean Hangul
	// simulates Latin words. See https://github.com/prettier/prettier/issues/6516
	(isNonCjkOrKoreanLetter(previousKind) && isNonCjkOrKoreanLetter(nextKind)) ||
		// Han & Hangul: same way preferred
		(previousKind == kindKLetter && nextKind == kindCjLetter) ||
		(nextKind == kindKLetter && previousKind == kindCjLetter) {
		return true
	}

	// Do not convert \n to a space:
	if
	// around CJK punctuation
	previousKind == kindCjkPunctuation ||
		nextKind == kindCjkPunctuation ||
		// between CJ
		(previousKind == kindCjLetter && nextKind == kindCjLetter) {
		return false
	}

	// The rest of this function deals only with line breaks between CJ and non-CJK characters.

	// Convert a line break between CJ and certain non-letter characters (e.g. ASCII punctuation) to a
	// space. E.g. :::\n句子句子句子\n::: → ::: 句子句子句子 :::
	//
	// Note: line breaks like "(\n句子句子\n)" or "句子\n." are suppressed in `isBreakable(...)`.
	if convertsToSpaceAroundCj(firstUnit(next.Value)) || convertsToSpaceAroundCj(lastUnit(previous.Value)) {
		return true
	}

	// Converting a line break between CJ and non-ASCII punctuation to a space is undesired in many
	// cases, e.g. "〜" (U+301C) in "ア〜\nエの中から1つ選べ。" or "…" (U+2026) in "これはひどい……\nなんと汚いコミットログなんだ……".
	if previous.HasTrailingPunctuation || next.HasLeadingPunctuation {
		return false
	}

	// If the sentence uses the style with spaces between CJ and non-CJK, "\n" can be converted to a
	// space.
	return isInSentenceWithCjSpaces(path)
}

// isNonCjkOrKoreanLetter is true if kind is Korean letter or non-CJK.
func isNonCjkOrKoreanLetter(kind string) bool {
	return kind == kindNonCjk || kind == kindKLetter
}

// isBreakable checks whether whitespace can be printed as a line break.
func isBreakable(path *astPath, value string, proseWrap string, isLink bool) bool {
	if proseWrap != "always" ||
		path.HasAncestor(func(node *Node) bool {
			// options.parser is never "mdx" here.
			return singleLineNodeTypes[node.NodeType] || (node.NodeType == "heading" && !isSetextHeading(node))
		}) {
		return false
	}

	if isLink {
		return value != ""
	}

	previous, next := previousNode(path), nextNode(path)

	// [1]: We will make a breaking change to the rule to convert spaces between a Chinese or Japanese
	//      character and another character in the future. Such a space must have been always
	//      interchangeable with a line break.
	// [2]: we should not break lines even between Chinese/Japanese characters because Chrome & Safari
	//      replaces "\n" between such characters with " " now.
	// [3]: Hangul (Korean) must simulate Latin words; see https://github.com/prettier/prettier/issues/6516

	if previous == nil || next == nil {
		// empty side is Latin ASCII symbol (e.g. *, [, ], or `)
		// value is " " or "\n" (not "")
		return true
	}

	if value == "" {
		// [1] & [2] & [3]
		// At least either of previous or next is non-Latin (=CJK)
		return false
	}

	if (previous.Kind == kindKLetter && next.Kind == kindCjLetter) ||
		(next.Kind == kindKLetter && previous.Kind == kindCjLetter) {
		return true
	}

	// [1] & [2]
	if previous.IsCj || next.IsCj {
		return false
	}

	return true
}

// printWhitespace prints a whitespace node's value. isLink is a special mode of (un)wrapping that
// preserves the normalized form of link labels (https://spec.commonmark.org/0.30/#matches).
//
// indentation is a line break's: what the source indented the next line of a paragraph with, which prints
// after the break under proseWrap preserve (#jpejr6y; see keepLineIndentations).
//
// spacing is the run of spaces and tabs the node stood for within a line. A run of more than one space, or
// one holding a tab, prints as written (#jpejr6y): the spacing of prose read as raw text is part of what it
// says, where upstream prints every run as one space. Such a run is never a point to wrap the line at under
// proseWrap always, since wrapping there would replace it. A run that holds a line break is that line break,
// which proseWrap always and never may join or move as upstream does.
func printWhitespace(
	path *astPath,
	value string,
	spacing string,
	indentation string,
	proseWrap string,
	isLink bool,
	_ *options,
) doc.Doc {
	if spacing != "" && spacing != " " {
		return doc.Text(spacing)
	}
	if proseWrap == "preserve" && value == "\n" {
		if indentation != "" {
			return doc.Concat{doc.Hardline, doc.Text(indentation)}
		}
		return doc.Hardline
	}

	canBeSpace := value == " " || (value == "\n" && lineBreakCanBeConvertedToSpace(path, isLink))

	if isBreakable(path, value, proseWrap, isLink) {
		if canBeSpace {
			return doc.LineDoc
		}
		return doc.Softline
	}

	if canBeSpace {
		return doc.Text(" ")
	}
	return doc.Text("")
}
