package go_language

import (
	"encoding/json"
	"fmt"
	"runtime"
	"runtime/metrics"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/go_language/contract"
	"github.com/system-inc/cohere/internal/go_language/project"
)

// nearFullReaders is how many packages of nearFullWindows read base's Kind.
const nearFullReaders = 6

// nearFullWindows is threeExtraBuilds with a package base that most of the others read, whose Kind windows declares
// otherwise than every other platform, so the windows build's reads of it decline and its first load checks nearly
// every package of its graph from source, while the tagged build and the third platform each check only the package
// it alone compiles. lightTags more packages each compile a file under a tag of their own, each one more light build.
func nearFullWindows(test *testing.T, lightTags int) string {
	test.Helper()
	root := threeExtraBuilds(test)
	files := map[string]string{
		"internal/base/base.go": "// Package base is what most of the fixture's packages read, its Kind each " +
			"platform's own.\npackage base\n",
		"internal/base/kind.go": "//go:build !windows\n\npackage base\n\n// Kind is a number.\n" +
			"type Kind int\n",
		"internal/base/kind_windows.go": "package base\n\n// Kind is a name on windows.\ntype Kind string\n",
	}
	for index := range nearFullReaders {
		files[fmt.Sprintf("internal/reader%d/reader.go", index)] = fmt.Sprintf("// Package reader%d hands back "+
			"a base.Kind.\npackage reader%d\n\nimport \"example.com/builds/internal/base\"\n\n// Same is kind."+
			"\nfunc Same(kind base.Kind) base.Kind { return kind }\n", index, index)
	}
	for index := range lightTags {
		tag := fmt.Sprintf("gate_light_%d", index)
		directory := fmt.Sprintf("internal/light%d/", index)
		files[directory+"light.go"] = fmt.Sprintf("//go:build !%s\n\n// Package light%d is compiled one way "+
			"without its tag.\npackage light%d\n\n// Value is the package's value.\nconst Value = 1\n", tag, index,
			index)
		files[directory+"light_tagged.go"] = fmt.Sprintf("//go:build %s\n\n// Package light%d is compiled "+
			"another way under its tag.\npackage light%d\n\n// Value is the package's value.\nconst Value = 2\n",
			tag, index, index)
	}
	writeFixtureFiles(test, root, files)
	return root
}

// extraBuildRecords is the lint record's builds in a stream as written, but the host's, failing test when it has none.
func extraBuildRecords(test *testing.T, stream string) []contract.BuildRecord {
	test.Helper()
	for line := range strings.Lines(stream) {
		var record contract.LintRecord
		if !strings.HasPrefix(line, `{"kind":"lint"`) || json.Unmarshal([]byte(line), &record) != nil {
			continue
		}
		if len(record.Builds) < 2 {
			break
		}
		return record.Builds[1:]
	}
	test.Fatalf("the stream holds no lint record with builds beside the host's:\n%s", stream)
	return nil
}

// checksHalf reports whether record's first load checked at least half of its packages from source, the share at or
// above which a build's lint takes the whole budget.
func checksHalf(record contract.BuildRecord) bool {
	return record.CheckedFromSource*lintBudget >= heavyLintShare*record.PackagesLoaded
}

// A build that checks most of its packages from source lints alone (#b2t9xmf): over nearFullWindows at width 3, the
// records say windows checked at least half of its graph from source and the other two less than half, and with each
// lint made to hold its weight until every build has come to the gate, no lint ever held weight beside windows'. With
// the gate granting every weight at once, all three would hold weight together.
func TestNoLintHoldsWeightBesideANearFullOne(test *testing.T) {
	test.Parallel()
	steps := newGateSteps()
	everyReady := make(chan struct{})
	var readyLock sync.Mutex
	ready := 0
	configure := func(pipeline *pipeline) {
		pipeline.buildsWidthForced = 3
		extras := len(pipeline.described.builds) - 1
		pipeline.lintSteps = func(extra project.Build, step lintStep, weight int) {
			steps.step(extra, step, weight)
			switch step {
			case lintStepReady:
				readyLock.Lock()
				defer readyLock.Unlock()
				ready++
				if ready == extras {
					close(everyReady)
				}
			case lintStepTaken:
				// Every build comes to the gate without weight, so this ends whatever the gate does, and a gate that
				// lets a lint beside a near-full one has them hold weight together here.
				awaitStep(test, everyReady, "every build at the gate")
			case lintStepQueued, lintStepGiving:
			}
		}
	}
	pipeline, raw := runOverConfigured(test, nearFullWindows(test, 0), exitFindings, configure, "--no-cache")
	if pipeline.buildsAtOnce != 3 || len(pipeline.buildRuns) != 4 {
		test.Fatalf("the run ran %d builds beside the host's, %d at once, want 3 at once", len(pipeline.buildRuns)-1,
			pipeline.buildsAtOnce)
	}
	for _, record := range extraBuildRecords(test, raw) {
		windows := strings.HasPrefix(record.Target, "windows/")
		if record.PackagesLoaded == 0 || checksHalf(record) != windows {
			test.Errorf("%s checked %d of %d packages from source, want at least half for windows alone",
				record.Target, record.CheckedFromSource, record.PackagesLoaded)
		}
	}
	steps.lock.Lock()
	defer steps.lock.Unlock()
	if len(steps.beside) > 0 {
		test.Errorf("lints held weight beside a near-full one: %q", steps.beside)
	}
	if len(steps.taken) != 3 || steps.given != 3 || len(steps.holding) != 0 {
		test.Errorf("the builds took weight %d times and gave it back %d times, %v still holding, want three each",
			len(steps.taken), steps.given, steps.holding)
	}
}

