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

// callerDataMutationRandomChanges are the changes a function makes itself: by the parameter's place, and then to the
// list and to an element of it.
type callerDataMutationRandomChanges [2][2]bool

// callerDataMutationRandomFunction is one function of a random file, which takes two lists: whether another file can
// call it, whether it gives something back, its second list among them, or prints, which of its parameters are marked
// MutatedType, what it changes itself, and its calls.
type callerDataMutationRandomFunction struct {
	isExported  bool
	answers     bool
	givesSecond bool
	prints      bool
	marked      [2]bool
	changes     callerDataMutationRandomChanges
	calls       []callerDataMutationRandomCall
}

// callerDataMutationRandomCall is a call of another function, by itself or by a method that runs it, and what it hands
// over, each by its place in callerDataMutationRandomValues.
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
)

// callerDataMutationRandomNames are a function's parameters, by their places.
var callerDataMutationRandomNames = [2]string{"first", "second"}

// callerDataMutationRandomValue is what a function hands over: how it's written, the function's own parameters that
// the list may be, and those whose elements it may hold, each by its place, and whether it may be or hold what the
// module's list does.
type callerDataMutationRandomValue struct {
	written string
	shares  [2][]int
	isHelds bool
}

// callerDataMutationRandomValues come from one place, from two and from three.
var callerDataMutationRandomValues = []callerDataMutationRandomValue{
	{"first", [2][]int{{0}, {0}}, false},
	{"second", [2][]int{{1}, {1}}, false},
	{"held", [2][]int{}, true},
	{"[...first]", [2][]int{{}, {0}}, false},
	{"[...first, ...second]", [2][]int{{}, {0, 1}}, false},
	{"[...held, ...second]", [2][]int{{}, {1}}, true},
	{"[...second, ...held, ...first]", [2][]int{{}, {0, 1}}, true},
	{"first ?? second", [2][]int{{0, 1}, {0, 1}}, false},
	{"first ?? held ?? second", [2][]int{{0, 1}, {0, 1}}, true},
	{"(first.length > 5 ? held : first)", [2][]int{{0}, {0}}, true},
	{"(first.length > 5 ? second : first)", [2][]int{{0, 1}, {0, 1}}, false},
	{"(first.length > 5 ? [...first] : second)", [2][]int{{1}, {0, 1}}, false},
}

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
		return file.reaches(borrower, func(reached int) bool {
			return file[reached].changes != callerDataMutationRandomChanges{}
		})
	}
	return !file[function].isExported || !file[function].answers && !file.reaches(function, func(reached int) bool {
		return file[reached].prints ||
			slices.ContainsFunc(file[reached].calls, func(call callerDataMutationRandomCall) bool {
				return call.form == 0 && slices.ContainsFunc(call.handed[:], func(handed int) bool {
					return callerDataMutationRandomValues[handed].isHelds
				}) && changesAnything(call.callee)
			})
	})
}

// wanted is every finding the line asks for, by the function it stands in, what it covers and whose data it names.
// Each parameter has one, the first in the function, and a function's own writes stand before its calls. A parameter
// that is marked has none, and answers for no other.
func (file callerDataMutationRandomFile) wanted() []string {
	// The first call that is to be reported for each parameter, by its function and its place, or ownWrite.
	const ownWrite = -1
	found := map[[2]int]int{}
	seen := map[[3]int]bool{}
	// judge judges a change a function makes to a parameter, at one of its calls or where it writes: depth is 0 for
	// the list and 1 for an element of it.
	var judge func(function int, place int, depth int, index int)
	judgeCalls := func(function int, place int, depth int) {
		if seen[[3]int{function, place, depth}] {
			return
		}
		seen[[3]int{function, place, depth}] = true
		for caller := range file {
			for index, call := range file[caller].calls {
				if call.callee != function || call.form == callerDataMutationRandomForEach && place == 1 {
					continue
				}
				if call.form == callerDataMutationRandomReduce && place == 0 && file[function].givesSecond {
					// What it gave back is the first list of the next turn.
					judge(function, 1, depth, index)
				}
				for _, shared := range callerDataMutationRandomValues[call.handed[place]].shares[depth] {
					judge(caller, shared, depth, index)
				}
			}
		}
	}
	judge = func(function int, place int, depth int, index int) {
		if file[function].marked[place] {
			return
		}
		if file.isLeftToCalls(function) {
			judgeCalls(function, place, depth)
		} else if first, isFound := found[[2]int{function, place}]; !isFound || index < first {
			found[[2]int{function, place}] = index
		}
	}
	for function := range file {
		for place, depths := range file[function].changes {
			for depth, isChanged := range depths {
				if isChanged {
					judge(function, place, depth, ownWrite)
				}
			}
		}
	}
	var wanted []string
	for parameter, index := range found {
		at := fmt.Sprintf("%d call %d", parameter[0], index)
		if index == ownWrite {
			at = fmt.Sprintf("%d write", parameter[0])
		}
		wanted = append(wanted, at+" of "+callerDataMutationRandomNames[parameter[1]])
	}
	slices.Sort(wanted)
	return wanted
}

