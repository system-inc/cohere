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
	"slices"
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
		if got := alone.outgrown(live, stopWithin(alone.startingRoom())); got != want {
			test.Errorf("a run keeping %d bytes under a ceiling of 8 GB is Go's: %v, want %v", live, got, want)
		}
	}
	if got := stopWithin(alone.startingRoom()); got != 12.8e9 {
		test.Errorf("a run alone stops at %d, want four fifths of the 16 GB available", got)
	}
	shared := memoryPolicy{available: 16e9, share: 4, ceiling: 2e9}
	if got := stopWithin(shared.startingRoom()); got != 3.2e9 {
		test.Errorf("one of four projects stops at %d, want a quarter of four fifths of 16 GB", got)
	}
	for stop, want := range map[uint64]bool{8e9 - 1: false, 8e9: false, 8e9 + 1: true} {
		if got := alone.outgrown(7e9, stop); got != want {
			test.Errorf("a run with a ceiling of 8 GB and a stop of %d is Go's: %v, want %v", stop, got, want)
		}
	}
}

// TestARunsRoomIsWhatIsFreeAndWhatItHolds: what is available as a run asks leaves out what the run itself holds, so
// the two together are its room, and never more than its share of what was available as it started. Memory that can't
// be read is no room at all, which leaves the run under its ceiling.
func TestARunsRoomIsWhatIsFreeAndWhatItHolds(test *testing.T) {
	test.Parallel()
	policy := memoryPolicy{available: 16e9, share: 2, ceiling: 4e9}
	for _, row := range []struct {
		name            string
		available, held uint64
		failure         error
		want            uint64
	}{
		{"a neighbor holds most of it", 1e9, 5e9, nil, 6e9},
		{"nobody else holds any", 11e9, 5e9, nil, 8e9},
		{"it can't be read", 11e9, 5e9, errors.New("no such file"), 0},
	} {
		if got := policy.room(row.available, row.held, row.failure); got != row.want {
			test.Errorf("%s: a room of %d, want %d", row.name, got, row.want)
		}
	}
}

// TestWhatAProcessHoldsGrowsByWhatItTakes asks a process of its own, since the tests beside this one take memory and
// give it back while it looks.
func TestWhatAProcessHoldsGrowsByWhatItTakes(test *testing.T) {
	test.Parallel()
	if !isMemoryPolicyChild(test) {
		return
	}
	held := heldBytes()
	kept := make([]byte, 64<<20)
	for index := range kept {
		kept[index] = 1
	}
	if grown := heldBytes(); held == 0 || grown < held+32<<20 {
		test.Errorf("a process that took 64 MiB more holds %d bytes, and %d before", grown, held)
	}
	runtime.KeepAlive(kept)
}

// memoryPolicyChildVariable has this test binary be the process isMemoryPolicyChild starts.
const memoryPolicyChildVariable = "COHERE_TEST_MEMORY_POLICY_CHILD"

// isMemoryPolicyChild is whether this process is the one a test about a whole process's memory runs in. In any other it
// starts that one, which runs the test alone, and fails the test unless it passed there.
func isMemoryPolicyChild(test *testing.T) bool {
	test.Helper()
	if os.Getenv(memoryPolicyChildVariable) != "" {
		return true
	}
	child := exec.Command(testExecutable(), "-test.run=^"+test.Name()+"$", "-test.v")
	child.Env = append(os.Environ(), memoryPolicyChildVariable+"=1")
	output, childError := child.CombinedOutput()
	if childError != nil || !strings.Contains(string(output), "--- PASS: "+test.Name()) {
		test.Errorf("the child didn't pass (%v):\n%s", childError, output)
	}
	return false
}

