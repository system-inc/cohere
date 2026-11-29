//go:build unix

package main

import (
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"
)

// A fixture job's account opens on its clock start and closes on its clock end, each in the shape its reader parses:
// the start's moment and each process it runs under, or why the processes above went unread, and the end's moment, its
// seconds after the verdict line and after the start. Nothing the job said falls outside the two moments.
func TestAnIntegrateJobsAccountOpensAndClosesOnItsClock(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	ran := fixture.integrateJob(fixture.merged())
	if ran.exit != 0 {
		test.Fatalf("the integrate job exited %d:\n%s", ran.exit, ran.errors)
	}
	account := []string{}
	for _, line := range strings.Split(ran.errors, "\n") {
		if said, found := strings.CutPrefix(line, integrateJobMarker); found {
			account = append(account, said)
		}
	}
	start := regexp.MustCompile(`^clock start [0-9-]+T[0-9:.]+Z(, -?[0-9]+\.[0-9]s after .+ began \(pid [0-9]+\))*` +
		`(, the processes above unread: .+)?$`)
	end := regexp.MustCompile(`^clock end [0-9-]+T[0-9:.]+Z, [0-9]+\.[0-9]s after the verdict line and ` +
		`[0-9]+\.[0-9]s after the clock start$`)
	if len(account) < 2 || !start.MatchString(account[0]) || !end.MatchString(account[len(account)-1]) {
		test.Errorf("the account doesn't open on a clock start matching %s and close on a clock end matching %s:\n%s",
			start, end, ran.errors)
	}
}

// The clock's first line says the moment the job's timer started and, for each process it runs under, itself first,
// how long before that moment it began, so a reader splits the time before the first step by process; a walk that
// stopped at a process it couldn't read says so after the ones it read.
func TestTheClockStartSaysHowLongBeforeItEachProcessBegan(test *testing.T) {
	test.Parallel()
	started := time.Date(2026, 11, 29, 14, 14, 37, 512_000_000, time.UTC)
	ancestry := []processStart{
		{pid: 4242, name: "cohere-dev", started: started.Add(-30 * time.Millisecond)},
		{pid: 4200, name: "go", started: started.Add(-2300 * time.Millisecond)},
		{pid: 4100, name: "loom-job-runner", started: started.Add(-19 * time.Second)},
	}
	for _, row := range []struct {
		name   string
		unread error
		want   string
	}{
		{"every process read", nil, "clock start 2026-11-29T14:14:37.512Z, 0.0s after cohere-dev began (pid 4242), " +
			"2.3s after go began (pid 4200), 19.0s after loom-job-runner began (pid 4100)"},
		{"the walk stopped", errors.New("pid 1: operation not permitted"), "clock start 2026-11-29T14:14:37.512Z, " +
			"0.0s after cohere-dev began (pid 4242), 2.3s after go began (pid 4200), 19.0s after loom-job-runner " +
			"began (pid 4100), the processes above unread: pid 1: operation not permitted"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			// Started in another zone, so the line is shown to say UTC whatever the job's clock is set to.
			mountain := started.In(time.FixedZone("MST", -7*60*60))
			if got := clockStartLine(mountain, ancestry, row.unread); got != row.want {
				test.Errorf("the clock start reads\n%s\nwant\n%s", got, row.want)
			}
		})
	}
}

// The clock's last line says its moment, the seconds after the verdict line, and the seconds after the clock start, so
// what the job did after its verdict reads apart from the steps; a job that refused said no verdict line.
func TestTheClockEndSaysTheSecondsAfterTheVerdict(test *testing.T) {
	test.Parallel()
	started := time.Date(2026, 11, 29, 14, 14, 37, 512_000_000, time.UTC)
	ended := started.Add(147_100 * time.Millisecond)
	for _, row := range []struct {
		name        string
		verdictSaid time.Time
		want        string
	}{
		{"after a verdict", started.Add(146_500 * time.Millisecond), "clock end 2026-11-29T14:17:04.612Z, 0.6s after " +
			"the verdict line and 147.1s after the clock start"},
		{"after a refusal", time.Time{}, "clock end 2026-11-29T14:17:04.612Z, no verdict line and 147.1s after the " +
			"clock start"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			if got := clockEndLine(started, row.verdictSaid, ended); got != row.want {
				test.Errorf("the clock end reads\n%s\nwant\n%s", got, row.want)
			}
		})
	}
}
