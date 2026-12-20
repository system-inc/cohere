//go:build unix

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/executable_testing"
	"github.com/system-inc/cohere/internal/testing/needs"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
)

// shardThreadsCalls is the threads each shard's go test ran on, read from the calls shardGo recorded, a `-run` call
// each, and fails test on a shard whose call says none.
func shardThreadsCalls(test *testing.T, calls string) []string {
	test.Helper()
	threads := []string{}
	for _, call := range strings.Split(strings.TrimSpace(string(readMaybeMissing(test, calls))), "\n") {
		if !strings.Contains(call, " -run ") {
			continue
		}
		_, said, found := strings.Cut(call, " GOMAXPROCS=")
		if !found {
			test.Errorf("a shard ran as %q, saying no threads", call)
			continue
		}
		threads = append(threads, said)
	}
	return threads
}

// A sharded package's shards share the box's cores while the test parts run one after another (#8p2wqhg): each runs
// on the cores over the shards, rounded down and at least 2, in the plain run and under -race alike. Beside the other
// parts, under a core budget, or with no cores handed to the script, as on a gate box, each keeps 2. The block says
// which once, after the package's listing. shardGo lists 11 tests, so its most shards are 11, which on 16 cores is 1
// a shard before the floor.
func TestAShardedPackagesShardsShareTheBoxsCoresInSeries(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate's script is a bash script")
	for _, row := range []struct {
		name string
		// cores is boxCores, empty for none handed, beside whether the parts run beside each other, budget the box's
		// core budget, empty for none, and race the shards' -race flag.
		cores        string
		shards       int
		beside       bool
		budget, race string
		// threads is each shard's `GOMAXPROCS`, and why the said line's reason.
		threads int
		why     string
	}{
		{name: "16 cores over 4 shards", cores: "16", shards: 4, threads: 4,
			why: "the box's 16 cores shared while the parts run in series"},
		{name: "16 cores over 3 shards", cores: "16", shards: 3, threads: 5,
			why: "the box's 16 cores shared while the parts run in series"},
		{name: "16 cores over 8 shards", cores: "16", shards: 8, threads: 2,
			why: "the box's 16 cores shared while the parts run in series"},
		{name: "16 cores over 11 shards, held at the floor", cores: "16", shards: 11, threads: 2,
			why: "the box's 16 cores shared while the parts run in series"},
		{name: "-race's 4 shards on 16 cores", cores: "16", shards: 4, race: "-race", threads: 4,
			why: "the box's 16 cores shared while the parts run in series"},
		{name: "-race's 11 shards on 16 cores, held at the floor", cores: "16", shards: 11, race: "-race",
			threads: 2, why: "the box's 16 cores shared while the parts run in series"},
		{name: "beside the other parts", cores: "16", shards: 4, beside: true, threads: 2,
			why: "beside the other parts"},
		{name: "-race beside the other parts", cores: "16", shards: 4, beside: true, race: "-race", threads: 2,
			why: "beside the other parts"},
		{name: "no cores handed", shards: 4, threads: 2, why: "no count of the box's cores handed to the script"},
		{name: "under a core budget", cores: "16", shards: 4, budget: "16", threads: 2,
			why: "under the box's core budget"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			stand := test.TempDir()
			if writeError := executable_testing.WriteFile(filepath.Join(stand, "go"), []byte(shardGo),
				0o755); writeError != nil {
				test.Fatal(writeError)
			}
			calls := filepath.Join(test.TempDir(), "calls")
			beside := ""
			if row.beside {
				beside = "1"
			}
			bash := exec.Command("bash", "-s")
			bash.Stdin = strings.NewReader(fmt.Sprintf("set -euo pipefail\nsharded=%s\nshardsAsked=%d\n"+
				"shardPins=''\ncountFlag=-count=1\ntestsFailed=0\nraceFlag='%s'\nboxCores='%s'\nbesideAtOnce='%s'\n",
				shardFixturePackage, row.shards, row.race, row.cores, beside) + sharedBoxShards +
				"echo \"testsFailed=$testsFailed\"\n")
			// Only what the block reads: nothing of the machine's own Go settings or core budget reaches it.
			bash.Env = []string{"PATH=" + stand + ":/usr/bin:/bin", "TMPDIR=" + test.TempDir(),
				"SHARD_CALLS=" + calls, "SHARD_STARTED=" + test.TempDir(), fmt.Sprintf("SHARD_EXPECTED=%d", row.shards)}
			if row.budget != "" {
				bash.Env = append(bash.Env, boxCoreBudgetVariable+"="+row.budget)
			}
			output, bashError := bash.CombinedOutput()
			if bashError != nil || !strings.HasSuffix(string(output), "testsFailed=0\n") {
				test.Fatalf("the block failed (%v):\n%s", bashError, output)
			}
			threads := shardThreadsCalls(test, calls)
			want := slices.Repeat([]string{fmt.Sprint(row.threads)}, row.shards)
			if !slices.Equal(threads, want) {
				test.Errorf("the shards ran on %q threads, want %q:\n%s", threads, want, output)
			}
			raceSaid := ""
			if row.race != "" {
				raceSaid = " " + row.race
			}
			said := fmt.Sprintf("%s%s's %d%s shards run on %d threads each, %s", boxShardThreadsMarker,
				shardFixturePackage, row.shards, raceSaid, row.threads, row.why)
			lines := strings.Split(string(output), "\n")
			saidAt := slices.Index(lines, said)
			listedAt := slices.IndexFunc(lines, func(line string) bool {
				return strings.HasPrefix(line, boxShardListingMarker)
			})
			firstShardAt := slices.IndexFunc(lines, func(line string) bool {
				return strings.HasPrefix(line, boxShardMarker)
			})
			if saidAt < 0 || saidAt < listedAt || saidAt > firstShardAt {
				test.Errorf("the block didn't say %q once between the listing and the first shard:\n%s", said, output)
			}
			// The said line reads as no shard and no event: the package is one result, its shards covering its
			// listing.
			verdict := readTestJson([]byte(boxMarker + "0123 on darwin/arm64\n" + string(output)))
			verdict.box = "the box"
			if len(verdict.shardGaps) > 0 || verdict.packagesPassed != 1 || verdict.failed() {
				test.Errorf("the shards read as %d passed, %v failed, gaps %q", verdict.packagesPassed,
					verdict.packagesFailed, verdict.shardGaps)
			}
		})
	}
}

