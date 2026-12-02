package tailwind

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// updateLookupAnswers has the golden test write the answers it computes over the recorded ones, after a change meant
// to move Lookup's answers.
var updateLookupAnswers = flag.Bool("update", false, "write the recorded Lookup answers")

// lookupAnswersGolden is the recorded answers: for every root of the corpus, each answer its candidates give and the
// shapes that give it.
var lookupAnswersGolden = filepath.Join("testdata", "lookup_answers.txt")

// lookupValueShapes are the value shapes each root is probed with (#xdaqqdd): bare, a number, a fraction, `px`,
// `full`, an arbitrary length, a variable, `auto`, a size keyword and a typed arbitrary. Shapes rather than roots,
// so a root the tables gain or lose moves the corpus with it.
var lookupValueShapes = []string{"", "-4", "-1/2", "-px", "-full", "-[3px]", "-(--x)", "-auto", "-sm", "-[color:red]"}

// lookupModifierShapes are the modifiers each shape is probed under: none, a bare number, an arbitrary one, and a
// keyword.
var lookupModifierShapes = []string{"", "/50", "/[2]", "/none"}

// lookupBareShape is how the record writes the shape of the root alone, which has no text of its own.
const lookupBareShape = "(bare)"

// lookupImpliedAnswer is the answer of a candidate the record does not write: one reading, on the root itself, that
// Lookup declines. 6,443 of the corpus's 13,120 answers read so, and leaving them out keeps the record lossless
// because the test holds every unwritten candidate to exactly this answer.
const lookupImpliedAnswer = "declined"

// lookupRecordHeader opens the record, so a reader of the file alone knows how to read it.
const lookupRecordHeader = `// Lookup's answers over the corpus of TestLookupAnswersStayAsRecorded, on the public theme. Written with -update.
// A root, then each answer its candidates give and the shapes that give it, the root's class being the root and the
// shape. A reading on the root itself is written as Lookup's answer alone, any other as its kind, root and answer.
// A candidate not written reads "declined": one reading, on the root itself, which Lookup declines.
`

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

// lookupShapes is every shape of the corpus, each value shape under each modifier, in that order.
func lookupShapes() []string {
	shapes := make([]string, 0, len(lookupValueShapes)*len(lookupModifierShapes))
	for _, valueShape := range lookupValueShapes {
		for _, modifierShape := range lookupModifierShapes {
			shapes = append(shapes, valueShape+modifierShape)
		}
	}
	return shapes
}

// lookupShapeLabel is how the record writes a shape.
func lookupShapeLabel(shape string) string {
	if shape == "" {
		return lookupBareShape
	}
	return shape
}

// lookupAnswer is one candidate's answer: each reading the parser returns in its order with Lookup's answer for it,
// or that the class does not parse. Every reading is answered rather than the first, because which readings the
// parser offers is the routing a deleted registration moves. A functional reading on root itself is Lookup's answer
// alone; any other names its kind and root first.
func lookupAnswer(table *Table, system *LoadedDesignSystem, root string, className string) string {
	parsed := ParseCandidate(className, system)
	if len(parsed) == 0 {
		return "unparsed"
	}
	answers := make([]string, 0, len(parsed))
	for index := range parsed {
		answer := "declined"
		if reading, answered := table.Lookup(&parsed[index]); answered {
			answer = reading.Format()
		}
		if parsed[index].Kind != ParsedCandidateKindFunctional || parsed[index].Root != root {
			answer = string(parsed[index].Kind) + " " + parsed[index].Root + " " + answer
		}
		answers = append(answers, answer)
	}
	return strings.Join(answers, "; ")
}

// lookupRootAnswers is every root's answers, each keyed by shape.
type lookupRootAnswers map[string]map[string]string

// computeLookupAnswers is the answer of every candidate of the corpus today.
func computeLookupAnswers(table *Table, system *LoadedDesignSystem, roots []string) lookupRootAnswers {
	answers := make(lookupRootAnswers, len(roots))
	for _, root := range roots {
		answers[root] = map[string]string{}
		for _, shape := range lookupShapes() {
			answers[root][shape] = lookupAnswer(table, system, root, root+shape)
		}
	}
	return answers
}

// renderLookupAnswers is the record of the answers: the header, then for each root in order its line and, indented,
// each answer other than the implied one with the shapes that give it, the answers in the order their first shape
// comes in the corpus.
func renderLookupAnswers(roots []string, answers lookupRootAnswers) string {
	var record strings.Builder
	record.WriteString(lookupRecordHeader)
	for _, root := range roots {
		record.WriteString(root + "\n")
		var order []string
		shapesByAnswer := map[string][]string{}
		for _, shape := range lookupShapes() {
			answer := answers[root][shape]
			if answer == lookupImpliedAnswer {
				continue
			}
			if _, seen := shapesByAnswer[answer]; !seen {
				order = append(order, answer)
			}
			shapesByAnswer[answer] = append(shapesByAnswer[answer], lookupShapeLabel(shape))
		}
		for _, answer := range order {
			record.WriteString("\t" + answer + "\t" + strings.Join(shapesByAnswer[answer], " ") + "\n")
		}
	}
	return record.String()
}

