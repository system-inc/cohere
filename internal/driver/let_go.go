package driver

import (
	"fmt"
	"runtime"
	"weak"

	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// testLetGoVariable is the instrument letGoOf reads.
const testLetGoVariable = "COHERE_TEST_LET_GO"

// letGoOf lets go of graph's program, called name, once nothing reads it again (program.Graph.LetGo), and has it
// collected, so what is built next takes its memory rather than more.
//
// The collection is asked for because nothing else would start one: a run's collector is off up to its ceiling
// (ApplyMemoryPolicy). It runs beside what comes next, and costs little, since what is left to mark is small: on a cold
// run over ahra that fixed one file, the peak was 22 GiB with it and 33 without, for the same CPU (#a29cv84). Where
// the policy set nothing, for a host or an environment that chose its own collector, that collector decides.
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
	if released.Value() != nil {
		held = "still held"
	}
	fmt.Fprintf(invocation.streams.errors, "let go: the %s program is %s, collected by %s, under %s\n", name, held,
		collector, testLetGoVariable)
	showWarning(invocation)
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
