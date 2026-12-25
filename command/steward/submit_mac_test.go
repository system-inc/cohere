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
	"github.com/system-inc/cohere/internal/testing/needs"
	"github.com/system-inc/cohere/internal/testing/tagged_tests"
	"github.com/system-inc/steward-go/source/gotest"
)

// steward submit's Mac (submit_mac.go, #b5kq158): asked beside the box for the packages a change touches, refusing on
// its red, and holding nothing when it never came.

// A Mac's red refuses, naming the test, while the box still runs and after the box is green, and stands until the head
// is asked for again, of both. The pull request a later green opens names it.
func TestSubmitRefusesOnAMacsRed(test *testing.T) {
	test.Parallel()
	const running = `{"state":"Running","outcome":null,"exit":null}`
	const green = `{"state":"Ended","outcome":"Exit","exit":0}`
	fixture := newSubmitBoxFixture(test)
	first := fixture.submit()
	merge := fixture.merge()
	// The fixture's change touches both packages.
	want := submitOnMacFlag + " " + merge + " alpha internal/driver --kind mac-proof --task " + fixtureTask + " "
	if asked := fixture.macAsked(); len(asked) != 1 || !strings.Contains(asked[0], want) ||
		!strings.HasSuffix(asked[0], " --ceiling 20m") {
		test.Fatalf("a Mac wasn't asked for the change's tests at the box's merge: %q", asked)
	}
	if !strings.Contains(first.output, submitMacJob+" runs the tests of alpha, internal/driver on a Mac") {
		test.Errorf("the first submit doesn't name the Mac's job:\n%s", first.output)
	}
	fixture.plant("mac.json", `{"state":"Ended","outcome":"Exit","exit":1}`)
	fixture.plant("mac.log", "FAIL example.com/fixture/alpha TestOnlyAMacShows\nno such processor\n")
	fixture.plant("job.log", submitBoxPassed(merge)+"\n")
	for _, row := range []struct {
		name string
		job  string
		more []string
		exit int
		asks int
	}{
		{"the box still running", running, nil, 1, 1},
		{"the box green", green, nil, 1, 1},
		{"the box lost with its machine", `{"state":"Ended","outcome":"Infrastructure","exit":null}`, nil, 1, 1},
		{"--again", green, []string{submitAgainFlag}, submitNotYet, 2},
	} {
		fixture.plant("job.json", row.job)
		ran := fixture.submit(row.more...)
		if ran.exit != row.exit || len(fixture.asked()) != row.asks || len(fixture.macAsked()) != row.asks {
			test.Fatalf("%s: exit %d after %d and %d asks, want %d after %d of each:\n%s\n%s", row.name, ran.exit,
				len(fixture.asked()), len(fixture.macAsked()), row.exit, row.asks, ran.output, ran.errors)
		}
		if row.exit == 1 && (!strings.Contains(ran.errors, "TestOnlyAMacShows") ||
			!strings.Contains(ran.errors, submitMacJob+" failed on a Mac") ||
			strings.Contains(ran.errors, submitBoxJob+" failed")) {
			test.Errorf("%s: the red isn't the Mac's alone, naming its test:\n%s", row.name, ran.errors)
		}
	}
	if fixture.ghCalled() != nil {
		test.Fatal("a pull request opened on a Mac's red")
	}
	merge = fixture.merge()
	fixture.green(merge)
	fixture.plant("mac.json", green)
	fixture.plant("mac.log", submitBoxMarker+"the tests of alpha: passed, 1 test binaries\n"+submitBoxPassed(merge)+
		"\n")
	ran := fixture.submit()
	called := fixture.ghCalled()
	if ran.exit != 0 || len(called) == 0 {
		test.Fatalf("both green, and submit exited %d:\n%s\n%s", ran.exit, ran.output, ran.errors)
	}
	for _, want := range []string{"This head was red before, on " + submitMacJob + ".",
		"- on a Mac, by " + submitMacJob + ", the tests of alpha: passed, 1 test binaries\n"} {
		if !strings.Contains(called[len(called)-1], want) {
			test.Errorf("the body doesn't say %q:\n%s", want, called[len(called)-1])
		}
	}
}

