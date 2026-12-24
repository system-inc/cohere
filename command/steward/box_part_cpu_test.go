//go:build darwin || linux

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/executable_testing"
	"github.com/system-inc/cohere/internal/testing/needs"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
)

// burnGo stands in for a shared box's go whose every test run burns a little CPU in a loop of its own before it
// passes, so the part that ran it has user seconds to say. With GATE_RACE_FAILS each -race run fails instead, after
// its loop.
const burnGo = `#!/bin/bash
case "$1" in
env) [ "$2" = GOOS ] && echo darwin; [ "$2" = GOARCH ] && echo arm64; exit 0 ;;
mod) [ "$2" = verify ] && echo "all modules verified"; exit 0 ;;
test)
  case " $* " in
  *" -race "*) package=example.com/raced; fails="${GATE_RACE_FAILS:-}" ;;
  *) package=example.com/module; fails="" ;;
  esac
  burned=0
  while [ "$burned" -lt 100000 ]; do burned=$((burned + 1)); done
  if [ -n "$fails" ]; then
    echo '{"Action":"fail","Package":"'"$package"'","Test":"TestPlanted"}'
    echo '{"Action":"fail","Package":"'"$package"'","Elapsed":0.1}'
    exit 1
  fi
  echo '{"Action":"pass","Package":"'"$package"'","Elapsed":0.1}' ;;
esac
`

// Each of the times builtin's figures reads as seconds to the tenth, rounded, minutes above zero among them, a
// figure whose seconds read as a bad octal number and a comma for the decimal point alike, and any other shape is
// refused with nothing said (boxCpuSeconds). Read by the path's bash and by a gate Mac's bash 3.2 where it is.
func TestTheTimesFiguresReadAsSecondsToTheTenth(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the stage's reading of times is bash")
	shells := []string{"bash"}
	if _, statError := os.Stat("/bin/bash"); statError == nil {
		shells = append(shells, "/bin/bash")
	}
	rows := []struct{ figure, want string }{
		{"0m0.000s", "0.0"},
		{"0m1.234s", "1.2"},
		{"2m3.500s", "123.5"},
		{"0m0.050s", "0.1"},
		{"0m0.049s", "0.0"},
		{"0m08.090s", "8.1"},
		{"10m59.999s", "660.0"},
		{"0m1,250s", "1.3"},
		{"", "refused"},
		{"1.234s", "refused"},
		{"0m1.23s", "refused"},
		{"1m2m3.000s", "refused"},
		{"xm1.000s", "refused"},
		{"0m1.234", "refused"},
	}
	figures := []string{}
	for _, row := range rows {
		figures = append(figures, row.figure)
	}
	script := "set -euo pipefail\n" + boxCpuSeconds + `for figure in "$@"; do
  if said=$(cpuSeconds "$figure"); then echo "$said"; else echo "refused${said}"; fi
done
`
	for _, shell := range shells {
		output, bashError := exec.Command(shell, append([]string{"-c", script, "cpu"}, figures...)...).CombinedOutput()
		if bashError != nil {
			test.Fatalf("%s failed reading the figures (%v):\n%s", shell, bashError, output)
		}
		said := strings.Split(strings.TrimSuffix(string(output), "\n"), "\n")
		if len(said) != len(rows) {
			test.Fatalf("%s said %d lines of %d figures:\n%s", shell, len(said), len(rows), output)
		}
		for index, row := range rows {
			if said[index] != row.want {
				test.Errorf("%s read %q as %q, want %q", shell, row.figure, said[index], row.want)
			}
		}
	}
}

// partCpuLine matches a part's CPU line (boxCpuMarker) and the step line printed just after it, the part's name, its
// wall on both, and its user and system seconds.
var partCpuLine = regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(boxCpuMarker) + `(\S+) ([0-9]+) ([0-9]+\.[0-9]) ` +
	`([0-9]+\.[0-9])\n` + regexp.QuoteMeta(boxStepMarker) + `(\S+) ([0-9]+)( ` + boxStepBeside + `)?$`)