// parseLookupAnswers reads a record back into its roots, in order, and every root's answers, each candidate it does
// not write given the implied answer. A line it cannot place is an error rather than skipped, so a record edited by
// hand can't read as holding fewer answers than it does.
func parseLookupAnswers(text string) ([]string, lookupRootAnswers, error) {
	labels := map[string]string{}
	for _, shape := range lookupShapes() {
		labels[lookupShapeLabel(shape)] = shape
	}
	var roots []string
	answers := lookupRootAnswers{}
	for number, line := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
		if strings.HasPrefix(line, "//") {
			continue
		}
		if !strings.HasPrefix(line, "\t") {
			if _, seen := answers[line]; seen || line == "" {
				return nil, nil, fmt.Errorf("line %d: %q is not a root the record has yet to name", number+1, line)
			}
			roots = append(roots, line)
			answers[line] = map[string]string{}
			for _, shape := range lookupShapes() {
				answers[line][shape] = lookupImpliedAnswer
			}
			continue
		}
		answer, shapeList, cut := strings.Cut(strings.TrimPrefix(line, "\t"), "\t")
		if !cut || len(roots) == 0 {
			return nil, nil, fmt.Errorf("line %d: %q is not an answer and its shapes under a root", number+1, line)
		}
		root := roots[len(roots)-1]
		for label := range strings.SplitSeq(shapeList, " ") {
			shape, known := labels[label]
			if !known {
				return nil, nil, fmt.Errorf("line %d: %q is not a shape of the corpus", number+1, label)
			}
			answers[root][shape] = answer
		}
	}
	return roots, answers, nil
}

// lookupMovedRootsShown is how many moved roots a red prints every moved candidate of, so a change that moves the
// whole corpus still prints a message a person reads.
const lookupMovedRootsShown = 20

// Lookup's answers over the corpus stay as the record holds them on the public theme (#xdaqqdd). Deleting the
// `block` and `inline` rows from baseDescriptors once moved 60 answers and only a test reading the table directly went
// red, so this holds the answers rather than the rows: a deleted row, a changed routing or a moved reading goes red
// here printing, for each root whose answers moved, every candidate that moved with its recorded answer beside
// today's, and is written again on purpose with -update.
//
// It is a change detector of Go's own answers, not an oracle of Tailwind's: the readings oracle holds Lookup to
// Tailwind. The record holds every one of the 13,120 answers, readably, in 88 KB rather than the 662 KB of a line
// per candidate: a candidate whose answer is the implied one is not written, and the candidates of a root sharing an
// answer are written once under it.
func TestLookupAnswersStayAsRecorded(test *testing.T) {
	test.Parallel()
	system := publicThemeSystem(test)
	table := NewTable(system)

	roots := lookupRoots(table)
	answers := computeLookupAnswers(table, system, roots)
	record := renderLookupAnswers(roots, answers)
	candidates := len(roots) * len(lookupShapes())

	if *updateLookupAnswers {
		if writeError := os.WriteFile(lookupAnswersGolden, []byte(record), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
		test.Logf("wrote %d roots' %d answers to %s", len(roots), candidates, lookupAnswersGolden)
		return
	}

	recordedText, readError := os.ReadFile(lookupAnswersGolden)
	if readError != nil {
		test.Fatalf("reading the recorded answers: %v (write them with -update)", readError)
	}
	if string(recordedText) == record {
		test.Logf("%d roots' %d answers read as recorded", len(roots), candidates)
		return
	}
	recordedRoots, recorded, parseError := parseLookupAnswers(string(recordedText))
	if parseError != nil {
		test.Fatalf("reading %s: %v (write it again with -update)", lookupAnswersGolden, parseError)
	}

	message := []string{}
	movedRoots := 0
	for _, root := range roots {
		recordedAnswers, isRecorded := recorded[root]
		if !isRecorded {
			continue
		}
		moved := []string{}
		for _, shape := range lookupShapes() {
			if recordedAnswers[shape] != answers[root][shape] {
				moved = append(moved, fmt.Sprintf("\t%s\trecorded %s\ttoday %s",
					root+shape, recordedAnswers[shape], answers[root][shape]))
			}
		}
		if len(moved) == 0 {
			continue
		}
		movedRoots++
		if movedRoots <= lookupMovedRootsShown {
			message = append(message, fmt.Sprintf("%s: %d of %d candidates moved", root, len(moved),
				len(lookupShapes())))
			message = append(message, moved...)
		}
	}
	if movedRoots > lookupMovedRootsShown {
		message = append(message, fmt.Sprintf("and %d more roots moved", movedRoots-lookupMovedRootsShown))
	}
	joined := []string{}
	for _, root := range roots {
		if _, isRecorded := recorded[root]; !isRecorded {
			joined = append(joined, root)
		}
	}
	if len(joined) > 0 {
		message = append(message, "roots that joined the corpus: "+strings.Join(joined, ", "))
	}
	left := []string{}
	for _, root := range recordedRoots {
		if _, isComputed := answers[root]; !isComputed {
			left = append(left, root)
		}
	}
	if len(left) > 0 {
		message = append(message, "roots recorded that left the corpus: "+strings.Join(left, ", "))
	}
	if len(message) == 0 {
		test.Fatalf("every candidate reads as recorded but %s differs in its order or spacing; write it again "+
			"with -update", lookupAnswersGolden)
	}
	test.Fatalf("%d of %d roots moved, joined or left; write the record again with -update if the move is meant. "+
		"A reading on the root itself is its answer alone.\n%s", movedRoots+len(joined)+len(left), len(roots),
		strings.Join(message, "\n"))
}
