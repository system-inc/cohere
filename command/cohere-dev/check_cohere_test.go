package main

import (
	"slices"
	"strings"
	"testing"
)

// The gate refuses a landing unless cohere on the tree reads 0 (#06g3f7x): a finding is refused with the finding
// named, a run that passes but names a gap is refused naming it, a run with no summary is refused, and a clean run
// passes. Before, the gate never ran cohere on cohere, and two landings that each read green brought main 8 findings.
// The run checks every build (#72n9mq0, #qqyq61s): under `--host-build-only` a file only another platform builds is a
// gap the gate would refuse every landing over, never checked.
func TestTheGateRefusesATreeCohereDoesNotReadZeroOn(test *testing.T) {
	test.Parallel()
	if want := []string{"--no-fix", "--json"}; !slices.Equal(gateCohereArguments, want) {
		test.Errorf("the gate runs cohere %q, want %q, which checks every build", gateCohereArguments, want)
	}
	clean := `{"kind":"summary","schemaVersion":1,"label":".","verdict":"pass","findings":0,"typeErrors":0,` +
		`"gaps":{"programFiles":0,"crashedFiles":0,"formattingNotChecked":false,"crashes":[]}}`
	for _, run := range []struct {
		name   string
		output string
		want   []string
	}{
		{name: "a clean tree", output: clean},
		{
			name: "one finding",
			output: `{"kind":"finding","path":"/repo/a.go","line":3,"column":7,"severity":"error",` +
				`"rule":"cohere-go/consistency-no-long-line","message":"This line is 121 columns"}` + "\n" +
				`{"kind":"summary","label":".","verdict":"fail","findings":1,"typeErrors":0,"gaps":{}}`,
			want: []string{"/repo/a.go:3:7 cohere-go/consistency-no-long-line This line is 121 columns",
				".: verdict fail; 1 findings"},
		},
		{
			name:   "a gap",
			output: `{"kind":"summary","label":"swift","verdict":"pass","findings":0,"typeErrors":0,"gaps":{"crashedFiles":2}}`,
			want:   []string{"swift: gaps: crashedFiles=2"},
		},
		{name: "no summary", output: "", want: []string{"cohere printed no summary"}},
	} {
		test.Run(run.name, func(test *testing.T) {
			test.Parallel()
			problems := cohereProblems([]byte(run.output))
			if len(run.want) == 0 && len(problems) > 0 {
				test.Errorf("a clean run was refused: %q", problems)
			}
			for _, want := range run.want {
				if !slices.ContainsFunc(
					problems,
					func(problem string) bool { return strings.Contains(problem, want) },
				) {
					test.Errorf("the refusal lacks %q: %q", want, problems)
				}
			}
		})
	}
}

// The self-check says each project's own account of its run (#gert6s0): a project replayed whole says so and how many
// files, one that checked says how many it checked and took from the cache, with its seconds, and why its cache didn't
// answer, a reason's lines joined and a long one cut, or that the cache was off. A finding is no project's account.
func TestTheSelfCheckSaysWhatEachProjectReplayed(test *testing.T) {
	test.Parallel()
	long := strings.Repeat("an input changed ", 30)
	output := strings.Join([]string{
		`{"kind":"summary","label":"go","seconds":0.31,"checked":0,"cached":812,` +
			`"cache":{"replayed":true,"filesReplayed":812}}`,
		`{"kind":"finding","path":"/repo/a.go","line":1,"column":1,"rule":"r","message":"m"}`,
		`{"kind":"summary","label":"swift","seconds":38.04,"checked":120,"cached":3,"cache":{"replayed":false,` +
			`"missReason":"the run on record was taken under another key:\nthe binary","findingsMissReason":"` + long +
			`"}}`,
		`{"kind":"summary","seconds":2,"checked":9,"cached":0,"cache":{"off":true}}`,
	}, "\n")
	cut := strings.Join(strings.Fields(long), " ")[:cohereMissMost-3] + "..."
	want := []string{
		"go replayed whole, 812 files, 0.3s",
		"swift 120 checked, 3 cached, 38.0s; not replayed whole: the run on record was taken under another key: the " +
			"binary; findings: " + cut,
		". 9 checked, 0 cached, 2.0s; the cache was off",
	}
	if got := cohereAccount([]byte(output)); !slices.Equal(got, want) {
		test.Errorf("the self-check says\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
