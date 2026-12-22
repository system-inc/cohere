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
// replayed whole says so and how many files; one whose summary names its language says how many files it checked and
// took from the cache, a Go one the packages cohere-go restored and analyzed beside them, and a Swift one that replayed
// nothing says 0 cached (#q5bqgkx); one from a cohere older than that names no language, and its Go one says no count
// of the files it restored is reported, its Swift one that its replay is not reported, never 0 cached; each with its
// findings, its type errors when it has any, and its seconds, then why its cache didn't answer, a reason's lines joined
// and a long one cut, or that the cache was off. A finding is no project's account. The summaries naming a language are
// a run's at this head of a tiny project of each, after its first run and one file's change, the Go one replayed whole
// before that change, trimmed to the fields the account reads, their paths shortened; the two naming none are an older
// cohere's of the same; the last is the TypeScript one with its label gone, its reasons made long and two type errors,
// to pin the joining, the cut and the count.
//
// A Go summary that says a sweep of its findings store has it said after its seconds, what it removed and how long that
// took, then what is left when anything is (#6vbh4x0). Those two are written by hand in the shape the contract gives.
func TestTheSelfCheckSaysWhatEachProjectReplayed(test *testing.T) {
	test.Parallel()
	long := strings.Repeat("an input changed ", 30)
	output := strings.Join([]string{
		`{"kind":"summary","schemaVersion":1,"label":"go","language":"Go","verdict":"fail","seconds":0.003352791,` +
			`"cache":{"replayed":true,"filesReplayed":2,"off":false},"typeErrors":0,"findings":2,"filesInScope":2,` +
			`"checked":0,"cached":2}`,
		`{"kind":"finding","path":"/repo/go/other.go","line":3,"column":6,"severity":"error",` +
			`"rule":"cohere-go/U1000","message":"func other is unused"}`,
		`{"kind":"summary","schemaVersion":1,"label":"go","language":"Go","verdict":"fail","seconds":0.104319709,` +
			`"cache":{"replayed":false,"filesReplayed":1,"off":false,"missReason":"/repo/go/main.go changed size"},` +
			`"packageCache":{"on":true,"hit":1,"standardLibraryFromSystemCache":57,"missed":1,"written":1,` +
			`"unstorable":0,"factsDropped":0,"factsSkipped":6,"waves":1},"typeErrors":0,"findings":2,` +
			`"filesInScope":3,"checked":2,"cached":1}`,
		`{"kind":"summary","schemaVersion":1,"label":"swift","language":"Swift","verdict":"fail",` +
			`"seconds":0.287705458,"cache":{"replayed":false,"filesReplayed":1,"off":false,` +
			`"missReason":"/repo/swift/Sources/Tiny/main.swift changed size"},"typeErrors":0,"findings":3,` +
			`"filesInScope":2,"checked":1,"cached":1}`,
		`{"kind":"summary","schemaVersion":1,"label":"swift","language":"Swift","verdict":"fail","seconds":0.5498675,` +
			`"cache":{"replayed":false,"filesReplayed":0,"off":false,` +
			`"missReason":"/repo/swift/Sources/Tiny/main.swift changed size"},"typeErrors":0,"findings":3,` +
			`"filesInScope":1,"checked":1,"cached":0}`,
		`{"kind":"summary","schemaVersion":1,"label":"ts","language":"TypeScript","verdict":"fail",` +
			`"seconds":0.038979542,"cache":{"replayed":false,"filesReplayed":1,"off":false,` +
			`"missReason":"/repo/ts/main.ts changed size",` +
			`"findingsMissReason":"files not replayed: 1 whose bytes or rules changed"},"typeErrors":0,"findings":0,` +
			`"filesInScope":2,"checked":1,"cached":1}`,
		`{"kind":"summary","schemaVersion":1,"label":".","language":"Format","verdict":"pass","seconds":0.003337958,` +
			`"cache":{"replayed":false,"filesReplayed":0,"off":false,"missReason":"/repo/readme.md changed size"},` +
			`"typeErrors":0,"findings":0,"filesInScope":2,"checked":1,"cached":1}`,
		`{"kind":"summary","schemaVersion":1,"label":"go","verdict":"pass","seconds":0.087257542,` +
			`"cache":{"replayed":false,"filesReplayed":0,"off":false,"missReason":"/repo/go/main.go changed size"},` +
			`"packageCache":{"on":true,"hit":1,"standardLibraryFromSystemCache":51,"missed":1,"written":1,` +
			`"unstorable":0,"factsDropped":0,"factsSkipped":4,"waves":1},"typeErrors":0,"findings":0,` +
			`"filesInScope":2,"checked":2,"cached":0}`,
		`{"kind":"summary","schemaVersion":1,"label":"swift","verdict":"fail","seconds":2.2677435409999998,` +
			`"cache":{"replayed":false,"filesReplayed":0,"off":true},"typeErrors":0,"findings":3,"filesInScope":2,` +
			`"checked":2,"cached":0}`,
		`{"kind":"summary","schemaVersion":1,"language":"TypeScript","verdict":"fail","seconds":38.04,` +
			`"cache":{"replayed":false,"filesReplayed":1,"off":false,` +
			`"missReason":"the run on record was taken under another key:\nthe binary","findingsMissReason":"` + long +
			`"},"typeErrors":2,"findings":0,"filesInScope":2,"checked":1,"cached":1}`,
		`{"kind":"summary","schemaVersion":1,"label":"go","language":"Go","verdict":"pass","seconds":41.2,` +
			`"cache":{"replayed":false,"filesReplayed":0,"off":false,"missReason":"no run is on record"},` +
			`"storeSweep":{"removedFiles":26800,"milliseconds":1412,"identitiesLeft":12,"flatLayoutLeft":false,` +
			`"unrecognized":0},"typeErrors":0,"findings":0,"filesInScope":2,"checked":2,"cached":0}`,
		`{"kind":"summary","schemaVersion":1,"label":"go","language":"Go","verdict":"pass","seconds":2,` +
			`"cache":{"replayed":false,"filesReplayed":0,"off":false},` +
			`"storeSweep":{"removedFiles":999,"milliseconds":40,"identitiesLeft":0,"flatLayoutLeft":true,` +
			`"unrecognized":3},"typeErrors":0,"findings":0,"filesInScope":2,"checked":2,"cached":0}`,
	}, "\n")
	cut := strings.Join(strings.Fields(long), " ")[:cohereMissMost-3] + "..."
	want := []string{
		"go replayed whole, 2 files, 2 findings, 0.0s",
		"go 2 checked, 1 cached, 1 packages restored, 1 analyzed, 2 findings, 0.1s; not replayed whole: " +
			"/repo/go/main.go changed size",
		"swift 1 checked, 1 cached, 3 findings, 0.3s; not replayed whole: /repo/swift/Sources/Tiny/main.swift " +
			"changed size",
		"swift 1 checked, 0 cached, 3 findings, 0.5s; not replayed whole: /repo/swift/Sources/Tiny/main.swift " +
			"changed size",
		"ts 1 checked, 1 cached, 0 findings, 0.0s; not replayed whole: /repo/ts/main.ts changed size; findings: " +
			"files not replayed: 1 whose bytes or rules changed",
		". 1 checked, 1 cached, 0 findings, 0.0s; not replayed whole: /repo/readme.md changed size",
		"go 2 files, 1 packages restored, 1 analyzed, file replay not reported, 0 findings, 0.1s; not replayed " +
			"whole: /repo/go/main.go changed size",
		"swift 2 files, replay not reported, 3 findings, 2.3s; the cache was off",
		". 1 checked, 1 cached, 0 findings, 2 type errors, 38.0s; not replayed whole: the run on record was taken " +
			"under another key: the binary; findings: " + cut,
		"go 2 checked, 0 cached, 0 findings, 41.2s, swept 26,800 files of other executables in 1.4s, 12 sets left; " +
			"not replayed whole: no run is on record",
		"go 2 checked, 0 cached, 0 findings, 2.0s, swept 999 files of other executables in 0.0s, an older cohere's " +
			"files left, 3 paths no store writes left",
	}
	if got := cohereAccount([]byte(output)); !slices.Equal(got, want) {
		test.Errorf("the self-check says\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
