package driver

import (
	"errors"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"runtime/metrics"
	"strings"
	"testing"
	"time"
)

func TestMemoryPolicyTurnsCollectionOffUnderHalfOfWhatIsAvailable(test *testing.T) {
	test.Parallel()
	noEnvironment := func(string) (string, bool) { return "", false }
	policy := decideMemoryPolicy(noEnvironment, func() (uint64, error) { return 108e9, nil })
	if policy.ceiling != 54e9 {
		test.Fatalf("ceiling %d, want half of 108 GB", policy.ceiling)
	}
	if got, want := policy.line(), "memory: collector off, ceiling 54 GB (half of 108 GB available)"; got != want {
		test.Fatalf("line %q, want %q", got, want)
	}
	small := decideMemoryPolicy(noEnvironment, func() (uint64, error) { return 7e9, nil })
	if got, want := small.line(), "memory: collector off, ceiling 3.5 GB (half of 7.0 GB available)"; got != want {
		test.Fatalf("line %q, want %q", got, want)
	}
}

func TestMemoryPolicyStepsAsideForTheEnvironment(test *testing.T) {
	test.Parallel()
	for _, set := range []map[string]string{
		{"GOGC": "100"},
		{"GOMEMLIMIT": "2GiB"},
		{"GOGC": "off", "GOMEMLIMIT": "6GiB"},
	} {
		lookup := func(name string) (string, bool) { value, ok := set[name]; return value, ok }
		asked := false
		policy := decideMemoryPolicy(lookup, func() (uint64, error) { asked = true; return 108e9, nil })
		if policy.ceiling != 0 || asked {
			test.Fatalf(
				"%v: the policy set a ceiling of %d (memory read: %v) where the environment decides",
				set,
				policy.ceiling,
				asked,
			)
		}
		for name, value := range set {
			if !strings.Contains(policy.line(), name+"="+value) {
				test.Fatalf("%v: line %q does not name %s", set, policy.line(), name)
			}
		}
	}
}

func TestMemoryPolicyKeepsTheDefaultWhenMemoryCannotBeRead(test *testing.T) {
	test.Parallel()
	noEnvironment := func(string) (string, bool) { return "", false }
	for _, reading := range []func() (uint64, error){
		func() (uint64, error) { return 0, errors.New("no reader") },
		func() (uint64, error) { return 0, nil },
	} {
		policy := decideMemoryPolicy(noEnvironment, reading)
		if policy.ceiling != 0 || !strings.Contains(policy.line(), "Go's default") {
			test.Fatalf("an unreadable reading turned collection off: %+v, %q", policy, policy.line())
		}
	}
}

func TestDarwinAvailableMemoryCountsFreeFileBackedAndPurgeablePages(test *testing.T) {
	test.Parallel()
	if got := darwinAvailableMemory(16384, 2_898_869, 1_800_168, 57_667); got != 16384*(2_898_869+1_800_168+57_667) {
		test.Fatalf("got %d", got)
	}
}

func TestLinuxAvailableMemoryTakesTheSmallerOfMemAvailableAndTheCgroup(test *testing.T) {
	test.Parallel()
	meminfo := []byte("MemTotal:       16384000 kB\nMemFree:         1000000 kB\nMemAvailable:    8000000 kB\n")
	host := uint64(8_000_000 * 1024)
	cases := []struct {
		name   string
		cgroup linuxCgroupMemory
		want   uint64
	}{
		{"no cgroup", linuxCgroupMemory{}, host},
		{"v2 without a limit", linuxCgroupMemory{v2Maximum: []byte("max\n"), v2Current: []byte("1000\n")}, host},
		{
			"v2 limit with usage",
			linuxCgroupMemory{v2Maximum: []byte("4294967296\n"), v2Current: []byte("1073741824\n")},
			3 << 30,
		},
		{"v2 limit without usage", linuxCgroupMemory{v2Maximum: []byte("4294967296\n")}, 4 << 30},
		{"v2 over its limit", linuxCgroupMemory{v2Maximum: []byte("1000\n"), v2Current: []byte("2000\n")}, 0},
		{"v1 unlimited", linuxCgroupMemory{v1Limit: []byte("9223372036854771712\n"), v1Usage: []byte("1000\n")}, host},
		{
			"v1 limit with usage",
			linuxCgroupMemory{v1Limit: []byte("2147483648\n"), v1Usage: []byte("1073741824\n")},
			1 << 30,
		},
		{
			"a cgroup above the host",
			linuxCgroupMemory{v2Maximum: []byte("68719476736\n"), v2Current: []byte("0\n")},
			host,
		},
	}
	for _, entry := range cases {
		got, linuxAvailableMemoryError := linuxAvailableMemory(meminfo, entry.cgroup)
		if linuxAvailableMemoryError != nil || got != entry.want {
			test.Errorf("%s: got %d, %v; want %d", entry.name, got, linuxAvailableMemoryError, entry.want)
		}
	}
	if _, linuxAvailableMemoryError := linuxAvailableMemory(
		[]byte("MemTotal: 1 kB\n"),
		linuxCgroupMemory{},
	); linuxAvailableMemoryError == nil {
		test.Error("a meminfo without MemAvailable read as a number")
	}
}

