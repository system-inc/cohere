package doc

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/format/differential"
	"github.com/system-inc/cohere/internal/testing/recorded"
)

// showDoc is a canonical serialization of a doc's structure, so a comparison of two docs catches a pair that
// prints the same but builds a different tree.
func showDoc(document Doc) string {
	quote := func(text string) string {
		var buffer bytes.Buffer
		encoder := json.NewEncoder(&buffer)
		encoder.SetEscapeHTML(false)
		// Ignored: a string always has a JSON form, and a bytes.Buffer never fails a write.
		_ = encoder.Encode(text)
		return strings.TrimSuffix(buffer.String(), "\n")
	}
	list := func(parts []Doc) string {
		shown := make([]string, len(parts))
		for index, part := range parts {
			shown[index] = showDoc(part)
		}
		return strings.Join(shown, ",")
	}
	idName := func(id *GroupId) string {
		if id == nil {
			return ""
		}
		return id.name
	}
	switch typed := document.(type) {
	case nil:
		return "undefined"
	case Text:
		return quote(string(typed))
	case *Group:
		result := "group(" + idName(typed.Id) + "," + fmt.Sprint(typed.Break) + "," + showDoc(typed.Contents)
		if typed.ExpandedStates != nil {
			result += ",states[" + list(typed.ExpandedStates) + "]"
		}
		return result + ")"
	case *Fill:
		return "fill[" + list(typed.Parts) + "]"
	case *IfBreak:
		return "ifBreak(" +
			idName(typed.GroupId) +
			"," +
			showDoc(typed.BreakContents) +
			"," +
			showDoc(typed.FlatContents) +
			")"
	case *Indent:
		return "indent(" + showDoc(typed.Contents) + ")"
	case *Align:
		var argument string
		switch typed.Kind {
		case AlignWidth:
			argument = fmt.Sprint(typed.Width)
		case AlignString:
			argument = quote(typed.String)
		case AlignRoot:
			argument = "markRoot"
		case AlignDedentToRoot:
			argument = "root"
		}
		return "align(" + argument + "," + showDoc(typed.Contents) + ")"
	case *IndentIfBreak:
		return "indentIfBreak(" +
			idName(typed.GroupId) +
			"," +
			fmt.Sprint(typed.Negate) +
			"," +
			showDoc(typed.Contents) +
			")"
	case *LineSuffix:
		return "lineSuffix(" + showDoc(typed.Contents) + ")"
	case lineSuffixBoundaryDoc:
		return "lineSuffixBoundary"
	case *Line:
		return "line(" + fmt.Sprint(typed.Soft) + "," + fmt.Sprint(typed.Hard) + "," + fmt.Sprint(typed.Literal) + ")"
	case breakParentDoc:
		return "breakParent"
	case trimDoc:
		return "trim"
	case *Label:
		return "label(" + typed.Label + "," + showDoc(typed.Contents) + ")"
	case Concat, *Sequence, *fillProgress, traverseExit:
		// Arrays are shown below through Parts, and the stack-only kinds panic after them.
	}
	if parts, isArray := Parts(document); isArray {
		return "[" + list(parts) + "]"
	}
	panic(fmt.Sprintf("unknown doc %T", document))
}

// utilitiesDirectory holds upstream's recorded answers for TestUtilitiesAgreeWithUpstream's specs.
var utilitiesDirectory = filepath.Join("testdata", "upstream_utilities")

// utilitiesSpecCount is how many specs TestUtilitiesAgreeWithUpstream holds: the first of the old live test's
// 3,000, drawn from specGenerator at utilitiesSeed. The answers held 350 until mutants planted in this package
// (#1mcvp3r) found every catch of the 350 in the first 86, but for the printer's, kept in utilitiesKeptSpecs;
// 100 leave a margin over 86.
const utilitiesSpecCount = 100

