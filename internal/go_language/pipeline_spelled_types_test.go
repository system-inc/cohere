package go_language

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/contract"
)

// spelledFunction is a declared function of a test's package: its text, and what a run finds in it, each rule with
// the first line of its words.
type spelledFunction struct {
	name  string
	text  string
	found []string
}

// spelledPackage is a package whose two functions spell one type two ways, under the rule that reads the spelling, in
// either order.
type spelledPackage struct {
	name     string
	declared string
	first    spelledFunction
	second   spelledFunction
}

// spelledEach is the generic function whose instance's signature types a loop's variable, so the variable is spelled as
// the instance is.
const spelledEach = "// Each ranges.\nfunc Each[T any](yield func(T) bool) {}\n\n"

// spelledPackages are the four rules known to answer by a type's spelling: SA6001 and SA1025 find one spelling and not
// the other, and SA5010 and SA1028 print it.
var spelledPackages = []spelledPackage{
	{name: "lookup", declared: spelledEach,
		first: spelledFunction{name: "Bytes", text: "(m map[string]int) int {\n\tfor b := range Each[[]byte] {\n" +
			"\t\tk := string(b)\n\t\treturn m[k]\n\t}\n\treturn 0\n}\n",
			found: []string{"SA6001: m[string(key)] would be more efficient than k := string(key); m[k]"}},
		second: spelledFunction{name: "Integers", text: "(m map[string]int) int {\n" +
			"\tfor b := range Each[[]uint8] {\n\t\tk := string(b)\n\t\treturn m[k]\n\t}\n\treturn 0\n}\n"}},
	{name: "method", declared: "// List ranges.\ntype List[T any] struct{}\n\n// All ranges.\n" +
		"func (List[T]) All(yield func(T) bool) {}\n\n",
		first: spelledFunction{name: "Bytes", text: "(m map[string]int, list List[[]byte]) int {\n" +
			"\tfor b := range list.All {\n\t\tk := string(b)\n\t\treturn m[k]\n\t}\n\treturn 0\n}\n",
			found: []string{"SA6001: m[string(key)] would be more efficient than k := string(key); m[k]"}},
		second: spelledFunction{name: "Integers", text: "(m map[string]int, list List[[]uint8]) int {\n" +
			"\tfor b := range list.All {\n\t\tk := string(b)\n\t\treturn m[k]\n\t}\n\treturn 0\n}\n"}},
	{name: "drain", declared: "import \"time\"\n\n// Moment is time.Time.\ntype Moment = time.Time\n\n" + spelledEach,
		first: spelledFunction{name: "Plain", text: "(t *time.Timer) {\n\tfor c := range Each[<-chan time.Time] {\n" +
			"\t\tif t.Reset(0) {\n\t\t\t<-c\n\t\t}\n\t}\n}\n",
			found: []string{"SA1025: it is not possible to use Reset's return value correctly, as there is a race " +
				"condition between draining the channel and the new timer expiring"}},
		second: spelledFunction{name: "Named", text: "(t *time.Timer) {\n\tfor c := range Each[<-chan Moment] {\n" +
			"\t\tif t.Reset(0) {\n\t\t\t<-c\n\t\t}\n\t}\n}\n"}},
	{name: "assertion", declared: "// Source reads.\ntype Source interface{ Read() int }\n\n// Feed is Source.\n" +
		"type Feed = Source\n\n// Other reads too.\ntype Other interface{ Read() string }\n\n" + spelledEach,
		first: spelledFunction{name: "Plain",
			text:  "() {\n\tfor v := range Each[Source] {\n\t\t_ = v.(Other)\n\t}\n}\n",
			found: []string{"SA5010: impossible type assertion; Source and Other contradict each other:"}},
		second: spelledFunction{name: "Named",
			text:  "() {\n\tfor v := range Each[Feed] {\n\t\t_ = v.(Other)\n\t}\n}\n",
			found: []string{"SA5010: impossible type assertion; Feed and Other contradict each other:"}}},
	{name: "sorted", declared: "import \"sort\"\n\n// Left takes one.\nfunc Left[T any](left T) {}\n\n" +
		"// Right takes one.\nfunc Right[T any](right T) {}\n\n",
		first: spelledFunction{name: "SortLeft",
			text:  "() {\n\tsort.Slice(Left[int], func(i, j int) bool { return i < j })\n}\n",
			found: []string{"SA1028: sort.Slice must only be called on slices, was called on func(left int)"}},
		second: spelledFunction{name: "SortRight",
			text:  "() {\n\tsort.Slice(Right[int], func(i, j int) bool { return i < j })\n}\n",
			found: []string{"SA1028: sort.Slice must only be called on slices, was called on func(right int)"}}},
}

// source is the package's one file, its functions as ordered.
func (spelled spelledPackage) source(ordered ...spelledFunction) string {
	text := "// Package " + spelled.name + " spells one type two ways.\npackage " + spelled.name + "\n\n" +
		spelled.declared
	for _, function := range ordered {
		text += "// " + function.name + " is asked.\nfunc " + function.name + function.text + "\n"
	}
	return strings.TrimSuffix(text, "\n")
}

