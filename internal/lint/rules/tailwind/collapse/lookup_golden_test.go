package tailwind

import (
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// updateLookupAnswers has the golden test write the digests it computes over the recorded ones, after a change meant
// to move Lookup's answers.
var updateLookupAnswers = flag.Bool("update", false, "write the recorded Lookup answer digests")

// lookupAnswersGolden is the recorded set: for every root of the corpus, a digest of its candidates' answers on the
// public theme, and a digest of the whole list.
var lookupAnswersGolden = filepath.Join("testdata", "lookup_answer_digests.txt")

// wholeListKey is the recorded line holding the digest of every root's answers together. No root is written with
// parentheses, so it can't be mistaken for one.
const wholeListKey = "(whole list)"

// lookupValueShapes are the value shapes each root is probed with (#xdaqqdd): bare, a number, a fraction, `px`,
// `full`, an arbitrary length, a variable, `auto`, a size keyword and a typed arbitrary. Shapes rather than roots,
// so a root the tables gain or lose moves the corpus with it.
var lookupValueShapes = []string{"", "-4", "-1/2", "-px", "-full", "-[3px]", "-(--x)", "-auto", "-sm", "-[color:red]"}

// lookupModifierShapes are the modifiers each shape is probed under: none, a bare number, an arbitrary one, and a
// keyword.
var lookupModifierShapes = []string{"", "/50", "/[2]", "/none"}

// lookupRoots is every root the tables and registrations know, sorted: frameworkFunctionalRoots, which is
// baseDescriptors and both registration tables with their negated names, joined with the table's own descriptors,
// which adds the public theme's functional `@utility` roots. Derived from the tables rather than typed here, so a row
// deleted from one moves the corpus with it.
func lookupRoots(table *Table) []string {
	roots := map[string]bool{}
	for root := range frameworkFunctionalRoots {
		roots[root] = true
	}
	for root := range table.Descriptors {
		roots[root] = true
	}
	sorted := make([]string, 0, len(roots))
	for root := range roots {
		sorted = append(sorted, root)
	}
	slices.Sort(sorted)
	return sorted
}

// lookupAnswerLine is one candidate's line: the class, a tab, then each reading the parser returns in its order with
// Lookup's answer for it, or that the class does not parse. Every reading is answered rather than the first, because
// which readings the parser offers is the routing a deleted registration moves.
func lookupAnswerLine(table *Table, system *LoadedDesignSystem, className string) string {
	parsed := ParseCandidate(className, system)
	if len(parsed) == 0 {
		return className + "\tunparsed"
	}
	answers := make([]string, 0, len(parsed))
	for index := range parsed {
		answer := string(parsed[index].Kind) + " " + parsed[index].Root + " "
		if reading, answered := table.Lookup(&parsed[index]); answered {
			answer += reading.Format()
		} else {
			answer += "declined"
		}
		answers = append(answers, answer)
	}
	return className + "\t" + strings.Join(answers, "; ")
}

// rootAnswerLines is the answer line of every candidate of root, each value shape under each modifier, in that order.
func rootAnswerLines(table *Table, system *LoadedDesignSystem, root string) []string {
	lines := make([]string, 0, len(lookupValueShapes)*len(lookupModifierShapes))
	for _, valueShape := range lookupValueShapes {
		for _, modifierShape := range lookupModifierShapes {
			lines = append(lines, lookupAnswerLine(table, system, root+valueShape+modifierShape))
		}
	}
	return lines
}

// answerDigest is the first 16 hex digits of the SHA-256 of lines, one to a line. 64 bits keeps the recorded set
// small while leaving a chance collision out of reach for a few hundred roots.
func answerDigest(lines []string) string {
	sum := sha256.Sum256([]byte(strings.Join(lines, "\n") + "\n"))
	return hex.EncodeToString(sum[:8])
}

// recordedDigests reads the recorded set, a root or wholeListKey, a tab and its digest on each line.
func recordedDigests(text string) map[string]string {
	digests := map[string]string{}
	for line := range strings.SplitSeq(text, "\n") {
		if key, digest, found := strings.Cut(line, "\t"); found {
			digests[key] = digest
		}
	}
	return digests
}

// Lookup's answers over the corpus stay as the recorded set holds them on the public theme (#xdaqqdd). Deleting the
// `block` and `inline` rows from baseDescriptors once moved 60 answers and only a test reading the table directly went
// red, so this holds the answers rather than the rows: a deleted row, a changed routing or a moved reading goes red
// here naming the roots whose answers moved and showing the first one's answers now, and is written again on purpose
// with -update.
//
// The record holds a digest per root rather than the answers themselves, because the 13,120 answer lines are 662 KB
// and the house holds a fixture to 50 KB (#z9bah8g). A digest per root still names where an answer moved, and the
// whole list's digest catches anything the per-root digests would share.
func TestLookupAnswersStayAsRecorded(test *testing.T) {
	test.Parallel()
	system := publicThemeSystem(test)
	table := NewTable(system)

	roots := lookupRoots(table)
	linesByRoot := make(map[string][]string, len(roots))
	computed := make(map[string]string, len(roots)+1)
	var everyLine []string
	var record strings.Builder
	for _, root := range roots {
		lines := rootAnswerLines(table, system, root)
		linesByRoot[root] = lines
		everyLine = append(everyLine, lines...)
		computed[root] = answerDigest(lines)
		record.WriteString(root + "\t" + computed[root] + "\n")
	}
	computed[wholeListKey] = answerDigest(everyLine)
	record.WriteString(wholeListKey + "\t" + computed[wholeListKey] + "\n")

	if *updateLookupAnswers {
		if writeError := os.WriteFile(lookupAnswersGolden, []byte(record.String()), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
		test.Logf("wrote the digests of %d roots' %d answers to %s", len(roots), len(everyLine), lookupAnswersGolden)
		return
	}

	recordedText, readError := os.ReadFile(lookupAnswersGolden)
	if readError != nil {
		test.Fatalf("reading the recorded answers: %v (write them with -update)", readError)
	}
	if string(recordedText) == record.String() {
		test.Logf("%d roots' %d answers read as recorded", len(roots), len(everyLine))
		return
	}

	recorded := recordedDigests(string(recordedText))
	moved := []string{}
	for _, root := range roots {
		if recorded[root] != computed[root] {
			moved = append(moved, root)
		}
	}
	gone := []string{}
	for key := range recorded {
		if _, isComputed := computed[key]; !isComputed {
			gone = append(gone, key)
		}
	}
	slices.Sort(gone)
	if len(moved) == 0 && len(gone) == 0 {
		test.Fatalf("every root's answers read as recorded but %s differs, in its whole-list digest or its order or "+
			"spacing; write it again with -update", lookupAnswersGolden)
	}

	message := []string{}
	if len(moved) > 0 {
		message = append(message, "roots whose answers moved or joined the corpus: "+
			strings.Join(moved[:min(len(moved), 10)], ", "))
		message = append(message, "the answers of "+moved[0]+" now:\n\t"+strings.Join(linesByRoot[moved[0]], "\n\t"))
	}
	if len(gone) > 0 {
		message = append(message, "roots recorded that left the corpus: "+strings.Join(gone[:min(len(gone), 10)], ", "))
	}
	test.Fatalf("%d of %d roots moved their answers; write the recorded set again with -update if the move is "+
		"meant.\n%s", len(moved)+len(gone), len(roots), strings.Join(message, "\n"))
}
