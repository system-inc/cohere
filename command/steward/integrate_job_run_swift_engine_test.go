//go:build unix

package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/testing/executable_testing"
)

// The account names each cohere-swift the tests built, a binary in the job's layer that wasn't there before them, and
// whether the runner's shared folder holds it (#9b9d4x3, the -race shard's 236 s): one the folder doesn't hold, and one
// it does, which never looked or never matched, each by name. A binary in the layer before the tests is no build of
// theirs. A runner that names a shared folder and no layer, a cache the job's kind owns, has a build left in the shared
// folder itself, which the account reads there (#qh6knrt), and a runner that names neither has nothing to read.
func TestAnIntegrateJobSaysEachSwiftEngineItsTestsBuilt(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name, built, want string
	}{
		{"a key the shared folder lacks", "cohere-swift-darwin-arm64-new", "the shared folder doesn't hold it"},
		{"a key the layer held, built again", "cohere-swift-darwin-arm64-before", "the shared folder doesn't hold it"},
		{"a key the shared folder holds", "cohere-swift-darwin-arm64-held", "the shared folder holds it, so this " +
			"build never looked or never matched"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
			shared, layer := test.TempDir(), test.TempDir()
			writeFixtureFile(test, filepath.Join(shared, "cohere-swift-darwin-arm64-held"), "held\n")
			writeFixtureFile(test, filepath.Join(shared, "cohere-swift-darwin-arm64-held.sha256"), "sum\n")
			writeFixtureFile(test, filepath.Join(layer, "cohere-swift-darwin-arm64-before"), "before\n")
			// Older than the tests, so a build that writes it again during them is newer.
			old := time.Now().Add(-time.Hour)
			if timesError := os.Chtimes(filepath.Join(layer, "cohere-swift-darwin-arm64-before"), old,
				old); timesError != nil {
				test.Fatal(timesError)
			}
			fixture.reply("tests.builds", filepath.Join(layer, row.built))
			ran := fixture.integrateJob(fixture.merged(), "LOOM_CACHE_SWIFT_SHARED="+shared,
				"LOOM_CACHE_SWIFT_LAYER="+layer)
			if ran.exit != 0 {
				test.Fatalf("the integrate job exited %d:\n%s", ran.exit, ran.errors)
			}
			said := regexp.MustCompile(`(?m)^`+regexp.QuoteMeta(integrateJobAccount+"swift engine ")+`.* the tests.*$`).
				FindAllString(ran.errors, -1)
			want := regexp.MustCompile(`^` + regexp.QuoteMeta(integrateJobAccount+"swift engine built "+row.built+
				", finished ") + `-?[0-9]+\.[0-9]s into the tests, ` + regexp.QuoteMeta(row.want) + `$`)
			if len(said) != 1 || !want.MatchString(said[0]) {
				test.Errorf("the account says %q, want one line matching %s:\n%s", said, want, ran.errors)
			}
		})
	}
	// A shared folder the job's kind owns, with no layer: a build is left in the shared folder, as a new name or over
	// an entry there before the tests, which the build found it couldn't use.
	for _, row := range []struct {
		name, built, want string
	}{
		{"a shared folder the job's kind owns, a new key", "cohere-swift-darwin-arm64-new",
			"left in the shared folder, which held none of its name before the tests"},
		{"a shared folder the job's kind owns, an entry built over", "cohere-swift-darwin-arm64-held",
			"written again in the shared folder, over the one there before the tests"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
			shared := test.TempDir()
			writeFixtureFile(test, filepath.Join(shared, "cohere-swift-darwin-arm64-held"), "held\n")
			old := time.Now().Add(-time.Hour)
			if timesError := os.Chtimes(filepath.Join(shared, "cohere-swift-darwin-arm64-held"), old,
				old); timesError != nil {
				test.Fatal(timesError)
			}
			fixture.reply("tests.builds", filepath.Join(shared, row.built))
			ran := fixture.integrateJob(fixture.merged(), "LOOM_CACHE_SWIFT_SHARED="+shared)
			if ran.exit != 0 {
				test.Fatalf("the integrate job exited %d:\n%s", ran.exit, ran.errors)
			}
			said := regexp.MustCompile(`(?m)^`+regexp.QuoteMeta(integrateJobAccount+"swift engine ")+`.* the tests.*$`).
				FindAllString(ran.errors, -1)
			want := regexp.MustCompile(`^` + regexp.QuoteMeta(integrateJobAccount+"swift engine built "+row.built+
				", finished ") + `-?[0-9]+\.[0-9]s into the tests, ` + regexp.QuoteMeta(row.want) + `$`)
			if len(said) != 1 || !want.MatchString(said[0]) {
				test.Errorf("the account says %q, want one line matching %s:\n%s", said, want, ran.errors)
			}
		})
	}
	// An engine the tests took from that folder is marked used, which moves its time and is no build.
	test.Run("a shared folder the job's kind owns, an entry taken and marked used", func(test *testing.T) {
		test.Parallel()
		fixture := newIntegrateJobFixture(test)
		fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
		shared := test.TempDir()
		held := filepath.Join(shared, "cohere-swift-darwin-arm64-held")
		writeFixtureFile(test, held, "held\n")
		old := time.Now().Add(-72 * time.Hour).Truncate(time.Second)
		if timesError := os.Chtimes(held, old, old); timesError != nil {
			test.Fatal(timesError)
		}
		fixture.reply("tests.marks", held)
		ran := fixture.integrateJob(fixture.merged(), "LOOM_CACHE_SWIFT_SHARED="+shared)
		if information, statError := os.Stat(held); statError != nil || !information.ModTime().After(old) {
			test.Fatalf("the tests left the engine's time as it was, so nothing was marked: %v", statError)
		}
		if ran.exit != 0 || !strings.Contains(ran.errors, integrateJobAccount+"swift engine built none during the "+
			"tests: each came from the shared folder or the cache\n") {
			test.Errorf("a job whose tests took an engine exited %d and said:\n%s", ran.exit, ran.errors)
		}
	})
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	ran := fixture.integrateJob(fixture.merged())
	if ran.exit != 0 || !strings.Contains(ran.errors, integrateJobAccount+"swift engine not read: the runner names "+
		"no shared folder and no layer\n") {
		test.Errorf("a job with no folder exited %d and said:\n%s", ran.exit, ran.errors)
	}
}