// written is the file's text with its functions in an order, each on a line of its own, and the finding that each
// place in it stands for. They're arrows, since a function's own accumulator is quiet for another reason.
func (file callerDataMutationRandomFile) written(order []int) (string, map[int]string) {
	places := map[int]string{}
	var text strings.Builder
	text.WriteString("type MutatedType<Value> = Value;\ninterface RowInterface { count: number }\n" +
		"declare function use(value: unknown): void;\nexport const held: RowInterface[] = [];\n")
	for _, function := range order {
		declared := file[function]
		if declared.isExported {
			text.WriteString("export ")
		}
		answer := "void"
		if declared.answers {
			answer = "unknown"
		}
		var types [2]string
		for place, isMarked := range declared.marked {
			types[place] = "RowInterface[]"
			if isMarked {
				types[place] = "MutatedType<RowInterface[]>"
			}
		}
		fmt.Fprintf(&text, "const step%d = (first: %s, second: %s): %s => { ", function, types[0], types[1], answer)
		if declared.prints {
			text.WriteString("use(0); ")
		}
		for place, depths := range declared.changes {
			for depth, change := range []string{".push({ count: 1 }); ", "[0]!.count = 1; "} {
				if depths[depth] {
					places[text.Len()] = fmt.Sprintf("%d write", function)
					text.WriteString(callerDataMutationRandomNames[place] + change)
				}
			}
		}
		for index, call := range declared.calls {
			text.WriteString("if(first.length > 9) ")
			places[text.Len()] = fmt.Sprintf("%d call %d", function, index)
			first := callerDataMutationRandomValues[call.handed[0]].written
			second := callerDataMutationRandomValues[call.handed[1]].written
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

	reported, quiet, atOneCall := 0, 0, 0
	for seed := range callerDataMutationRandomPrograms {
		random := rand.New(rand.NewSource(int64(seed)))
		file := make(callerDataMutationRandomFile, 3+random.Intn(5))
		for function := range file {
			made := callerDataMutationRandomFunction{
				isExported: random.Intn(2) == 0, answers: random.Intn(3) == 0, prints: random.Intn(8) == 0,
				marked: [2]bool{random.Intn(6) == 0, random.Intn(6) == 0},
				changes: callerDataMutationRandomChanges{
					{random.Intn(8) == 0, random.Intn(8) == 0}, {random.Intn(9) == 0, random.Intn(9) == 0},
				},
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
		findingsAt := map[int]int{}
		for _, diagnostic := range result.Diagnostics {
			for _, name := range callerDataMutationRandomNames {
				if strings.Contains(diagnostic.Message.Description, "`"+name+"`, which") {
					got = append(got, places[diagnostic.Range.Pos()]+" of "+name)
				}
			}
			findingsAt[diagnostic.Range.Pos()]++
			if findingsAt[diagnostic.Range.Pos()] == 2 {
				atOneCall++
			}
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
	test.Logf("%d reported, %d quiet, %d calls with two findings", reported, quiet, atOneCall)
	if min(reported, quiet, 3*atOneCall) < callerDataMutationRandomPrograms/10 {
		test.Errorf("want files of both kinds and calls with two findings, got %d reported, %d quiet and %d such calls",
			reported, quiet, atOneCall)
	}
}