// With the box green, a Mac that hasn't started, gave no verdict or was never asked holds nothing: the pull request
// opens and says that no Mac ran the tests, and why. One that has started is waited for, and one that ended well
// without saying so of this merge is a red.
func TestSubmitNeverWaitsForAMacThatDoesNotCome(test *testing.T) {
	test.Parallel()
	const missing = "**no Mac ran the tests of alpha, internal/driver**"
	for name, row := range map[string]struct {
		job, log string
		refused  string
		exit     int
		says     []string
	}{
		"still in line": {`{"state":"Queued"}`, "", "", 0, []string{missing, submitMacJob + " is still in line for " +
			"one, and its ending lands on the task"}},
		"stopped at its ceiling": {`{"state":"Ended","outcome":"Exit","exit":143,"outcomeWhy":"its ceiling came"}`, "",
			"", 0, []string{missing, submitMacJob + " ended with no verdict: its ceiling came"}},
		"lost with its machine": {`{"state":"Ended","outcome":"Infrastructure","exit":null}`, "", "", 0,
			[]string{missing, submitMacJob + " ended with no verdict"}},
		"a Mac that lacks the tools": {`{"state":"Ended","outcome":"Exit","exit":3}`, "noise\nplanted lack\n", "", 0,
			[]string{missing, "planted lack"}},
		"refused by Loom": {"", "", "planted refusal\n", 0, []string{missing, "planted refusal"}},
		"running":         {`{"state":"Running"}`, "", "", submitNotYet, []string{submitMacJob + " is still running"}},
		"placed":          {`{"state":"Placed"}`, "", "", submitNotYet, []string{submitMacJob + " is still running"}},
		"a green over another merge": {`{"state":"Ended","outcome":"Exit","exit":0}`,
			submitBoxPassed("0000") + "\n", "", 1, []string{"never said every check passed"}},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			fixture := newSubmitBoxFixture(test)
			if row.refused != "" {
				fixture.plant("mac-refused", row.refused)
			}
			if first := fixture.submit(); first.exit != submitNotYet {
				test.Fatalf("the first submit exited %d:\n%s\n%s", first.exit, first.output, first.errors)
			}
			fixture.green(fixture.merge())
			fixture.plant("mac.json", row.job)
			fixture.plant("mac.log", row.log)
			ran := fixture.submit()
			said := ran.output + ran.errors
			called := fixture.ghCalled()
			if ran.exit != row.exit || (called != nil) != (row.exit == 0) {
				test.Fatalf("submit exited %d, want %d, and ran gh %q:\n%s", ran.exit, row.exit, called, said)
			}
			for _, want := range row.says {
				if !strings.Contains(said, want) || called != nil && !strings.Contains(called[len(called)-1], want) {
					test.Errorf("%q isn't said, or isn't in the body:\n%s\n%q", want, said, called)
				}
			}
			if len(fixture.asked()) != 1 {
				test.Errorf("%d boxes were asked", len(fixture.asked()))
			}
		})
	}
}

// A record from before a Mac was asked reads as one no Mac was asked for.
func TestARecordWithNoMacHoldsNothing(test *testing.T) {
	test.Parallel()
	answer, readError := submitMacRead(submitLoom{checkout: test.TempDir()}, submitBoxRecord{Job: submitBoxJob})
	if readError != nil || answer.state != submitBoxUnavailable || !slices.Equal(submitMacLines(answer),
		[]string{"no Mac ran a test of this: none was asked for this head"}) {
		test.Errorf("%+v (%v), saying %q", answer, readError, submitMacLines(answer))
	}
}