// utilitiesKeptSpecs are the specs past utilitiesSpecCount the test holds as well, by their index in the seed's
// sequence: the only ones of the 350 whose printed docs caught a mutant in the printer, which
// TestPrintAgreesWithUpstream catches too. Spec 199 caught dedentToRoot returning the indentation it was
// given; 202, fits measuring an if-break on a group not yet printed as broken, and fits refusing contents
// that fill the width exactly; 228, fits measuring on past a line in break mode rather than stopping there.
var utilitiesKeptSpecs = []int{199, 202, 228}

// utilitiesSeed is the old live test's seed, so the specs are the ones upstream answered.
const utilitiesSeed = 20261002

// digestedTextLength is the length in bytes past which an answer records its spec's Digest rather than its
// text: a digest is 64 bytes, so a shorter spec repeated beside its name costs less and reads in review.
const digestedTextLength = 200

// writtenSpec is a spec as its answer was recorded for it: the same fields in the same order, each left out
// when it is zero, so the JSON is what the recorder read.
type writtenSpec struct {
	Kind      string         `json:"Kind"`
	Text      string         `json:"Text,omitempty"`
	Children  []*writtenSpec `json:"Children,omitempty"`
	Number    int            `json:"Number,omitempty"`
	Flag      bool           `json:"Flag,omitempty"`
	Id        string         `json:"Id,omitempty"`
	Reference int            `json:"Reference,omitempty"`
}

// writeSpec is a spec as writtenSpec holds it.
func writeSpec(node *spec) *writtenSpec {
	written := &writtenSpec{
		Kind:      node.Kind,
		Text:      node.Text,
		Number:    node.Number,
		Flag:      node.Flag,
		Id:        node.Id,
		Reference: node.Reference,
	}
	for _, child := range node.Children {
		written.Children = append(written.Children, writeSpec(child))
	}
	return written
}

// utilitiesOutcome is upstream's answer for one spec, with what it was recorded for, the spec's JSON or its
// Digest (see digestedTextLength): the three booleans, and each utility's result, a doc shown in showDoc's
// serialization and, for cleanDoc and stripTrailingHardline, printed at printWidth 20 and tabWidth 2; or the
// error the spec raised. Strip and StripPrinted are kept only where they differ from Clean and CleanPrinted,
// since stripTrailingHardline leaves most specs as cleanDoc does and a doc twice is bytes, not a case; absent,
// upstream's result is cleanDoc's, and the test holds Go's to that. The answers can never be recorded again,
// so a mismatch is a regression of ours, and the failure shows upstream's side beside Go's.
type utilitiesOutcome struct {
	recorded.RecordedFor
	WillBreak    bool    `json:"willBreak"`
	CanBreak     bool    `json:"canBreak"`
	IsEmpty      bool    `json:"isEmpty"`
	Clean        string  `json:"clean"`
	CleanPrinted string  `json:"cleanPrinted"`
	Strip        *string `json:"strip,omitempty"`
	StripPrinted *string `json:"stripPrinted,omitempty"`
	Replaced     string  `json:"replaced"`
	Removed      string  `json:"removed"`
	Error        string  `json:"error,omitempty"`
}

// strip is upstream's stripTrailingHardline doc for outcome: Strip where it is kept, and Clean, which it
// equals, where it is not.
func (outcome utilitiesOutcome) strip() string {
	if outcome.Strip != nil {
		return *outcome.Strip
	}
	return outcome.Clean
}

// stripPrinted is upstream's stripTrailingHardline doc for outcome as printed: StripPrinted where it is kept,
// and CleanPrinted, which it equals, where it is not.
func (outcome utilitiesOutcome) stripPrinted() string {
	if outcome.StripPrinted != nil {
		return *outcome.StripPrinted
	}
	return outcome.CleanPrinted
}

