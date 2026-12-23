package program_test

import (
	"context"
	"crypto/sha256"
	"path/filepath"
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// A trial given the one before it checks only the files the change between their programs reaches, and finds what a
// whole check does. A run that keeps it says it replayed what the cache's table held and no more, since the rest it
// checked itself, and so writes the table. A trial before it that saw an error of no file is not replayed, and the
// table is.
func TestATrialReplaysTheOneBefore(test *testing.T) {
	test.Parallel()
	const leaf, other = "export const leaf = 1;\n", "export const other: string = 2;\n"
	root := writeProject(test, map[string]string{
		"tsconfig.json": minimalConfiguration,
		"leaf.ts":       leaf,
		"reader.ts":     "import { leaf } from './leaf';\nexport const read: number = leaf;\n",
		"other.ts":      other,
		"alone.ts":      "export const alone = 3;\n",
	})
	key := sha256.Sum256([]byte("compiler options"))
	check := func(reuse *program.TypeDiagnosticsReuse, changed string, globalsClean bool) []string {
		test.Helper()
		graph, buildError := program.Build(program.Options{
			ConfigurationFileName: "tsconfig.json", CurrentDirectory: root,
			Overlay: map[string]string{filepath.Join(root, "leaf.ts"): changed},
		})
		if buildError != nil {
			test.Fatalf("building: %v", buildError)
		}
		graph.Shapes, _ = graph.FileShapes(nil)
		parts, reused := graph.CheckReusing(context.Background(), reuse)
		if !reused {
			parts = graph.AllDiagnosticParts(context.Background())
			graph.RecordFull(context.Background(), reuse, parts)
		}
		reuse.FinishGlobals(globalsClean)
		return renderedFully(parts.All())
	}

	run := program.NewTypeDiagnosticsReuse(nil, key)
	first := run.Trial(nil)
	check(first, leaf, true)
	const broken = "export const leaf = 'one';\n"
	second := run.Trial(first)
	found := check(second, broken, true)
	if whole := check(run.Trial(nil), broken, true); !slices.Equal(found, whole) || len(whole) != 2 {
		test.Errorf("the second trial finds:\n%v\nand a whole check, which should find two errors:\n%v", found, whole)
	}
	if second.Replayed() != 2 {
		test.Errorf("the second trial replayed %d files, want other.ts and alone.ts", second.Replayed())
	}
	run.Keep(second)
	if run.Replayed() != 0 || run.Unchanged() {
		test.Errorf("a run with no table says it replayed %d files from it, and that it is unchanged: %t",
			run.Replayed(), run.Unchanged())
	}

	// The next run has the table that one wrote: what its first trial replays, its second still counts.
	next := program.NewTypeDiagnosticsReuse(run.Recorded(), key)
	replaying := next.Trial(nil)
	check(replaying, leaf, true)
	last := next.Trial(replaying)
	check(last, broken, true)
	next.Keep(last)
	if replaying.Replayed() != 2 || next.Replayed() != 2 {
		test.Errorf("the next run's trials replayed %d and %d files of the table's, want 2 and 2",
			replaying.Replayed(), next.Replayed())
	}

	// The table's record stands in for one that can't be replayed.
	unclean := next.Trial(nil)
	check(unclean, leaf, false)
	after := next.Trial(unclean)
	check(after, broken, true)
	if after.Replayed() != 4 {
		test.Errorf("after a trial that saw an error of no file, %d files replay, want the 4 the table holds",
			after.Replayed())
	}
}