// The packages a Mac tests are those whose own files the change touches: a Go file's folder, and the nearest one above
// any other file, but never the root's for a file that isn't Go. A folder with no test a Mac compiles, one in no module
// of ours and one the change deleted are none.
func TestSubmitMacPackages(test *testing.T) {
	test.Parallel()
	tree := test.TempDir()
	const tests = "package a\n"
	for file, contents := range map[string]string{
		"go.mod":                       "module example.com/fixture\n\ngo 1.27\n",
		"root_test.go":                 tests,
		"CHANGELOG.md":                 "# Changes\n",
		"testdata/a.go":                tests,
		"one/one_test.go":              tests,
		"one/testdata/deep/a.go":       tests,
		"one/data/page.json":           "{}\n",
		"one/two/two.go":               tests,
		"linux/a_linux_test.go":        tests,
		"mac/a_darwin_test.go":         tests,
		"apart/go.mod":                 "module example.com/apart\n\ngo 1.27\n",
		"apart/apart_test.go":          tests,
		"documentation/generated/a.md": "# A\n",
	} {
		place := filepath.Join(tree, file)
		if writeError := errors.Join(os.MkdirAll(filepath.Dir(place), 0o755),
			os.WriteFile(place, []byte(contents), 0o644)); writeError != nil {
			test.Fatal(writeError)
		}
	}
	commitTree(test, tree)
	for name, row := range map[string]struct{ changed, want []string }{
		"Go files, once each": {[]string{"one/one.go", "one/one_test.go", "mac/a.go"}, []string{"mac", "one"}},
		"the root's own":      {[]string{"root.go"}, []string{"."}},
		"a fixture":           {[]string{"one/testdata/deep/a.go"}, []string{"one"}},
		"what one embeds":     {[]string{"one/data/page.json"}, []string{"one"}},
		"nothing of Go's":     {[]string{"CHANGELOG.md", "documentation/generated/a.md", "testdata/a.go"}, []string{}},
		"no test, a deleted folder, no test on a Mac, another module": {[]string{"one/two/two.go", "gone/gone.go",
			"linux/a.go", "apart/apart.go"}, []string{}},
	} {
		packages, packagesError := submitMacPackages(tree, row.changed)
		if packagesError != nil || !slices.Equal(packages, row.want) {
			test.Errorf("%s: %q (%v), want %q", name, packages, packagesError, row.want)
		}
	}
}

// A red on a Mac whose disk filled is no verdict, since a full disk fails whatever writes next, and any other red is
// one, a go that failed after every test it told of had passed among them.
func TestAMacWithAFullDiskJudgesNothing(test *testing.T) {
	test.Parallel()
	fixture := newSubmitFixture(test)
	merge := strings.Repeat("a", 40)
	for name, row := range map[string]struct {
		says string
		ends string
		exit int
	}{
		"a full disk":            {"open /tmp/x: no space left on device", "fail", submitBoxNoVerdict},
		"a red":                  {"planted: it fails", "fail", 1},
		"a go that failed alone": {"", "pass", 1},
	} {
		directory := test.TempDir()
		script := "#!/bin/sh\ncat <<'SAID'\n" +
			`{"Action":"output","Package":"alpha","Test":"TestA","Output":"` + row.says + `\n"}` + "\n" +
			`{"Action":"` + row.ends + `","Package":"alpha","Test":"TestA"}` + "\n" +
			`{"Action":"` + row.ends + `","Package":"alpha"}` + "\nSAID\nexit 1\n"
		if writeError := executable_testing.WriteFile(filepath.Join(directory, "go"), []byte(script),
			0o755); writeError != nil {
			test.Fatal(writeError)
		}
		ran := fixture.submit([]string{integrateJobCommitVariable + "=" + merge,
			"PATH=" + directory + string(os.PathListSeparator) + fixture.path}, submitOnMacFlag, merge, "alpha")
		if ran.exit != row.exit || !strings.Contains(ran.output, row.says) {
			test.Errorf("%s: exit %d, want %d, with the tests' own words:\n%s\n%s", name, ran.exit, row.exit,
				ran.output, ran.errors)
		}
	}
}

