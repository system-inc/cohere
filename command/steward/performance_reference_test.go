//go:build unix

package main

import (
	"encoding/base64"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_submodule"
	"github.com/system-inc/cohere/modules/jsonc"
	measuresettings "github.com/system-inc/cohere/steward"
)

// performanceOtherCommit is a commit the reference's tag may peel to that isn't the one Measure.jsonc names.
const performanceOtherCommit = "4444444444444444444444444444444444444444"

// measuredReference is the reference steward/Measure.jsonc names, as steward reads it (measureReference), for a test
// that builds what a measurement says or asks of git: a file that doesn't read fails the test, naming why.
func measuredReference(test testing.TB) performanceReferenceRecord {
	test.Helper()
	reference, referenceError := measureReference()
	if referenceError != nil {
		test.Fatal(referenceError)
	}
	return reference
}

// decodedMeasureFile is Measure.jsonc as a test reads it on its own, encoding/json straight into the file's shape,
// apart from steward's reader (measureReferenceOf), so a test can hold what steward reads to what the file says.
type decodedMeasureFile struct {
	Reference struct {
		Tag       string            `json:"tag"`
		TagObject string            `json:"tagObject"`
		Commit    string            `json:"commit"`
		Pins      map[string]string `json:"pins"`
	} `json:"reference"`
}

// decodedMeasure is the embedded Measure.jsonc, read as decodedMeasureFile.
func decodedMeasure(test *testing.T) decodedMeasureFile {
	test.Helper()
	standard, standardError := jsonc.Standardize(measuresettings.MeasureFile())
	if standardError != nil {
		test.Fatal(standardError)
	}
	decoded := decodedMeasureFile{}
	if decodeError := json.Unmarshal(standard, &decoded); decodeError != nil {
		test.Fatal(decodeError)
	}
	return decoded
}

// The reference a measurement times is the one steward/Measure.jsonc names, which steward's binary embeds: `steward
// measure` asks git for its tag, hands Shackler the script naming it and the commit it peels to, and records both.
// What the file says is read here apart from steward's reader, so a reader that reads another member, or ignores the
// file, fails here, while a refresh of the reference edits Measure.jsonc alone.
func TestTheMeasureReadsItsReferenceFromMeasureJsonc(test *testing.T) {
	test.Parallel()
	file := decodedMeasure(test)
	tag, commit := file.Reference.Tag, file.Reference.Commit
	if tag == "" || commit == "" {
		test.Fatalf("Measure.jsonc, decoded on its own, names no tag or commit: %+v", file)
	}
	if reference := measuredReference(test); reference != (performanceReferenceRecord{Tag: tag, Commit: commit}) {
		test.Errorf("steward reads the reference %+v from Measure.jsonc, which names %s at %s", reference, tag, commit)
	}
	fixture := newPerformanceFixture(test, true)
	writeFixtureFile(test, filepath.Join(fixture.replies, performanceBox+".run"), shacklerSays([]int64{9900, 9700,
		9800}))
	measured, output, _, measureError := fixture.measuring()
	if measureError != nil {
		test.Fatalf("the measurement failed (%v):\n%s", measureError, output)
	}
	remote := string(readMaybeMissing(test, filepath.Join(fixture.replies, performanceBox+".remote")))
	encoded, arguments, found := strings.Cut(strings.TrimPrefix(remote, "echo "), " | base64 -d | bash -s -- ")
	script, decodeError := base64.StdEncoding.DecodeString(encoded)
	if !found || decodeError != nil {
		test.Fatalf("the gap's remote is not the encoded script and its arguments (%v):\n%s", decodeError, remote)
	}
	if !strings.Contains(string(script), "\nreferenceTag=\""+tag+"\"\n") ||
		!strings.HasPrefix(arguments, measured+" "+commit+" ") {
		test.Errorf("Shackler was handed a script naming another tag, or the arguments %q, want %s at %s", arguments,
			tag, commit)
	}
	want := "\"reference\": {\n        \"tag\": \"" + tag + "\",\n        \"commit\": \"" + commit + "\"\n    }"
	if !strings.Contains(output, want) {
		test.Errorf("the record doesn't name the reference as %q:\n%s", want, output)
	}
}

