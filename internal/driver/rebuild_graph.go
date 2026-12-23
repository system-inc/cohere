package driver

import (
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
	yieldedFiles map[string]struct{},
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
		Yielded:               yieldedFiles,
		Overlay:               overlay,
		Inputs:                inputs,
	})
	if buildError != nil {
		return nil, time.Since(start), buildError
	}
	configureLintFrom(rebuilt, lintConfiguration, directory, invocation)
	return rebuilt, time.Since(start), nil
}
