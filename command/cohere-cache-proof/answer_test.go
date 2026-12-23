package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// answerOf is the answer read from lines, an exit code of 0 and a summary's fields after it.
func answerOf(test *testing.T, summary string, lines ...string) answer {
	test.Helper()
	output := strings.Join(append(lines, `{"kind":"summary"`+summary+`}`), "\n")
	read, readError := readAnswer(".", 0, []byte(output), nil)
	if readError != nil {
		test.Fatal(readError)
	}
	return read
}

// TestEveryFieldIsComparedButTheAccount: a field that says how a run went may differ, and any other may not, one this
// command has never heard of included.
func TestEveryFieldIsComparedButTheAccount(test *testing.T) {
	test.Parallel()
	const phases = `,"phases":[{"name":"types","outcome":"ran","seconds":2},{"name":"lint","outcome":"ran","seconds":1}]`
	for _, row := range []struct {
		name         string
		warm, cold   string
		wantInResult string
	}{
		{"times and counts of what was reused", `,"seconds":1,"checked":2,"cached":8,"cache":{"filesReplayed":8}`,
			`,"seconds":9,"checked":10,"cached":0,"cache":{"filesReplayed":0}`, ""},
		{"a phase reused", strings.Replace(phases, `"ran","seconds":2`, `"reused","seconds":0`, 1), phases, ""},
		{"a run answered whole, which ran no phase", `,"cache":{"replayed":true},"phases":[]`,
			`,"cache":{"replayed":false}` + phases, ""},
		{"a phase that ran in one alone", `,"phases":[{"name":"types","outcome":"ran","seconds":2}]`, phases,
			`phasesRun: cached ["types"], cold ["types","lint"]`},
		{"a phase not reached by a run answered whole", `,"cache":{"replayed":true},"phases":[]`,
			`,"phases":[{"name":"lint","outcome":"not reached","seconds":0,"detail":"types bailed"}]`,
			"phases: cached []"},
		{"a Go build's times and restores", `,"builds":[{"target":"linux/arm64","loadMilliseconds":4,"untouched":9}]`,
			`,"builds":[{"target":"linux/arm64","loadMilliseconds":7}]`, ""},
		{"a finding only one run's build added", `,"builds":[{"target":"linux/arm64","findingsAdded":0}]`,
			`,"builds":[{"target":"linux/arm64","findingsAdded":1}]`, "builds: cached "},
		{"a Swift run's index seed", `,"swift":{"sdkIndexSeed":{"hit":true}}`, ``, ""},
		{"anything else a Swift run says", `,"swift":{"sdkIndexSeed":{"hit":true},"other":1}`, ``,
			`swift: cached {"other":1}, cold absent`},
		{"a count of findings", `,"findings":1`, `,"findings":2`, "findings: cached 1, cold 2"},
		{"a gap", `,"gaps":{"crashedFiles":0}`, `,"gaps":{"crashedFiles":1}`, "gaps: "},
		{"a field a later release adds", `,"suggestions":3`, ``, "suggestions: cached 3, cold absent"},
	} {
		found := strings.Join(differences(answerOf(test, row.warm), answerOf(test, row.cold)), "\n")
		if row.wantInResult == "" && found != "" || !strings.Contains(found, row.wantInResult) {
			test.Errorf("%s: %q, want %q", row.name, found, row.wantInResult)
		}
	}
}

// TestWhatARunDecidedIsNeverLeftOut: each of these fields is one a reader acts on, so none may join the account, and a
// line of any kind is compared, a crash and one on stderr among them.
func TestWhatARunDecidedIsNeverLeftOut(test *testing.T) {
	test.Parallel()
	cold := answerOf(test, "")
	decided := []string{"verdict", "error", "rules", "typeErrors", "findings", "filesFixed", "filesFormatted",
		"wouldChange", "nestedWouldChange", "repairsHeld", "filesInScope", "excludedByIgnorePatterns", "gaps",
		"withheld", "ignorePatterns", "goModulesIgnored", "nestedOffs", "typesOnly", "phases", "language",
		"a field of tomorrow"}
	for _, field := range decided {
		if len(differences(answerOf(test, `,"`+field+`":7`), cold)) != 1 {
			test.Errorf("a cached run that alone holds %s wasn't said to differ", field)
		}
	}
	for _, kind := range []string{"crash", "programBuild", "duplicate", "a kind of tomorrow"} {
		if len(differences(answerOf(test, "", `{"kind":"`+kind+`"}`), cold)) != 1 {
			test.Errorf("a cached run that alone prints a %s wasn't said to differ", kind)
		}
	}
	noting := answerOf(test, "")
	noting.errorLines = []string{"note"}
	if len(differences(noting, cold)) != 1 {
		test.Error("a cached run that alone says a line on stderr wasn't said to differ")
	}
}