// Measure.jsonc is read strictly, as Loom reads it: reference alone, holding exactly its tag, tagObject, commit and
// pins, its tag performance/ and a version, its tagObject, commit and each pin a whole commit. Anything else is
// refused in words naming what, never read as a default, while comments and trailing commas read.
func TestAMeasureFileThatDoesntReadIsRefused(test *testing.T) {
	test.Parallel()
	file := string(measuresettings.MeasureFile())
	reference := measuredReference(test)
	replaced := func(old string, new string) string {
		test.Helper()
		if !strings.Contains(file, old) {
			test.Fatalf("Measure.jsonc holds no %q to replace", old)
		}
		return strings.Replace(file, old, new, 1)
	}
	const refused = "steward/Measure.jsonc doesn't read: "
	for _, row := range []struct{ name, contents, said string }{
		{"a fifth key", replaced(`"pins": {`, `"mirror": "cohere.git", "pins": {`), refused +
			"its reference holds commit, mirror, pins, tag, tagObject, where it holds tag, tagObject, commit, pins"},
		{"a key missing", replaced(`"commit": "`+reference.Commit+`",`, ""), refused +
			"its reference holds pins, tag, tagObject, where it holds tag, tagObject, commit, pins"},
		{"a short commit", replaced(reference.Commit, reference.Commit[:12]), refused + "its reference's commit is " +
			`"` + reference.Commit[:12] + `", not a whole commit's 40 hex digits`},
		{"a commit in capitals", replaced(reference.Commit, strings.ToUpper(reference.Commit)), refused +
			"its reference's commit is \"" + strings.ToUpper(reference.Commit) + "\", not a whole commit's 40 hex " +
			"digits"},
		{"a short tag object", replaced(`"tagObject": "`, `"tagObject": "0`), refused + "its reference's tagObject " +
			"is \"0" + decodedMeasure(test).Reference.TagObject + "\", not a whole commit's 40 hex digits"},
		{"a tag of another series", replaced(reference.Tag, "v1.2.3"), refused +
			`its reference's tag is "v1.2.3", where a tag is performance/ and its version`},
		{"a tag a shell would read apart", replaced(reference.Tag, reference.Tag+`\"; rm -f x; \"`), refused +
			"its reference's tag is " + strconv.Quote(reference.Tag+`"; rm -f x; "`) + ", where a tag is " +
			"performance/ and its version"},
		{"a tag that is no string", replaced(`"`+reference.Tag+`"`, "12"), refused +
			"its reference's tag is 12, not a string"},
		{"a short pin", replaced(`"pins": {`, `"pins": {"libraries/a": "4c94707",`), refused +
			`its reference pins "libraries/a" at "4c94707", where a pin is a path and a whole commit's 40 hex digits`},
		{"a second setting beside the reference", replaced(`"reference": {`, `"rounds": 3, "reference": {`), refused +
			"it holds reference, rounds, where it holds reference alone"},
		{"a key set twice", replaced(`"commit": "`, `"commit": "`+reference.Commit+`", "commit": "`), refused +
			"its reference sets commit twice"},
		{"no object", "[]", refused + "the file is not an object"},
	} {
		if _, readError := measureReferenceOf([]byte(row.contents)); readError == nil || readError.Error() != row.said {
			test.Errorf("%s: the file reads with %v, want it refused saying %q", row.name, readError, row.said)
		}
	}
}