// A Loom unit, with no cgroup namespace: the root states no limit, the unit's cgroup two levels down
// states 16 GiB and holds 4 GiB, and the command's leaf under it states none. The room is the unit's 12
// GiB, not the host's 60 GiB available, so a run in a unit collects before the kernel kills it (#mf4x0hb).
func TestLinuxAvailableMemoryReadsTheLimitOfTheUnitAboveItsLeaf(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	for name, contents := range map[string]string{
		"proc/meminfo":                                                 "MemAvailable: 62914560 kB\n",
		"proc/self/cgroup":                                             "0::/loom-serve.service/unit-a/cmd-1\n",
		"sys/fs/cgroup/cgroup.controllers":                             "cpu memory\n",
		"sys/fs/cgroup/loom-serve.service/memory.max":                  "max\n",
		"sys/fs/cgroup/loom-serve.service/memory.current":              "8589934592\n",
		"sys/fs/cgroup/loom-serve.service/unit-a/memory.max":           "17179869184\n",
		"sys/fs/cgroup/loom-serve.service/unit-a/memory.current":       "4294967296\n",
		"sys/fs/cgroup/loom-serve.service/unit-a/cmd-1/memory.current": "1073741824\n",
	} {
		file := filepath.Join(root, filepath.FromSlash(name))
		if makeError := os.MkdirAll(filepath.Dir(file), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		if writeError := os.WriteFile(file, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	got, linuxAvailableMemoryError := linuxAvailableMemoryFrom(os.DirFS(root))
	if want := uint64(12 << 30); linuxAvailableMemoryError != nil || got != want {
		test.Fatalf("got %d (%v), want the unit's room, %d", got, linuxAvailableMemoryError, want)
	}
}

func TestATestBinaryKeepsTheDefaultCollector(test *testing.T) {
	test.Parallel()
	if !activeMemoryPolicy.testBinary || activeMemoryPolicy.ceiling != 0 {
		test.Fatalf("the test binary's policy is %+v, which would hold every graph it builds", activeMemoryPolicy)
	}
}

// One cohere run checking several projects never piles into itself: the Go and TypeScript project children it runs
// at once share its half of what is available, each through the environment runProject starts it with, so two at once
// take a quarter each and a child alone takes the half (#jrr6a5x). A Swift or format child holds no share and takes
// its own half, and a Go child beside them alone keeps the whole half: counting them starved the Go child on a 16 GB
// machine. A share inherited from a parent run is replaced, never divided again.
func TestProjectChildrenAtOnceShareTheRunsHalf(test *testing.T) {
	test.Parallel()
	const available = 64e9
	const half = "memory: collector off, ceiling 32 GB (half of 64 GB available)"
	goModule, typeScript := projectKindGoModule, projectKindTypeScriptProgram
	swift, folder := projectKindSwiftPackage, projectKindFolder
	for _, each := range []struct {
		name       string
		kinds      []projectKind
		runsAtOnce int
		// child is the position in kinds whose environment is read.
		child       int
		inherited   []string
		wantCeiling uint64
		wantLine    string
	}{
		{name: "two Go children at once take a quarter each", kinds: []projectKind{goModule, goModule},
			runsAtOnce: 4, wantCeiling: 16e9,
			wantLine: "memory: collector off, ceiling 16 GB (half of 64 GB available, shared by 2 projects at once)"},
		{name: "a Go and a TypeScript child at once take a quarter each", kinds: []projectKind{typeScript, goModule},
			runsAtOnce: 4, child: 1, wantCeiling: 16e9,
			wantLine: "memory: collector off, ceiling 16 GB (half of 64 GB available, shared by 2 projects at once)"},
		{name: "six Go projects four at once take an eighth each", kinds: []projectKind{goModule, goModule, goModule,
			goModule, goModule, goModule}, runsAtOnce: 4, wantCeiling: 8e9,
			wantLine: "memory: collector off, ceiling 8.0 GB (half of 64 GB available, shared by 4 projects at once)"},
		{name: "a Go child alone takes the half", kinds: []projectKind{goModule}, runsAtOnce: 4, wantCeiling: 32e9,
			wantLine: half},
		{name: "a Go child beside a Swift and a format child keeps the whole half",
			kinds: []projectKind{goModule, folder, swift}, runsAtOnce: 2, wantCeiling: 32e9, wantLine: half},
		{name: "a Swift child beside two Go children takes its own half",
			kinds: []projectKind{goModule, swift, goModule}, runsAtOnce: 4, child: 1, wantCeiling: 32e9,
			wantLine: half},
		{name: "a format child beside two Go children takes its own half",
			kinds: []projectKind{folder, goModule, goModule}, runsAtOnce: 4, wantCeiling: 32e9, wantLine: half},
		{name: "a Go child alone drops a share it inherited", kinds: []projectKind{goModule}, runsAtOnce: 4,
			inherited: []string{memoryShareVariable + "=3"}, wantCeiling: 32e9, wantLine: half},
		{name: "two Go children replace a share they inherited", kinds: []projectKind{goModule, goModule},
			runsAtOnce: 4, inherited: []string{memoryShareVariable + "=3"}, wantCeiling: 16e9,
			wantLine: "memory: collector off, ceiling 16 GB (half of 64 GB available, shared by 2 projects at once)"},
	} {
		shares := projectMemoryShares(each.kinds, each.runsAtOnce)
		environment := projectChildEnvironment(append([]string{"HOME=/nowhere"}, each.inherited...),
			discoveredProject{Kind: each.kinds[each.child]}, "child", "/nowhere", "", "", "", shares[each.child],
			"/nowhere/.cache/cohere")
		lookupEnvironment := func(name string) (string, bool) {
			for _, entry := range environment {
				if value, found := strings.CutPrefix(entry, name+"="); found {
					return value, true
				}
			}
			return "", false
		}
		policy := decideMemoryPolicy(lookupEnvironment, func() (uint64, error) { return available, nil })
		if policy.ceiling != each.wantCeiling {
			test.Errorf("%s: the child's ceiling is %d, want %d (environment %v)", each.name, policy.ceiling,
				each.wantCeiling, environment)
		}
		if got := policy.line(); got != each.wantLine {
			test.Errorf("%s: line %q, want %q", each.name, got, each.wantLine)
		}
	}
}

// A share only cohere's parent writes is read as no share when it is not a whole number of at least 1.
func TestAMalformedMemoryShareIsNoShare(test *testing.T) {
	test.Parallel()
	for _, value := range []string{"0", "-2", "two", ""} {
		lookupEnvironment := func(name string) (string, bool) {
			if name == memoryShareVariable {
				return value, true
			}
			return "", false
		}
		if share := memoryShare(lookupEnvironment); share != 1 {
			test.Errorf("%s=%q is a share of %d, want 1", memoryShareVariable, value, share)
		}
	}
}

// TestMemoryPolicyCollectsInAProcessThatAnswersManyRecords: collection off is for a run that dies seconds after it
// starts, and a `--stdin-files` process lives for every record, so its batch turns the collector on, and the report
// says so at the same ceiling. In a process cohere's policy was never applied to, a test binary or a host that embeds
// runs, the batch leaves the collector alone.
func TestMemoryPolicyCollectsInAProcessThatAnswersManyRecords(test *testing.T) {
	test.Parallel()
	noEnvironment := func(string) (string, bool) { return "", false }
	policy := decideMemoryPolicy(noEnvironment, func() (uint64, error) { return 108e9, nil })
	policy.collecting = true
	if got, want := policy.line(), "memory: collector at 200%, ceiling 54 GB (half of 108 GB available), since this "+
		"process answers many records"; got != want {
		test.Errorf("line %q, want %q", got, want)
	}
	collectForManyRecords()
	if memoryCollecting.Load() {
		test.Errorf("a batch in a process cohere's policy was never applied to turned the collector on")
	}
}

// TestAStdinBatchTurnsTheCollectorOnWhereThePolicyWasApplied: in a process cohere's policy was applied to (the binary's
// main does, a test binary does not), the batch sets the collector's percent to batchCollectorPercent and says so. The
// test applies the policy's one visible mark by hand, collection off and the applied flag, runs the batch's call, and
// reads the percent back through SetGCPercent, which returns the one it replaces.
//
// Not parallel: it writes the process's collector percent and the two flags every run's report reads. Its cleanup puts
// back all three: the percent to what it was when the test began, and memoryPolicyApplied and memoryCollecting to
// false, which is what a test binary holds, since no test applies the policy.
func TestAStdinBatchTurnsTheCollectorOnWhereThePolicyWasApplied(test *testing.T) {
	before := debug.SetGCPercent(-1)
	test.Cleanup(func() {
		debug.SetGCPercent(before)
		memoryPolicyApplied.Store(false)
		memoryCollecting.Store(false)
	})
	memoryPolicyApplied.Store(true)

	collectForManyRecords()

	if got := debug.SetGCPercent(-1); got != batchCollectorPercent {
		test.Errorf("the batch left the collector at %d percent, want %d", got, batchCollectorPercent)
	}
	if !memoryCollecting.Load() {
		test.Errorf("the batch turned the collector on and did not say so")
	}
}

// TestARunIsGosToCollectBetweenHalfItsCeilingAndTheStop pins when a ceiling is lifted and to what. Go's default
// collects once a heap has doubled, so at half the ceiling the two collect at the same size, and a run lifted any
// sooner would collect more often than it does under its ceiling. Past the stop neither has room, and the ceiling peaks
// lower.
func TestARunIsGosToCollectBetweenHalfItsCeilingAndTheStop(test *testing.T) {
	test.Parallel()
	alone := memoryPolicy{available: 16e9, share: 1, ceiling: 8e9}
	for live, want := range map[uint64]bool{
		0: false, 1e9: false, 4e9: false, 4e9 + 1: true, 8e9: true, 12.8e9: true, 12.8e9 + 1: false, 15e9: false,
	} {
		if got := alone.outgrown(live); got != want {
			test.Errorf("a run keeping %d bytes under a ceiling of 8 GB is Go's: %v, want %v", live, got, want)
		}
	}
	if got := alone.stop(); got != 12.8e9 {
		test.Errorf("a run alone stops at %d, want four fifths of the 16 GB available", got)
	}
	shared := memoryPolicy{available: 16e9, share: 4, ceiling: 2e9}
	if got := shared.stop(); got != 3.2e9 {
		test.Errorf("one of four projects stops at %d, want a quarter of four fifths of 16 GB", got)
	}
}

// memoryPolicyChildVariable has this test binary be the process TestRealCollectionsMoveARunBetweenTheTwo starts.
const memoryPolicyChildVariable = "COHERE_TEST_MEMORY_POLICY_CHILD"

// TestRealCollectionsMoveARunBetweenTheTwo applies a policy to a process and has the runtime collect while the process
// keeps less than half its ceiling, then more, then more than the stop, then less than that again, and reads what each
// collection left it under. The process is a child, since a policy goes on choosing for as long as its process lives.
func TestRealCollectionsMoveARunBetweenTheTwo(test *testing.T) {
	test.Parallel()
	if os.Getenv(memoryPolicyChildVariable) == "" {
		child := exec.Command(testExecutable(), "-test.run=^TestRealCollectionsMoveARunBetweenTheTwo$", "-test.v")
		child.Env = append(os.Environ(), memoryPolicyChildVariable+"=1")
		output, childError := child.CombinedOutput()
		if childError != nil ||
			!strings.Contains(string(output), "--- PASS: TestRealCollectionsMoveARunBetweenTheTwo") {
			test.Fatalf("the child didn't pass (%v):\n%s", childError, output)
		}
		return
	}
	policy := memoryPolicy{available: 1 << 30, share: 1, ceiling: 512 << 20}
	policy.apply()
	for _, each := range []struct {
		name    string
		keeps   uint64
		limit   uint64
		percent int
	}{
		{"under half its ceiling", 1 << 20, policy.ceiling, -1},
		{"over half its ceiling", policy.ceiling/2 + 1<<20, policy.stop(), liftedCollectorPercent},
		{"over the stop", policy.stop() + 1<<20, policy.ceiling, -1},
		{"under the stop again", policy.ceiling/2 + 1<<20, policy.stop(), liftedCollectorPercent},
	} {
		kept := make([]byte, each.keeps)
		var limit int64
		var percent int
		for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); {
			runtime.GC()
			// The choice is made beside this goroutine, and one that is wrong needs a moment to show.
			time.Sleep(20 * time.Millisecond)
			limit, percent = debug.SetMemoryLimit(-1), collectorPercent()
			if limit == int64(each.limit) && percent == each.percent {
				break
			}
		}
		if limit != int64(each.limit) || percent != each.percent {
			test.Fatalf("a run keeping %s (%d bytes) is under a limit of %d at %d%%, want %d at %d%%", each.name,
				liveHeapBytes(), limit, percent, each.limit, each.percent)
		}
		if lifted := each.percent != -1; memoryCeilingLifted.Load() != lifted {
			test.Errorf("a run keeping %s says its ceiling is lifted: %v", each.name, !lifted)
		}
		runtime.KeepAlive(kept)
	}
}

// collectorPercent is the process's collector percent, -1 with the collector off, read without setting it.
func collectorPercent() int {
	samples := []metrics.Sample{{Name: "/gc/gogc:percent"}}
	metrics.Read(samples)
	if percent := samples[0].Value.Uint64(); percent <= math.MaxInt32 {
		return int(percent)
	}
	return -1
}

// TestTheReportSaysACeilingWasLifted holds the report's line to what the process ended under, alone, shared and in a
// batch, whose own percent stands.
func TestTheReportSaysACeilingWasLifted(test *testing.T) {
	test.Parallel()
	const why = ", since the run kept more than half of its first ceiling, "
	for _, each := range []struct {
		policy memoryPolicy
		want   string
	}{
		{memoryPolicy{available: 36e9, share: 1, ceiling: 18e9, lifted: true},
			"memory: collector at 100%, ceiling 29 GB (four fifths of 36 GB available)" + why + "18 GB"},
		{memoryPolicy{available: 64e9, share: 2, ceiling: 16e9, lifted: true},
			"memory: collector at 100%, ceiling 26 GB (four fifths of 64 GB available, shared by 2 projects at once)" +
				why + "16 GB"},
		{memoryPolicy{available: 36e9, share: 1, ceiling: 18e9, lifted: true, collecting: true},
			"memory: collector at 200%, ceiling 29 GB (four fifths of 36 GB available)" + why + "18 GB"},
	} {
		if got := each.policy.line(); got != each.want {
			test.Errorf("line %q, want %q", got, each.want)
		}
	}
}

// TestALiftedBatchKeepsItsOwnCollectorPercent: a `--stdin-files` batch chose its percent as it started, so lifting its
// ceiling and putting it back move the limit and leave the percent alone.
//
// Not parallel: it sets the process's collector and memory limit and the two flags the report reads. Its cleanup puts
// back all four.
func TestALiftedBatchKeepsItsOwnCollectorPercent(test *testing.T) {
	percent, limit := debug.SetGCPercent(batchCollectorPercent), debug.SetMemoryLimit(-1)
	test.Cleanup(func() {
		debug.SetMemoryLimit(limit)
		debug.SetGCPercent(percent)
		memoryCollecting.Store(false)
		memoryCeilingLifted.Store(false)
	})
	memoryCollecting.Store(true)
	policy := memoryPolicy{available: 64e9, share: 1, ceiling: 32e9}

	for _, each := range []struct{ live, limit uint64 }{{20e9, policy.stop()}, {60e9, policy.ceiling}} {
		policy.choose(each.live)
		if got := debug.SetMemoryLimit(-1); got != int64(each.limit) {
			test.Errorf("a batch keeping %d bytes has a limit of %d, want %d", each.live, got, each.limit)
		}
		if got := collectorPercent(); got != batchCollectorPercent {
			test.Errorf("a batch keeping %d bytes collects at %d%%, want its own %d%%", each.live, got,
				batchCollectorPercent)
		}
	}
}
