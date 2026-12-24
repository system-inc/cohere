package program_test

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// unheardRuns is a project one of whose files, holder.ts, asks for none of its type errors to be heard, type-checked
// and walked again and again, with what each run keeps of its types.
type unheardRuns struct {
	test  *testing.T
	root  string
	types *program.TypesSection
	// crashed is what the last walk said crashed, and keepsFindings whether its findings are kept.
	crashed       []program.FileCrash
	keepsFindings bool
}

// newUnheardRuns writes the project, whose holder.ts holds a type nested depth deep that eight files import.
func newUnheardRuns(test *testing.T, depth int) *unheardRuns {
	test.Helper()
	files := map[string]string{
		"tsconfig.json": minimalConfiguration,
		"base.ts": "export type Deep<Size extends number, Held extends unknown[] = []> =\n" +
			"    Held['length'] extends Size ? Held : Deep<Size, [...Held, 0]> & { deep: Size };\n",
		"holder.ts": fmt.Sprintf("// @ts-nocheck\nimport type { Deep } from './base';\n"+
			"export interface Holder {\n    readonly held: Deep<%d>;\n}\n", depth),
	}
	for index := range 8 {
		files[fmt.Sprintf("uses%02d.ts", index)] = "import type { Holder } from './holder';\n" +
			"export function uses(holder: Holder): string {\n    return typeof holder;\n}\n"
	}
	return &unheardRuns{test: test, root: writeProject(test, files)}
}

// run is one run on checkers, which walks unless it only type-checks: how many files its rule was stopped on, and the
// files checked though the compiler skips them. before is called ahead of each of those checks, nil for nothing.
func (runs *unheardRuns) run(checkers int, walks bool, before func()) (stopped int, checked []string) {
	runs.test.Helper()
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: "tsconfig.json", CurrentDirectory: runs.root, Checkers: checkers,
	})
	if buildError != nil {
		runs.test.Fatal(buildError)
	}
	graph.Shapes, _ = graph.FileShapes(nil)
	reuse := program.NewTypeDiagnosticsReuse(runs.types, sha256.Sum256([]byte("options")))
	var parts program.TypeDiagnosticParts
	if walks {
		graph.FusedCheck = program.NewFusedCheckReusing(graph, reuse)
		var mutex sync.Mutex
		program.BeforeUnheardChecks(graph, func(sourceFile *ast.SourceFile) {
			mutex.Lock()
			checked = append(checked, path.Base(sourceFile.FileName().AsString()))
			mutex.Unlock()
			if before != nil {
				before()
			}
		})
		graph.FindingsReuse = program.NewFindingsReuse([sha256.Size]byte{}, nil, graph.Anchor)
		var result program.Result
		result, stopped = walkOnce(runs.test, graph, graph.ProjectFiles(), func(ruleContext rule.Context) {
			if path.Base(ruleContext.SourceFile.FileName().AsString())[:4] == "uses" {
				parameter := ruleContext.SourceFile.Statements.Nodes[1].AsFunctionDeclaration().Parameters.Nodes[0]
				askForProperties(ruleContext.TypeChecker, parameter.Name())
			}
		})
		runs.crashed, runs.keepsFindings = result.Coverage.FilesCrashed, !graph.FindingsReuse.IsRefused()
		if again, _ := walkOnce(runs.test, graph, graph.ProjectFiles(), func(rule.Context) {
			// It asks nothing: what crashed is said of every walk of the graph.
		}); len(again.Coverage.FilesCrashed) != len(runs.crashed) {
			runs.test.Errorf("a second walk says %v crashed, and the first %v", again.Coverage.FilesCrashed,
				runs.crashed)
		}
		parts = graph.FusedCheck.DiagnosticParts(context.Background(), graph)
		if !graph.FusedCheck.Reused() {
			graph.RecordFull(context.Background(), reuse, parts)
		}
	} else if reused, isReused := graph.CheckReusing(context.Background(), reuse); isReused {
		parts = reused
	} else {
		parts = graph.AllDiagnosticParts(context.Background())
		graph.RecordFull(context.Background(), reuse, parts)
	}
	reuse.FinishGlobals(parts.GlobalsClean())
	if !reuse.Unchanged() {
		runs.types = reuse.Recorded()
	}
	slices.Sort(checked)
	return stopped, slices.Compact(checked)
}

// write puts text in the project's file called name.
func (runs *unheardRuns) write(name string, text string) {
	runs.test.Helper()
	if writeError := os.WriteFile(filepath.Join(runs.root, name), []byte(text), 0o644); writeError != nil {
		runs.test.Fatal(writeError)
	}
}

// A run that only type-checks keeps a file the compiler skips as one with no errors, and nobody looked at it. The run
// that lints after it looks, so a type in it that the checker gives up on stops no rule, as in a run with nothing kept.
func TestAFileOnlyTypeCheckedIsStillWorkedOutBeforeRules(test *testing.T) {
	test.Parallel()
	for _, checkers := range []int{1, 4} {
		runs := newUnheardRuns(test, 5000)
		runs.run(checkers, false, nil)
		if runs.types == nil {
			test.Fatal("the run that type-checks kept nothing, so this shows nothing")
		}
		for _, when := range []string{"the first", "the second"} {
			if stopped, checked := runs.run(checkers, true, nil); stopped != 0 || len(checked) != 1 {
				test.Errorf("on %d checkers %s run that lints stopped the rule on %d files and checked %v, want none "+
					"and holder.ts", checkers, when, stopped, checked)
			}
		}
	}
}

