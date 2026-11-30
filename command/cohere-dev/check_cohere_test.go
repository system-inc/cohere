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

// The self-check says each project's own account of its run (#gert6s0), from the summaries cohere writes: a project
// replayed whole says so and how many files; a Go one its files, the packages cohere-go restored and analyzed, and that
// no count of the files it restored is reported; a TypeScript one how many it checked and took from the cache; a Swift
// one its files and that its replay is not reported, never 0 cached; each with its findings, its type errors when it
// has any, and its seconds, then why its cache didn't answer, a reason's lines joined and a long one cut, or that the
// cache was off. A finding is no project's account. Each summary is a second run's of a tiny project of its language,
// trimmed to the fields the account reads, its label the one a run of several projects gives and its paths shortened;
// the last is the TypeScript one with its reasons made long and two type errors, to pin the joining, the cut and the
// count.
func TestTheSelfCheckSaysWhatEachProjectReplayed(test *testing.T) {
	test.Parallel()
	long := strings.Repeat("an input changed ", 30)
	output := strings.Join([]string{
		`{"kind":"summary","schemaVersion":1,"label":"go","verdict":"fail","seconds":0.002702416,` +
			`"cache":{"replayed":true,"filesReplayed":2,"off":false},"typeErrors":0,"findings":1,"filesInScope":2,` +
			`"checked":0,"cached":2}`,
		`{"kind":"finding","path":"/repo/go/main.go","line":6,"column":2,"severity":"error",` +
			`"rule":"cohere-go/correctness-require-handled-error","message":"m"}`,
		`{"kind":"summary","schemaVersion":1,"label":"go","verdict":"pass","seconds":0.087257542,` +
			`"cache":{"replayed":false,"filesReplayed":0,"off":false,"missReason":"/repo/go/main.go changed size"},` +
			`"packageCache":{"on":true,"hit":1,"standardLibraryFromSystemCache":51,"missed":1,"written":1,` +
			`"unstorable":0,"factsDropped":0,"factsSkipped":4,"waves":1},"typeErrors":0,"findings":0,` +
			`"filesInScope":2,"checked":2,"cached":0}`,
		`{"kind":"summary","schemaVersion":1,"label":"swift","verdict":"fail","seconds":0.468077,` +
			`"cache":{"replayed":false,"filesReplayed":0,"off":false,` +
			`"missReason":"/repo/swift/Sources/Tiny/main.swift changed size"},"typeErrors":0,"findings":3,` +
			`"filesInScope":2,"checked":2,"cached":0}`,
		`{"kind":"summary","schemaVersion":1,"label":"swift","verdict":"fail","seconds":2.2677435409999998,` +
			`"cache":{"replayed":false,"filesReplayed":0,"off":true},"typeErrors":0,"findings":3,"filesInScope":2,` +
			`"checked":2,"cached":0}`,
		`{"kind":"summary","schemaVersion":1,"label":"ts","verdict":"fail","seconds":0.037840417,` +
			`"cache":{"replayed":false,"filesReplayed":1,"off":false,"missReason":"/repo/ts/main.ts changed size",` +
			`"findingsMissReason":"files not replayed: 1 whose bytes or rules changed"},"typeErrors":0,"findings":0,` +
			`"filesInScope":2,"checked":1,"cached":1}`,
		`{"kind":"summary","schemaVersion":1,"verdict":"fail","seconds":38.04,"cache":{"replayed":false,` +
			`"filesReplayed":1,"off":false,"missReason":"the run on record was taken under another key:\nthe binary",` +
			`"findingsMissReason":"` + long + `"},"typeErrors":2,"findings":0,"filesInScope":2,"checked":1,"cached":1}`,
	}, "\n")
	cut := strings.Join(strings.Fields(long), " ")[:cohereMissMost-3] + "..."
	want := []string{
		"go replayed whole, 2 files, 1 findings, 0.0s",
		"go 2 files, 1 packages restored, 1 analyzed, file replay not reported, 0 findings, 0.1s; not replayed " +
			"whole: /repo/go/main.go changed size",
		"swift 2 files, replay not reported, 3 findings, 0.5s; not replayed whole: " +
			"/repo/swift/Sources/Tiny/main.swift changed size",
		"swift 2 files, replay not reported, 3 findings, 2.3s; the cache was off",
		"ts 1 checked, 1 cached, 0 findings, 0.0s; not replayed whole: /repo/ts/main.ts changed size; findings: " +
			"files not replayed: 1 whose bytes or rules changed",
		". 1 checked, 1 cached, 0 findings, 2 type errors, 38.0s; not replayed whole: the run on record was taken " +
			"under another key: the binary; findings: " + cut,
	}
	if got := cohereAccount([]byte(output)); !slices.Equal(got, want) {
		test.Errorf("the self-check says\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