// TestUtilitiesAgreeWithUpstream holds the doc utilities to upstream's, src/document/utilities in the
// fork: the same random specs printer_test.go generates are built on both sides, each utility is applied,
// and the results compared: the booleans directly, and the docs both structurally (showDoc, so a transform
// that prints the same but builds a different tree is still caught) and by printing them.
//
// Upstream's answers are recorded, so the test runs no node and reads nothing outside this package. They
// were read from the fork's own source, src/document/public.js and src/document/utilities/index.js, since
// the standalone bundle exports neither cleanDoc nor isEmptyDoc. The specs are the first 100 of the old
// live test's 3,000 and utilitiesKeptSpecs, generated here again from its seed, and each answer records the
// spec it was recorded for, so a change to specGenerator fails here as answers recorded for other specs.
// utilities_answers.json keeps each doc as showDoc wrote it and each printed text as the printer wrote it, and
// Go's must be the same text. They were kept as fingerprints for a while (#1mcvp3r), and each was written back
// (#fje72wc) from the answers as recorded, only where its fingerprint was the one kept. To record them again,
// run record-doc-utilities.mjs, attached to #bahm7k3, its usage in its header, on the specs
// generate-utility-specs_test.go, attached there too, writes.
func TestUtilitiesAgreeWithUpstream(test *testing.T) {
	test.Parallel()
	answersPath := filepath.Join(utilitiesDirectory, "utilities_answers.json")
	answers, readAnswersError := recorded.ReadJson[recorded.Answers[utilitiesOutcome]](answersPath)
	if readAnswersError != nil {
		test.Fatal(readAnswersError)
	}
	random := rand.New(rand.NewSource(utilitiesSeed))
	var specs []*spec
	// names are each spec's index in the seed's sequence, which its answer is recorded under.
	var names []string
	// Every spec up to the last kept is generated, since each draws from the one random sequence after the last.
	for index := range max(utilitiesSpecCount, slices.Max(utilitiesKeptSpecs)+1) {
		generator := &specGenerator{random: random}
		generated := generator.node()
		if index < utilitiesSpecCount || slices.Contains(utilitiesKeptSpecs, index) {
			specs = append(specs, generated)
			names = append(names, strconv.Itoa(index))
		}
	}
	specTexts := make([]string, len(specs))
	inputEntries := make([]recorded.Entry, len(specs))
	for index := range specs {
		// Unescaped, as the recorded specs were written: json.Marshal would write alignString's "> " as "\u003e ".
		var written bytes.Buffer
		encoder := json.NewEncoder(&written)
		encoder.SetEscapeHTML(false)
		if encodeError := encoder.Encode(writeSpec(specs[index])); encodeError != nil {
			test.Fatalf("spec %s: %v", names[index], encodeError)
		}
		specTexts[index] = strings.TrimSuffix(written.String(), "\n")
		inputEntries[index] = recorded.Entry{Name: names[index], Input: specTexts[index]}
		if len(specTexts[index]) > digestedTextLength {
			inputEntries[index].Input = recorded.Digest([]byte(specTexts[index]))
		}
	}
	answerEntries := make([]recorded.Entry, len(answers.Answers))
	for index, answer := range answers.Answers {
		answerEntries[index] = answer.Entry()
	}
	answerIndexes, matchError := recorded.Match(inputEntries, answerEntries)
	if matchError != nil {
		test.Fatalf("%s: %v: record them again with record-doc-utilities.mjs, attached to #bahm7k3%s",
			answersPath, matchError, utilitiesUnanswered(names, specs, specTexts, answers.Answers))
	}

	mismatches, upstreamErrors := 0, 0
	report := func(index int, what string, want string, got string) {
		mismatches++
		if mismatches <= 8 {
			test.Errorf("spec %s %s\nspec %s\nwant %v\ngot  %v", names[index], what, specTexts[index], want, got)
		}
	}
	// compare holds Go's result to upstream's, and says whether they agree; a mismatch shows the two beside
	// each other, the first line where they part and both whole.
	compare := func(index int, what string, want string, got string) bool {
		if got != want {
			mismatches++
			if mismatches <= 8 {
				test.Errorf(
					"spec %s %s\nspec %s\nupstream's (want) and Go's (got) part at %s",
					names[index],
					what,
					specTexts[index],
					differential.Beside("upstream's", want, "Go's", got),
				)
			}
			return false
		}
		return true
	}
	for index, each := range specs {
		want := answers.Answers[answerIndexes[index]]
		if want.Error != "" {
			upstreamErrors++
			continue
		}
		if got := WillBreak(buildSpec(each)); got != want.WillBreak {
			report(index, "willBreak", fmt.Sprint(want.WillBreak), fmt.Sprint(got))
		}
		if got := CanBreak(buildSpec(each)); got != want.CanBreak {
			report(index, "canBreak", fmt.Sprint(want.CanBreak), fmt.Sprint(got))
		}
		if got := IsEmptyDoc(buildSpec(each)); got != want.IsEmpty {
			report(index, "isEmptyDoc", fmt.Sprint(want.IsEmpty), fmt.Sprint(got))
		}
		cleaned := CleanDoc(buildSpec(each))
		if compare(index, "cleanDoc", want.Clean, showDoc(cleaned)) {
			compare(index, "cleanDoc printed", want.CleanPrinted, printSpecDoc(cleaned))
		}
		stripped := StripTrailingHardline(buildSpec(each))
		if compare(index, "stripTrailingHardline", want.strip(), showDoc(stripped)) {
			compare(index, "stripTrailingHardline printed", want.stripPrinted(), printSpecDoc(stripped))
		}
		compare(index, "replaceEndOfLine", want.Replaced, showDoc(ReplaceEndOfLine(buildSpec(each), nil)))
		compare(index, "removeLines", want.Removed, showDoc(RemoveLines(buildSpec(each))))
	}
	test.Logf("%d docs against %s, recorded %s: %d upstream refused, %d mismatches", len(specs), answers.Source,
		answers.Recorded, upstreamErrors, mismatches)
	if upstreamErrors > len(specs)/10 {
		test.Errorf("upstream refused %d of %d docs; the comparison is thinner than it looks", upstreamErrors,
			len(specs))
	}
}