// TestLinesAreComparedAsOftenAsTheyArePrinted: a finding printed twice isn't one printed once, and the same lines in
// another order are said to be.
func TestLinesAreComparedAsOftenAsTheyArePrinted(test *testing.T) {
	test.Parallel()
	const one = `{"kind":"finding","line":1}`
	const two = `{"kind":"finding","line":2}`
	twice := differences(answerOf(test, "", one, one), answerOf(test, "", one))
	if len(twice) != 1 || !strings.HasPrefix(twice[0], "cached only: ") {
		test.Errorf("a finding printed twice against once: %q", twice)
	}
	ordered := differences(answerOf(test, "", one, two), answerOf(test, "", two, one))
	if len(ordered) != 1 || !strings.Contains(ordered[0], "another order") {
		test.Errorf("two findings in another order: %q", ordered)
	}
}

// TestTheAccountNamesFieldsCohereWrites: each field left out of the comparison is one the output's schema has, so one
// renamed is compared again rather than left out under a name nothing writes.
func TestTheAccountNamesFieldsCohereWrites(test *testing.T) {
	test.Parallel()
	contents, readError := os.ReadFile(filepath.Join("..", "..", "schema", "CohereOutput.schema.json"))
	if readError != nil {
		test.Fatal(readError)
	}
	var schema struct {
		Definitions map[string]struct {
			Properties map[string]any `json:"properties"`
		} `json:"$defs"`
	}
	if unmarshalError := json.Unmarshal(contents, &schema); unmarshalError != nil {
		test.Fatal(unmarshalError)
	}
	written := schema.Definitions["summary"].Properties
	builds, isObject := written["builds"].(map[string]any)
	if !isObject {
		test.Fatal("the schema's summary holds no builds, so this test compared nothing")
	}
	items, _ := builds["items"].(map[string]any)
	ofBuilds, _ := items["properties"].(map[string]any)
	for _, held := range []struct {
		name    string
		leftOut map[string]string
		written map[string]any
	}{{"accountFields", accountFields, written}, {"buildAccountFields", buildAccountFields, ofBuilds}} {
		for field, reason := range held.leftOut {
			if _, isWritten := held.written[field]; !isWritten || reason == "" {
				test.Errorf("%s leaves out %s (%q), which the schema doesn't hold", held.name, field, reason)
			}
		}
	}
}

// TestARewrittenFileIsReadInItsOwnProject: in a run of several projects cohere names a rewritten file from its
// project, which the summary after the line labels.
func TestARewrittenFileIsReadInItsOwnProject(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	for name, contents := range map[string]string{"A.ts": "outer", "library/A.ts": "inner"} {
		if writeError := writePlanted(root, name, []byte(contents)); writeError != nil {
			test.Fatal(writeError)
		}
	}
	const formatted = `{"kind":"formatted","path":"A.ts"}`
	read, readError := readAnswer(root, 0, []byte(formatted+"\n"+`{"kind":"summary","label":"library"}`+"\n"+formatted+
		"\n"+`{"kind":"summary","label":"."}`), nil)
	if readError != nil {
		test.Fatal(readError)
	}
	if len(read.lines) != 2 || read.lines[0] == read.lines[1] ||
		!strings.Contains(read.lines[1], "now holding sha256") {
		test.Errorf("two projects' files of one name read as %q", read.lines)
	}
}

// TestFixedFilesAreCountedApartFromFormattedOnes: a file only formatted was never a finding's to fix.
func TestFixedFilesAreCountedApartFromFormattedOnes(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	printed := ""
	for index, kind := range []string{"fixed", "fixed", "fixed", "formatted", "formatted"} {
		name := fmt.Sprintf("File%d.ts", index)
		if writeError := writePlanted(root, name, []byte("written")); writeError != nil {
			test.Fatal(writeError)
		}
		printed += fmt.Sprintf(`{"kind":%q,"path":%q}`+"\n", kind, name)
	}
	read, readError := readAnswer(root, 0, []byte(printed+`{"kind":"summary","checked":1,"cached":9}`), nil)
	if readError != nil {
		test.Fatal(readError)
	}
	if read.account.FilesFixed != 3 {
		test.Errorf("%d files fixed, want 3", read.account.FilesFixed)
	}
}