// A run that failed by go's limit alone gives no verdict, and names each package it stopped and what was running then,
// for how long, so a hang can be told. A test that failed beside it, or a package that failed another way, is a red.
func TestAMacOutOfTimeJudgesNothing(test *testing.T) {
	test.Parallel()
	const slow = `{"Action":"output","Package":"slow","Test":"TestA","Output":"panic: test timed out after 12m0s\n"}` +
		"\n" + `{"Action":"output","Package":"slow","Test":"TestA","Output":"\trunning tests:\n"}` + "\n" +
		`{"Action":"output","Package":"slow","Test":"TestA","Output":"\t\tTestA (11m58s)\n"}` + "\n" +
		`{"Action":"output","Package":"slow","Test":"TestA","Output":"\t\tTestB/deep (3.5s)\n"}` + "\n" +
		`{"Action":"output","Package":"slow","Test":"TestA","Output":"\t\tTestC (1s)\n"}` + "\n" +
		`{"Action":"output","Package":"slow","Test":"TestA","Output":"\t\tTestD (1s)\n"}` + "\n" +
		`{"Action":"output","Package":"slow","Test":"TestA","Output":"goroutine 7 [chan receive]:\n"}` + "\n" +
		`{"Action":"fail","Package":"slow"}` + "\n"
	const passed = `{"Action":"pass","Package":"quick"}` + "\n"
	const failed = `{"Action":"fail","Package":"other","Test":"TestPlanted"}` + "\n" +
		`{"Action":"fail","Package":"other"}` + "\n"
	const failedFirst = `{"Action":"fail","Package":"slow","Test":"TestPlanted"}` + "\n"
	const unbuilt = `{"Action":"fail","Package":"unbuilt"}` + "\n"
	const stopped = "go's limit of 12m stopped slow while TestA (11m58s), TestB/deep (3.5s), TestC (1s) and 1 more ran"
	for name, row := range map[string]struct {
		runs []string
		code int
		note string
	}{
		"the limit alone":                  {[]string{passed + slow}, submitBoxNoVerdict, stopped},
		"the limit in one run of two":      {[]string{passed, slow}, submitBoxNoVerdict, stopped},
		"a test that failed beside it":     {[]string{slow + failed}, 1, "other TestPlanted"},
		"a test that failed before it":     {[]string{failedFirst + slow}, 1, "slow TestPlanted"},
		"a test that failed in another":    {[]string{slow, failed}, 1, "other TestPlanted"},
		"a package that failed beside it":  {[]string{slow + unbuilt}, 1, "with no test named"},
		"a package that failed in another": {[]string{unbuilt, slow}, 1, "with no test named"},
	} {
		testing := &submitBoxTests{}
		for _, output := range row.runs {
			run := &submitBoxTestRun{isEnded: true, endError: errors.New("exit status 1")}
			run.output.WriteString(output)
			testing.runs = append(testing.runs, run)
		}
		if row.runs[0] == passed {
			testing.runs[0].endError = nil
		}
		var said strings.Builder
		code, note, _ := submitMacEnd(testing, &said)
		if code != row.code || !strings.HasPrefix(note, row.note) {
			test.Errorf("%s: exit %d noting %q, want %d noting %q", name, code, note, row.code, row.note)
		}
	}
}

// commitTree makes tree a repository of one commit holding all of it.
func commitTree(test *testing.T, tree string) {
	test.Helper()
	for _, arguments := range [][]string{{"init", "--quiet"}, {"add", "."}, {"-c", "user.name=test", "-c",
		"user.email=test@test.invalid", "commit", "--quiet", "--message", "planted"}} {
		if _, gitError := gitOutput(tree, arguments...); gitError != nil {
			test.Fatal(gitError)
		}
	}
}