// Each test part the stage ran says its own CPU on a line of its own just before its step line (#ca09g8n): its wall,
// as its step says it, and the user and system seconds of what it ran, the stand-in go's loop giving each part that
// ran a go test user seconds above zero, run one after another or beside each other. A part stopped before it started
// says none. The account reads them a line a part, then the parts' CPU summed, the time they took together and how,
// and the cores that kept busy.
func TestEachTestPartSaysItsOwnCpu(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	for _, row := range []struct {
		name      string
		variables []string
		// burned are the parts that ran a go test, so said user seconds above zero, idle the parts that ran none and
		// silent those that said no CPU.
		burned, idle, silent []string
	}{
		{name: "in series", variables: []string{"besideAsked=off"}, burned: []string{"tests", "race"},
			idle: []string{"race-runs"}},
		{name: "beside each other", variables: []string{"besideAsked=on"}, burned: []string{"tests", "race"},
			idle: []string{"race-runs"}},
		{name: "a part stopped before it started", variables: []string{"besideAsked=off", "integrateJob=1",
			"GATE_RACE_FAILS=1"}, burned: []string{"tests", "race"}, silent: []string{"race-runs"}},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			goroot := filepath.Join(test.TempDir(), "go")
			writeFixtureFile(test, filepath.Join(goroot, "src", "fmt", "print.go"), "package fmt\n")
			if makeError := os.MkdirAll(filepath.Join(goroot, "bin"), 0o755); makeError != nil {
				test.Fatal(makeError)
			}
			if writeError := executable_testing.WriteFile(filepath.Join(goroot, "bin", "go"), []byte(burnGo),
				0o755); writeError != nil {
				test.Fatal(writeError)
			}
			digest := toolchainDigest(test, goroot)
			tree := test.TempDir()
			writeFixtureFile(test, filepath.Join(tree, "go.mod"), "module example.com/module\n\ngo 1.27\n")
			environment := append(own_go_cache.Environment(withoutModuleCache(os.Environ()), test.TempDir()),
				"TMPDIR="+test.TempDir())
			environment = append(environment, row.variables...)
			// besideAsked and integrateJob are the script's own lines, read from the environment as bash reads any.
			script := "set -euo pipefail\n" + `goroot="$1"; digest="$2"; node="$3"; nodeDigest="$4"; races="$5"; ` +
				"shift 5\n" + sharedBoxGate
			installedNode, installedNodeDigest := standInNode(test)
			gate := exec.Command("bash", "-c", script, "gate", goroot, digest, installedNode, installedNodeDigest,
				"./internal/edit", "./...")
			gate.Dir, gate.Env = tree, withTestsKept(environment)
			output, gateError := gate.CombinedOutput()
			said := string(output)
			if (gateError != nil) != (len(row.silent) > 0) {
				test.Fatalf("the gate ended %v, want it failed only when a part was stopped:\n%s", gateError, said)
			}
			besideItsStep := []string{}
			for _, match := range partCpuLine.FindAllStringSubmatch(said, -1) {
				if match[1] != match[5] || match[2] != match[6] {
					test.Errorf("the CPU line of %s, wall %s, is followed by the step %s, wall %s:\n%s", match[1],
						match[2], match[5], match[6], said)
				}
				besideItsStep = append(besideItsStep, match[1])
			}
			for _, name := range slices.Concat(row.burned, row.idle) {
				if !slices.Contains(besideItsStep, name) {
					test.Errorf("the part %s says no CPU just before its step:\n%s", name, said)
				}
			}
			read := readPartsCpu(output)
			for _, name := range row.burned {
				index := slices.IndexFunc(read, func(part partCpu) bool { return part.name == name })
				if index < 0 || read[index].user <= 0 {
					test.Errorf("the part %s ran a go test that burned CPU and reads as %+v:\n%s", name, read, said)
				}
			}
			for _, name := range row.silent {
				if strings.Contains(said, boxCpuMarker+name+" ") {
					test.Errorf("the part %s, stopped before it started, says CPU:\n%s", name, said)
				}
			}
			lines := partsCpuLines(output, 16)
			parts := len(row.burned) + len(row.idle)
			if len(lines) != parts+1 {
				test.Fatalf("the account's CPU lines are %q, want one for each of %d parts and the sum", lines, parts)
			}
			for index, part := range read {
				want := fmt.Sprintf("part %s wall %ds, user %.1fs, sys %.1fs", part.name, part.wall, part.user,
					part.system)
				if lines[index] != want {
					test.Errorf("the account says %q, want %q", lines[index], want)
				}
			}
			how := "one after another"
			if slices.Contains(row.variables, "besideAsked=on") {
				how = "beside each other"
			}
			summary := regexp.MustCompile(`^parts cpu [0-9]+\.[0-9]s summed over ` + strconv.Itoa(parts) +
				` parts, which took [0-9]+s ` + how + `: ` +
				`([0-9]+\.[0-9] of 16 cores busy on average|too short to say how many of its cores were busy)$`)
			if !summary.MatchString(lines[len(lines)-1]) {
				test.Errorf("the account sums the parts' CPU as %q", lines[len(lines)-1])
			}
		})
	}
}