// The whole gate hands its shards the threads its way of running the parts asks for: handed the box's 16 cores and
// a package of the shard table asking 4 shards, the shards run on 4 threads each in series, and on 2 each beside the
// module's run or under a core budget, which runs the parts in series but sizes every go to the budget.
func TestTheGatesShardsTakeTheirThreadsFromHowItsPartsRun(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	const alpha = "example.com/module/alpha"
	const plain = "example.com/module/plain"
	for _, row := range []struct {
		name string
		// environment is what the gate is handed beyond the test's own, threads each shard's `GOMAXPROCS`.
		environment []string
		threads     string
	}{
		{name: "in series", threads: "4"},
		{name: "beside", environment: []string{boxBesideVariable + "=on"}, threads: "2"},
		{name: "under a core budget", environment: []string{boxCoreBudgetVariable + "=16"}, threads: "2"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			goroot := filepath.Join(test.TempDir(), "go")
			writeFixtureFile(test, filepath.Join(goroot, "src", "fmt", "print.go"), "package fmt\n")
			if makeError := os.MkdirAll(filepath.Join(goroot, "bin"), 0o755); makeError != nil {
				test.Fatal(makeError)
			}
			if writeError := executable_testing.WriteFile(filepath.Join(goroot, "bin", "go"), []byte(shardGo),
				0o755); writeError != nil {
				test.Fatal(writeError)
			}
			digest := toolchainDigest(test, goroot)
			tree := test.TempDir()
			writeFixtureFile(test, filepath.Join(tree, "go.mod"), "module example.com/module\n\ngo 1.27\n")
			calls := filepath.Join(test.TempDir(), "calls")
			// The machine's own way for the parts and its own budget never reach the gate: each row names its own.
			inherited := slices.DeleteFunc(withoutModuleCache(os.Environ()), func(variable string) bool {
				return strings.HasPrefix(variable, boxBesideVariable+"=") ||
					strings.HasPrefix(variable, boxCoreBudgetVariable+"=") || strings.HasPrefix(variable, "LOOM_")
			})
			environment := append(append(own_go_cache.Environment(inherited, test.TempDir()),
				"TMPDIR="+test.TempDir(), "SHARD_CALLS="+calls, "SHARD_STARTED="+test.TempDir(), "SHARD_EXPECTED=4",
				"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1"), row.environment...)
			gateScript, replaceError := replacedOnce(sharedBoxGate, boxShardTableLine, "shardTable='"+alpha+" 4'")
			if replaceError != nil {
				test.Fatal(replaceError)
			}
			installedNode, installedNodeDigest := standInNode(test)
			// boxCores set before the gate, as macBoxScript's line, once the integrate job replaced it, sets it.
			gate := exec.Command("bash", "-s", "--", goroot, digest, installedNode, installedNodeDigest, "", plain,
				alpha)
			gate.Stdin = strings.NewReader("set -euo pipefail\nboxCores=16\n" +
				`goroot="$1"; digest="$2"; node="$3"; nodeDigest="$4"; races="$5"; shift 5` + "\n" + gateScript)
			gate.Dir, gate.Env = tree, withTestsKept(environment)
			output, gateError := gate.CombinedOutput()
			if gateError != nil {
				test.Fatalf("the gate failed (%v):\n%s", gateError, output)
			}
			if threads := shardThreadsCalls(test, calls); !slices.Equal(threads, slices.Repeat([]string{row.threads},
				4)) {
				test.Errorf("the shards ran on %q threads, want 4 shards on %s:\n%s", threads, row.threads, output)
			}
			want := boxShardThreadsMarker + alpha + "'s 4 shards run on " + row.threads + " threads each, "
			if !strings.Contains(string(output), "\n"+want) {
				test.Errorf("the gate didn't say %q:\n%s", want, output)
			}
		})
	}
}

// The integrate job hands the script the machine's cores, as Go counts them, on the script's own line, which stands in
// it once.
func TestTheIntegrateJobHandsTheScriptTheBoxsCores(test *testing.T) {
	test.Parallel()
	if want := fmt.Sprintf("boxCores=%d", runtime.NumCPU()); macBoxCoresSetting() != want {
		test.Errorf("the job hands the script %q, want %q", macBoxCoresSetting(), want)
	}
	if count := strings.Count(macBoxScript, "\n"+macBoxCoresLine+"\n"); count != 1 {
		test.Errorf("the script holds its cores' line %d times, want once", count)
	}
}