// spelledFindings is what stream's findings of the rules named found in files, by path, each under the package and the
// function whose line is the last to declare one above it.
func spelledFindings(test *testing.T, stream string, root string, files map[string]string,
	names ...string) map[string][]string {
	test.Helper()
	found := map[string][]string{}
	for line := range strings.Lines(stream) {
		if !strings.HasPrefix(line, `{"kind":"finding"`) {
			continue
		}
		var record contract.FindingRecord
		if decodeError := json.Unmarshal([]byte(line), &record); decodeError != nil {
			test.Fatal(decodeError)
		}
		name := strings.TrimPrefix(record.Rule, "cohere-go/")
		if !slices.Contains(names, name) {
			continue
		}
		path := strings.TrimPrefix(strings.TrimPrefix(record.File, root), "/")
		declaring := ""
		for number, text := range strings.Split(files[path], "\n") {
			if rest, declares := strings.CutPrefix(text, "func "); declares && number < record.Line {
				declaring = rest[:strings.IndexAny(rest, "([")]
			}
		}
		words, _, _ := strings.Cut(record.Message, "\n")
		key := strings.TrimSuffix(path, ".go") + "." + declaring
		found[key] = append(found[key], name+": "+words)
	}
	return found
}

// requireSpelled fails unless a run over files finds in each function what it is to find, and nothing more.
func requireSpelled(test *testing.T, files map[string]string, want map[string][]string, names ...string) {
	test.Helper()
	root := test.TempDir()
	writeFixtureFiles(test, root, files)
	_, stream := runOverRaw(test, root, exitFindings)
	found := spelledFindings(test, stream, root, files, names...)
	for name, wanted := range want {
		if !slices.Equal(found[name], wanted) {
			test.Errorf("%s has %q, want %q", name, found[name], wanted)
		}
		delete(found, name)
	}
	for name, extra := range found {
		test.Errorf("%s has %q, want nothing", name, extra)
	}
}

// What a run finds in a function is read from the types as that function spells them, whichever of two functions that
// spell one type apart is declared first. An instance spelled as the first of them built spells it would answer for
// both.
func TestAFindingKeepsToTheSpellingItsFunctionWrote(test *testing.T) {
	test.Parallel()
	for name, order := range map[string]func(spelled spelledPackage) string{
		"first declared first": func(spelled spelledPackage) string {
			return spelled.source(spelled.first, spelled.second)
		},
		"second declared first": func(spelled spelledPackage) string {
			return spelled.source(spelled.second, spelled.first)
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := map[string]string{"go.mod": "module example.com/spelled\n\ngo 1.24\n"}
			want := map[string][]string{}
			for _, spelled := range spelledPackages {
				path := spelled.name + "/" + spelled.name
				files[path+".go"] = order(spelled)
				want[path+"."+spelled.first.name] = spelled.first.found
				want[path+"."+spelled.second.name] = spelled.second.found
			}
			requireSpelled(test, files, want, "SA6001", "SA1025", "SA5010", "SA1028")
		})
	}
}

// A package of more functions than one goroutine builds is found the same in every run: each pair of functions here
// spells a type apart over a generic function of its own, so each is a race of its own, and every second pair declares
// the spelling with nothing to find first, so handing both the first one built is wrong in every order of building.
func TestAPackageBuiltSideBySideKeepsEachFunctionsSpelling(test *testing.T) {
	test.Parallel()
	lookup := spelledPackages[0]
	source := "// Package pairs holds more functions than one goroutine builds.\npackage pairs\n\n"
	want := map[string][]string{}
	for index := range 120 {
		each := fmt.Sprintf("Each%d", index)
		source += "// " + each + " ranges.\nfunc " + each + "[T any](yield func(T) bool) {}\n\n"
		pair := []spelledFunction{lookup.first, lookup.second}
		if index%2 == 1 {
			slices.Reverse(pair)
		}
		for _, function := range pair {
			name := fmt.Sprintf("%s%d", function.name, index)
			source += "// " + name + " looks one up.\nfunc " + name +
				strings.ReplaceAll(function.text, "Each[", each+"[") + "\n"
			want["pairs/pairs."+name] = function.found
		}
	}
	files := map[string]string{"go.mod": "module example.com/pairs\n\ngo 1.24\n",
		"pairs/pairs.go": strings.TrimSuffix(source, "\n")}
	requireSpelled(test, files, want, "SA6001")
}

// Two calls of one generic function with one type spelled two ways are two calls, each found once and in the same
// words, by rules that report at a call: SA4017 a result left unread, and SA5012 an odd number of arguments.
func TestACallIsFoundOnceForEachSpellingOfItsTypeArguments(test *testing.T) {
	test.Parallel()
	source := "// Package calls calls one function four ways.\npackage calls\n\nimport \"time\"\n\n" +
		"// Moment is time.Time.\ntype Moment = time.Time\n\n" +
		"// Next is the number after one.\nfunc Next[T any](number int) int { return number + 1 }\n\n" +
		"// Pairs takes pairs.\nfunc Pairs[T any](value T, pairs ...string) {\n\tif len(pairs)%2 != 0 {\n" +
		"\t\tpanic(\"odd\")\n\t}\n}\n"
	want := map[string][]string{}
	for index, spelling := range []string{"[]byte", "[]uint8", "[]time.Time", "[]Moment"} {
		name := fmt.Sprintf("Call%d", index)
		source += "\n// " + name + " calls both.\nfunc " + name + "() {\n\tNext[" + spelling + "](1)\n\tPairs[" +
			spelling + "](nil, \"one\")\n}\n"
		want["calls/calls."+name] = []string{
			"SA4017: Next doesn't have side effects and its return value is ignored",
			"SA5012: variadic argument \"pairs\" is expected to have even number of elements, but has 1 elements"}
	}
	requireSpelled(test, map[string]string{"go.mod": "module example.com/calls\n\ngo 1.24\n", "calls/calls.go": source},
		want, "SA4017", "SA5012")
}
