// Command compact_profile rewrites a CPU profile as what Go's compiler takes from it, and nothing else.
//
//	compact_profile <profile> <compact profile>
//
// A profile-guided build reads a profile as calls: who called, whom, how many lines below the caller's first, and how
// heavily, taken from the last two locations of each stack (internal/profile's NewGraph, cmd/internal/pgo). A profile
// as recorded holds every stack whole, with the files, addresses and binaries they were in. This keeps one two-frame
// sample for each call, so the compiler builds the same program from a fraction of the bytes, and no file name or path
// of the machines it was recorded on is left. Go's own `preprofile`, which every such build runs first, shows it: it
// writes the same bytes for both.
package main

import (
	"bytes"
	"cmp"
	"fmt"
	"os"
	"slices"

	"github.com/google/pprof/profile"
)

func main() {
	if len(os.Args) != 3 {
		// Ignored: stderr is the last place left to say it, and the exit code says it whether or not this lands.
		_, _ = fmt.Fprintln(os.Stderr, "usage: compact_profile <profile> <compact profile>")
		os.Exit(2)
	}
	if compactFileError := compactFile(os.Args[1], os.Args[2]); compactFileError != nil {
		// Ignored: as above.
		_, _ = fmt.Fprintln(os.Stderr, "compact_profile:", compactFileError)
		os.Exit(1)
	}
}

// compactFile writes the profile at from, compacted, to to.
func compactFile(from string, to string) error {
	contents, readError := os.ReadFile(from)
	if readError != nil {
		return readError
	}
	recorded, parseError := profile.ParseData(contents)
	if parseError != nil {
		return fmt.Errorf("reading %s: %w", from, parseError)
	}
	compacted, compactError := compact(recorded)
	if compactError != nil {
		return compactError
	}
	written := bytes.Buffer{}
	if writeError := compacted.Write(&written); writeError != nil {
		return fmt.Errorf("writing the compact profile: %w", writeError)
	}
	return os.WriteFile(to, written.Bytes(), 0o644)
}

// call is one call as the compiler keys it.
type call struct {
	caller string
	callee string
	offset int64 // The call's line, counted from the caller's first.
}

// frame is one function in a stack, an inlined one a frame of its own.
type frame struct {
	address uint64
	name    string
	line    int64
	from    int64
}

// compact is recorded with a sample for each call the compiler reads in it, as heavy as the compiler weighs it: the
// calls among a stack's last two locations, inlined ones included, each counted once a stack.
func compact(recorded *profile.Profile) (*profile.Profile, error) {
	index := slices.IndexFunc(recorded.SampleType, func(value *profile.ValueType) bool {
		return value.Type == "samples" && value.Unit == "count"
	})
	if index < 0 {
		return nil, fmt.Errorf("the profile counts no samples, so it is no CPU profile")
	}
	type site struct {
		caller frame
		callee frame
	}
	weights := map[call]int64{}
	for _, sample := range recorded.Sample {
		frames := []frame{}
		for _, location := range sample.Location[:min(2, len(sample.Location))] {
			for _, line := range location.Line {
				if line.Function != nil {
					frames = append(frames, frame{
						address: location.Address,
						name:    line.Function.Name,
						line:    line.Line,
						from:    line.Function.StartLine,
					})
				}
			}
		}
		seen := map[site]bool{}
		for position := 0; position+1 < len(frames); position++ {
			callee, caller := frames[position], frames[position+1]
			if key := (site{caller, callee}); caller != callee && !seen[key] {
				seen[key] = true
				weights[call{caller.name, callee.name, caller.line - caller.from}] += sample.Value[index]
			}
		}
	}
	calls := make([]call, 0, len(weights))
	for key, weight := range weights {
		if weight != 0 {
			calls = append(calls, key)
		}
	}
	slices.SortFunc(calls, func(left call, right call) int {
		return cmp.Or(cmp.Compare(left.caller, right.caller), cmp.Compare(left.callee, right.callee),
			cmp.Compare(left.offset, right.offset))
	})

	compacted := &profile.Profile{SampleType: []*profile.ValueType{{Type: "samples", Unit: "count"}}}
	functions := map[string]*profile.Function{}
	function := func(name string) *profile.Function {
		if functions[name] == nil {
			// Every function starts at line 1, so a call's line is its offset past that.
			functions[name] = &profile.Function{ID: uint64(len(compacted.Function) + 1), Name: name, StartLine: 1}
			compacted.Function = append(compacted.Function, functions[name])
		}
		return functions[name]
	}
	type place struct {
		address uint64
		name    string
		line    int64
	}
	locations := map[place]*profile.Location{}
	location := func(address uint64, name string, line int64) *profile.Location {
		key := place{address, name, line}
		if locations[key] == nil {
			locations[key] = &profile.Location{
				ID:      uint64(len(compacted.Location) + 1),
				Address: address,
				Line:    []profile.Line{{Function: function(name), Line: line}},
			}
			compacted.Location = append(compacted.Location, locations[key])
		}
		return locations[key]
	}
	for _, key := range calls {
		// A callee's place has an address of its own, or a function calling itself on its first line would be one
		// place, which is no call.
		compacted.Sample = append(compacted.Sample, &profile.Sample{
			Location: []*profile.Location{location(2, key.callee, 1), location(1, key.caller, 1+key.offset)},
			Value:    []int64{weights[key]},
		})
	}
	return compacted, compacted.CheckValid()
}