// A Mac's run says each test that skipped itself with its reason, those a build tag holds and those no gate runs among
// them, and names what failed. It runs under -short, so a test that builds for minutes skips, and it runs nothing of a
// package or a row it wasn't asked about. It says the same of a package it runs in shards.
func TestAMacsRunSaysWhatSkippedAndWhy(test *testing.T) {
	test.Parallel()
	const skips = "package probe\n\nimport \"testing\"\n\n" +
		"func TestLong(test *testing.T) {\n\tif testing.Short() {\n\t\ttest.Skip(\"builds for minutes\")\n\t}\n" +
		"\ttest.Fatal(\"it ran whole\")\n}\n\n" +
		"func TestSilent(test *testing.T) { test.SkipNow() }\n\n" +
		"func TestAsked(test *testing.T) { test.Skip(\"" + needs.OptInPhrase + "PLANTED set: it measures\") }\n"
	const apart = "package apart\n\nimport \"testing\"\n\n" +
		"func TestApart(test *testing.T) { test.Fatal(\"it wasn't asked for\") }\n"
	const tagged = "//go:build mytag\n\npackage probe\n\nimport \"testing\"\n\n" +
		"func TestTagged(test *testing.T) { %s }\n"
	probe := []gotest.ShardRow{{Package: "example.com/fixture/probe", Shards: 2}}
	for name, row := range map[string]struct {
		body   string
		shards []gotest.ShardRow
		code   int
		note   string
		said   string
	}{
		"a green":           {`test.Log("first"); test.Skip("no terminal here")`, nil, 0, "2 test binaries on ", ""},
		"a green in shards": {`test.Log("first"); test.Skip("no terminal here")`, probe, 0, "2 test binaries on ", ""},
		"a red":             {`test.Fatal("planted")`, nil, 1, "example.com/fixture/probe TestTagged", "planted"},
		"a red in shards":   {`test.Fatal("planted")`, probe, 1, "example.com/fixture/probe TestTagged", "planted"},
	} {
		tree := test.TempDir()
		for file, contents := range map[string]string{
			"go.mod":               "module example.com/fixture\n\ngo 1.27\n",
			"probe/skips_test.go":  skips,
			"probe/tagged_test.go": fmt.Sprintf(tagged, row.body),
			"apart/apart_test.go":  apart,
			"apart/tagged_test.go": strings.Replace(fmt.Sprintf(tagged, `test.Fatal("nor was it")`), "probe", "apart",
				1),
		} {
			place := filepath.Join(tree, file)
			if writeError := errors.Join(os.MkdirAll(filepath.Dir(place), 0o755),
				os.WriteFile(place, []byte(contents), 0o644)); writeError != nil {
				test.Fatal(writeError)
			}
		}
		testing := startSubmitMacTests(tree, []string{"probe"}, os.Environ(),
			[]tagged_tests.Row{{Directory: "probe", Tag: "mytag"}, {Directory: "apart", Tag: "mytag"}}, row.shards)
		for _, run := range testing.runs {
			if !run.isEnded {
				test.Errorf("%s: a run was left going beside the next, and both write to one disk", name)
			}
		}
		var said strings.Builder
		code, note, skipped := submitMacEnd(testing, &said)
		if code != row.code || !strings.Contains(note, row.note) || !strings.Contains(said.String(), row.said) {
			test.Errorf("%s: exit %d noting %q, want %d noting %q:\n%s", name, code, note, row.code, row.note,
				said.String())
		}
		want := []string{
			"not run there, skipped by the test itself, TestLong (example.com/fixture/probe): builds for minutes",
			"not run there, skipped by the test itself, TestSilent (example.com/fixture/probe): it says no reason",
			"not run there, skipped by the test itself, TestAsked (example.com/fixture/probe): " + needs.OptInPhrase +
				"PLANTED set: it measures",
		}
		if row.code == 0 {
			// By reason, in order.
			want = slices.Insert(want, 2, "not run there, skipped by the test itself, TestTagged "+
				"(example.com/fixture/probe): no terminal here")
		}
		if !slices.Equal(skipped, want) {
			test.Errorf("%s: the skips are\n%s\nwant\n%s", name, strings.Join(skipped, "\n"), strings.Join(want, "\n"))
		}
	}
}

// macShardRun is the tests a shard's go test was asked to run, as shardGo recorded its call.
var macShardRun = regexp.MustCompile(` -run \^\((.*)\)\$ (\S+) GOMAXPROCS=(\S+)$`)