// The gate admits in the order the builds come to it (#b2t9xmf): with one light build holding weight, windows, near
// full, comes and waits in line, and only then the other light build comes, which the budget would hold beside the
// first. It waits behind windows rather than pass it, so the builds take their weight light, windows, light, and the
// two that waited say so in their records. A gate that let a build the budget holds pass a waiting one would admit the
// second light build before windows.
func TestTheGateAdmitsInTheOrderTheBuildsCome(test *testing.T) {
	test.Parallel()
	steps := newGateSteps()
	var rolesLock sync.Mutex
	firstLight, secondLight := "", ""
	firstHolding := make(chan struct{})
	windowsInLine := make(chan struct{})
	secondAsked := make(chan struct{})
	var secondAskedOnce sync.Once
	// misweighed closes when a build comes with the wrong weight, windows light or another build near full: the order
	// the test plants can then never come, so every wait ends at once and the test fails with the weights it saw.
	misweighed := make(chan struct{})
	var misweighedOnce sync.Once
	role := func(name string) (bool, bool) {
		rolesLock.Lock()
		defer rolesLock.Unlock()
		return name == firstLight, name == secondLight
	}
	configure := func(pipeline *pipeline) {
		pipeline.buildsWidthForced = 3
		pipeline.lintSteps = func(extra project.Build, step lintStep, weight int) {
			steps.step(extra, step, weight)
			name := extra.String()
			heavy := weight >= lintBudget
			switch step {
			case lintStepReady:
				if heavy != (extra.OperatingSystem == "windows") {
					test.Errorf("%s came to the gate weighing %d of %d, want windows alone near full", name, weight,
						lintBudget)
					misweighedOnce.Do(func() { close(misweighed) })
					return
				}
				if heavy {
					awaitStepUnlessBroken(test, firstHolding, misweighed, "the first light build holding weight")
					return
				}
				rolesLock.Lock()
				first := firstLight == ""
				if first {
					firstLight = name
				} else {
					secondLight = name
				}
				rolesLock.Unlock()
				if !first {
					awaitStepUnlessBroken(test, windowsInLine, misweighed, "windows in line")
				}
			case lintStepQueued:
				if heavy && extra.OperatingSystem == "windows" {
					close(windowsInLine)
				}
				if _, second := role(name); second {
					secondAskedOnce.Do(func() { close(secondAsked) })
				}
			case lintStepTaken:
				first, second := role(name)
				if second {
					secondAskedOnce.Do(func() { close(secondAsked) })
				}
				// The first light build holds its weight until the second has asked for its own, in line or taken.
				if first {
					close(firstHolding)
					awaitStepUnlessBroken(test, secondAsked, misweighed, "the second light build asking for weight")
				}
			case lintStepGiving:
			}
		}
	}
	pipeline, raw := runOverConfigured(test, nearFullWindows(test, 0), exitFindings, configure, "--no-cache")
	if pipeline.buildsAtOnce != 3 || len(pipeline.buildRuns) != 4 {
		test.Fatalf("the run ran %d builds beside the host's, %d at once, want 3 at once", len(pipeline.buildRuns)-1,
			pipeline.buildsAtOnce)
	}
	windows := slices.IndexFunc(pipeline.buildRuns, func(run buildRun) bool {
		return run.build.OperatingSystem == "windows"
	})
	if windows < 1 {
		test.Fatal("the run checked no windows build beside the host's")
	}
	windowsName := pipeline.buildRuns[windows].build.String()
	steps.lock.Lock()
	taken := slices.Clone(steps.taken)
	steps.lock.Unlock()
	want := []string{firstLight, windowsName, secondLight}
	if !slices.Equal(taken, want) {
		test.Errorf("the builds took their weight in the order %q, want %q", taken, want)
	}
	for _, record := range extraBuildRecords(test, raw) {
		wantWaited := record.Target != firstLight
		if record.LintWaited != wantWaited {
			test.Errorf("%s's record says its lint waited %t, want %t", record.Target, record.LintWaited, wantWaited)
		}
	}
}

