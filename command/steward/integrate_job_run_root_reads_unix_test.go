//go:build unix

package main

import (
	"strings"
	"testing"
)

// The integrate job judges each test package that ran by its own test log once the tests' verdict is green
// (#z15hs2d). The list's check holds every plain part's log to reading no root before it (wholeTreeWalkersUnlisted), so
// what is left to this one is the -race parts: alpha, whose -race log stats the laid tree's root from its own directory
// as `..`, refuses the landing, named with the cure; and the driver, which ran under -race and left no log in its work
// directory, is said unjudged and refuses nothing.
func TestAnIntegrateJobRefusesATestThatReadsTheRoot(test *testing.T) {
	test.Parallel()
	fixture, kept := newPartsFixture(test)
	fixture.reply("tests.run", partsRun("", partsWork("go-build3")+"\n"+partsPassed(partsAlpha, false)+"\n"+
		partsPassed(partsCommand, false)))
	fixture.plantLog("go-build1", partsAlpha, "stat go.mod\n")
	fixture.plantLog("go-build3", partsAlpha, "stat go.mod\nstat ..\n")
	job := fixture.integrateJob(fixture.merged(), keptSettings(kept)...)
	if job.exit == 0 {
		test.Fatalf("an integrate job whose test stats the repository's root integrated:\n%s", job.errors)
	}
	refusal := ""
	for line := range strings.SplitSeq(job.errors, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), partsAlpha+" reads `stat ") {
			refusal = strings.TrimSpace(line)
		}
	}
	if !strings.Contains(job.errors, "steward: a test package that ran reads the repository's root, so nothing "+
		"integrates") || !strings.HasSuffix(refusal, ", the log's stat ..`: "+rootReadCure) {
		test.Errorf("the job's refusal doesn't name alpha's read of the root and the cure:\n%s", job.errors)
	}
	if strings.Contains(job.errors, partsCommand+" reads `") {
		test.Errorf("the driver, which left no log, was refused:\n%s", job.errors)
	}
	if !strings.Contains(job.errors, integrateJobAccount+"root reads "+partsCommand+" in -race not judged: "+
		"its work directory go-build3 holds no test log of it") {
		test.Errorf("the job doesn't say the driver's log wasn't found:\n%s", job.errors)
	}
}
