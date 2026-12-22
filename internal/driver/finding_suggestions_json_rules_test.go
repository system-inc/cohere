//go:build cohere_rules && unix

// The Go fixture is go_run_cache_end_to_end_test.go's, which builds on Unix alone.

package driver

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/system-inc/cohere/internal/release/dispatch"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// `--json` holds what a rule offers with its edits, and the edits are right when a reader that knows only the contract,
// the file's bytes and the offsets, splices them and gets the code the rule meant. So each test here splices rather
// than reading numbers: a character offset taken for a byte offset, or a byte order mark counted wrong, cuts the code
// elsewhere. Each file has characters outside ASCII before the edit, and one has the mark too.

const byteOrderMark = "\ufeff"

// jsonFinding is a finding's line as a reader of the contract takes it, Suggestions nil when the line has no such key.
type jsonFinding struct {
	Kind        string               `json:"kind"`
	Path        string               `json:"path"`
	Rule        string               `json:"rule"`
	Suggestions *[]findingSuggestion `json:"suggestions"`
}

// spliceEachSuggestion is, for each suggestion output's findings hold, in order, its finding's file with the edits
// spliced into the file's own bytes, or for a UTF-16 file into its text as UTF-8. It fails the test for a finding whose
// line leaves `suggestions` out.
func spliceEachSuggestion(test *testing.T, output string) []splicedSuggestion {
	test.Helper()
	spliced := []splicedSuggestion{}
	for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
		var finding jsonFinding
		if decodeError := json.Unmarshal([]byte(line), &finding); decodeError != nil {
			test.Fatalf("not a line of JSON: %v\n%s", decodeError, line)
		}
		if finding.Kind != "finding" {
			continue
		}
		if finding.Suggestions == nil {
			test.Errorf("a finding with no suggestions key: %s", line)
			continue
		}
		contents, readError := os.ReadFile(finding.Path)
		if readError != nil {
			test.Fatal(readError)
		}
		for _, suggestion := range *finding.Suggestions {
			text := textAsUtf8(contents)
			for _, edit := range slices.Backward(suggestion.Edits) {
				text = text[:edit.Start] + edit.Text + text[edit.End:]
			}
			spliced = append(spliced, splicedSuggestion{
				file: filepath.Base(finding.Path), rule: finding.Rule, messageId: suggestion.MessageId, text: text,
			})
		}
	}
	return spliced
}

// utf16LittleEndianMark is a byte order mark as a UTF-16 file saved little endian opens.
const utf16LittleEndianMark = "\xff\xfe"

// asUtf16LittleEndian is text as the bytes of a UTF-16 file, its mark first when text has one.
func asUtf16LittleEndian(text string) string {
	var contents []byte
	for _, unit := range utf16.Encode([]rune(text)) {
		contents = binary.LittleEndian.AppendUint16(contents, unit)
	}
	return string(contents)
}

// textAsUtf8 is a file's contents as they are, or a UTF-16 one's text written as UTF-8, the mark included.
func textAsUtf8(contents []byte) string {
	if !strings.HasPrefix(string(contents), utf16LittleEndianMark) {
		return string(contents)
	}
	units := make([]uint16, 0, len(contents)/2)
	for pair := range slices.Chunk(contents, 2) {
		units = append(units, binary.LittleEndian.Uint16(pair))
	}
	return string(utf16.Decode(units))
}

// splicedSuggestion is one suggestion, and its file as the suggestion would leave it.
type splicedSuggestion struct {
	file      string
	rule      string
	messageId string
	text      string
}

// requireSplicedAndReplayed runs fixture's tree under `--json`, uncached and then twice cached, and requires each run
// to offer want, in the order of the files' names, the last of them a replay.
func requireSplicedAndReplayed(
	test *testing.T,
	fixture *goReplayFixture,
	want []splicedSuggestion,
	arguments ...string,
) {
	test.Helper()
	commandLine := append([]string{"--no-fix", "--json"}, arguments...)
	runs := []goReplayRun{
		fixture.run(false, commandLine...), fixture.run(true, commandLine...), fixture.run(true, commandLine...),
	}
	if isGoReplay(runs[0]) || isGoReplay(runs[1]) || !isGoReplay(runs[2]) {
		test.Fatalf("the third run was not a replay of the second:\n%s%s", runs[2].stdout, runs[2].stderr)
	}
	for index, run := range runs {
		got := spliceEachSuggestion(test, run.stdout)
		slices.SortStableFunc(got, func(left splicedSuggestion, right splicedSuggestion) int {
			return strings.Compare(left.file, right.file)
		})
		if !slices.Equal(got, want) {
			test.Errorf("run %d offered\n%+v\nwant\n%+v\nin\n%s%s", index, got, want, run.stdout, run.stderr)
		}
	}
}

