//go:build cohere_rules

package driver

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// What a run on one checker keeps answers for no ordinary run, nor the other way round (#vd2h129). The project is clean
// on one checker, where Half.ts has it work out half of the type in Whole.ts first, and refused on twelve. The findings
// kept beside the types are no more the other's.
func TestARunOnOneCheckerAnswersForNoOrdinaryRun(test *testing.T) {
	test.Parallel()
	const single = "--single-threaded"
	for name, phases := range map[string][]string{"types alone": {"--types"}, "a whole run": {"--no-fix"}} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := writeCheckerCountProject(test)
			run := func(flags ...string) (string, int) {
				output, exitCode := runInProcess(test, root, nil, slices.Concat(phases, flags)...)
				return findingsAt(root, output), exitCode
			}
			alone, aloneExit := run(single, "--no-cache")
			ordinary, ordinaryExit := run("--no-cache")
			if strings.Contains(alone, "TS5114") || !strings.Contains(ordinary, "TS5114") || ordinaryExit == 0 {
				test.Fatalf("with no cache one checker exits %d and finds\n%s\nand twelve exit %d and find\n%s",
					aloneExit, alone, ordinaryExit, ordinary)
			}
			for _, step := range []struct {
				flags []string
				want  string
				exit  int
			}{
				{[]string{single}, alone, aloneExit},
				{nil, ordinary, ordinaryExit},
				{[]string{single}, alone, aloneExit},
			} {
				if found, exitCode := run(step.flags...); found != step.want || exitCode != step.exit {
					test.Errorf("a run with %v exits %d and finds\n%s\nand with no cache it exits %d and finds\n%s",
						step.flags, exitCode, found, step.exit, step.want)
				}
			}
		})
	}
	// A run under --single-threaded keeps no findings and reads none, so the instrument asks here. The project is clean
	// on any number of checkers, so lint runs after the types.
	test.Run("findings", func(test *testing.T) {
		test.Parallel()
		root := writeOneTypeScriptProject(test)
		writeTree(test, root, map[string]string{
			"Cohere.ts":         templateSettings(),
			"source/Other.ts":   "export const other = 1;\n",
			"source/Another.ts": "export const another = 1;\n",
		})
		edits := 1
		// replayed is how many files' findings a run after an edit takes from an earlier one.
		replayed := func(environment []string) int {
			edits++
			writeTree(test, root, map[string]string{
				"source/Value.ts": fmt.Sprintf("export const value = %d;\n", edits),
			})
			output, _ := runInProcess(test, root, environment, "--no-fix", "--json")
			return summaryOfRun(test, output).Cache.FilesReplayed
		}
		for _, environment := range [][]string{{testCheckersVariable + "=1"}, nil} {
			if files := replayed(environment); files != 0 {
				test.Errorf("a run with %v replays %d files' findings from one on other checkers", environment, files)
			}
			if replayed(environment) == 0 {
				test.Fatalf("a run with %v replays nothing of its own, so this proves nothing", environment)
			}
		}
	})
}

// writeCheckerCountProject is a project whose one deep type is worked out on one checker and given up on by twelve.
func writeCheckerCountProject(test *testing.T) string {
	test.Helper()
	root := writeOneTypeScriptProject(test)
	writeTree(test, root, map[string]string{
		"Cohere.ts":      templateSettings(),
		"source/Grow.ts": growType,
		"source/Half.ts": "import type { NestType, ThirtyType } from './Grow';\n\n" +
			"export interface HalfInterface {\n    readonly held: NestType<ThirtyType>;\n}\n",
		"source/Whole.ts": "import type { NestType, ThirtyType } from './Grow';\n\n" +
			"export interface WholeInterface {\n    readonly held: NestType<[...ThirtyType, ...ThirtyType]>;\n}\n",
	})
	return root
}