// TestRealCollectionsMoveARunBetweenTheTwo applies a policy to a process and has the runtime collect while the process
// keeps less than half its ceiling, then more, then more than the stop, then less than that again, and reads what each
// collection left it under. The process is a child, since a policy goes on choosing for as long as its process lives.
func TestRealCollectionsMoveARunBetweenTheTwo(test *testing.T) {
	test.Parallel()
	if !isMemoryPolicyChild(test) {
		return
	}
	policy := memoryPolicy{available: 1 << 30, share: 1, ceiling: 512 << 20,
		readAvailable: func() (uint64, error) { return 1 << 30, nil }}
	policy.apply()
	stop := stopWithin(policy.startingRoom())
	for _, each := range []struct {
		name    string
		keeps   uint64
		limit   uint64
		percent int
	}{
		{"under half its ceiling", 1 << 20, policy.ceiling, -1},
		{"over half its ceiling", policy.ceiling/2 + 1<<20, stop, liftedCollectorPercent},
		{"over the stop", stop + 1<<20, policy.ceiling, -1},
		{"under the stop again", policy.ceiling/2 + 1<<20, stop, liftedCollectorPercent},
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
		if lifted := each.percent != -1; (memoryLiftedRoom.Load() != 0) != lifted {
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

// TestARunWhoseNeighborGrewGoesBackUnderItsCeiling: each collection asks the room again, so a lifted run's stop comes
// down as another run takes the memory it was counting on, and its ceiling comes back once that room is no better. A
// run that keeps less than half its ceiling never asks.
//
// Not parallel: it sets the process's collector and memory limit and the flag the report reads. Its cleanup puts back
// all three.
func TestARunWhoseNeighborGrewGoesBackUnderItsCeiling(test *testing.T) {
	percent, limit := debug.SetGCPercent(-1), debug.SetMemoryLimit(-1)
	test.Cleanup(func() {
		debug.SetMemoryLimit(limit)
		debug.SetGCPercent(percent)
		memoryLiftedRoom.Store(0)
		memoryHighestRoom.Store(0)
	})
	policy := memoryPolicy{available: 64e9, share: 1, ceiling: 32e9}
	for _, each := range []struct {
		name             string
		live, room, want uint64
		percent          int
	}{
		{"all of it is free", 20e9, 64e9, stopWithin(64e9), liftedCollectorPercent},
		{"a neighbor took some", 20e9, 50e9, stopWithin(50e9), liftedCollectorPercent},
		{"a neighbor took the rest", 20e9, 40e9, policy.ceiling, -1},
		{"the neighbor ended", 20e9, 64e9, stopWithin(64e9), liftedCollectorPercent},
	} {
		policy.choose(each.live, func() uint64 { return each.room })
		if got := debug.SetMemoryLimit(-1); got != int64(each.want) || collectorPercent() != each.percent {
			test.Errorf("%s: a limit of %d at %d%%, want %d at %d%%", each.name, got, collectorPercent(), each.want,
				each.percent)
		}
		// Put back under its ceiling or lifted again by less, a run was once raised this far, and says so.
		if used := policy.use(true, memoryHighestRoom.Load()); used.RaisedToBytes != stopWithin(64e9) ||
			used.LimitBytes != policy.ceiling || used.AvailableBytes != policy.available {
			test.Errorf("%s: the run says %+v of its memory, want its limit, what was free and the highest it had",
				each.name, *used)
		}
	}
	policy.choose(1e9, func() uint64 {
		test.Error("a run that keeps little asked how much room it has")
		return 0
	})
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
		{memoryPolicy{available: 36e9, share: 1, ceiling: 18e9, lifted: 36e9},
			"memory: collector at 100%, ceiling 29 GB (four fifths of 36 GB available)" + why + "18 GB"},
		{memoryPolicy{available: 64e9, share: 2, ceiling: 16e9, lifted: 32e9},
			"memory: collector at 100%, ceiling 26 GB (four fifths of 64 GB available, shared by 2 projects at once)" +
				why + "16 GB"},
		{memoryPolicy{available: 36e9, share: 1, ceiling: 18e9, lifted: 25e9},
			"memory: collector at 100%, ceiling 20 GB (four fifths of the 25 GB it could hold by then)" + why +
				"18 GB"},
		{memoryPolicy{available: 36e9, share: 1, ceiling: 18e9, lifted: 36e9, collecting: true},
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
		memoryLiftedRoom.Store(0)
		memoryHighestRoom.Store(0)
	})
	memoryCollecting.Store(true)
	policy := memoryPolicy{available: 64e9, share: 1, ceiling: 32e9}

	for _, each := range []struct{ live, room, limit uint64 }{
		{20e9, 64e9, stopWithin(64e9)}, {60e9, 64e9, policy.ceiling},
	} {
		policy.choose(each.live, func() uint64 { return each.room })
		if got := debug.SetMemoryLimit(-1); got != int64(each.limit) {
			test.Errorf("a batch keeping %d bytes has a limit of %d, want %d", each.live, got, each.limit)
		}
		if got := collectorPercent(); got != batchCollectorPercent {
			test.Errorf("a batch keeping %d bytes collects at %d%%, want its own %d%%", each.live, got,
				batchCollectorPercent)
		}
	}
}

// TestARunSaysNothingOfAMemoryPolicyItNeverHad: a host that embeds a run decides a policy and never applies it, and a
// process whose environment sets the collector has none to apply.
func TestARunSaysNothingOfAMemoryPolicyItNeverHad(test *testing.T) {
	test.Parallel()
	policy := memoryPolicy{available: 64e9, share: 1, ceiling: 32e9}
	if used := policy.use(false, 0); used != nil {
		test.Errorf("a run in a host with its own collector says %+v", *used)
	}
	if used := (memoryPolicy{environment: "GOGC=100"}).use(true, 0); used != nil {
		test.Errorf("a run whose environment sets the collector says %+v", *used)
	}
	if used := policy.use(true, 0); used == nil || *used != (memoryUse{LimitBytes: 32e9, AvailableBytes: 64e9}) {
		test.Errorf("a run under the policy says %+v, want its limit and what was free", used)
	}
}

// TestAJsonSummarySaysWhatMemoryItsRunHad: a cold run, one that replays part of it and one that replays all of it each
// say the limit they started under and what was free, and leave out a raise that never came. A run whose environment
// sets the collector says nothing, and so does one started in a test's process, which has no policy of cohere's.
func TestAJsonSummarySaysWhatMemoryItsRunHad(test *testing.T) {
	test.Parallel()
	binary, root := buildCohere(test), test.TempDir()
	writeTree(test, root, map[string]string{
		".gitignore":    ".cache/\n",
		"tsconfig.json": fixScopeTsconfig,
		"Tidy.ts":       "export const tidy = 1;\n",
	})
	memoryOf := func(output string) *memoryUse {
		test.Helper()
		return summaryOfRun(test, output).Memory
	}
	arguments := []string{"--no-fix", "--no-format", "--json"}
	// A test may run under a collector of its own, which a run it starts would inherit.
	policed := func(more ...string) string {
		test.Helper()
		command := exec.Command(binary, append(slices.Clone(arguments), more...)...)
		command.Dir = root
		command.Env = slices.DeleteFunc(os.Environ(), func(variable string) bool {
			return strings.HasPrefix(variable, "GOGC=") || strings.HasPrefix(variable, "GOMEMLIMIT=")
		})
		// Ignored: an exit code says what the run found, and the summary is what is asked here.
		output, _ := command.Output()
		return string(output)
	}
	for _, each := range []struct{ name, output string }{
		{"cold", policed("--no-cache")}, {"recording", policed()}, {"replayed whole", policed()},
	} {
		used := memoryOf(each.output)
		if used == nil || used.AvailableBytes == 0 || used.LimitBytes == 0 || used.LimitBytes >= used.AvailableBytes ||
			used.RaisedToBytes != 0 {
			test.Errorf("%s: the run says %+v of its memory, want a limit under what was free and no raise:\n%s",
				each.name, used, each.output)
		}
	}
	collected, _ := runCohereWithEnvironment(test, binary, root, []string{"GOGC=100"}, arguments...)
	if used := memoryOf(collected); used != nil {
		test.Errorf("a run whose environment sets the collector says %+v of a policy it never had", *used)
	}
	inProcess, _ := runInProcess(test, root, nil, arguments...)
	if used := memoryOf(inProcess); used != nil {
		test.Errorf("a run in a host with a collector of its own says %+v of a policy it never had", *used)
	}
}