// no-implicit-coercion's suggestion says its finding's own words, so the text views leave it out, and it is here.
func TestATypeScriptSuggestionInJsonSplicesIntoTheFilesBytes(test *testing.T) {
	test.Parallel()
	source := "export const café = '👍 naïve';\ndeclare const a: unknown;\nexport const b = café == a;\n" +
		"export var c = 1;\nexport const d = +café;\n"
	compared := strings.Replace(source, "==", "===", 1)
	converted := strings.Replace(source, "+café", "Number(café)", 1)
	root := resolvedTemporaryDirectory(test)
	writeTree(test, root, map[string]string{
		"tsconfig.json": incrementalFixtureConfiguration,
		"Cohere.ts": settings_fixture.CohereTypeScript(
			`{"rules":{"eqeqeq":"error","no-var":"error","no-implicit-coercion":"error"},"ignorePatterns":["Cohere.ts"]}`),
		"Marked.ts": byteOrderMark + source,
		"Plain.ts":  source,
	})
	fixture := &goReplayFixture{test: test, children: buildCohere(test), driverBinary: true, root: root}
	requireSplicedAndReplayed(test, fixture, []splicedSuggestion{
		{file: "Marked.ts", rule: "eqeqeq", messageId: "replaceOperator", text: byteOrderMark + compared},
		{
			file: "Marked.ts", rule: "no-implicit-coercion", messageId: "useRecommendation",
			text: byteOrderMark + converted,
		},
		{file: "Plain.ts", rule: "eqeqeq", messageId: "replaceOperator", text: compared},
		{file: "Plain.ts", rule: "no-implicit-coercion", messageId: "useRecommendation", text: converted},
	})
}

// A UTF-16 file has no UTF-8 offsets of its own, so its edits count into its text written as UTF-8, the mark
// included, in a file of ASCII alone and in one with wider characters before the edit.
func TestAUtf16FilesSuggestionInJsonCountsIntoItsTextAsUtf8(test *testing.T) {
	test.Parallel()
	const ascii = "declare const a: unknown;\nexport const b = 'c' == a;\n"
	const wide = "export const café = '👍 naïve';\n" + ascii
	root := resolvedTemporaryDirectory(test)
	writeTree(test, root, map[string]string{
		"tsconfig.json": incrementalFixtureConfiguration,
		"Cohere.ts": settings_fixture.CohereTypeScript(
			`{"rules":{"eqeqeq":"error"},"ignorePatterns":["Cohere.ts"]}`),
		"Ascii.ts": asUtf16LittleEndian(byteOrderMark + ascii),
		"Wide.ts":  asUtf16LittleEndian(byteOrderMark + wide),
	})
	fixture := &goReplayFixture{test: test, children: buildCohere(test), driverBinary: true, root: root}
	requireSplicedAndReplayed(test, fixture, []splicedSuggestion{
		{
			file: "Ascii.ts", rule: "eqeqeq", messageId: "replaceOperator",
			text: byteOrderMark + strings.Replace(ascii, "==", "===", 1),
		},
		{
			file: "Wide.ts", rule: "eqeqeq", messageId: "replaceOperator",
			text: byteOrderMark + strings.Replace(wide, "==", "===", 1),
		},
	})
}

func TestAGoSuggestionInJsonSplicesIntoTheFilesBytes(test *testing.T) {
	test.Parallel()
	source := func(function string) string {
		return "package replay\n\n// " + function + " is a café 👍.\nfunc " + function +
			"(text string) string {\n\ttext = text\n\treturn text\n}\n"
	}
	repaired := func(function string) string {
		return strings.Replace(source(function), "\ttext = text\n", "", 1)
	}
	fixture := newGoReplayFixture(test)
	fixture.driverBinary = true
	fixture.write("marked.go", byteOrderMark+source("Marked"))
	fixture.write("plain.go", source("Plain"))
	requireSplicedAndReplayed(test, fixture, []splicedSuggestion{
		{file: "marked.go", rule: "cohere-go/assign", text: byteOrderMark + repaired("Marked")},
		{file: "plain.go", rule: "cohere-go/assign", text: repaired("Plain")},
	}, "--host-build-only")
}

// The real cohere-swift, built from this checkout when its sources changed since the last build, which takes minutes,
// so -short leaves it out.
func TestASwiftSuggestionInJsonSplicesIntoTheFilesBytes(test *testing.T) {
	test.Parallel()
	if testing.Short() {
		test.Skip("runs the real cohere-swift, built from this checkout when its sources changed")
	}
	source := func(structure string) string {
		return "struct " + structure + " {\n    let name = \"café 👍\"\n\n" +
			"    func smallest(of values: [Int]) -> Int? {\n        values.sorted().first\n    }\n}\n"
	}
	repaired := func(structure string) string {
		return strings.Replace(source(structure), "values.sorted().first", "values.min()", 1)
	}
	root := resolvedTemporaryDirectory(test)
	writeTree(test, root, map[string]string{
		"Package.swift":            swiftNothingCheckedManifest,
		".gitignore":               ".cache/\n",
		"Sources/App/Marked.swift": byteOrderMark + source("Marked"),
		"Sources/App/Plain.swift":  source("Plain"),
	})
	fixture := &goReplayFixture{
		test: test, children: buildCohere(test), driverBinary: true, root: root,
		environment: []string{dispatch.SwiftBinaryOverrideVariable + "=" + builtSwiftBinary(test)},
	}
	requireSplicedAndReplayed(test, fixture, []splicedSuggestion{
		{file: "Marked.swift", rule: "cohere-swift/sorted-first-last", text: byteOrderMark + repaired("Marked")},
		{file: "Plain.swift", rule: "cohere-swift/sorted-first-last", text: repaired("Plain")},
	})
}
