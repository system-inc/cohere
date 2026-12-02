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

// lookupAnswersGolden is the recorded answers: every root of the corpus and, under each probed one, each answer its
// probes give and the shapes that give it.
var lookupAnswersGolden = filepath.Join("testdata", "lookup_answers.txt")

// lookupProbes are the candidates the record answers, each root's shapes, the class being the root and the shape
// (#fje72wc). Every root of the corpus is held by name besides, so a deleted row that takes its root out of the tables
// goes red as a root that left, which is 240 of the 258 single-row deletions of baseDescriptors and both registration
// tables. These hold the rest: each is a candidate whose answer moves under the change named beside it.
//
// Cut from the whole corpus, 40 shapes on each of 328 roots, 13,120 candidates in an 88 KB record, by planting the
// same 27 mutants against both: each killed 26, the same 26, and this record is 4 KB. The rest of the package killed 26
// as well but not the deletion of max-w-screen's descriptor row, which only this test catches (J-3bxg93t, J-f3h3qpq).
var lookupProbes = map[string][]string{
	// A negative registration reads as its root's with the sign stripped before the table is asked.
	"-col": {"-4"},
	// A bare value matching no key and inferring nothing reads the root's `@none` reading, not its axis fallback.
	"-scale": {"-4"},
	// accent's descriptor row, which its registration leaves this candidate to.
	"accent": {"-4"},
	// A root written alone whose axis has no empty reading declines rather than reading its fallback.
	"bg": {""},
	// block's descriptor row; and the parser yields the static reading first and offers the exact root.
	"block": {""},
	// caret's descriptor row.
	"caret": {"-4"},
	// divide's descriptor row.
	"divide": {"-4"},
	// Inference against the type list, after the theme; the variable shorthand rewritten as `var()`, which infers as
	// nothing; and a type hint trusted over inference, which reads `red` as a family name.
	"font": {"-4", "-sm", "-(--x)", "-[color:red]"},
	// inline's descriptor row.
	"inline": {""},
	// max-w-screen's descriptor row, which no other test holds, and its registration's.
	"max-w-screen": {"", "-sm"},
	// A per-declaration `@utility` root declines, leaving it to the evaluator.
	"pane": {"-4"},
	// placeholder's descriptor row.
	"placeholder": {"-4"},
	// scrollbar-thumb's descriptor row.
	"scrollbar-thumb": {"-4"},
	// scrollbar-track's descriptor row.
	"scrollbar-track": {"-4"},
	// A theme key before inference; and `/none`, the themed modifier axis rather than an alpha.
	"text": {"-sm", "-4/none"},
	// A second modifier refuses the class.
	"w": {"-1/2/50"},
}

// lookupBareShape is how the record writes the shape of the root alone, which has no text of its own.
const lookupBareShape = "(bare)"

// lookupRecordHeader opens the record, so a reader of the file alone knows how to read it.
const lookupRecordHeader = `// Lookup's answers to the probes of TestLookupAnswersStayAsRecorded, on the public theme. Written with -update.
// Every root the tables and registrations know, and under a probed root each answer its probes give and the shapes
// that give it, the class being the root and the shape. A reading on the root itself is written as Lookup's answer
// alone, any other as its kind, root and answer. An answer is the properties the class sorts on, in Tailwind's
// property order, and after the # how many declarations it emits.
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

// lookupShapeLabel is how the record writes a shape.
func lookupShapeLabel(shape string) string {
	if shape == "" {
		return lookupBareShape
	}
	return shape
}

// lookupPropertyNames is each position of the property order the table's readings index, named: the inverse of
// table.PropertyOrder, so a reading is written with the names the class order sorts on rather than their positions.
// It fails unless every position has exactly one name, which keeps a reading's written form one to one with its
// positions, so the record compares exactly as the positions would.
func lookupPropertyNames(test *testing.T, table *Table) []string {
	test.Helper()
	names := make([]string, len(table.PropertyOrder))
	for property, position := range table.PropertyOrder {
		if position < 0 || position >= len(names) || names[position] != "" {
			test.Fatalf("the property order is not one name per position: %s at %d", property, position)
		}
		names[position] = property
	}
	return names
}

// formatLookupReading writes a reading as its property names in order and its declaration count, `[a,b]#2`. A
// position outside the order is written as its number, which no property name is, so the form stays one to one.
func formatLookupReading(reading Reading, propertyNames []string) string {
	properties := make([]string, len(reading.Order))
	for index, position := range reading.Order {
		if position >= 0 && position < len(propertyNames) {
			properties[index] = propertyNames[position]
		} else {
			properties[index] = fmt.Sprint(position)
		}
	}
	return "[" + strings.Join(properties, ",") + "]#" + fmt.Sprint(reading.Count)
}

