//go:build unix

package main

import (
	"encoding/base64"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_submodule"
	measuresettings "github.com/system-inc/cohere/steward"
)

// performanceOtherCommit is a commit the reference's tag may peel to that isn't the one Measure.jsonc names.
const performanceOtherCommit = "4444444444444444444444444444444444444444"

// measuredReference is the reference steward/Measure.jsonc names, as steward reads it
// (measuresettings.MeasureReference), in the shape a record names it, for a test that builds what a measurement says
// or asks of git: a file that doesn't read fails the test, naming why.
func measuredReference(test testing.TB) performanceReferenceRecord {
	test.Helper()
	reference, referenceError := measuresettings.MeasureReference()
	if referenceError != nil {
		test.Fatal(referenceError)
	}
	return performanceReferenceRecord{Tag: reference.Tag, Commit: reference.Commit}
}

// The reference a measurement times is the one steward/Measure.jsonc names, which steward's binary embeds: `steward
// measure` asks git for its tag, hands Shackler the script naming it and the commit it peels to, and records both.
// That the reader reads what the file says is held in the reader's own package
// (TestTheReferenceIsTheOneMeasureJsoncNames), so a refresh of the reference edits Measure.jsonc alone.
func TestTheMeasureTimesTheReferenceMeasureJsoncNames(test *testing.T) {
	test.Parallel()
	reference := measuredReference(test)
	tag, commit := reference.Tag, reference.Commit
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
