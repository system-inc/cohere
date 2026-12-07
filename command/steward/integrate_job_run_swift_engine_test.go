//go:build unix

package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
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
			fixture.reply("tests.grows", filepath.Join(layer, row.built))
			ran := fixture.integrateJob(fixture.merged(), "LOOM_CACHE_SWIFT_SHARED="+shared,
				"LOOM_CACHE_SWIFT_LAYER="+layer)
			if ran.exit != 0 {
				test.Fatalf("the integrate job exited %d:\n%s", ran.exit, ran.errors)
			}
			said := regexp.MustCompile(`(?m)^`+regexp.QuoteMeta(integrateJobAccount+"swift engine built ")+`.*$`).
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
			fixture.reply("tests.grows", filepath.Join(shared, row.built))
			ran := fixture.integrateJob(fixture.merged(), "LOOM_CACHE_SWIFT_SHARED="+shared)
			if ran.exit != 0 {
				test.Fatalf("the integrate job exited %d:\n%s", ran.exit, ran.errors)
			}
			said := regexp.MustCompile(`(?m)^`+regexp.QuoteMeta(integrateJobAccount+"swift engine ")+`.*$`).
				FindAllString(ran.errors, -1)
			want := regexp.MustCompile(`^` + regexp.QuoteMeta(integrateJobAccount+"swift engine built "+row.built+
				", finished ") + `-?[0-9]+\.[0-9]s into the tests, ` + regexp.QuoteMeta(row.want) + `$`)
			if len(said) != 1 || !want.MatchString(said[0]) {
				test.Errorf("the account says %q, want one line matching %s:\n%s", said, want, ran.errors)
			}
		})
	}
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	ran := fixture.integrateJob(fixture.merged())
	if ran.exit != 0 || !strings.Contains(ran.errors, integrateJobAccount+"swift engine not read: the runner names "+
		"no shared folder and no layer\n") {
		test.Errorf("a job with no folder exited %d and said:\n%s", ran.exit, ran.errors)
	}
}
