package driver

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// runFrom runs cohere in process standing in dir spelled as dir spells it, as a shell there with PWD naming dir hands
// a process its directory, so the run spells its root the way dir does. Arguments are fixture.run's: verbose, cached,
// no formatting.
func (fixture *runCacheFixture) runFrom(dir string) string {
	fixture.test.Helper()
	output, _ := fixture.runAs(inProcessRun{}, dir, nil, verboseArguments([]string{"--no-format"})...)
	return output
}

// withoutVariables is the environment without the named variables, which a run sets for itself.
func withoutVariables(environment []string, names ...string) []string {
	kept := make([]string, 0, len(environment))
	for _, variable := range environment {
		name, _, _ := strings.Cut(variable, "=")
		if !contains(names, name) {
			kept = append(kept, variable)
		}
	}
	return kept
}

func contains(names []string, name string) bool {
	for _, candidate := range names {
		if candidate == name {
			return true
		}
	}
	return false
}

// A run that could have replayed and did not says why, in --verbose and --json (#547dhjz): here, a run after an
// edit names the input that changed, and a run under another binary names the binary.
func TestARunThatMissesTheCacheSaysWhy(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	fixture.establishHit()

	fixture.write("source/a.ts", "// edited\nexport const a: number = 1;\n")
	edited, _ := fixture.run(true)
	if !strings.Contains(edited, "cache: not replayed whole: ") || !strings.Contains(edited, "a.ts") {
		test.Errorf("a run after an edit does not say which input kept it from replaying:\n%s", edited)
	}
	// And --json counts the files whose findings did replay, which it used to report as none.
	fixture.write("source/a.ts", "// edited again\nexport const a: number = 1;\n")
	counted, _ := fixture.run(true, "--json")
	if !regexp.MustCompile(`"filesReplayed":[1-9]`).MatchString(counted) {
		test.Errorf("a run that replayed files' findings reports none in --json:\n%s", counted)
	}
	// And a whole replay counts every file in scope, never the 0 a full check reads.
	if replayed, _ := fixture.run(
		true,
		"--json",
	); !isRunCacheReplay(replayed) && !strings.Contains(replayed, `"replayed":true`) {
		test.Errorf("an unchanged tree's second --json run did not replay:\n%s", replayed)
	} else if !regexp.MustCompile(`"filesReplayed":[1-9]`).MatchString(replayed) {
		test.Errorf("a whole replay reports no file replayed in --json:\n%s", replayed)
	}

	// Another binary is another file to key on, which the run stats and never starts.
	other := filepath.Join(test.TempDir(), "cohere")
	if writeError := os.WriteFile(other, []byte("another build\n"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	output, _ := fixture.runAs(inProcessRun{executable: other}, fixture.root, nil,
		verboseArguments([]string{"--json", "--no-format"})...)
	for _, want := range []string{
		`"missReason":"the run on record was taken under another key: the cohere binary changed"`,
		`"findingsMissReason":"the findings on record were taken under another key: the cohere binary changed"`,
	} {
		if !strings.Contains(output, want) {
			test.Errorf("a run under another binary's --json does not say %s:\n%s", want, output)
		}
	}
}