// The self-check's cohere compiles cohere-swift when a change moved what Swift is built from, which no record of its
// run says, so the account names the binary it left in the shared folder and the seconds into the self-check it was
// finished (#xxs53kc, 190 s of J-rhv9vmg's 228 with no name). One that took its engine from the folder says it built
// none, and one that refuses still says what it built, since its seconds went there all the same.
func TestAnIntegrateJobSaysTheSwiftEngineItsSelfCheckBuilt(test *testing.T) {
	test.Parallel()
	const name = "cohere-swift-darwin-arm64-new"
	const passes = `{"kind":"summary","schemaVersion":1,"label":".","language":"Go","verdict":"pass",` +
		`"seconds":0.25,"typeErrors":0,"findings":0,"gaps":{}}`
	for _, row := range []struct {
		name, records string
		builds        bool
		exit          int
		want          string
	}{
		{"one it built", passes, true, 0, `swift engine built ` + name + `, finished [1-9][0-9]*\.[0-9]s into the ` +
			`self-check, left in the shared folder, which held none of its name before the self-check`},
		{"none", passes, false, 0, `swift engine built none during the self-check: each came from the shared folder ` +
			`or the cache`},
		{"one it built, and refused", strings.Replace(passes, `"pass"`, `"fail"`, 1), true, 1, `swift engine built ` +
			name + `, finished [1-9][0-9]*\.[0-9]s into the self-check, left in the shared folder, which held none ` +
			`of its name before the self-check`},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
			shared, cohere := test.TempDir(), filepath.Join(test.TempDir(), "cohere")
			// A second passes before it is finished, as a compile's would, so the account's seconds are this run's.
			compiles := "sleep 1\n"
			if row.builds {
				compiles += "echo built > " + shellQuoted(filepath.Join(shared, name)) + "\n"
			}
			if writeError := executable_testing.WriteFile(cohere, []byte("#!/bin/sh\n"+compiles+"echo "+
				shellQuoted(row.records)+"\n"), 0o755); writeError != nil {
				test.Fatal(writeError)
			}
			ran := fixture.integrateJob(fixture.merged(), "LOOM_CACHE_SWIFT_SHARED="+shared,
				gateCohereVariable+"="+cohere)
			if ran.exit != row.exit {
				test.Fatalf("the integrate job exited %d, want %d:\n%s", ran.exit, row.exit, ran.errors)
			}
			said := regexp.MustCompile(`(?m)^`+regexp.QuoteMeta(integrateJobAccount)+`swift engine .*self-check.*$`).
				FindAllString(ran.errors, -1)
			want := regexp.MustCompile(`^` + regexp.QuoteMeta(integrateJobAccount) + row.want + `$`)
			if len(said) != 1 || !want.MatchString(said[0]) {
				test.Errorf("the account says %q, want one line matching %s:\n%s", said, want, ran.errors)
			}
		})
	}
}