// `steward measure` resolves the reference's tag in the repository it read its commit from, before Shackler is asked,
// and never trusts it: a tag that peels to another commit than the one Measure.jsonc names refuses, naming both, and a
// repository without the tag refuses, naming it, whether it exists, and how the tag is brought. Neither runs a gap.
func TestTheMeasureVerbResolvesTheReferenceTag(test *testing.T) {
	test.Parallel()
	reference := measuredReference(test)
	for _, row := range []struct {
		name string
		tag  gitAnswer
		said string
	}{
		{name: "a tag that peels to another commit", tag: gitAnswer{output: performanceOtherCommit},
			said: "the tag " + reference.Tag + " in this worktree's repository at WORKTREE peels to " +
				performanceOtherCommit + ", where it peels to " + reference.Commit + ", so nothing is timed " +
				"against another tree"},
		{name: "no tag", tag: gitAnswer{exit: 1},
			said: "no store holds the tag " + reference.Tag + ", which every measurement also times: this " +
				"worktree's repository at WORKTREE, which exists and doesn't hold it; `git fetch origin tag " +
				reference.Tag + "` brings it"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newPerformanceFixtureTagged(test, false, row.tag)
			writeFixtureFile(test, filepath.Join(fixture.replies, performanceBox+".run"),
				shacklerSays([]int64{9900, 9700, 9800}))
			_, output, calls, measureError := fixture.measuring()
			if measureError == nil {
				test.Fatalf("a measurement with %s ended cleanly:\n%s", row.name, output)
			}
			if want := "steward: " + strings.ReplaceAll(row.said, "WORKTREE", fixture.worktree) + "\n"; !strings.
				Contains(output, want) {
				test.Errorf("the measurement doesn't refuse saying %q:\n%s", want, output)
			}
			if calls != "" {
				test.Errorf("a measurement that refused its reference asked ahra:\n%s", calls)
			}
		})
	}
}

// The integrate job resolves the reference's tag before its measurement's script runs, in the history alone, which
// Loom's runner copied (#kc2fw7y), and never trusts it. A tag that peels to another commit refuses, naming both; one
// the history doesn't hold refuses as the road's gap, naming the history and whether it exists, and never as a red of
// the merge, even when the house's mirror holds it. With performanceReferenceVariable unset, as in production, a
// missing tag refuses in the same words. Each refusal runs no script, and is a measurement that failed, which holds
// nothing back (#pxdcbdv): the merge integrates with no performance line.
func TestAnIntegrateJobResolvesTheReferenceTag(test *testing.T) {
	test.Parallel()
	tag := measuredReference(test).Tag
	for _, row := range []struct {
		name string
		// moveTag moves the tag, returning what the job says when it refuses, empty when it measures.
		moveTag func(fixture *integrateJobFixture) string
	}{
		{name: "a tag that peels to another commit", moveTag: func(fixture *integrateJobFixture) string {
			candidate := fixture.git(fixture.worktree("a"), "rev-parse", "HEAD")
			fixture.tagReference(fixture.historyRepository(), candidate)
			return "the tag " + tag + " in the job's history at " + fixture.historyRepository() +
				" peels to " + candidate + ", where it peels to " + fixture.reference + ", so nothing is timed " +
				"against another tree"
		}},
		{name: "no store holds the tag", moveTag: func(fixture *integrateJobFixture) string {
			fixture.git(fixture.historyRepository(), "update-ref", "-d", "refs/tags/"+tag)
			return "no store holds the tag " + tag + ", which every measurement also times: the job's " +
				"history at " + fixture.historyRepository() + ", which exists and doesn't hold it; Loom's runner " +
				"owes copying it there (#kc2fw7y), which is the road's to fix and never a red of this merge"
		}},
		{name: "no store holds the tag and no commit stands in", moveTag: func(fixture *integrateJobFixture) string {
			fixture.git(fixture.historyRepository(), "update-ref", "-d", "refs/tags/"+tag)
			fixture.environment = slices.DeleteFunc(slices.Clone(fixture.environment), func(variable string) bool {
				return strings.HasPrefix(variable, performanceReferenceVariable+"=")
			})
			return "no store holds the tag " + tag + ", which every measurement also times: the job's " +
				"history at " + fixture.historyRepository() + ", which exists and doesn't hold it; Loom's runner " +
				"owes copying it there (#kc2fw7y), which is the road's to fix and never a red of this merge"
		}},
		{name: "the house's mirror alone holds the tag", moveTag: func(fixture *integrateJobFixture) string {
			fixture.git(fixture.historyRepository(), "update-ref", "-d", "refs/tags/"+tag)
			macMirror := filepath.Join(fixture.macMirrors, "cohere.git")
			fixture.git(fixture.repository, "init", "-q", "--bare", macMirror)
			fixture.tagReference(macMirror, fixture.reference)
			return "no store holds the tag " + tag + ", which every measurement also times: the job's " +
				"history at " + fixture.historyRepository() + ", which exists and doesn't hold it; Loom's runner " +
				"owes copying it there (#kc2fw7y), which is the road's to fix and never a red of this merge"
		}},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
			merge := fixture.merged()
			refusal := row.moveTag(fixture)
			ran := fixture.integrateJob(merge)
			if refusal == "" {
				if ran.exit != 0 || ran.integrated == "" {
					test.Fatalf("the integrate job exited %d, its last line %q:\n%s", ran.exit, ran.lastLine,
						ran.errors)
				}
				if measured := fixture.arguments("measure"); len(measured) != 8 || measured[1] != fixture.reference {
					test.Errorf("the measurement was handed %q, want the reference at %s", measured, fixture.reference)
				}
				return
			}
			if ran.exit != 0 || ran.integrated == "" ||
				strings.Contains(ran.output, integrateJobMarker+"performance ") {
				test.Fatalf("the integrate job exited %d, its last line %q, want 0, a landing and no performance "+
					"line:\n%s%s", ran.exit, ran.lastLine, ran.output, ran.errors)
			}
			for _, want := range []string{"steward: " + refusal + "\n", "verify step measure refused in "} {
				if !strings.Contains(ran.errors, want) {
					test.Errorf("the integrate job doesn't say %q:\n%s", want, ran.errors)
				}
			}
			if !fixture.stepSkipped(ran, "Measure") {
				test.Errorf("the integrate job's report doesn't end its Measure step Skipped, as a measurement that " +
					"refused is")
			}
			if measured := fixture.arguments("measure"); measured != nil {
				test.Errorf("a reference the job refused was measured, handed %q", measured)
			}
		})
	}
}