// printSpecDoc is document printed as the answers were, at printWidth 20 and tabWidth 2, or the panic it raised,
// in words.
func printSpecDoc(document Doc) (result string) {
	defer func() {
		if recovered := recover(); recovered != nil {
			result = fmt.Sprint("error: ", recovered)
		}
	}()
	return Print(document, Options{PrintWidth: 20, TabWidth: 2})
}

// utilitiesUnanswered is Go's answer for each spec no answer is recorded under the name of, so the red for an
// answer deleted, or a spec added, shows our side whole beside the answer that is not there.
func utilitiesUnanswered(names []string, specs []*spec, specTexts []string, answers []utilitiesOutcome) string {
	answered := make(map[string]bool, len(answers))
	for _, answer := range answers {
		answered[answer.Name] = true
	}
	var account strings.Builder
	for index, each := range specs {
		if answered[names[index]] {
			continue
		}
		cleaned := CleanDoc(buildSpec(each))
		stripped := StripTrailingHardline(buildSpec(each))
		fmt.Fprintf(
			&account,
			"\nspec %s has no recorded answer: %s\nand Go's is willBreak %v, canBreak %v, isEmptyDoc %v"+
				"\ncleanDoc %s\nprinted %q\nstripTrailingHardline %s\nprinted %q\nreplaceEndOfLine %s\nremoveLines %s",
			names[index],
			specTexts[index],
			WillBreak(buildSpec(each)),
			CanBreak(buildSpec(each)),
			IsEmptyDoc(buildSpec(each)),
			showDoc(cleaned),
			printSpecDoc(cleaned),
			showDoc(stripped),
			printSpecDoc(stripped),
			showDoc(ReplaceEndOfLine(buildSpec(each), nil)),
			showDoc(RemoveLines(buildSpec(each))),
		)
	}
	return account.String()
}
