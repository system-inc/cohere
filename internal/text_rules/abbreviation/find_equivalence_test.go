package abbreviation

import (
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/policy"
)

// Find tests each form as literal text before it runs a pattern, and drops the prefix pattern for a comparison
// (#300qvxj). That is a claim that the literal tests only ever say no where the patterns would, so this holds the
// Find that ships to the Find it replaced, kept below as it was, over every name the vocabulary generates.
//
// The corpus is SyntheticNames, every abbreviation in every form a name can hold it in, and SyntheticCleanNames, the
// expansions joined to each other and to plain words, both generated from the vocabulary's own tables. A finding must
// agree field for field: the form, the entry, the message id and every value.
func TestFindAgreesWithTheRegularExpressionFind(test *testing.T) {
	test.Parallel()
	reference := newRegexpOnlyFind(test, Policy)
	names := equivalenceCorpus(test, Policy)
	disagreements := 0
	for _, name := range names {
		want, wantFound := reference.find(name)
		got, gotFound := Policy.Find(name)
		if gotFound == wantFound && got.Form == want.Form && got.Entry == want.Entry &&
			got.MessageId == want.MessageId && maps.Equal(got.Values, want.Values) {
			continue
		}
		disagreements++
		// The first few name the shape that broke; the count says how far it reaches.
		if disagreements <= 20 {
			test.Errorf("%q: got %v %+v, the regular expression Find gives %v %+v", name, gotFound, got, wantFound,
				want)
		}
	}
	if disagreements > 0 {
		test.Errorf("%d of %d names disagree", disagreements, len(names))
	}
	test.Logf("%d names compared", len(names))
}

// equivalenceCorpus is the names the two Finds are compared over, each once: the vocabulary's synthetic names and its
// clean ones, both generated from its own tables, so the comparison reads nothing but what is committed and spends
// nothing on walking a tree.
func equivalenceCorpus(test *testing.T, vocabulary *Vocabulary) []string {
	test.Helper()
	names := map[string]bool{}
	for _, name := range slices.Concat(SyntheticNames(vocabulary), SyntheticCleanNames(vocabulary)) {
		names[name] = true
	}
	// A corpus that came back nearly empty would agree with anything. The floor scales with the vocabulary, since the
	// names are made from it: measured on 2026-11-25, Policy's 75 abbreviations gave 65,170 names and NameWords' 2 gave
	// 893, where the floor asks 7,500 and 200. It was 100,000 while the corpus also read the repository's words and a
	// recording of another tree's identifiers, which no generated corpus of these vocabularies reaches.
	if minimum := 100 * len(vocabulary.abbreviations()); len(names) < minimum {
		test.Fatalf("generated %d names, fewer than the %d its vocabulary should give", len(names), minimum)
	}
	return slices.Sorted(maps.Keys(names))
}

// regexpOnlyFind is Find as it was before #300qvxj, every form tested by its regular expression alone, kept as the
// reference the shipped Find is held to. The patterns are built here from the vocabulary's tables, as Load built
// them then, so nothing the shipped Find reads stands in for them.
//
// Keyword terms (#hvyvfr5) are read a second way here: rather than walking each segment, every spelling that ends
// at a word boundary has its keyword rewritten to `Term`, and the segment patterns run on what is left, so a segment
// survives exactly where it is no keyword term. `Term` opens with a capital and ends in a lowercase letter, as the
// keyword capitalized does, so no other word's segment is made or lost by the rewrite, and it opens no spelling, so
// a bare keyword before it is not made into one: `Keyword` would turn `VarVarKeyword` into `VarKeywordKeyword`.
type regexpOnlyFind struct {
	vocabulary      *Vocabulary
	prefixPatterns  map[string]*regexp.Regexp
	segmentPatterns map[string]wordSegmentPatterns
	keywordTerms    map[string]*regexp.Regexp
}

func newRegexpOnlyFind(test *testing.T, vocabulary *Vocabulary) regexpOnlyFind {
	test.Helper()
	reference := regexpOnlyFind{
		vocabulary:      vocabulary,
		prefixPatterns:  map[string]*regexp.Regexp{},
		segmentPatterns: map[string]wordSegmentPatterns{},
		keywordTerms:    map[string]*regexp.Regexp{},
	}
	for _, keywordTerm := range policy.KeywordTerms.KeywordTerms {
		alternatives := make([]string, len(keywordTerm.Spellings))
		for index, spelling := range keywordTerm.Spellings {
			alternatives[index] = regexp.QuoteMeta(strings.TrimPrefix(spelling, Capitalize(keywordTerm.Term)))
		}
		reference.keywordTerms[keywordTerm.Term] = regexp.MustCompile(
			Capitalize(keywordTerm.Term) + `((?:` + strings.Join(alternatives, "|") + `)(?:$|[^a-z]))`,
		)
	}
	for _, entry := range slices.Concat(vocabulary.EarlyPrefixes, vocabulary.LatePrefixes) {
		reference.prefixPatterns[entry.Abbreviation] = regexp.MustCompile(`^` + entry.Abbreviation + `[A-Z]`)
	}
	for _, entry := range vocabulary.Segments {
		word := Capitalize(entry.Abbreviation)
		reference.segmentPatterns[entry.Abbreviation] = wordSegmentPatterns{
			boundary: regexp.MustCompile(`(^|[^a-zA-Z])` + word + `($|[A-Z0-9])`),
			camel:    regexp.MustCompile(`[a-z0-9]` + word + `($|[A-Z0-9])`),
			replace:  regexp.MustCompile(word + `($|[A-Z0-9])`),
		}
	}
	return reference
}