// A Mac runs a package that has a row in the shard table in its shards, side by side and sharing the cores, and each of
// its tests in one of them; every other package in one go test, as it always has, and one run after another. What a
// person reads is what one go test would have said: a test that failed in a shard is a red naming it, and one that met
// go's limit is no verdict and is named, unless anything failed another way, in its own shard or another. A listed test
// that no shard ran, a shard that failed with no word and a package that doesn't build are none of them a pass.
func TestAMacRunsATabledPackageInShards(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the shards run by a bash script")
	const checker = "example.com/module/checker"
	const beta = "example.com/module/beta"
	shards, shardsError := shardRows(checker + " 4 TestTwo+TestSix darwin:TestNine linux:TestElsewhere\n" + beta +
		" 2\nexample.com/module/unasked 2")
	if shardsError != nil {
		test.Fatal(shardsError)
	}
	const limit = "go's limit of 12m stopped " + checker + " while TestSix (11m58s) ran, so"
	for name, row := range map[string]struct {
		planted []string
		code    int
		note    string
		said    string
	}{
		"every test passes": {nil, 0, "3 test binaries on ", ""},
		"a test fails": {[]string{"SHARD_FAILS=TestSix"}, 1, checker + " TestSix",
			"FAIL " + checker + " TestSix\n"},
		"a test hangs":         {[]string{"SHARD_HANGS=TestSix"}, submitBoxNoVerdict, limit, "TestSix (11m58s)"},
		"one hangs, one fails": {[]string{"SHARD_HANGS=TestSix", "SHARD_FAILS=TestNine"}, 1, checker + " TestNine", ""},
		"one hangs, a shard dies": {[]string{"SHARD_HANGS=TestSix", "SHARD_DIES=TestNine"}, 1, "with no test named",
			"FAIL " + checker + "\n"},
		"no shard runs a test": {[]string{"SHARD_MISSES=TestSix"}, 1, "with no test named",
			"FAIL TestSix (" + checker + ") ended 0 times across its shards"},
		"a shard runs no test": {[]string{"SHARD_MISSES=TestNine"}, 1, "with no test named",
			"FAIL TestNine (" + checker + ") ended 0 times across its shards"},
		"a shard's go fails alone": {[]string{"SHARD_EXITS=1"}, 1, "with no test named", ""},
		"it doesn't build":         {[]string{"SHARD_LIST_FAILS=1", "SHARD_EXITS=1"}, 1, "with no test named", ""},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			stand, tree := test.TempDir(), test.TempDir()
			if writeError := executable_testing.WriteFile(filepath.Join(stand, "go"), []byte(shardGo),
				0o755); writeError != nil {
				test.Fatal(writeError)
			}
			writeFixtureFile(test, filepath.Join(tree, "go.mod"), "module example.com/module\n\ngo 1.27\n")
			// The one go test of the other packages is this test's own go's, since a command is found on the path of
			// the process that starts it, and the shards' is the stand-in, found on the path they are handed.
			writeFixtureFile(test, filepath.Join(tree, "plain", "plain_test.go"),
				"package plain\n\nimport \"testing\"\n\nfunc TestPlain(test *testing.T) {}\n")
			calls := filepath.Join(test.TempDir(), "calls")
			testing := startSubmitMacTests(tree, []string{"beta", "checker", "plain"}, slices.Concat(os.Environ(),
				[]string{"PATH=" + stand + ":/usr/bin:/bin", "TMPDIR=" + test.TempDir(), "SHARD_CALLS=" + calls,
					"SHARD_STARTED=" + test.TempDir(), "SHARD_EXPECTED=2", boxCoreBudgetVariable + "="},
				row.planted), nil, shards)
			if ran := testing.runs[0]; len(testing.runs) != 3 || !ran.isEnded || ran.endError != nil ||
				!slices.Equal(ran.command.Args, []string{"go", "test", "-json", "-short", "-timeout",
					submitMacTestsMost, "./plain"}) {
				test.Fatalf("%d runs, and the package with no row ran first as %q (%v):\n%s", len(testing.runs),
					ran.command.Args, ran.endError, ran.output.String())
			}
			var said strings.Builder
			code, note, _ := submitMacEnd(testing, &said)
			if code != row.code || !strings.HasPrefix(note, row.note) || !strings.Contains(said.String(), row.said) {
				test.Errorf("exit %d noting %q, want %d noting %q and saying %q:\n%s", code, note, row.code, row.note,
					row.said, said.String())
			}
			if strings.Contains(said.String(), boxShardListingMarker) {
				test.Errorf("a person reads the name of every test:\n%s", said.String())
			}
			if row.planted != nil {
				return
			}
			// ran is each package's shards, a shard's tests in order, and turns the packages as their runs came.
			ran, turns := map[string][]string{}, []string{}
			for call := range strings.SplitSeq(strings.TrimSpace(string(readMaybeMissing(test, calls))), "\n") {
				found := macShardRun.FindStringSubmatch(call)
				switch {
				case strings.Contains(call, "waited alone"):
					test.Errorf("the shards ran one after another: %s", call)
				case !strings.Contains(call, " -short "):
					test.Errorf("a run isn't under -short: %s", call)
				case strings.Contains(call, " -list "):
					turns = append(turns, strings.Fields(call)[4])
				case !strings.Contains(call, " -timeout "+submitMacTestsMost+" "):
					test.Errorf("a run isn't bounded as a Mac's is: %s", call)
				case found == nil:
					test.Errorf("a package with a row ran whole: %s", call)
				default:
					ran[found[2]] = append(ran[found[2]], found[1])
					want := map[string]int{checker: max(macBoxCores()/4, 2), beta: max(macBoxCores()/2, 2)}[found[2]]
					if found[3] != fmt.Sprint(want) || turns[len(turns)-1] != found[2] {
						test.Errorf("a shard ran on %s threads after %q, want %d in its package's own turn: %s",
							found[3], turns, want, call)
					}
				}
			}
			if want := []string{beta, checker}; !slices.Equal(turns, want) {
				test.Errorf("the packages in shards came as %q, want %q", turns, want)
			}
			for importPath, want := range map[string][]string{
				// Both pins that hold on the stand-in's darwin, then the rest dealt in the listing's order.
				checker: {"TestTwo|TestSix", "TestNine", "TestOne|ExampleFive|TestEight|TestEleven",
					"TestFour|FuzzSeven|TestTen|TestTwelve"},
				beta: {"TestBetaOne|TestBetaThree", "TestBetaTwo|TestBetaFour"},
			} {
				// They start side by side, so their calls are in no order.
				if !slices.Equal(slices.Sorted(slices.Values(ran[importPath])), slices.Sorted(slices.Values(want))) {
					test.Errorf("the shards of %s ran %q, want %q", importPath, ran[importPath], want)
				}
			}
		})
	}
}

// A Mac whose tree isn't the merge asked about, by what Loom says of it, judges nothing, and neither does one told of
// no package. One whose tree is does, with no word asked of git.
func TestAMacJudgesOnlyTheMergeItWasAsked(test *testing.T) {
	test.Parallel()
	fixture := newSubmitFixture(test)
	merge := strings.Repeat("a", 40)
	for name, row := range map[string]struct {
		held     string
		packages []string
		judges   bool
	}{
		"another commit's tree": {strings.Repeat("b", 40), []string{"alpha"}, false},
		"a tree of no name":     {"", []string{"alpha"}, false},
		"no package":            {merge, nil, false},
		"the merge's tree":      {merge, []string{"alpha"}, true},
	} {
		ran := fixture.submit([]string{integrateJobCommitVariable + "=" + row.held},
			append([]string{submitOnMacFlag, merge}, row.packages...)...)
		isRefused := ran.exit == submitBoxNoVerdict && strings.HasPrefix(ran.output, submitBoxMarker+"no verdict: ")
		if isRefused == row.judges || row.judges && !strings.Contains(ran.output, "the tests of alpha: ") {
			test.Errorf("%s: exit %d saying %q, judged should be %t", name, ran.exit, ran.output, row.judges)
		}
	}
}