// lookupAnswer is one candidate's answer: each reading the parser returns in its order with Lookup's answer for it,
// or that the class does not parse. Every reading is answered rather than the first, because which readings the
// parser offers is the routing a deleted registration moves. A functional reading on root itself is Lookup's answer
// alone; any other names its kind and root first. A reading is written with its property names.
func lookupAnswer(
	table *Table,
	system *LoadedDesignSystem,
	propertyNames []string,
	root string,
	className string,
) string {
	parsed := ParseCandidate(className, system)
	if len(parsed) == 0 {
		return "unparsed"
	}
	answers := make([]string, 0, len(parsed))
	for index := range parsed {
		answer := "declined"
		if reading, answered := table.Lookup(&parsed[index]); answered {
			answer = formatLookupReading(reading, propertyNames)
		}
		if parsed[index].Kind != ParsedCandidateKindFunctional || parsed[index].Root != root {
			answer = string(parsed[index].Kind) + " " + parsed[index].Root + " " + answer
		}
		answers = append(answers, answer)
	}
	return strings.Join(answers, "; ")
}

// lookupRootAnswers is every root's answers, each keyed by shape. A root with no probe has an empty map.
type lookupRootAnswers map[string]map[string]string

// computeLookupAnswers is the answer of every probe of the corpus's roots today.
func computeLookupAnswers(
	table *Table,
	system *LoadedDesignSystem,
	propertyNames []string,
	roots []string,
) lookupRootAnswers {
	answers := make(lookupRootAnswers, len(roots))
	for _, root := range roots {
		answers[root] = map[string]string{}
		for _, shape := range lookupProbes[root] {
			answers[root][shape] = lookupAnswer(table, system, propertyNames, root, root+shape)
		}
	}
	return answers
}