func (reference regexpOnlyFind) find(name string) (Finding, bool) {
	vocabulary := reference.vocabulary
	if vocabulary.AllowedNames[name] {
		return Finding{}, false
	}

	if entry, found := vocabulary.WholeByName[name]; found {
		return wholeFinding(entry, name), true
	}

	for _, entry := range vocabulary.EarlyPrefixes {
		if vocabulary.allowedSegmentHolds(name, entry.Abbreviation) {
			continue
		}
		if reference.prefixPatterns[entry.Abbreviation].MatchString(name) {
			return prefixFinding(entry, name), true
		}
	}

	for _, entry := range vocabulary.Suffixes {
		if entry.Suffix.Matcher == "millisecondWord" {
			if millisecondSegmentPattern.MatchString(name) {
				replacement := "${1}" + entry.Suffix.Replacement + "${2}"
				suggestion := replaceFirst(millisecondSegmentPattern, name, replacement)
				return Finding{
					Form:      FormSuffix,
					Entry:     entry,
					MessageId: MillisecondSuffix,
					Values:    map[string]string{"name": name, "suggestion": suggestion},
				}, true
			}
			continue
		}
		suffix := Capitalize(entry.Abbreviation)
		if !strings.HasSuffix(name, suffix) || vocabulary.allowedSegmentHolds(name, entry.Abbreviation) {
			continue
		}
		return suffixFinding(entry, name, suffix), true
	}

	for _, entry := range vocabulary.LatePrefixes {
		if !reference.prefixPatterns[entry.Abbreviation].MatchString(name) {
			continue
		}
		return prefixFinding(entry, name), true
	}

	if vocabulary.ContainsAllowedSegment(name) {
		return reference.capitalizedPrefix(name)
	}

	for _, entry := range vocabulary.Segments {
		patterns := reference.segmentPatterns[entry.Abbreviation]
		judged := name
		if keywordTerm, isKeyword := reference.keywordTerms[entry.Abbreviation]; isKeyword {
			// The match takes the character after a spelling, which may open the next one, so it runs until
			// nothing is left to rewrite.
			for rewritten := keywordTerm.ReplaceAllString(judged, "Term$1"); rewritten != judged; {
				judged = rewritten
				rewritten = keywordTerm.ReplaceAllString(judged, "Term$1")
			}
		}
		if !patterns.boundary.MatchString(judged) && !patterns.camel.MatchString(judged) {
			continue
		}
		advice := entry.Advice
		if entry.Segment.Style != "advice" {
			suggestions := expandedNames(entry, func(expansion string) string {
				return replaceFirst(patterns.replace, name, Capitalize(expansion)+"${1}")
			})
			if slices.Contains(suggestions, name) {
				continue
			}
			advice = useAdvice(suggestions)
		}
		return Finding{
			Form:      FormSegment,
			Entry:     entry,
			MessageId: AbbreviatedWordSegment,
			Values: map[string]string{
				"name":   name,
				"word":   Capitalize(entry.Abbreviation),
				"advice": advice,
			},
		}, true
	}

	return reference.capitalizedPrefix(name)
}

// capitalizedPrefix is the prefix finding of a name that opens with a capital, asked last, by the prefix patterns run
// on its lowercase spelling, with the early phase's allowed-segment guard.
func (reference regexpOnlyFind) capitalizedPrefix(name string) (Finding, bool) {
	if name == "" || !isAsciiUppercase(name[0]) {
		return Finding{}, false
	}
	lowercaseSpelling := strings.ToLower(name[:1]) + name[1:]
	for _, entry := range slices.Concat(reference.vocabulary.EarlyPrefixes, reference.vocabulary.LatePrefixes) {
		if !reference.prefixPatterns[entry.Abbreviation].MatchString(lowercaseSpelling) {
			continue
		}
		if entry.Prefix.Phase == "early" && reference.vocabulary.allowedSegmentHolds(name, entry.Abbreviation) {
			continue
		}
		return prefixFinding(entry, name), true
	}
	return Finding{}, false
}
