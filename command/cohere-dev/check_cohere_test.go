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
