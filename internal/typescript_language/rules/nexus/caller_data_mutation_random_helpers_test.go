package nexus

import (
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// callerDataMutationRandomPrograms is how many random files the rule is held to the plain model on.
const callerDataMutationRandomPrograms = 300

// callerDataMutationRandomFunction is one function of a random file, which takes two lists: whether another file can
// call it, whether it gives something back, its second list among them, or prints, the parameters it changes itself,
// and its calls.
type callerDataMutationRandomFunction struct {
	isExported  bool
	answers     bool
	givesSecond bool
	prints      bool
	changes     [2]bool
	calls       []callerDataMutationRandomCall
}

// callerDataMutationRandomCall is a call of another function, by itself or by a method that runs it, and what it hands
// over: the calling function's own first or second parameter, by its place, or one of callerDataMutationRandomValues.
type callerDataMutationRandomCall struct {
	callee int
	form   int
	handed [2]int
}

const (
	// callerDataMutationRandomForEach runs the function on a list that holds the first alone, which leaves the second
	// a number, and callerDataMutationRandomReduce starts from the first and goes through a list of the second.
	callerDataMutationRandomForEach = 1
	callerDataMutationRandomReduce  = 2
	// callerDataMutationRandomCopy is a copy of the calling function's first parameter, and
	// callerDataMutationRandomHeld a list the module holds.
	callerDataMutationRandomCopy = 2
	callerDataMutationRandomHeld = 3
)

// callerDataMutationRandomValues are what each of those is written as.
var callerDataMutationRandomValues = []string{"first", "second", "[...first]", "held"}

// callerDataMutationRandomFile is a random file's functions, and the text of each finding the line asks for. It answers
// each question from the start and keeps nothing.
type callerDataMutationRandomFile []callerDataMutationRandomFunction

// reaches says whether a function, or one it calls by however many steps, is what is asked for.
func (file callerDataMutationRandomFile) reaches(from int, isAskedFor func(function int) bool) bool {
	seen := map[int]bool{}
	var visit func(function int) bool
	visit = func(function int) bool {
		if seen[function] {
			return false
		}
		seen[function] = true
		return isAskedFor(function) ||
			slices.ContainsFunc(file[function].calls, func(call callerDataMutationRandomCall) bool {
				return visit(call.callee)
			})
	}
	return visit(from)
}

// isLeftToCalls says whether a function's changes are judged at its calls.
func (file callerDataMutationRandomFile) isLeftToCalls(function int) bool {
	changesAnything := func(borrower int) bool {
		return file.reaches(borrower, func(reached int) bool { return file[reached].changes != [2]bool{} })
	}
	return !file[function].isExported || !file[function].answers && !file.reaches(function, func(reached int) bool {
		return file[reached].prints ||
			slices.ContainsFunc(file[reached].calls, func(call callerDataMutationRandomCall) bool {
				return call.form == 0 && slices.Contains(call.handed[:], callerDataMutationRandomHeld) &&
					changesAnything(call.callee)
			})
	})
}

// wanted is every finding the line asks for, by the function it stands in and what it covers. Each parameter has one,
// the first in the function, and a function's own writes stand before its calls.
func (file callerDataMutationRandomFile) wanted() []string {
	// The first call that is to be reported for each parameter, by its function and its place, or ownWrite.
	const ownWrite = -1
	found := map[[2]int]int{}
	seen := map[[2]int]bool{}
	var judgeCalls func(function int, place int)
	judgeCalls = func(function int, place int) {
		if seen[[2]int{function, place}] {
			return
		}
		seen[[2]int{function, place}] = true
		for caller := range file {
			for index, call := range file[caller].calls {
				if call.callee != function {
					continue
				}
				if call.form == callerDataMutationRandomReduce && place == 0 && file[function].givesSecond {
					// What it gave back is the first list of the next turn.
					judgeCalls(function, 1)
				}
				handed := call.handed[place]
				if handed > 1 || call.form == callerDataMutationRandomForEach && place == 1 {
					continue
				}
				if file.isLeftToCalls(caller) {
					judgeCalls(caller, handed)
				} else if first, isFound := found[[2]int{caller, handed}]; !isFound || index < first {
					found[[2]int{caller, handed}] = index
				}
			}
		}
	}
	for function := range file {
		for place, isChanged := range file[function].changes {
			switch {
			case !isChanged:
			case file.isLeftToCalls(function):
				judgeCalls(function, place)
			default:
				found[[2]int{function, place}] = ownWrite
			}
		}
	}
	var wanted []string
	for parameter, index := range found {
		if index == ownWrite {
			wanted = append(wanted, fmt.Sprintf("%d write %d", parameter[0], parameter[1]))
		} else {
			wanted = append(wanted, fmt.Sprintf("%d call %d", parameter[0], index))
		}
	}
	slices.Sort(wanted)
	return wanted
}

// written is the file's text with its functions in an order, each on a line of its own, and the finding that each
// place in it stands for. They're arrows, since a function's own accumulator is quiet for another reason.
func (file callerDataMutationRandomFile) written(order []int) (string, map[int]string) {
	places := map[int]string{}
	var text strings.Builder
	text.WriteString("declare function use(value: unknown): void;\nexport const held: number[] = [];\n")
	for _, function := range order {
		declared := file[function]
		if declared.isExported {
			text.WriteString("export ")
		}
		answer := "void"
		if declared.answers {
			answer = "unknown"
		}
		fmt.Fprintf(&text, "const step%d = (first: number[], second: number[]): %s => { ", function, answer)
		if declared.prints {
			text.WriteString("use(0); ")
		}
		for place, isChanged := range declared.changes {
			if isChanged {
				places[text.Len()] = fmt.Sprintf("%d write %d", function, place)
				text.WriteString(callerDataMutationRandomValues[place] + ".push(1); ")
			}
		}
		for index, call := range declared.calls {
			text.WriteString("if(first.length > 9) ")
			places[text.Len()] = fmt.Sprintf("%d call %d", function, index)
			first := callerDataMutationRandomValues[call.handed[0]]
			second := callerDataMutationRandomValues[call.handed[1]]
			switch call.form {
			case callerDataMutationRandomForEach:
				fmt.Fprintf(&text, "[%s].forEach(step%d); ", first, call.callee)
			case callerDataMutationRandomReduce:
				fmt.Fprintf(&text, "[%s].reduce(step%d, %s); ", second, call.callee, first)
			default:
				fmt.Fprintf(&text, "step%d(%s, %s); ", call.callee, first, second)
			}
		}
		switch {
		case declared.answers && declared.givesSecond:
			text.WriteString("return second; ")
		case declared.answers:
			text.WriteString("return 1; ")
		}
		text.WriteString("};\n")
	}
	return text.String(), places
}

// What the rule keeps of a file between its questions, and the order the functions stand in, may change no finding. So
// it's held to a plain model of the line, over files of functions that call each other at random.
func TestRandomHelpersAreJudgedAsThePlainModelHasThem(test *testing.T) {
	test.Parallel()

	reported, quiet := 0, 0
	for seed := range callerDataMutationRandomPrograms {
		random := rand.New(rand.NewSource(int64(seed)))
		file := make(callerDataMutationRandomFile, 3+random.Intn(5))
		for function := range file {
			made := callerDataMutationRandomFunction{
				isExported: random.Intn(2) == 0, answers: random.Intn(3) == 0, prints: random.Intn(8) == 0,
				changes: [2]bool{random.Intn(4) == 0, random.Intn(5) == 0},
			}
			made.givesSecond = made.answers && random.Intn(2) == 0
			for range random.Intn(4) {
				made.calls = append(made.calls, callerDataMutationRandomCall{
					callee: random.Intn(len(file)), form: random.Intn(3),
					handed: [2]int{
						random.Intn(len(callerDataMutationRandomValues)),
						random.Intn(len(callerDataMutationRandomValues)),
					},
				})
			}
			file[function] = made
		}
		text, places := file.written(random.Perm(len(file)))
		result := rule_testing.RunTyped(
			test, CorrectnessNoCallerDataMutation, correctnessNoCallerDataMutationFile, text)
		var got []string
		for _, diagnostic := range result.Diagnostics {
			got = append(got, places[diagnostic.Range.Pos()])
		}
		slices.Sort(got)
		wanted := file.wanted()
		if !slices.Equal(got, wanted) {
			test.Fatalf("seed %d: want %q, got %q in\n%s", seed, wanted, got, text)
		}
		if len(wanted) == 0 {
			quiet++
		} else {
			reported++
		}
	}
	if min(reported, quiet) < callerDataMutationRandomPrograms/10 {
		test.Errorf("want files of both kinds, got %d reported and %d quiet", reported, quiet)
	}
}
