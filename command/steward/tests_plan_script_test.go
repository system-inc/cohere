//go:build unix

package main

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/needs"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
	"github.com/system-inc/steward-go/source/gotest"
)

// The shard grammar and count-once are each decided twice until the script's test run is deleted: in the gate's bash
// and in the library's plan. The test here feeds both one table and one cache block's variables and holds what each
// decides to the other's.

// cacheShardGo is shardGo recording, beside each call, the Go cache, its program and the tests' share of it that the
// call ran under, each after a tab, which no argument holds.
var cacheShardGo = strings.Replace(shardGo, `printf '%s GOMAXPROCS=%s\n' "$*" "${GOMAXPROCS:-unset}"`,
	`printf '%s GOMAXPROCS=%s\t%s\t%s\t%s\n' "$*" "${GOMAXPROCS:-unset}" "${GOCACHE:-}" "${GOCACHEPROG:-}" "${`+
		own_go_cache.TestsGoCacheVariable+`:-}"`, 1)

// One shard table and one set of the runner's cache variables, read by the gate's script as an integrate job runs it
// and by the library's plan, are decided alike. For the table: the same packages run in shards, a row the run isn't
// handed in none; each in as many shards as its row asks, a row asking 0 one shard per two of the core budget's cores;
// each pin of this platform a shard of its own, first and in the row's order, a group's tests together; and each pin of
// another platform set aside. For the cache: every go test runs on the same `GOCACHE` and `GOCACHEPROG`, the tests'
// share of it the same where no program serves it, and with -count=1 exactly when the plan counts once.
//
// Not parallel: each row sets the job's Go cache variables, which readTestsGoCache takes from the process's
// environment.
func TestTheScriptAndThePlanDecideOneShardTableAndCacheAlike(test *testing.T) {
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	if !strings.Contains(cacheShardGo, own_go_cache.TestsGoCacheVariable) {
		test.Fatal("the stand-in go doesn't record the cache it ran under: shardGo's call line moved")
	}
	// shardGo says it is darwin's, so the pins of darwin hold and linux's are set aside.
	const platform = "darwin"
	table := "example.com/module/checker 3 TestSix darwin:TestTwo+TestTen linux:TestGone\n" +
		"example.com/module/beta 0\n" +
		"example.com/module/absent 2 TestOne"
	packages := []string{"example.com/module/checker", "example.com/module/beta", "example.com/module/plain"}
	const budget = "6"
	folder := test.TempDir()
	verdictProgram := "/usr/local/sbin/loom-job-runner verdict-cache - --owned " + folder + " /notes"
	for _, row := range []struct {
		name, cache, program, shared string
	}{
		{name: "a declared cache and program", cache: folder, program: "loom-job-runner gocacheprog shared layer"},
		{name: "the shared folder through the verdict-cache program", cache: folder, program: verdictProgram,
			shared: folder},
		{name: "the shared folder with no program", cache: folder, shared: folder},
		{name: "none", cache: ""},
	} {
		// Not parallel: each row sets the job's Go cache variables, which readTestsGoCache reads.
		test.Run(row.name, func(test *testing.T) {
			// The row's folder, then its program over it, which the plan reads; the gate is handed the same below.
			own_go_cache.Set(test, row.cache)
			test.Setenv("GOCACHEPROG", row.program)
			test.Setenv(runnerSharedCacheVariable, row.shared)
			temporary := test.TempDir()
			cache := readTestsGoCache(test.TempDir(), temporary)
			inputs := fixedTestsPlanInputs()
			inputs.packages, inputs.races, inputs.forecast = packages, nil, testsForecast{}
			inputs.shardTable, inputs.cache = table, cache
			inputs.handed = append(inputs.handed, boxCoreBudgetVariable+"="+budget)
			plan, planError := testsPlan(inputs)
			if planError != nil {
				test.Fatal(planError)
			}
			calls := filepath.Join(test.TempDir(), "calls")
			_, output, gateError := gateRunWithGo(test, cacheShardGo, "", func(_ string, bash *exec.Cmd) {
				// An integrate job's run, as macBoxScript sets it, handed the packages in place of ./... .
				bash.Args[2] = strings.Replace(strings.Replace(bash.Args[2], boxShardTableLine,
					"shardTable='"+table+"'", 1), "set -euo pipefail\n", "set -euo pipefail\nintegrateJob=1\n", 1)
				bash.Args = append(bash.Args[:len(bash.Args)-1], packages...)
			}, "TMPDIR="+temporary, "GOCACHE="+row.cache, "GOCACHEPROG="+row.program,
				runnerSharedCacheVariable+"="+row.shared, boxCoreBudgetVariable+"="+budget, "SHARD_CALLS="+calls,
				"SHARD_STARTED="+test.TempDir(), "SHARD_EXPECTED=0")
			said := string(output)
			if gateError != nil {
				test.Fatalf("the gate failed (%v):\n%s", gateError, said)
			}
			for _, importPath := range packages {
				planned := slices.ContainsFunc(plan.Shards, func(row gotest.ShardRow) bool {
					return row.Package == importPath
				})
				if sharded := len(shardMarkers(test, said, importPath)) > 0; sharded != planned {
					test.Errorf("the script runs %s in shards %v, and the plan holds a row of it %v", importPath,
						sharded, planned)
				}
			}
			for _, shardRow := range plan.Shards {
				markers := shardMarkers(test, said, shardRow.Package)
				if !slices.Contains(plan.Packages, shardRow.Package) {
					if len(markers) > 0 {
						test.Errorf("%s isn't among the plan's packages, and the script ran it in shards %q",
							shardRow.Package, markers)
					}
					continue
				}
				shards := shardRow.Shards
				if shards == 0 {
					shards = plan.Cores / 2
				}
				// The plan's pins of this platform, each as the table writes it, and each of another set aside.
				pins, elsewhere := []string{}, []string{}
				for _, pin := range shardRow.Pins {
					if pin.Platform != "" && pin.Platform != platform {
						elsewhere = append(elsewhere, boxShardPinElsewhereMarker+shardRow.Package+" "+
							strings.Join(pin.Tests, "+")+" holds on "+pin.Platform+", not on "+platform)
						continue
					}
					pins = append(pins, strings.Join(pin.Tests, "+"))
				}
				listed := shardListed
				if strings.HasSuffix(shardRow.Package, "beta") {
					listed = shardBetaListed
				}
				// The listing dealt as the script deals it (dealtShards), from the plan's count and pins.
				if want := dealtShards(listed, pins, shards); !reflect.DeepEqual(markers, want) {
					test.Errorf("the script ran %s in the shards %q, and the plan's row deals %q", shardRow.Package,
						markers, want)
				}
				setAside := slices.DeleteFunc(strings.Split(said, "\n"), func(line string) bool {
					return !strings.HasPrefix(line, boxShardPinElsewhereMarker+shardRow.Package+" ")
				})
				if !slices.Equal(setAside, elsewhere) {
					test.Errorf("the script set aside %q of %s, and the plan's pins of another platform are %q",
						setAside, shardRow.Package, elsewhere)
				}
			}
			// Each go test the script ran, and the first that ran otherwise than the plan says, which is said alone.
			ran, otherwise := 0, ""
			// Each line's last field may be empty, so only the last line break is cut.
			for line := range strings.SplitSeq(strings.TrimSuffix(string(readMaybeMissing(test, calls)), "\n"), "\n") {
				arguments, ranUnder, _ := strings.Cut(line, "\t")
				if !strings.HasPrefix(arguments, "test ") {
					continue
				}
				ran++
				under := strings.Split(ranUnder, "\t")
				if len(under) != 3 {
					test.Fatalf("a call's cache reads %q", ranUnder)
				}
				switch countOnce := strings.Contains(" "+arguments+" ", " -count=1 "); {
				case otherwise != "":
				case countOnce != plan.CountOnce:
					otherwise = fmt.Sprintf("%q with -count=1 %v, and the plan counts once %v", arguments, countOnce,
						plan.CountOnce)
				case !slices.Equal(under[:2], []string{cache.cache, cache.program}):
					otherwise = fmt.Sprintf("%q on the cache and program %q, and the plan's are %q %q", arguments,
						under[:2], cache.cache, cache.program)
				// Where a program serves the cache, the tests' share is the folder macBoxTemporaryBlock keeps, which
				// the gate's block alone doesn't set.
				case cache.program == "" && under[2] != cache.testsCache:
					otherwise = fmt.Sprintf("%q with the tests' share of the cache %q, and the plan's is %q",
						arguments, under[2], cache.testsCache)
				}
			}
			if otherwise != "" {
				test.Errorf("the script ran %s", otherwise)
			}
			if ran == 0 {
				test.Errorf("the script ran no go test:\n%s", said)
			}
		})
	}
}
