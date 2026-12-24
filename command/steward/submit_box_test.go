//go:build unix

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/executable_testing"
	"github.com/system-inc/cohere/internal/testing/tagged_tests"
)

// steward submit's checks on a box (submit_box.go, #zg9frgh): the job asked once for a head and read by the same line
// run again, so nothing waits here, and no pull request opens on anything but that job's green.

// submitBoxFixture is a submit fixture whose worktree holds a change and whose Loom is a stand-in ahra: it writes down
// each ask, a box's apart from a Mac's, and answers a read from the job and log a test planted for either. A Mac's job
// is in line until a test says otherwise.
type submitBoxFixture struct {
	*submitFixture
	checkout string
	head     string
}

// submitBoxJob is the job the stand-in Loom gives every ask of a box, and submitMacJob every ask of a Mac.
const (
	submitBoxJob = "J-ab12cd3"
	submitMacJob = "J-mc45ef6"
)

func newSubmitBoxFixture(test *testing.T) *submitBoxFixture {
	test.Helper()
	fixture := &submitBoxFixture{submitFixture: newSubmitFixture(test), checkout: test.TempDir()}
	bin := filepath.Join(fixture.checkout, "node_modules", ".bin")
	if makeError := os.MkdirAll(bin, 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	// Run in its checkout, as submit runs it. An ask is refused where a test planted `refused`, its words, and a Mac's
	// alone where it planted `mac-refused`.
	if writeError := executable_testing.WriteFile(filepath.Join(bin, "ahra"), []byte("#!/bin/sh\n"+
		"case \" $* \" in\n"+
		"*\" "+submitMacJob+" --json \"*) cat mac.json; exit 0 ;;\n"+
		"*\" "+submitMacJob+" --log \"*) cat mac.log; exit 0 ;;\n"+
		"*\" --kind mac-proof \"*)\n"+
		"  [ ! -e mac-refused ] || { cat mac-refused >&2; exit 210; }\n"+
		"  printf '%s\\n' \"$*\" >> mac-asked; echo '"+submitMacJob+" queued, 1st in line'; exit 0 ;;\n"+
		"*\" --json \"*) cat job.json; exit 0 ;;\n"+
		"*\" --log \"*) cat job.log; exit 0 ;;\n"+
		"*\" verdicts \"*) exit 208 ;;\n"+
		"esac\n"+
		"[ ! -e refused ] || { cat refused >&2; exit 210; }\n"+
		"printf '%s\\n' \"$*\" >> asked\n"+
		"echo 'hop 1: pushed'\necho '"+submitBoxJob+" queued, 2nd in line, 1 ahead'\n"), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	fixture.plant("mac.json", `{"state":"Queued","outcome":null,"exit":null}`)
	worktree := fixture.worktree("a")
	fixture.commitOn(worktree, map[string]string{"alpha/third.go": "package alpha\n"}, fixtureSubject("a third file"))
	fixture.head = fixture.git(worktree, "rev-parse", "HEAD")
	return fixture
}

// submit runs submit with the stand-in Loom, and more arguments after the fixture's task and title.
func (fixture *submitBoxFixture) submit(more ...string) preflightOnlyRan {
	fixture.test.Helper()
	return fixture.submitFixture.submit([]string{submitProofReaderVariable + "=" + fixture.checkout},
		append([]string{"--task", fixtureTask, "--title", submitFixtureTitle}, more...)...)
}

// plant writes a file the stand-in Loom reads.
func (fixture *submitBoxFixture) plant(name string, contents string) {
	fixture.test.Helper()
	if writeError := os.WriteFile(filepath.Join(fixture.checkout, name), []byte(contents), 0o644); writeError != nil {
		fixture.test.Fatal(writeError)
	}
}

// asked is each ask of a box the stand-in Loom took, and macAsked each of a Mac.
func (fixture *submitBoxFixture) asked() []string {
	fixture.test.Helper()
	return fixture.asks("asked")
}

func (fixture *submitBoxFixture) macAsked() []string {
	fixture.test.Helper()
	return fixture.asks("mac-asked")
}

// asks is each line of the file the stand-in Loom writes its asks down in.
func (fixture *submitBoxFixture) asks(name string) []string {
	fixture.test.Helper()
	asked := strings.TrimSpace(string(readMaybeMissing(fixture.test, filepath.Join(fixture.checkout, name))))
	if asked == "" {
		return nil
	}
	return strings.Split(asked, "\n")
}

// merge is the commit the last ask named.
func (fixture *submitBoxFixture) merge() string {
	fixture.test.Helper()
	asked := fixture.asked()
	if len(asked) == 0 {
		fixture.test.Fatal("no box was asked")
	}
	found := regexp.MustCompile(`--at cohere@([0-9a-f]{40})`).FindStringSubmatch(asked[len(asked)-1])
	if found == nil {
		fixture.test.Fatalf("the ask names no merge: %q", asked)
	}
	return found[1]
}

// green plants a job that passed on merge.
func (fixture *submitBoxFixture) green(merge string) {
	fixture.test.Helper()
	fixture.plant("job.json", `{"state":"Ended","outcome":"Exit","exit":0}`)
	fixture.plant("job.log", "noise\n"+submitBoxMarker+"every test: passed in 2m0s\n"+submitBoxPassed(merge)+"\n")
}

// A head's first submit asks one box for its checks and ends, having run none of the heavy ones here and pushed
// nothing. Run again while the job runs it asks for no second one, and once the job is green it opens the pull
// request, whose body names the job, the main it tested and each check it said.
func TestSubmitAsksABoxOnceAndOpensOnItsGreen(test *testing.T) {
	test.Parallel()
	fixture := newSubmitBoxFixture(test)
	before := fixture.originBranches()
	first := fixture.submit()
	if first.exit != submitNotYet || !strings.Contains(first.output, submitBoxJob) {
		test.Fatalf("the first submit exited %d, want %d naming the job:\n%s\n%s", first.exit, submitNotYet,
			first.output, first.errors)
	}
	merge := fixture.merge()
	if parents := fixture.git(fixture.worktree("a"), "rev-parse", merge+"^2"); parents != fixture.head {
		test.Errorf("the box was asked for %s, which isn't a merge of the head", merge)
	}
	// Worktree a's change adds a module, so the tree tests' gates open.
	if asked := fixture.asked()[0]; !strings.Contains(asked, submitOnBoxFlag+" "+merge+" "+submitOpenGatesFlag+
		" --kind proof --task "+fixtureTask+" ") {
		test.Errorf("the ask doesn't run submit's checks on the merge, for the task: %q", asked)
	}
	if calls := string(readMaybeMissing(test, fixture.goCalls)); strings.Contains(calls, "vet") ||
		strings.Contains(calls, "run ") {
		test.Errorf("a submit a box checks ran go here:\n%s", calls)
	}
	fixture.plant("job.json", `{"state":"Running","outcome":null,"exit":null}`)
	if second := fixture.submit(); second.exit != submitNotYet || !strings.Contains(second.output, "still checking") {
		test.Errorf("a submit whose job runs exited %d:\n%s\n%s", second.exit, second.output, second.errors)
	}
	if asked := fixture.asked(); len(asked) != 1 {
		test.Errorf("one head asked for %d jobs: %q", len(asked), asked)
	}
	if after := fixture.originBranches(); after != before || fixture.ghCalled() != nil {
		test.Fatalf("a submit pushed or opened before its job ended:\n%s\n%q", after, fixture.ghCalled())
	}
	main := fixture.git(fixture.repository, "rev-parse", "main")
	fixture.green(merge)
	third := fixture.submit()
	called := fixture.ghCalled()
	if third.exit != 0 || len(called) == 0 {
		test.Fatalf("a green job's submit exited %d and ran gh %q:\n%s\n%s", third.exit, called, third.output,
			third.errors)
	}
	body := called[len(called)-1]
	for _, want := range []string{submitBoxJob, "merged with main at " + shortCommit(main), "- " + submitQuickSaid +
		": passed in ", "- every test: passed in 2m0s\n"} {
		if !strings.Contains(body, want) {
			test.Errorf("the pull request's body doesn't say %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "Main has moved") || strings.Contains(body, "noise") {
		test.Errorf("the body says main moved, or a line that is no check's:\n%s", body)
	}
	if ran := readMaybeMissing(test, fixture.cohereArguments); ran != nil {
		test.Errorf("cohere ran here with %q", ran)
	}
}

// Main moving after the job was asked asks for no other job: the merge is made again onto the new main, and the body
// names both, the one tested and the one it opens on.
func TestSubmitSaysWhichMainTheBoxTested(test *testing.T) {
	test.Parallel()
	fixture := newSubmitBoxFixture(test)
	fixture.submit()
	tested := fixture.git(fixture.repository, "rev-parse", "main")
	fixture.green(fixture.merge())
	other := fixture.worktree("b")
	fixture.commitOn(other, map[string]string{"elsewhere.txt": "moved\n"}, fixtureSubject("main moves"))
	moved := fixture.git(other, "rev-parse", "HEAD")
	fixture.git(other, "push", "-q", "origin", "HEAD:main")
	ran := fixture.submit()
	called := fixture.ghCalled()
	if ran.exit != 0 || len(called) == 0 || len(fixture.asked()) != 1 {
		test.Fatalf("submit exited %d after %d asks:\n%s\n%s", ran.exit, len(fixture.asked()), ran.output, ran.errors)
	}
	body := called[len(called)-1]
	if !strings.Contains(body, "main at "+shortCommit(tested)+". Main has moved to "+shortCommit(moved)) {
		test.Errorf("the body doesn't name the main tested, %s, and the one now, %s:\n%s", shortCommit(tested),
			shortCommit(moved), body)
	}
}

// Every end of a job but a green that names its merge opens nothing: a red says the box's words, a green that never
// says it passed is a red, and one lost with its machine is asked for again. Where no box ran the checks, Loom refusing
// the ask or the box lacking what it needs, they run here and the pull request opens on them.
func TestSubmitOpensOnNothingButABoxesOwnGreen(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name     string
		job, log string
		refused  string
		exit     int
		asks     int
		opens    bool
		says     string
	}{
		{"a red", `{"state":"Ended","outcome":"Exit","exit":1}`, "FAIL TestPlanted\nwhy it failed\n", "", 1, 1, false,
			"why it failed"},
		{"a green over another merge", `{"state":"Ended","outcome":"Exit","exit":0}`, submitBoxPassed("0000") + "\n",
			"", 1, 1, false, "never said every check passed"},
		{"a job lost with its machine", `{"state":"Ended","outcome":"Infrastructure","exit":null}`, "", "",
			submitNotYet, 2, false, submitBoxJob},
		{"a box that couldn't run them", `{"state":"Ended","outcome":"Exit","exit":3}`,
			submitBoxMarker + "no verdict: planted\n", "", 0, 1, true, "no verdict: planted"},
		{"an ask Loom refuses", `{}`, "", "planted refusal\n", 0, 0, true, "planted refusal"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newSubmitBoxFixture(test)
			if row.refused != "" {
				fixture.plant("refused", row.refused)
			} else if first := fixture.submit(); first.exit != submitNotYet {
				test.Fatalf("the first submit exited %d:\n%s\n%s", first.exit, first.output, first.errors)
			}
			fixture.plant("job.json", row.job)
			fixture.plant("job.log", row.log)
			ran := fixture.submit()
			if ran.exit != row.exit || !strings.Contains(ran.output+ran.errors, row.says) {
				test.Errorf("submit exited %d, want %d saying %q:\n%s\n%s", ran.exit, row.exit, row.says, ran.output,
					ran.errors)
			}
			if asked := fixture.asked(); len(asked) != row.asks {
				test.Errorf("%d jobs were asked, want %d", len(asked), row.asks)
			}
			if opened := fixture.ghCalled() != nil; opened != row.opens {
				test.Errorf("a pull request opened is %t, want %t", opened, row.opens)
			}
			ranHere := strings.Contains(string(readMaybeMissing(test, fixture.goCalls)), "vet")
			if ranHere != row.opens {
				test.Errorf("the checks ran here is %t, want %t", ranHere, row.opens)
			}
		})
	}
}

// A quick check that fails, and a dry run, ask nothing of a box.
func TestSubmitAsksNoBoxForNothing(test *testing.T) {
	test.Parallel()
	fixture := newSubmitBoxFixture(test)
	if dry := fixture.submit("--dry-run"); dry.exit != 0 || !strings.Contains(dry.output, "nothing asked") {
		test.Errorf("a dry run exited %d:\n%s\n%s", dry.exit, dry.output, dry.errors)
	}
	fixture.commitOn(fixture.worktree("a"), map[string]string{"alpha/fourth.go": "package alpha\n"},
		"a subject with no area")
	if refused := fixture.submit(); refused.exit != 1 {
		test.Errorf("a subject the preflight refuses exited %d:\n%s\n%s", refused.exit, refused.output, refused.errors)
	}
	if asked := fixture.asked(); asked != nil {
		test.Errorf("a box was asked: %q", asked)
	}
}

// The gated tree tests' gates open for a change that adds a package or adds or removes a rule's file, and for no other.
func TestSubmitOpensTheGatesForARuleOrAPackage(test *testing.T) {
	test.Parallel()
	const held = "internal/typescript_language/rules/nexus/held.go"
	for name, row := range map[string]struct {
		files   map[string]string
		removes string
		opens   bool
	}{
		"a file in a package there is": {map[string]string{"alpha/third.go": "package alpha\n"}, "", false},
		"a new package":                {map[string]string{"gamma/gamma.go": "package gamma\n"}, "", true},
		"a rule beside others": {map[string]string{"internal/typescript_language/rules/nexus/added.go": "package " +
			"nexus\n"}, "", true},
		"a rule taken away":             {map[string]string{"notes.txt": "gone\n"}, held, true},
		"a rule edited":                 {map[string]string{held: "package nexus\n\nconst edited = 1\n"}, "", false},
		"a fixture, which is no rule's": {map[string]string{"gamma/testdata/a.go": "package a\n"}, "", false},
		"a file that is no Go":          {map[string]string{"gamma/notes.md": "# Notes\n"}, "", false},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			fixture := newSubmitFixture(test)
			worktree := fixture.worktree("a")
			// Worktree a's own module change and a rule go to main first, so the change judged is the row's alone.
			fixture.commitOn(worktree, map[string]string{held: "package nexus\n"}, fixtureSubject("a rule"))
			fixture.git(worktree, "push", "-q", "origin", "HEAD:main")
			onto := fixture.git(worktree, "rev-parse", "HEAD")
			if row.removes != "" {
				fixture.git(worktree, "rm", "-q", row.removes)
			}
			fixture.commitOn(worktree, row.files, fixtureSubject("a change"))
			opens, readError := submitOpensGates(worktree, onto, fixture.git(worktree, "rev-parse", "HEAD"))
			if readError != nil || opens != row.opens {
				test.Errorf("the gates open is %t (%v), want %t", opens, readError, row.opens)
			}
		})
	}
}

