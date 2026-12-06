package program

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/incremental"
)

// NewIncrementalSession prepares a warm-capable pass whose build info is kept in cacheDirectory, cohere's own
// cache directory for this project. Returns nil when the graph cannot support one, which is a reason to run the
// full pass rather than an error: no compiler host, no config, no cache directory, or a tsconfig without
// `incremental` (or `composite`, which implies it) all mean the caller should use AllDiagnostics.
//
// The build info is never read from or written to the config's own build-info path. That path is in the
// project, beside the tsconfig or under its outDir, and a checker that wrote there would dirty the tree it
// judges; a build info tsc left there is tsc's, read only to seed signatures (SeedSignatures).
func (graph *Graph) NewIncrementalSession(cacheDirectory string) *IncrementalSession {
	if graph.CompilerHost == nil || graph.Configuration == nil || cacheDirectory == "" {
		return nil
	}
	if !graph.Configuration.CompilerOptions().IsIncremental() {
		return nil
	}

	// The host must be the one this graph's program was built with. Build info paths resolve
	// relative to it, so a fresh host with a different current directory resolves them
	// elsewhere and reports every file as changed. Silently, and in the direction that looks
	// like a cold cache rather than like a bug.
	host := incremental.CreateHost(graph.CompilerHost)

	// A nil previous program is a cold start, not a failure: no build info in the cache, a version
	// mismatch, or a non-incremental one all return nil and all mean check everything.
	buildInfoFile := filepath.Join(cacheDirectory, graph.buildInfoFileName())
	reader := incremental.StoredBuildInfoReader(func() ([]byte, bool) {
		text, readError := os.ReadFile(buildInfoFile)
		// Any failure to read, a missing file above all, is a cold start, as upstream's own reader treats it.
		return text, readError == nil
	})
	previous := incremental.ReadBuildInfoProgram(graph.Configuration, reader, graph.CompilerHost)

	incrementalProgram := incremental.NewProgram(graph.Program, previous, host)
	if incrementalProgram == nil {
		return nil
	}
	return &IncrementalSession{graph: graph, program: incrementalProgram, buildInfoFile: buildInfoFile}
}

// buildInfoFileName names this graph's build info in the cache directory by its tsconfig's path, so two configs
// whose runs share a cache directory never read each other's. The file names inside a build info are relative to
// the config's own build-info path, so one read back under another config would find every file new.
func (graph *Graph) buildInfoFileName() string {
	configurationPath := sha256.Sum256([]byte(graph.Configuration.ConfigFileName().AsString()))
	return "typescript-" + hex.EncodeToString(configurationPath[:8]) + ".tsbuildinfo"
}

// IncrementalDiagnostics is the one-shot form: check warm and persist for next time in cacheDirectory, falling
// back to the full pass when the graph cannot support a session.
//
// Prefer this at a call site that just wants the findings. Use NewIncrementalSession directly
// when the caller needs to decide whether to write, for example when it is about to report a
// failure and would rather not persist state from a run it is discarding.
func (graph *Graph) IncrementalDiagnostics(callerContext context.Context, cacheDirectory string) []*ast.Diagnostic {
	session := graph.NewIncrementalSession(cacheDirectory)
	if session == nil {
		return graph.AllDiagnostics(callerContext)
	}
	diagnostics := session.Diagnostics(callerContext)
	session.Write(callerContext)
	return diagnostics
}