// Once a run has worked such a file out and given up on nothing, the runs after take its word, one that only
// type-checks between them included, until something it can see changes.
func TestAFileWorkedOutOnceIsNotWorkedOutAgain(test *testing.T) {
	test.Parallel()
	runs := newUnheardRuns(test, 20)
	runs.run(4, false, nil)
	for _, step := range []struct {
		when   string
		walks  bool
		change string
		want   int
	}{
		{"the first run that lints", true, "", 1},
		{"the next", true, "", 0},
		{"a run that type-checks", false, "", 0},
		{"the run that lints after it", true, "", 0},
		{"one after an edit to what the file imports", true, "export type Deep<Size> = [Size];\n", 1},
		{"the one after that", true, "", 0},
	} {
		if step.change != "" {
			runs.write("base.ts", step.change)
		}
		if stopped, checked := runs.run(4, step.walks, nil); stopped != 0 || len(checked) != step.want {
			test.Errorf("%s stopped the rule on %d files and checked %v, want none and %d", step.when, stopped, checked,
				step.want)
		}
	}
}

// The compiler never checks such a file, so a checker can panic on one that tsc passes. The walk goes on and no other
// checker is sent to it, and it names the file as crashed and keeps nothing, since that checker's next answers may rest
// on what the panic left half done.
func TestAPanicOnAFileTheCompilerSkipsIsNamedAndNothingIsKept(test *testing.T) {
	test.Parallel()
	runs := newUnheardRuns(test, 20)
	for _, when := range []string{"the first run", "the next"} {
		calls := 0
		stopped, checked := runs.run(4, true, func() {
			calls++
			panic("a shape the checker never met")
		})
		if stopped != 0 || len(checked) != 1 || calls != 1 {
			test.Errorf("%s stopped the rule on %d files and sent %d checkers to %v, want none and one", when, stopped,
				calls, checked)
		}
		if len(runs.crashed) != 1 || path.Base(runs.crashed[0].FileName) != "holder.ts" || !runs.crashed[0].InChecker {
			test.Errorf("%s says %v crashed, want holder.ts, in the checker", when, runs.crashed)
		}
		if runs.types != nil || runs.keepsFindings {
			test.Errorf("%s kept type errors %t and findings %t, want neither", when, runs.types != nil,
				runs.keepsFindings)
		}
	}
	if runs.run(4, true, nil); runs.types == nil || !runs.keepsFindings || len(runs.crashed) != 0 {
		test.Errorf("with no panic the run says %v crashed, and kept type errors %t and findings %t", runs.crashed,
			runs.types != nil, runs.keepsFindings)
	}
}

// No rule is stopped in a file whose type errors nobody hears, so where only such files import one, no checker is sent
// to it. One file the project hears of that reaches it, through another even, is enough.
func TestAnUnheardFileOnlyOthersLikeItSeeIsNotChecked(test *testing.T) {
	test.Parallel()
	runs := newUnheardRuns(test, 20)
	runs.write("between.ts", "// @ts-nocheck\nexport type { Holder } from './holder';\n")
	runs.write("base.ts", "// @ts-nocheck\nexport type Deep<Size> = [Size];\n")
	unheard := "// @ts-nocheck\nimport type { Holder } from './between';\nexport type Uses = Holder;\n"
	for index := range 8 {
		runs.write(fmt.Sprintf("uses%02d.ts", index), unheard)
	}
	if _, checked := runs.run(4, true, nil); len(checked) != 0 {
		test.Errorf("with no file that anybody hears of, %v were checked", checked)
	}
	runs.write("uses03.ts", strings.TrimPrefix(unheard, "// @ts-nocheck\n"))
	_, checked := runs.run(4, true, nil)
	if want := []string{"base.ts", "between.ts", "holder.ts"}; !slices.Equal(checked, want) {
		test.Errorf("with one that reaches three of them, %v were checked, want %v", checked, want)
	}
}

// Every file sees what a silenced one declares for all, with no import of it: a script, a module that declares a
// global, and whatever either imports. With files the project hears of beside them, each is checked.
func TestAnUnheardFileEveryFileSeesIsChecked(test *testing.T) {
	test.Parallel()
	const imports = "import type { Holder } from './holder';\n"
	for name, row := range map[string]struct {
		declares string
		want     []string
	}{
		"a module that declares a global": {
			imports + "declare global {\n    interface Shared {\n        held: Holder;\n    }\n}\n",
			[]string{"holder.ts", "shared.ts"},
		},
		"a module that adds to another": {
			imports + "declare module './base' {\n    interface Added {\n        held: Holder;\n    }\n}\n",
			[]string{"holder.ts", "shared.ts"},
		},
		"a script, and what it imports the type of": {
			"interface Shared {\n    held: import('./holder').Holder;\n}\n", []string{"holder.ts", "shared.ts"},
		},
		"a module of its own": {imports + "export type Shared = Holder;\n", nil},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			runs := newUnheardRuns(test, 20)
			for index := range 8 {
				runs.write(fmt.Sprintf("uses%02d.ts", index),
					"export const one = 1;\nexport function uses(held: string): string {\n    return held;\n}\n")
			}
			runs.write("shared.ts", "// @ts-nocheck\n"+row.declares)
			if _, checked := runs.run(4, true, nil); !slices.Equal(checked, row.want) {
				test.Errorf("%v were checked, want %v", checked, row.want)
			}
		})
	}
}