// renderLookupAnswers is the record of the answers: the header, then for each root in order its line and, indented,
// each answer of its probes with the shapes that give it, the answers in the order their first shape is probed.
func renderLookupAnswers(roots []string, answers lookupRootAnswers) string {
	var record strings.Builder
	record.WriteString(lookupRecordHeader)
	for _, root := range roots {
		record.WriteString(root + "\n")
		var order []string
		shapesByAnswer := map[string][]string{}
		for _, shape := range lookupProbes[root] {
			answer := answers[root][shape]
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

// parseLookupAnswers reads a record back into its roots, in order, and every root's answers. A line it cannot place
// is an error rather than skipped, so a record edited by hand can't read as holding fewer answers than it does.
func parseLookupAnswers(text string) ([]string, lookupRootAnswers, error) {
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
			continue
		}
		answer, shapeList, cut := strings.Cut(strings.TrimPrefix(line, "\t"), "\t")
		if !cut || len(roots) == 0 {
			return nil, nil, fmt.Errorf("line %d: %q is not an answer and its shapes under a root", number+1, line)
		}
		root := roots[len(roots)-1]
		for label := range strings.SplitSeq(shapeList, " ") {
			shape := label
			if label == lookupBareShape {
				shape = ""
			}
			if _, seen := answers[root][shape]; seen {
				return nil, nil, fmt.Errorf("line %d: %s%s is answered twice", number+1, root, shape)
			}
			answers[root][shape] = answer
		}
	}
	return roots, answers, nil
}

// lookupMovedRootsShown is how many moved roots a red prints every moved candidate of, so a change that moves every
// probe still prints a message a person reads.
const lookupMovedRootsShown = 20

// lookupMovedCandidates is each candidate of root whose recorded answer is not today's, recorded beside today, in
// the order the probes list them and then the recorded shapes no longer probed.
func lookupMovedCandidates(root string, recorded map[string]string, today map[string]string) []string {
	shapes := slices.Clone(lookupProbes[root])
	var dropped []string
	for shape := range recorded {
		if !slices.Contains(shapes, shape) {
			dropped = append(dropped, shape)
		}
	}
	slices.Sort(dropped)
	shapes = append(shapes, dropped...)
	moved := []string{}
	for _, shape := range shapes {
		recordedAnswer, isRecorded := recorded[shape]
		if !isRecorded {
			recordedAnswer = "(not recorded)"
		}
		todayAnswer, isProbed := today[shape]
		if !isProbed {
			todayAnswer = "(not probed)"
		}
		if recordedAnswer != todayAnswer {
			moved = append(moved, fmt.Sprintf("\t%s\trecorded %s\ttoday %s", root+shape, recordedAnswer, todayAnswer))
		}
	}
	return moved
}

// Lookup's answers to its probes stay as the record holds them on the public theme (#xdaqqdd). Deleting the `block`
// and `inline` rows from baseDescriptors once moved 60 answers and only a test reading the table directly went red,
// so this holds the answers rather than the rows: a deleted row, a changed routing or a moved reading goes red here
// printing, for each root whose answers moved, every candidate that moved with its recorded answer beside today's,
// and naming the roots that joined or left the tables. It is written again on purpose with -update.
//
// It is a change detector of Go's own answers, not an oracle of Tailwind's: the readings oracle holds Lookup to
// Tailwind. What it holds that the oracle cannot is every root the tables know, and answers Tailwind gives none for.
func TestLookupAnswersStayAsRecorded(test *testing.T) {
	test.Parallel()
	system := publicThemeSystem(test)
	table := NewTable(system)

	roots := lookupRoots(table)
	answers := computeLookupAnswers(table, system, lookupPropertyNames(test, table), roots)
	record := renderLookupAnswers(roots, answers)
	probes := 0
	for _, root := range roots {
		probes += len(answers[root])
	}

	if *updateLookupAnswers {
		if writeError := os.WriteFile(lookupAnswersGolden, []byte(record), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
		test.Logf("wrote %d roots and %d probes' answers to %s", len(roots), probes, lookupAnswersGolden)
		return
	}

	unknown := []string{}
	for root := range lookupProbes {
		if _, isRoot := answers[root]; !isRoot {
			unknown = append(unknown, root)
		}
	}
	slices.Sort(unknown)

	recordedText, readError := os.ReadFile(lookupAnswersGolden)
	if readError != nil {
		test.Fatalf("reading the recorded answers: %v (write them with -update)", readError)
	}
	if string(recordedText) == record && len(unknown) == 0 {
		test.Logf("%d roots and %d probes' answers read as recorded", len(roots), probes)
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
		moved := lookupMovedCandidates(root, recordedAnswers, answers[root])
		if len(moved) == 0 {
			continue
		}
		movedRoots++
		if movedRoots <= lookupMovedRootsShown {
			message = append(message, fmt.Sprintf("%s: %d candidates moved", root, len(moved)))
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
	if len(unknown) > 0 {
		message = append(message, "probed roots the corpus does not hold: "+strings.Join(unknown, ", "))
	}
	if len(message) == 0 {
		test.Fatalf("every candidate reads as recorded but %s differs in its order or spacing; write it again "+
			"with -update", lookupAnswersGolden)
	}
	test.Fatalf("%d of %d roots moved, joined or left; write the record again with -update if the move is meant. "+
		"A reading on the root itself is its answer alone.\n%s", movedRoots+len(joined)+len(left), len(roots),
		strings.Join(message, "\n"))
}