// A change's Swift files and the tests of it that compile on a Mac alone are named, and nothing else of it is. The
// tests aren't once a Mac has run them.
func TestSubmitNamesWhatNoLinuxBoxChecks(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	for name, contents := range map[string]string{
		"a_darwin_test.go": "package a\n",
		"tagged_test.go":   "//go:build darwin\n\npackage a\n",
		"both_test.go":     "package a\n",
		"a_darwin.go":      "package a\n",
	} {
		if writeError := os.WriteFile(filepath.Join(root, name), []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	changed := []string{"a_darwin_test.go", "tagged_test.go", "both_test.go", "a_darwin.go", "deleted_test.go",
		"swift/Rule.swift"}
	for isMacGreen, want := range map[bool][]string{
		false: {"its Swift files: swift/Rule.swift",
			"its test files that compile in no run on Linux: a_darwin_test.go, tagged_test.go"},
		true: {"its Swift files: swift/Rule.swift"},
	} {
		left, leftError := submitLeftToTheJob(root, changed, isMacGreen)
		if leftError != nil || !slices.Equal(left, want) {
			test.Errorf("with a Mac's green %t: %q (%v), want %q", isMacGreen, left, leftError, want)
		}
	}
}

// A tree that isn't the merge asked about is judged by nothing: exit 3, never a red and never a green.
func TestABoxJudgesOnlyTheMergeItWasAsked(test *testing.T) {
	test.Parallel()
	fixture := newSubmitFixture(test)
	ran := fixture.submit(nil, submitOnBoxFlag, strings.Repeat("0", 40))
	if ran.exit != submitBoxNoVerdict || !strings.HasPrefix(ran.output, submitBoxMarker+"no verdict: ") {
		test.Errorf("exit %d saying %q, want %d and why", ran.exit, ran.output, submitBoxNoVerdict)
	}
}

// A project whose engine doesn't run on the box is set aside and named; one that also says anything else is not.
func TestAMissingEngineIsNamedAndNothingElseIsExcused(test *testing.T) {
	test.Parallel()
	const missing = `"gaps":{"engineUnavailable":{"reason":"macOS only"}}`
	const clean = `{"kind":"summary","label":".","verdict":"pass"}` + "\n"
	const swift = `{"kind":"summary","label":"swift","verdict":"fail","error":"macOS only, so no Swift was checked",` +
		missing + "}\n"
	const failing = `{"kind":"summary","label":"other","verdict":"fail","findings":1,` + missing + "}\n" +
		`{"kind":"summary","label":"broken","verdict":"fail","error":"it can't be loaded",` + missing + "}\n" +
		`{"kind":"summary","label":"engine","verdict":"fail","error":"it can't be loaded","gaps":{}}` + "\n"
	judged, left := withoutMissingEngines([]byte(clean + swift + failing))
	if string(judged) != clean+failing || !slices.Equal(left, []string{"swift"}) {
		test.Errorf("judged %s and left %q", judged, left)
	}
	if _, none := withoutMissingEngines([]byte(clean)); len(none) != 0 {
		test.Errorf("a run with every engine leaves %q", none)
	}
}

// Every test passed only when go test says so by its exit and its events alike, read whole, over a package at least.
func TestABoxesTestsPassOnlyWhenEverythingSaysSo(test *testing.T) {
	test.Parallel()
	const passed = `{"Action":"pass","Package":"a"}` + "\n"
	for name, row := range map[string]struct {
		output string
		exit   error
		want   bool
	}{
		"a package passed":               {passed, nil, true},
		"no package ran":                 {"", nil, false},
		"go test failed and said none":   {passed, errors.New("exit status 1"), false},
		"a test failed":                  {passed + `{"Action":"fail","Package":"b","Test":"T"}` + "\n", nil, false},
		"a line too long for its reader": {passed + strings.Repeat("a", 17*1024*1024) + "\n", nil, false},
	} {
		if got := submitBoxTestsPassed(readTestJson([]byte(row.output)), row.exit); got != row.want {
			test.Errorf("%s: passed is %t, want %t", name, got, row.want)
		}
	}
}

// A package whose test reads the repository's root is refused as the integrate job refuses it, read from the logs go
// keeps of the run, one that reads only its own folder isn't, and a run that left no log is an error, never a pass.
func TestABoxRefusesATestThatReadsTheRoot(test *testing.T) {
	test.Parallel()
	fixture := newSubmitFixture(test)
	testing := &submitBoxTests{tree: fixture.worktree("a"), runs: []*submitBoxTestRun{{}, {}}}
	kept, keptError := os.MkdirTemp("", "go-build")
	if keptError != nil {
		test.Fatal(keptError)
	}
	test.Cleanup(func() {
		if removeError := os.RemoveAll(kept); removeError != nil {
			test.Error(removeError)
		}
	})
	testing.runs[1].output.WriteString(`{"ImportPath":"a","Action":"build-output",` +
		`"Output":"WORK=` + kept + `\n"}` + "\n")
	work, workError := testing.keptWork()
	if workError != nil {
		test.Fatal(workError)
	}
	test.Cleanup(func() {
		if removeError := os.RemoveAll(work); removeError != nil {
			test.Error(removeError)
		}
	})
	if _, readError := testing.rootReads(work); readError == nil {
		test.Error("a run that left no log was read as one that read nothing")
	}
	for index, row := range []struct{ importPath, log string }{
		{"example.com/fixture/alpha", "stat .."},
		{"example.com/fixture/beta", "open beta.go"},
	} {
		directory := filepath.Join(kept, "b00"+string(rune('1'+index)))
		if makeError := os.MkdirAll(directory, 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		for name, contents := range map[string]string{
			"testlog.txt":    "# test log\n" + row.log + "\n",
			"importcfg.link": "packagefile " + row.importPath + ".test=/a\n",
		} {
			if writeError := os.WriteFile(filepath.Join(directory, name), []byte(contents), 0o644); writeError != nil {
				test.Fatal(writeError)
			}
		}
	}
	refusals, readError := testing.rootReads(work)
	said := strings.Join(refusals, "\n")
	if readError != nil || !strings.Contains(said, "example.com/fixture/alpha reads `stat ") ||
		strings.Contains(said, "example.com/fixture/beta") {
		test.Errorf("the reads are refused as %q (%v), want alpha's alone", said, readError)
	}
}

// TestABoxRunsTheTestsBehindATag: a test that compiles only under a row's tag runs, and its red is the box's. A tagged
// run whose selection never ran is a red too, and a test file no run compiles is named beside a green, so nothing that
// didn't run is left out without a word.
func TestABoxRunsTheTestsBehindATag(test *testing.T) {
	test.Parallel()
	row := tagged_tests.Row{Directory: "probe", Tag: "mytag"}
	// Each case's test says the folder it is planted in, which no run before had, since go answers for a binary it has
	// run already from its cache, and leaves no log of what the test read.
	const plain = "package probe\n\nimport \"testing\"\n\n" +
		"func TestPlain(test *testing.T) { test.Log(%q) }\n"
	const main = "package probe\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\n" +
		"func TestMain(suite *testing.M) { os.Exit(0) }\n"
	behind := func(constraint string, body string) string {
		return "//go:build " + constraint + "\n\npackage probe\n\nimport \"testing\"\n\n" +
			"func TestTagged(test *testing.T) {" + body + "}\n"
	}
	for name, planted := range map[string]struct {
		files map[string]string
		rows  []tagged_tests.Row
		code  int
		note  string
	}{
		"a green behind the tag": {map[string]string{"tagged_test.go": behind("mytag", "")}, []tagged_tests.Row{row}, 0,
			"1 of probe behind mytag"},
		"a red behind the tag": {map[string]string{"tagged_test.go": behind("mytag", ` test.Fatal("planted") `)},
			[]tagged_tests.Row{row}, 1, "1 of 2 runs of go test failed"},
		"a tagged test that never ran": {map[string]string{"tagged_test.go": behind("mytag", ""), "main_test.go": main},
			[]tagged_tests.Row{row}, 1, "1 of 2 runs of go test failed"},
		"a row that selects nothing": {map[string]string{}, []tagged_tests.Row{row}, 1,
			"1 of 2 runs of go test failed"},
		"a tag no row has": {map[string]string{"tagged_test.go": behind("mytag", "")}, nil, 0,
			"no run there compiles probe/tagged_test.go"},
	} {
		tree := test.TempDir()
		planted.files["plain_test.go"] = fmt.Sprintf(plain, tree)
		planted.files["../go.mod"] = "module example.com/fixture\n\ngo 1.27\n"
		for file, contents := range planted.files {
			place := filepath.Join(tree, "probe", file)
			if writeError := errors.Join(os.MkdirAll(filepath.Dir(place), 0o755),
				os.WriteFile(place, []byte(contents), 0o644)); writeError != nil {
				test.Fatal(writeError)
			}
		}
		for _, arguments := range [][]string{{"init", "--quiet"}, {"add", "."}, {"-c", "user.name=test", "-c",
			"user.email=test@test.invalid", "commit", "--quiet", "--message", "planted"}} {
			if _, gitError := gitOutput(tree, arguments...); gitError != nil {
				test.Fatal(gitError)
			}
		}
		covered, coveredError := submitBoxWorkspace(tree)
		if coveredError != nil {
			test.Fatal(coveredError)
		}
		var said strings.Builder
		code, note := startSubmitBoxTests(tree, covered, os.Environ(), false, planted.rows).end(&said)
		if code != planted.code || !strings.Contains(note, planted.note) ||
			strings.Contains(said.String(), "FAIL") != (code != 0) {
			test.Errorf("%s: exit %d saying %q, want %d saying %q:\n%s", name, code, note, planted.code, planted.note,
				said.String())
		}
	}
}

// Each gap a box's cohere says is named once, whichever project holds it, and a field that says nothing is none.
func TestABoxNamesEachGapOnce(test *testing.T) {
	test.Parallel()
	const output = `{"kind":"summary","gaps":{"withheld":2,"crashedFiles":0,"held":null}}` + "\n" +
		`{"kind":"finding","gaps":{"other":1}}` + "\n" +
		`{"kind":"summary","gaps":{"withheld":1,"unchecked":["a"]}}` + "\n"
	if gaps := submitBoxGaps([]byte(output)); !slices.Equal(gaps, []string{"withheld", "unchecked"}) {
		test.Errorf("the gaps are %q", gaps)
	}
}

// A red is said before anything replaces it, then stands while main does: the same line says it again. Once main has
// moved it asks again, as --again does at once, and every red the head had is named, on the ask and in the body of the
// pull request a green opens, so a flake is never washed away.
func TestSubmitAsksAgainAfterARedItHasSaid(test *testing.T) {
	test.Parallel()
	const red = `{"state":"Ended","outcome":"Exit","exit":1}`
	fixture := newSubmitBoxFixture(test)
	fixture.submit()
	fixture.plant("job.json", red)
	fixture.plant("job.log", "FAIL TestPlanted\n")
	other := fixture.worktree("b")
	fixture.commitOn(other, map[string]string{"moved.txt": "moved\n"}, fixtureSubject("main moves"))
	fixture.git(other, "push", "-q", "origin", "HEAD:main")
	for _, row := range []struct {
		name string
		more []string
		exit int
		asks int
	}{
		{"the first read of a red, main moved already", nil, 1, 1},
		{"main moved since, in a dry run", []string{"--dry-run"}, 1, 1},
		{"main moved since", nil, submitNotYet, 2},
		{"the second red", nil, 1, 2},
		{"main where it was", nil, 1, 2},
		{"--again", []string{submitAgainFlag}, submitNotYet, 3},
	} {
		ran := fixture.submit(row.more...)
		if ran.exit != row.exit || len(fixture.asked()) != row.asks {
			test.Fatalf("%s: exit %d after %d asks, want %d after %d:\n%s\n%s", row.name, ran.exit,
				len(fixture.asked()), row.exit, row.asks, ran.output, ran.errors)
		}
		if row.exit == 1 && !strings.Contains(ran.errors, "with "+submitAgainFlag+" now") {
			test.Errorf("%s: the red doesn't say how to ask again:\n%s", row.name, ran.errors)
		}
	}
	fixture.green(fixture.merge())
	ran := fixture.submit()
	called := fixture.ghCalled()
	want := "This head was red before, on " + submitBoxJob + ", " + submitBoxJob + "."
	if ran.exit != 0 || len(called) == 0 || !strings.Contains(called[len(called)-1], want) {
		test.Errorf("exit %d, and the body doesn't say %q:\n%q\n%s", ran.exit, want, called, ran.errors)
	}
}
