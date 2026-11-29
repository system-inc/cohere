package tailwind

import (
	"flag"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// updateLookupAnswers has the golden test write the answers it computes over the recorded set, after a change meant
// to move them.
var updateLookupAnswers = flag.Bool("update", false, "write the recorded Lookup answers")

// lookupAnswersGolden is the recorded set: every corpus candidate's answers on the public theme, one line each.
var lookupAnswersGolden = filepath.Join("testdata", "lookup_answers_public.txt")

// lookupValueShapes are the value shapes each root is probed with (#xdaqqdd): bare, a number, a fraction, `px`,
// `full`, an arbitrary length, a variable, `auto`, a size keyword and a typed arbitrary. Shapes rather than roots,
// so a root the tables gain or lose moves the corpus with it.
var lookupValueShapes = []string{"", "-4", "-1/2", "-px", "-full", "-[3px]", "-(--x)", "-auto", "-sm", "-[color:red]"}

// lookupModifierShapes are the modifiers each shape is probed under: none, a bare number, an arbitrary one, and a
// keyword.
var lookupModifierShapes = []string{"", "/50", "/[2]", "/none"}

// lookupCorpus is every root the tables and registrations know crossed with every value and modifier shape, sorted.
//
// The roots are frameworkFunctionalRoots, which is baseDescriptors and both registration tables with their negated
// names, joined with the table's own descriptors, which adds the public theme's functional `@utility` roots. Derived
// from the tables rather than typed here, so a row deleted from one shrinks the corpus and the recorded lines it held
// read as moved.
func lookupCorpus(table *Table) []string {
	roots := map[string]bool{}
	for root := range frameworkFunctionalRoots {
		roots[root] = true
	}
	for root := range table.Descriptors {
		roots[root] = true
	}
	corpus := make([]string, 0, len(roots)*len(lookupValueShapes)*len(lookupModifierShapes))
	for root := range roots {
		for _, valueShape := range lookupValueShapes {
			for _, modifierShape := range lookupModifierShapes {
				corpus = append(corpus, root+valueShape+modifierShape)
			}
		}
	}
	slices.Sort(corpus)
	return corpus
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

// lookupAnswersByClass is a recorded or computed set keyed by its class, the text before each line's tab.
func lookupAnswersByClass(lines []string) map[string]string {
	answers := make(map[string]string, len(lines))
	for _, line := range lines {
		if line == "" {
			continue
		}
		className, answer, _ := strings.Cut(line, "\t")
		answers[className] = answer
	}
	return answers
}

// Lookup's answers over the corpus stay as the recorded set holds them on the public theme (#xdaqqdd). Deleting the
// `block` and `inline` rows from baseDescriptors once moved 60 answers and only a test reading the table directly went
// red, so this holds the answers rather than the rows: a deleted row, a changed routing or a moved reading goes red
// here naming the candidates it moved, and is written again on purpose with -update.
func TestLookupAnswersStayAsRecorded(test *testing.T) {
	test.Parallel()
	system := publicThemeSystem(test)
	table := NewTable(system)

	corpus := lookupCorpus(table)
	lines := make([]string, 0, len(corpus))
	for _, className := range corpus {
		lines = append(lines, lookupAnswerLine(table, system, className))
	}
	computed := strings.Join(lines, "\n") + "\n"

	if *updateLookupAnswers {
		if writeError := os.WriteFile(lookupAnswersGolden, []byte(computed), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
		test.Logf("wrote %d answers to %s", len(lines), lookupAnswersGolden)
		return
	}

	recorded, readError := os.ReadFile(lookupAnswersGolden)
	if readError != nil {
		test.Fatalf("reading the recorded answers: %v (write them with -update)", readError)
	}
	if string(recorded) == computed {
		test.Logf("%d candidates answer as recorded", len(lines))
		return
	}

	recordedAnswers := lookupAnswersByClass(strings.Split(string(recorded), "\n"))
	computedAnswers := lookupAnswersByClass(lines)
	moved := []string{}
	for className := range recordedAnswers {
		if computedAnswers[className] != recordedAnswers[className] {
			moved = append(moved, className)
		}
	}
	for className := range computedAnswers {
		if _, wasRecorded := recordedAnswers[className]; !wasRecorded {
			moved = append(moved, className)
		}
	}
	slices.Sort(moved)
	if len(moved) == 0 {
		test.Fatalf("every candidate answers as recorded and %s differs in its order or spacing; write it again "+
			"with -update", lookupAnswersGolden)
	}

	shown := []string{}
	for _, className := range moved[:min(len(moved), 10)] {
		was, wasRecorded := recordedAnswers[className]
		if !wasRecorded {
			was = "(not in the corpus)"
		}
		now, isComputed := computedAnswers[className]
		if !isComputed {
			now = "(not in the corpus)"
		}
		shown = append(shown, className+"\n\twas "+was+"\n\tnow "+now)
	}
	test.Fatalf("%d of %d candidates moved their answers; write the recorded set again with -update if the move is "+
		"meant. The first %d:\n%s", len(moved), len(recordedAnswers), len(shown), strings.Join(shown, "\n"))
}
