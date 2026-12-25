package driver

import (
	"fmt"
	"runtime"
	"time"
	"weak"

	"github.com/microsoft/TypeScript/tsc/shim/compiler"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// testLetGoVariable is the instrument letGoOf reads.
const testLetGoVariable = "COHERE_TEST_LET_GO"

// letGoWithin is how long a program let go has to be gone under that instrument. One something keeps waits all of it.
const letGoWithin = time.Minute

// longestLetGoPause is the most collectUntilGone waits between two collections.
const longestLetGoPause = 50 * time.Millisecond

// letGoOf lets go of graph's program, called name, once nothing reads it again (program.Graph.LetGo), and has it
// collected, so what is built next takes its memory rather than more.
//
// The collection is asked for because nothing else would start one: a run's collector is off up to its ceiling
// (ApplyMemoryPolicy). It runs beside what comes next, and costs little, since what is left to mark is small: on a cold
// run over a large project that fixed one file, the peak was 22 GiB with it and 33 without, for the same CPU
// (#a29cv84). Where the policy set nothing, for a host or an environment that chose its own collector, that collector
// decides.
//
// Under the COHERE_TEST_LET_GO instrument it waits for that collection, or makes one where the run asked for none, and
// says whether the program is gone and whose collection it was, so a test can tell that nothing the run keeps still
// holds the program and that the run's own collection is what frees it.
func letGoOf(invocation *cohereInvocation, graph *program.Graph, name string) {
	if graph.IsLetGo() {
		return
	}
	released := weak.Make(graph.Program)
	graph.LetGo()
	collected := collectWhatWasLetGo()
	if invocation.environmentValue(testLetGoVariable) == "" {
		return
	}
	collector := "the run"
	if collected == nil {
		collector = "the test"
		runtime.GC()
	} else {
		<-collected
	}
	held := "gone"
	again, isGone := collectUntilGone(released)
	switch {
	case !isGone:
		held = "still held"
	case again > 0:
		collector += " and " + counted(again, "more collection", "more collections")
	}
	fmt.Fprintf(invocation.streams.errors, "let go: the %s program is %s, collected by %s, under %s\n", name, held,
		collector, testLetGoVariable)
	showWarning(invocation)
}

// collectUntilGone collects until released is gone or letGoWithin has passed, and returns how many times it did and
// whether it is gone. A goroutine that checked a file for the program can have told its caller it is done and not have
// ended yet, and the collector takes what is left on its stack for a use. That passes once it runs again, which a busy
// machine can put off, so the limit is a time and not a number of looks.
func collectUntilGone(released weak.Pointer[compiler.Program]) (int, bool) {
	started := time.Now()
	pause := time.Millisecond
	for again := 0; ; again++ {
		if released.Value() == nil {
			return again, true
		}
		if time.Since(started) > letGoWithin {
			return again, false
		}
		time.Sleep(pause)
		pause = min(2*pause, longestLetGoPause)
		runtime.GC()
	}
}

// collectWhatWasLetGo starts a collection where the run's own memory policy left the collector off, and returns at
// once with a channel that closes when it is done. Nil where another collector decides, and none was started.
func collectWhatWasLetGo() <-chan struct{} {
	if !memoryPolicyApplied.Load() {
		return nil
	}
	collected := make(chan struct{})
	go func() {
		defer close(collected)
		runtime.GC()
	}()
	return collected
}
