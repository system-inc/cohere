package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/pprof/profile"
)

// line is a line of a function in a recorded profile, whose functions each start at line 10.
type line struct {
	function string
	number   int64
}

// recordedProfile is a profile of a few stacks, leaf first, with what a compact one has to keep or drop: an inlined
// call, a function calling itself on its first line, a call three frames up, which the compiler doesn't read, a
// sample of no weight, and the path and address each place was recorded at.
func recordedProfile() *profile.Profile {
	mapping := &profile.Mapping{ID: 1, Start: 0x1000, Limit: 0x9000, File: "/recorded/on/someones/cohere"}
	recorded := &profile.Profile{
		SampleType: []*profile.ValueType{{Type: "samples", Unit: "count"}, {Type: "cpu", Unit: "nanoseconds"}},
		Mapping:    []*profile.Mapping{mapping},
		Comments:   []string{"trained on someone's tree"},
	}
	functions := map[string]*profile.Function{}
	place := func(address uint64, lines ...line) *profile.Location {
		location := &profile.Location{ID: uint64(len(recorded.Location) + 1), Mapping: mapping, Address: address}
		for _, at := range lines {
			if functions[at.function] == nil {
				functions[at.function] = &profile.Function{
					ID: uint64(len(functions) + 1), Name: at.function, StartLine: 10,
					Filename: "/recorded/on/someones/" + at.function + ".go",
				}
				recorded.Function = append(recorded.Function, functions[at.function])
			}
			location.Line = append(location.Line, profile.Line{Function: functions[at.function], Line: at.number})
		}
		recorded.Location = append(recorded.Location, location)
		return location
	}
	leaf := place(0x1100, line{"a.leaf", 11})
	middle := place(0x1200, line{"a.inlined", 14}, line{"a.middle", 12})
	top := place(0x1300, line{"a.top", 30})
	itself, itselfAgain := place(0x1400, line{"a.itself", 10}), place(0x1500, line{"a.itself", 10})
	sample := func(weight int64, stack ...*profile.Location) {
		recorded.Sample = append(recorded.Sample, &profile.Sample{Location: stack, Value: []int64{weight, weight * 10}})
	}
	sample(5, leaf, middle, top)
	sample(2, leaf, middle)
	sample(3, itself, itselfAgain, top)
	sample(0, leaf, top)
	return recorded
}

// Go's own `preprofile` turns a profile into what the compiler reads, so a compact profile that it turns into the same
// bytes builds the same program.
func TestTheCompilerReadsTheSameFromACompactProfile(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	recorded, compacted := filepath.Join(directory, "recorded.pgo"), filepath.Join(directory, "compact.pgo")
	contents := bytes.Buffer{}
	if writeError := recordedProfile().Write(&contents); writeError != nil {
		test.Fatal(writeError)
	}
	if writeError := os.WriteFile(recorded, contents.Bytes(), 0o600); writeError != nil {
		test.Fatal(writeError)
	}
	if compactFileError := compactFile(recorded, compacted); compactFileError != nil {
		test.Fatal(compactFileError)
	}
	read := func(path string) string {
		output, runError := exec.Command("go", "tool", "preprofile", "-i", path, "-o", path+".read").CombinedOutput()
		if runError != nil {
			test.Fatalf("preprofile on %s: %v\n%s", path, runError, output)
		}
		reading, readError := os.ReadFile(path + ".read")
		if readError != nil {
			test.Fatal(readError)
		}
		return string(reading)
	}
	before, after := read(recorded), read(compacted)
	if before != after {
		test.Errorf("the compiler reads\n%s\nfrom the compact profile, and from the recorded one\n%s", after, before)
	}
	for _, call := range []string{
		"a.inlined\na.leaf\n4 7\n", "a.middle\na.inlined\n2 7\n", "a.itself\na.itself\n0 3\n",
	} {
		if !strings.Contains(after, call) {
			test.Errorf("the compact profile holds no call %q:\n%s", call, after)
		}
	}
}

// Nothing of the machine a profile was recorded on is left in a compact one: no path, binary, address or comment.
func TestACompactProfileHoldsOnlyFunctionNames(test *testing.T) {
	test.Parallel()
	compacted, compactError := compact(recordedProfile())
	if compactError != nil {
		test.Fatal(compactError)
	}
	if said := compacted.String(); strings.Contains(said, "someone") || strings.Contains(said, ".go") {
		test.Errorf("the compact profile still says where it was recorded:\n%s", said)
	}
	if len(compacted.Mapping) != 0 || len(compacted.Comments) != 0 {
		test.Errorf("the compact profile keeps %d mappings and the comments %q",
			len(compacted.Mapping), compacted.Comments)
	}
}

func TestAProfileThatCountsNoSamplesIsRefused(test *testing.T) {
	test.Parallel()
	heap := &profile.Profile{SampleType: []*profile.ValueType{{Type: "inuse_space", Unit: "bytes"}}}
	if _, compactError := compact(heap); compactError == nil {
		test.Error("a heap profile was compacted, and it guides no build")
	}
}