// Many light builds and one near-full side by side share the gate (#b2t9xmf): over nearFullWindows with four more
// tagged builds at width 4, windows alone checked at least half its packages from source, and no lint held weight
// beside windows'.
func TestManyLightBuildsNeverLintBesideANearFullOne(test *testing.T) {
	test.Parallel()
	steps := newGateSteps()
	configure := func(pipeline *pipeline) {
		pipeline.buildsWidthForced = 4
		pipeline.lintSteps = steps.step
	}
	pipeline, raw := runOverConfigured(test, nearFullWindows(test, 4), exitFindings, configure, "--no-cache")
	if pipeline.buildsAtOnce != 4 || len(pipeline.buildRuns) != 8 {
		test.Fatalf("the run ran %d builds beside the host's, %d at once, want 7, 4 at once", len(pipeline.buildRuns)-1,
			pipeline.buildsAtOnce)
	}
	heavy := 0
	for _, record := range extraBuildRecords(test, raw) {
		if checksHalf(record) {
			heavy++
		}
	}
	if heavy != 1 {
		test.Errorf("%d builds checked at least half their packages from source, want windows alone", heavy)
	}
	steps.lock.Lock()
	defer steps.lock.Unlock()
	if len(steps.beside) > 0 {
		test.Errorf("lints held weight beside a near-full one: %q", steps.beside)
	}
}

// One build at a time never waits at the gate: over nearFullWindows at width 1 no build's lint is in line, and every
// extra build's record says its lint did not wait.
func TestOneBuildAtATimeNeverWaitsAtTheGate(test *testing.T) {
	test.Parallel()
	steps := newGateSteps()
	pipeline, raw := runOverConfigured(test, nearFullWindows(test, 0), exitFindings, func(pipeline *pipeline) {
		pipeline.buildsWidthForced = 1
		pipeline.lintSteps = steps.step
	}, "--no-cache")
	if pipeline.buildsAtOnce != 1 || len(pipeline.buildRuns) != 4 {
		test.Fatalf("the run ran %d builds beside the host's, %d at once, want 3, one at a time",
			len(pipeline.buildRuns)-1, pipeline.buildsAtOnce)
	}
	for _, record := range extraBuildRecords(test, raw) {
		if record.LintWaited || record.LintWaitMilliseconds != 0 {
			test.Errorf("%s's lint waited %t, %d ms, one build at a time", record.Target, record.LintWaited,
				record.LintWaitMilliseconds)
		}
	}
	steps.lock.Lock()
	defer steps.lock.Unlock()
	if len(steps.queued) > 0 || len(steps.taken) != 3 {
		test.Errorf("one build at a time, %v waited in line and %d took weight, want none and three", steps.queued,
			len(steps.taken))
	}
}

// A build's weight is its share of packages checked from source, rounded up, and the whole budget at or above one
// half; a load of no package weighs nothing.
func TestALintsWeightIsItsShareCheckedFromSource(test *testing.T) {
	test.Parallel()
	for _, each := range []struct {
		checked int
		loaded  int
		want    int
	}{
		{checked: 0, loaded: 12, want: 0},
		{checked: 1, loaded: 12, want: 84},
		{checked: 5, loaded: 12, want: 417},
		{checked: 6, loaded: 12, want: lintBudget},
		{checked: 5, loaded: 9, want: lintBudget},
		{checked: 12, loaded: 12, want: lintBudget},
		{checked: 0, loaded: 0, want: 0},
	} {
		if got := lintWeight(each.checked, each.loaded); got != each.want {
			test.Errorf("%d of %d checked from source weighs %d, want %d", each.checked, each.loaded, got, each.want)
		}
	}
}

// The sampler under `--timing` keeps the largest live heap it saw while the rules ran, not the last (#rmzehfg): 256 MiB
// held across two of its collections and let go before it stops is still in the peak it returns.
//
// Not parallel: it measures this process's live heap, which another test's run would move.
func TestTheLintPeakIsTheLargestHeapSampled(test *testing.T) {
	const heldBytes = 256 << 20
	stop := heldWhileLinting(time.Millisecond)
	held := make([]byte, heldBytes)
	for index := range held {
		held[index] = 1
	}
	forced := []metrics.Sample{{Name: forcedCyclesMetric}}
	metrics.Read(forced)
	since, counted := forcedCycles(forced)
	if !counted {
		test.Skip("this runtime counts no forced collections, so the test cannot tell when the sampler has sampled")
	}
	deadline := time.Now().Add(30 * time.Second)
	for cycles := since; cycles < since+2; cycles, _ = forcedCycles(forced) {
		if time.Now().After(deadline) {
			test.Fatal("the sampler forced no two collections in 30 s")
		}
		time.Sleep(time.Millisecond)
		metrics.Read(forced)
	}
	runtime.KeepAlive(held)
	held = nil
	peak := stop()
	if after := forcedLiveHeapBytes(); peak < heldBytes || peak <= after+heldBytes/2 {
		test.Errorf("the sampled peak is %d bytes, with %d live once it was let go, want at least the %d held, "+
			"well above the heap after", peak, after, heldBytes)
	}
}