// The reference's TypeScript is copied where the commit its tag peels to holds it, read from that commit's own
// `.gitmodules`, never where this tree holds its own: a reference whose `.gitmodules` names the compiler at lib/ts,
// where its tree holds the gitlink, is handed to the script at lib/ts.
func TestAReferenceIsCopiedWhereItsOwnGitmodulesHoldsTypeScript(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	merge := fixture.merged()
	pin := strings.Repeat("5", 40)
	gitmodules := fixture.gitWithInput(fixture.repository, "[submodule \"TypeScript\"]\n\tpath = lib/ts\n\t"+
		"url = https://github.com/system-inc/TypeScript.git\n", "hash-object", "-w", "--stdin")
	lib := fixture.gitWithInput(fixture.repository, "160000 commit "+pin+"\tts\n", "mktree")
	tree := fixture.gitWithInput(fixture.repository, "100644 blob "+gitmodules+"\t.gitmodules\n040000 tree "+lib+
		"\tlib\n", "mktree")
	reference := fixture.git(fixture.repository, "commit-tree", tree, "-m", "a reference holding TypeScript at lib/ts")
	fixture.tagReference(fixture.historyRepository(), reference)
	ran := fixture.integrateJob(merge, performanceReferenceVariable+"="+reference)
	if ran.exit != 0 || ran.integrated == "" {
		test.Fatalf("the integrate job exited %d, its last line %q:\n%s", ran.exit, ran.lastLine, ran.errors)
	}
	if measured := fixture.arguments("measure"); len(measured) != 8 || measured[1] != reference ||
		measured[6] != typescript_submodule.Path || measured[7] != "lib/ts" {
		test.Errorf("the measurement was handed %q, want the reference %s with its TypeScript at lib/ts", measured,
			reference)
	}
}

// gitWithInput runs git in directory, as the fixture's git does, handed input on its standard input, and returns what
// it printed.
func (fixture *repositoryFixture) gitWithInput(directory string, input string, arguments ...string) string {
	fixture.test.Helper()
	command := exec.Command("git", arguments...)
	command.Dir, command.Env, command.Stdin = directory, fixture.environment, strings.NewReader(input)
	output, outputError := command.CombinedOutput()
	if outputError != nil {
		fixture.test.Fatalf("git %v in %s: %v\n%s", arguments, directory, outputError, output)
	}
	return strings.TrimSpace(string(output))
}
