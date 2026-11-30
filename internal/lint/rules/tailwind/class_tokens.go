package tailwind

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/core"
)

// classToken is one class, or one run of whitespace between classes, at its own range in the source.
//
// The four rules in this package that fix (`no-duplicate-classes`, `no-unnecessary-whitespace`,
// `no-deprecated-classes` and `enforce-consistent-class-order`) all used to rewrite a literal whole.
// The edit Tailwind lands one edit per range per pass and refuses the rest as overlapping, so a
// shuffled, duplicated, badly spaced literal took a pass per rule, and every pass but the last
// counted refusals. Measured by @system_cohere_format_markdown on the perturbed corpus (#vf1hd6j):
// 6,847 overlap refusals in ahra and 8,517 in www-phi-health, every one of them landing a pass
// later. Nothing was lost, and a run that refuses thousands of fixes to land them reads as a run
// that is fighting itself.
//
// So each fixer edits only its own bytes, and the bytes are divided up here:
//
//   - a class belongs to the rule changing that class: `no-deprecated-classes` renames it,
//     `enforce-consistent-class-order` writes the class that belongs in its slot, and
//     `no-duplicate-classes` deletes a repeat
//   - the first character of the separator before a repeat belongs to `no-duplicate-classes`, which
//     deletes it along with the repeat so the list closes up behind it
//   - every other whitespace byte belongs to `no-unnecessary-whitespace`, which deletes the excess
//     past a separator's first character and the padding at either edge
//
// The rules still decide alone: none of them reads another's verdict. What they share is the claim
// on each byte, and two claims never cross, so every fix lands in the pass that proposes it.
type classToken struct {
	Text      string
	Range     core.TextRange
	Separator bool
}

// classTokensIn splits a run of class text into its classes and separators, at source offsets.
//
// False when the source bytes in the range are not the value the parser decoded. An escape such as
// ` ` decodes to a space, so the decoded text's offsets do not line up with the source's, and a
// token range computed from one would cut the other in the wrong place. A caller that gets false
// falls back to whatever it did before tokens existed, or reports without a fix.
//
// Separators are `isSpace`, the set `no-unnecessary-whitespace` has always used, so a separator here
// is one that rule would have seen.
func classTokensIn(sourceText string, textRange core.TextRange, value string) ([]classToken, bool) {
	start, end := textRange.Pos(), textRange.End()
	if start < 0 || end > len(sourceText) || start > end || sourceText[start:end] != value {
		return nil, false
	}
	return classTokensOf(value, start), true
}

// classTokensOf splits a run of class text into its classes and separators, with ranges offset by
// start. A caller that has no trustworthy source offset passes the text alone and uses only the
// tokens' text, never their ranges.
func classTokensOf(value string, start int) []classToken {
	tokens := []classToken{}
	index := 0
	for index < len(value) {
		tokenStart := index
		separator := isSpace(rune(value[index]))
		for index < len(value) && isSpace(rune(value[index])) == separator {
			index++
		}
		tokens = append(tokens, classToken{
			Text:      value[tokenStart:index],
			Range:     core.NewTextRange(start+tokenStart, start+index),
			Separator: separator,
		})
	}
	return tokens
}

// literalClassTokens is a literal's classes at their own source ranges, one token for each class
// SplitClasses reads from it, in the same order, so a rule's class index is a token index.
//
// False when there is no such token for every class: the literal's source is not its decoded value
// (classTokensIn says why), or the two splits disagree. They can, because SplitClasses splits on
// JavaScript's whitespace and drops a fragment holding `${`, where the tokens split on isSpace. A
// caller that gets false reports at the literal, as every rule here did before tokens existed.
func literalClassTokens(sourceText string, literal ClassLiteral, classes []string) ([]classToken, bool) {
	tokens, tokenized := classTokensIn(sourceText, literal.Range, literal.Text)
	if !tokenized {
		return nil, false
	}
	classTokens := classesOf(tokens)
	if len(classTokens) != len(classes) {
		return nil, false
	}
	for index, token := range classTokens {
		if token.Text != classes[index] {
			return nil, false
		}
	}
	return classTokens, true
}

// classFindingRange is where a finding about a literal's class sits: on the class itself, as upstream's
// lintClasses reports each class at its own range, and on the whole literal when the literal has no
// tokens to place it by. classTokens is literalClassTokens's answer, nil when it said false. An index
// that names no class, such as a search's -1, falls back to the literal too.
func classFindingRange(literal ClassLiteral, classTokens []classToken, index int) core.TextRange {
	if index >= 0 && index < len(classTokens) {
		return classTokens[index].Range
	}
	return literal.Range
}

// firstClassIndexOf is the index in classes of the earliest of names to be written, or -1 when none of
// them is. A finding about several classes sits there, where upstream reports the first of its
// findings for them.
func firstClassIndexOf(classes []string, names []string) int {
	first := -1
	for _, name := range names {
		if index := slices.Index(classes, name); index >= 0 && (first < 0 || index < first) {
			first = index
		}
	}
	return first
}

// classesOf is the class tokens alone, in source order.
func classesOf(tokens []classToken) []classToken {
	classes := make([]classToken, 0, len(tokens)/2+1)
	for _, token := range tokens {
		if !token.Separator {
			classes = append(classes, token)
		}
	}
	return classes
}
