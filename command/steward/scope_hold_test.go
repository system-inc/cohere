//go:build unix

package main

import (
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// scopedStandIn starts a stand-in for a scoped command's script (scopeScript) holding hold's ends as its descriptors 3
// and 4, as runAttached hands them: it waits for a line on the keeper's pipe, writes report on descriptor 4 and closes
// it, as the script reports its cgroup, then reads the keeper's pipe until steward closes it, as the keeper does. So
// a test that starts two holds and only then lets each stand-in go has both holds reading their reports at once.
func scopedStandIn(test *testing.T, hold *scopeHold, report string) *exec.Cmd {
	test.Helper()
	standIn := exec.Command("sh", "-c", `read -r line <&3; printf '%s' "$1" >&4; exec 4>&-; cat <&3 >/dev/null`,
		"scope-stand-in", report)
	standIn.ExtraFiles = hold.given
	if startError := standIn.Start(); startError != nil {
		hold.abandoned()
		test.Fatal(startError)
	}
	return standIn
}

// scopedAtOnce makes a hold for each report, starts a stand-in on each, and starts every hold before any stand-in
// writes, so each hold reads its report while the others read theirs. It releases each at its margin, and returns
// what each said, after checking each stand-in ended once its keeper's pipe closed.
func scopedAtOnce(test *testing.T, reports []string, margins []int) []string {
	test.Helper()
	holds := []*scopeHold{}
	standIns := []*exec.Cmd{}
	for _, report := range reports {
		hold, holdError := holdScope()
		if holdError != nil {
			test.Fatal(holdError)
		}
		holds = append(holds, hold)
		standIns = append(standIns, scopedStandIn(test, hold, report))
	}
	for _, hold := range holds {
		hold.started()
	}
	for _, hold := range holds {
		if _, writeError := hold.keeper.WriteString("report\n"); writeError != nil {
			test.Fatal(writeError)
		}
	}
	said := []string{}
	for index, hold := range holds {
		saying := &strings.Builder{}
		hold.release(margins[index], saying)
		said = append(said, saying.String())
		if waitError := standIns[index].Wait(); waitError != nil {
			test.Errorf("the stand-in reporting %q didn't end once its keeper's pipe closed: %v", reports[index],
				waitError)
		}
	}
	return said
}

// Two scoped runs held at once each read their own scope's report and say what the kernel refused at their own
// margin, read from their own cgroup: neither hold reads the other's pipe. Neither cgroup is there, so each says its
// own pids.events couldn't be read, naming it.
func TestTwoScopesHeldAtOnceEachReadTheirOwnReport(test *testing.T) {
	test.Parallel()
	scopes := []string{"/steward-test.slice/first.scope", "/steward-test.slice/second.scope"}
	said := scopedAtOnce(test, []string{"0::" + scopes[0] + "\n", "0::" + scopes[1] + "\n"}, []int{32, 64})
	for index, margin := range []int{32, 64} {
		want := "steward: the kernel's refusals at the margin of " +
			strconv.Itoa(margin) +
			" could not be read: open " +
			filepath.Join(cgroupRoot, scopes[index], "pids.events")
		if !strings.HasPrefix(said[index], want) || strings.Contains(said[index], scopes[1-index]) {
			test.Errorf("the hold of %s said %q, want its own cgroup's line opening %q", scopes[index], said[index],
				want)
		}
	}
}

// A scope that reports no cgroup is said unread beside one that reports its own, each hold read at once saying only
// what its own scope wrote.
func TestAScopeThatReportsNothingIsSaidUnreadBesideOneThatReports(test *testing.T) {
	test.Parallel()
	scope := "/steward-test.slice/reported.scope"
	said := scopedAtOnce(test, []string{"", "0::" + scope + "\n"}, []int{16, 16})
	unread := "steward: the kernel's refusals at the margin of 16 could not be read: "
	if want := unread + `the scope reported no cgroup v2 path, but ""`; strings.TrimSpace(said[0]) != want {
		test.Errorf("the hold whose scope reported nothing said %q, want %q", said[0], want)
	}
	if want := unread + "open " + filepath.Join(cgroupRoot, scope, "pids.events"); !strings.HasPrefix(said[1], want) {
		test.Errorf("the hold whose scope reported %s said %q, want a line opening %q", scope, said[1], want)
	}
}
