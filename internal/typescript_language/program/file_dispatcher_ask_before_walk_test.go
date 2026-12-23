package program_test

import (
	"context"
	"fmt"
	"path"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// requireEnds fails when walk is not over within a minute, since a worker that waits for a read nobody makes waits
// forever.
func requireEnds(test *testing.T, walk func()) {
	test.Helper()
	over := make(chan struct{})
	go func() {
		defer close(over)
		walk()
	}()
	select {
	case <-over:
	case <-time.After(time.Minute):
		test.Fatal("the workers were still waiting on one another after a minute")
	}
}

func noFile(*ast.SourceFile) bool { return false }

// A file asked about before it is walked has every file read, each once and on its owner, with no worker holding a
// checker while it waits: whether every file is asked about or one is, and whether files are then walked by a rule
// that waits on the same read with its checker held.
func TestAnAskBeforeTheWalkReadsEachFileOnItsOwner(test *testing.T) {
	test.Parallel()
	oddFile := func(sourceFile *ast.SourceFile) bool {
		return strings.ContainsAny(path.Base(sourceFile.FileName().AsString()), "13579")
	}
	for name, row := range map[string]struct {
		asks     func(name string) bool
		isWalked func(sourceFile *ast.SourceFile) bool
	}{
		"every file asks, none is walked":  {everyFile, noFile},
		"one file asks, none is walked":    {func(name string) bool { return name == "file0.ts" }, noFile},
		"every file asks, half are walked": {everyFile, oddFile},
		"half ask, and those are walked": {
			func(name string) bool { return strings.ContainsAny(name, "13579") },
			oddFile,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			graph := readingGraph(test)
			record := &readingRecord{}
			asking := readingRule(graph, record, row.asks, nil)
			requireEnds(test, func() {
				crashes := graph.AskBeforeEachWalk(graph.ProjectFiles(), rule_testing.EntryOf(test, asking),
					func(ruleContext rule.Context) {
						if ruleContext.TypeChecker != nil {
							test.Error("a file was asked about with a checker held")
						}
						asking.Run(ruleContext, rule.Given[rule.NoOptions]{})
					}, row.isWalked)
				if len(crashes) > 0 {
					test.Errorf("an ask crashed: %v", crashes[0].Cause)
				}
			})
			requireEachReadOnce(test, graph, record)
			for sourceFile, readOn := range record.readOn {
				if readOn[0] != ownerOf(graph, sourceFile) {
					test.Errorf("%s was read on a checker that does not own it", sourceFile.FileName())
				}
			}
			if record.asked == 0 {
				test.Error("no file was answered")
			}
		})
	}
}

// A reader's panic comes back as the rule's crash on each file asked about, with its words, and the workers finish: no
// dispatch is around an ask to contain it, and a read with a hole in it answers nothing.
func TestAPanicInAnAskBeforeTheWalkIsHandedBack(test *testing.T) {
	test.Parallel()
	graph := readingGraph(test)
	record := &readingRecord{}
	asking := readingRule(graph, record, everyFile, func(_ *checker.Checker, sourceFile *ast.SourceFile) {
		if strings.HasSuffix(sourceFile.FileName().AsString(), "/file7.ts") {
			panic("no reading of file7")
		}
	})
	requireEnds(test, func() {
		crashes := graph.AskBeforeEachWalk(graph.ProjectFiles(), rule_testing.EntryOf(test, asking),
			func(ruleContext rule.Context) { asking.Run(ruleContext, rule.Given[rule.NoOptions]{}) }, noFile)
		if len(crashes) != readingFiles || record.asked != 0 {
			test.Errorf("%d of %d asks crashed and %d were answered", len(crashes), readingFiles, record.asked)
		}
		for _, crash := range crashes {
			if crash.RuleName != asking.Name || !strings.Contains(fmt.Sprint(crash.Cause), "no reading of file7") {
				test.Fatalf("a crash does not say whose it is and why: %v", crash)
			}
		}
	})
}

// An ask's Context is over when the ask is: its view of the program refuses a rule that kept it.
func TestAnAskBeforeTheWalkKeepsNoProgram(test *testing.T) {
	test.Parallel()
	graph := readingGraph(test)
	var kept rule.Context
	asking := readingRule(graph, &readingRecord{}, everyFile, nil)
	graph.AskBeforeEachWalk(graph.ProjectFiles()[:1], rule_testing.EntryOf(test, asking),
		func(ruleContext rule.Context) {
			kept = ruleContext
			if len(ruleContext.Program.SourceFiles()) < readingFiles {
				test.Error("the ask couldn't read the program")
			}
		}, noFile)
	defer func() {
		if recover() == nil {
			test.Error("a rule read the program through an ask that is over")
		}
	}()
	kept.Program.SourceFiles()
}

// Files left for last are walked once every other file has been taken, by any worker, and each is still walked once.
// On foreign checkers no worker takes from another, so there each leaves its own for last and the others' may be going.
func TestTheWalkLeavesFilesForLast(test *testing.T) {
	test.Parallel()
	for name, onForeignCheckers := range map[string]bool{"on their owners": false, "on foreign checkers": true} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			graph := readingGraph(test)
			graph.WalkOnForeignCheckers = onForeignCheckers
			left := map[*ast.SourceFile]bool{}
			for _, owned := range ownedFiles(test, graph) {
				for _, sourceFile := range owned[:len(owned)/2] {
					left[sourceFile] = true
				}
			}
			graph.LeaveForLast(func(sourceFile *ast.SourceFile) bool { return left[sourceFile] })

			var mutex sync.Mutex
			begun := map[*ast.SourceFile]int{}
			others := readingFiles - len(left)
			subject := rule.Rule[rule.NoOptions]{
				Name:             "test/notes-its-files",
				NeedsTypeChecker: true,
				Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
					mutex.Lock()
					defer mutex.Unlock()
					begun[ruleContext.SourceFile]++
					if !left[ruleContext.SourceFile] {
						others--
					} else if !onForeignCheckers && others >= graph.Workers() {
						// Each other worker may have taken one it has not begun, and no more.
						test.Errorf("%s was walked with %d other files left", ruleContext.SourceFile.FileName(), others)
					}
					return nil
				},
			}
			if _, walkError := graph.Walk(context.Background(), graph.ProjectFiles(),
				[]rule.Entry{rule_testing.EntryOf(test, subject)}); walkError != nil {
				test.Fatal(walkError)
			}
			for _, sourceFile := range graph.ProjectFiles() {
				if begun[sourceFile] != 1 {
					test.Errorf("%s was walked %d times", sourceFile.FileName(), begun[sourceFile])
				}
			}
			if len(left) < graph.Workers() {
				test.Fatalf("only %d files were left for last", len(left))
			}
		})
	}
}
