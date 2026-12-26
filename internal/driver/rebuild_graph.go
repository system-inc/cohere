package driver

import (
	"fmt"
	"time"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// rebuildGraph reconstructs the type graph after files on disk have changed.
//
// The graph is a snapshot of the bytes as they were when it was built. Once the fix phase rewrites
// a file, every later phase reading that graph is reading source that no longer exists: the same
// stale-read corruption the fix pass refuses internally, one level up and with a wider blast
// radius, because a type diagnostic against deleted text points at a line nobody can find.
//
// It costs a full rebuild, which is why it only happens when something actually changed.
//
// overlay is text to read in place of the disk's, for the type guard's program over fixes not written yet, and inputs
// is told what that program looks up, since its verdict is the run's (typeGuard). Both nil for a rebuild from disk.
func rebuildGraph(
	invocation *cohereInvocation,
	configurationFileName string,
	directory string,
	singleThreaded bool,
	lintConfiguration *settings.Configuration,
	yield projectYield,
	overlay map[string]string,
	inputs *program.InputRecorder,
) (*program.Graph, time.Duration, error) {
	start := time.Now()
	// The check's stats predate the rewrite. See distrustCheckStats.
	distrustCheckStats(invocation)
	rebuilt, buildError := program.Build(program.Options{
		ConfigurationFileName: configurationFileName,
		FallbackModules:       cohereFallbackModules(),
		CurrentDirectory:      directory,
		SingleThreaded:        singleThreaded,
		Checkers:              testCheckerCount(invocation),
		ContentPack:           openContentPack(invocation, directory),
		Yielded:               yield.yieldedFiles(),
		OtherProjects:         yield.OtherProjects,
		Overlay:               overlay,
		Inputs:                inputs,
		LibraryParses:         invocation.libraryParses,
	})
	if buildError != nil {
		return nil, time.Since(start), buildError
	}
	invocation.programBuilt(configurationFileName)
	rebuilt.CheckerCrashesOn = invocation.environmentValue(testCheckerCrashVariable)
	configureLintFrom(rebuilt, lintConfiguration, directory, invocation)
	return rebuilt, time.Since(start), nil
}

// rebuiltFor is why the graph was rebuilt after the fix phase, as the run says it: files changed, or none, on a run
// that let go of the walked program to check its fixes and then held them all.
func rebuiltFor(filesChanged int) string {
	if filesChanged == 0 {
		return "no fix was kept, so every later phase reads the text as it was"
	}
	return fmt.Sprintf("%d files changed, so every later phase reads the new text", filesChanged)
}