// The cores the parts kept busy are their CPU summed over the time they took together: their walls summed when they ran
// one after another, and the stage's own wall when they ran at once. The account's own lane ran beside the others, so
// its CPU counts and its wall only where it outlasted them. A line whose fields don't read is passed over, a run that
// said no part's CPU has no lines, and one that took no whole second says no cores.
func TestTheCoresThePartsKeptBusyAreSaid(test *testing.T) {
	test.Parallel()
	driver := "sharded:example.com/fixture/internal/driver"
	said := func(lines ...string) []byte { return []byte(strings.Join(lines, "\n") + "\n") }
	three := []string{
		boxCpuMarker + "tests 40 30.5 2.0",
		boxStepMarker + "tests 40",
		boxCpuMarker + driver + " 181 2010.3 140.2",
		boxCpuMarker + "unread 1 x 0.1",
		boxCpuMarker + "short 1 0.1",
		boxStepMarker + driver + " 181",
		boxRaceMarker,
		boxCpuMarker + "race 100 200.0 7.0",
	}
	parts := []string{
		"part tests wall 40s, user 30.5s, sys 2.0s",
		"part " + driver + " wall 181s, user 2010.3s, sys 140.2s",
		"part race wall 100s, user 200.0s, sys 7.0s",
	}
	lane := func(wall string) string { return boxCpuMarker + "own-go " + wall + " 600.0 10.0" }
	for _, row := range []struct {
		name    string
		output  []byte
		summary string
	}{
		{"one after another", said(three...), "parts cpu 2390.0s summed over 3 parts, which took 321s one after " +
			"another: 7.4 of 16 cores busy on average"},
		{"at once", said(slices.Concat(three[:6], []string{boxStepMarker + "beside 190"}, three[6:])...),
			"parts cpu 2390.0s summed over 3 parts, which took 190s beside each other: 12.6 of 16 cores busy on " +
				"average"},
		{"with a lane inside them", said(append(slices.Clone(three), lane("150"))...), "parts cpu 3000.0s summed " +
			"over 4 parts, which took 321s one after another: 9.3 of 16 cores busy on average"},
		{"with a lane that outlasted them", said(append(slices.Clone(three), lane("400"))...), "parts cpu 3000.0s " +
			"summed over 4 parts, which took 400s one after another: 7.5 of 16 cores busy on average"},
	} {
		lines := partsCpuLines(row.output, 16)
		if len(lines) < len(parts)+1 || !slices.Equal(lines[:len(parts)], parts) || lines[len(lines)-1] != row.summary {
			test.Errorf("%s: the account's CPU lines are\n%q, want\n%q, then\n%q", row.name, lines, parts, row.summary)
		}
	}
	if lines := partsCpuLines([]byte(boxStepMarker+"tests 40\n"), 16); lines != nil {
		test.Errorf("a run that said no CPU has the lines %q", lines)
	}
	idle := partsCpuLines([]byte(boxCpuMarker+"race-runs 0 0.0 0.0\n"), 16)
	if len(idle) != 2 || !strings.HasSuffix(idle[1], "took 0s one after another: too short to say how many of its "+
		"cores were busy") {
		test.Errorf("a run that took no whole second sums its CPU as %q", idle)
	}
}

// The integrate job's account says each part's CPU the script printed, then the cores of its box they kept busy, on the
// script's road, after the steps of the box.
func TestTheIntegrateJobsAccountSaysEachPartsCpu(test *testing.T) {
	test.Parallel()
	fixture, kept := newPartsFixture(test)
	withCpu := func(run string, step string, cpu string) string {
		return strings.Replace(run, boxStepMarker+step+" ", boxCpuMarker+step+" "+cpu+"\n"+boxStepMarker+step+" ", 1)
	}
	run := partsRun(partsSharded("go-build2", "go-build3"), partsWork("go-build4")+"\n"+
		partsPassed(partsAlpha, false)+"\n"+boxStepMarker+"race 1\n"+partsSharded("go-build5", "go-build6"))
	run = withCpu(withCpu(withCpu(run, "tests", "1 0.8 0.2"), "sharded:"+partsCommand, "38 71.0 3.0"), "race",
		"1 1.6 0.4")
	fixture.reply("tests.run", run)
	ran := fixture.integrateJob(fixture.merged(), kept)
	if ran.exit != 0 {
		test.Fatalf("the integrate job exited %d:\n%s", ran.exit, ran.errors)
	}
	if missing := accountMissing(ran.errors, "tests part tests wall 1s, user 0.8s, sys 0.2s",
		"tests part sharded:"+partsCommand+" wall 38s, user 71.0s, sys 3.0s",
		"tests part race wall 1s, user 1.6s, sys 0.4s",
		fmt.Sprintf("tests parts cpu 77.0s summed over 3 parts, which took 40s one after another: 1.9 of %d cores "+
			"busy on average", macBoxCores())); len(missing) > 0 {
		test.Errorf("the account doesn't say %q:\n%s", missing, ran.errors)
	}
}
