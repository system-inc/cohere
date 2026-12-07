//go:build unix

package main

import (
	"strings"
	"testing"
)

// countsSharded is what the box prints of the command's two shards, after its listing, each in its own work directory
// under prefix, replayed `(cached)` as first and second say, then the job's step.
func countsSharded(prefix string, first bool, second bool) string {
	return strings.Join([]string{boxShardListingMarker + partsCommand + " TestOne TestTwo",
		boxShardMarker + "1 of 2 " + partsCommand + " 1s TestOne", partsWork(prefix + "-shard1"),
		partsPassed(partsCommand, first, "TestOne"),
		boxShardMarker + "2 of 2 " + partsCommand + " 1s TestTwo", partsWork(prefix + "-shard2"),
		partsPassed(partsCommand, second, "TestTwo"), boxStepMarker + "sharded:" + partsCommand + " 2"}, "\n")
}

// accountMissing is each of lines, an account line after integrateJobAccount, that errors doesn't hold whole.
func accountMissing(errors string, lines ...string) []string {
	missing := []string{}
	for _, line := range lines {
		if !strings.Contains(errors, "\n"+integrateJobAccount+line+"\n") {
			missing = append(missing, line)
		}
	}
	return missing
}

// A sharded package whose shard 1 replayed and shard 2 ran counts as ran, in the plain run and under -race alike: the
// packages lines count it, its ran line is said with the seconds of the shard that ran, and the report's run and
// replayed count it as run (#mcmxn9v). Read from the whole run, shard 1's `(cached)` counted it replayed and its ran
// line was never said.
func TestAShardThatRanCountsItsPackageAsRan(test *testing.T) {
	test.Parallel()
	fixture, kept := newPartsFixture(test)
	fixture.reply("tests.run", partsRun(partsSharded("go-build2", "go-build3"), partsWork("go-build4")+"\n"+
		partsPassed(partsAlpha, false)+"\n"+boxStepMarker+"race 1\n"+partsSharded("go-build5", "go-build6")))
	ran := fixture.integrateJob(fixture.merged(), kept)
	if ran.exit != 0 {
		test.Fatalf("the integrate job exited %d:\n%s", ran.exit, ran.errors)
	}
	if missing := accountMissing(ran.errors, "packages tests 2 ran, 0 replayed (cached)",
		"ran tests "+partsAlpha+" 1.0s", "ran tests "+partsCommand+" 1.0s",
		"packages -race 2 ran, 0 replayed (cached)", "ran -race "+partsAlpha+" 1.0s",
		"ran -race "+partsCommand+" 1.0s"); len(missing) > 0 {
		test.Errorf("the account doesn't say %q:\n%s", missing, ran.errors)
	}
	report, _ := readReportLine(test, ran.errors)
	if report.Packages == nil || report.Packages.Run != 2 || report.Packages.Replayed != 0 {
		test.Errorf("the report's packages are %+v, want 2 run and none replayed", report.Packages)
	}
	if report.Race == nil || report.Race.Run != 2 || report.Race.Replayed != 0 {
		test.Errorf("the report's race is %+v, want 2 run and none replayed", report.Race)
	}
}

// A sharded package whose every shard replayed still counts as replayed, and its ran line is never said; one whose
// every shard ran says the seconds of them all, summed, on its one ran line. Each timed part the box says is a `step
// box` line under the marker, the -race run's with `-race`, which Loom's job page reads (JobSteps.ts).
func TestAPackageReplaysOnlyWhenEveryPartReplayed(test *testing.T) {
	test.Parallel()
	fixture, kept := newPartsFixture(test)
	fixture.reply("tests.run", partsRun(countsSharded("plain", true, true), countsSharded("race", false, false)))
	ran := fixture.integrateJob(fixture.merged(), kept)
	if ran.exit != 0 {
		test.Fatalf("the integrate job exited %d:\n%s", ran.exit, ran.errors)
	}
	if missing := accountMissing(ran.errors, "packages tests 1 ran, 1 replayed (cached)",
		"ran tests "+partsAlpha+" 1.0s", "packages -race 1 ran, 0 replayed (cached)",
		"ran -race "+partsCommand+" 2.0s"); len(missing) > 0 {
		test.Errorf("the account doesn't say %q:\n%s", missing, ran.errors)
	}
	if strings.Contains(ran.errors, integrateJobAccount+"ran tests "+partsCommand+" ") {
		test.Errorf("the command, every shard of it replayed, is said to have run:\n%s", ran.errors)
	}
	for _, want := range []string{"step box tests 1s", "step box sharded:" + partsCommand + " 2s",
		"step box -race sharded:" + partsCommand + " 2s"} {
		if !strings.Contains(ran.errors, "\n"+integrateJobMarker+want+"\n") {
			test.Errorf("the job's lines don't say %q:\n%s", integrateJobMarker+want, ran.errors)
		}
	}
	report, _ := readReportLine(test, ran.errors)
	if report.Packages == nil || report.Packages.Run != 2 || report.Packages.Replayed != 1 {
		test.Errorf("the report's packages are %+v, want 2 run and 1 replayed", report.Packages)
	}
	if report.Race == nil || report.Race.Run != 1 || report.Race.Replayed != 0 {
		test.Errorf("the report's race is %+v, want 1 run and none replayed", report.Race)
	}
}
