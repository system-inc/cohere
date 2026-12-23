package program_test

import (
	"context"
	"fmt"
	"path"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// readingFiles is how many files the reading tests' project holds, enough for every checker to own several.
const readingFiles = 48

// readingRecord is what a test's reader saw: each file's reads, and the checker each was read on.
type readingRecord struct {
	mutex   sync.Mutex
	readers int
	readOn  map[*ast.SourceFile][]*checker.Checker
	// partial is each file whose rule was answered before every file was read.
	partial []string
	asked   int
	// ownerRead is each file the read said its own checker was reading.
	ownerRead map[*ast.SourceFile]bool
}

// readingGraph is a project of files that each import the one before, on four checkers.
func readingGraph(test *testing.T) *program.Graph {
	test.Helper()
	files := map[string]string{"tsconfig.json": minimalConfiguration}
	for index := range readingFiles {
		text := fmt.Sprintf("export const value%d = %d;\n", index, index)
		if index > 0 {
			text = fmt.Sprintf("import { value%d } from './file%d';\nexport const value%d = value%d + 1;\n",
				index-1, index-1, index, index-1)
		}
		files[fmt.Sprintf("file%d.ts", index)] = text
	}
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: "tsconfig.json",
		CurrentDirectory:      writeProject(test, files),
		Checkers:              4,
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	if len(graph.ProjectFiles()) != readingFiles || graph.Workers() != 4 {
		test.Fatalf("%d files on %d workers, not %d on 4", len(graph.ProjectFiles()), graph.Workers(), readingFiles)
	}
	return graph
}

// readingRule asks for reads from every file asks names, and records in record any answer that came before the read
// was whole. observe is called for each file read.
//
// Mutates: record gains every read and every answer, as the walk makes them
func readingRule(
	graph *program.Graph,
	record *readingRecord,
	asks func(name string) bool,
	observe func(typeChecker *checker.Checker, sourceFile *ast.SourceFile),
) rule.Rule[rule.NoOptions] {
	record.readOn = map[*ast.SourceFile][]*checker.Checker{}
	record.ownerRead = map[*ast.SourceFile]bool{}
	reads := &rule.FileReads{Files: graph.ProjectFiles()}
	reads.NewReader = func(typeChecker *checker.Checker) func(sourceFile *ast.SourceFile) {
		record.mutex.Lock()
		record.readers++
		record.mutex.Unlock()
		return func(sourceFile *ast.SourceFile) {
			// Asks the checker as an index does, so a checker used by two goroutines at once is a race here.
			typeChecker.GetTypeAtLocation(sourceFile.Statements.Nodes[len(sourceFile.Statements.Nodes)-1])
			record.mutex.Lock()
			record.readOn[sourceFile] = append(record.readOn[sourceFile], typeChecker)
			record.ownerRead[sourceFile] = reads.ReadByOwner(sourceFile)
			record.mutex.Unlock()
			if observe != nil {
				observe(typeChecker, sourceFile)
			}
		}
	}
	return rule.Rule[rule.NoOptions]{
		Name:             "test/reads-each-file",
		NeedsTypeChecker: true,
		ProgramReads:     rule.ReadsOtherFiles,
		Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
			name := path.Base(ruleContext.SourceFile.FileName().AsString())
			if !asks(name) {
				return nil
			}
			ruleContext.ReadEachFile(reads)
			record.mutex.Lock()
			defer record.mutex.Unlock()
			record.asked++
			if len(record.readOn) != len(reads.Files) {
				record.partial = append(record.partial, name)
			}
			return nil
		},
	}
}

// ownerOf is the checker that owns sourceFile.
func ownerOf(graph *program.Graph, sourceFile *ast.SourceFile) *checker.Checker {
	owner, release := graph.Program.GetTypeCheckerForFile(context.Background(), sourceFile)
	release()
	return owner
}

// ownedFiles is the project files each checker owns. The libraries can take a checker whole, so fewer own a project
// file than there are, and one owner would leave nothing to share out.
func ownedFiles(test *testing.T, graph *program.Graph) map[*checker.Checker][]*ast.SourceFile {
	test.Helper()
	owned := map[*checker.Checker][]*ast.SourceFile{}
	for _, sourceFile := range graph.ProjectFiles() {
		owner := ownerOf(graph, sourceFile)
		owned[owner] = append(owned[owner], sourceFile)
	}
	if len(owned) < 2 {
		test.Fatalf("%d checker owns every file, so nothing is shared out", len(owned))
	}
	return owned
}

// requireEachReadOnce fails unless every file was read once, no asking file was answered early, and the read said its
// owner was reading exactly where a walk had it do so.
func requireEachReadOnce(test *testing.T, graph *program.Graph, record *readingRecord) {
	test.Helper()
	for _, sourceFile := range graph.ProjectFiles() {
		if count := len(record.readOn[sourceFile]); count != 1 {
			test.Errorf("%s was read %d times", sourceFile.FileName(), count)
			continue
		}
		byOwner := record.readOn[sourceFile][0] == ownerOf(graph, sourceFile)
		if byOwner != record.ownerRead[sourceFile] {
			test.Errorf("%s was read by its owner: %t, and the read said %t", sourceFile.FileName(), byOwner,
				record.ownerRead[sourceFile])
		}
	}
	if len(record.partial) > 0 {
		test.Errorf("answered before every file was read: %s", strings.Join(record.partial, ", "))
	}
}

func everyFile(string) bool { return true }

// Every file is read once, on the checker that owns it, whether every file asks or one does, and whichever asks: the
// other workers read theirs between files, or once they are out of them.
func TestEachFileIsReadOnceByItsOwner(test *testing.T) {
	test.Parallel()
	for name, asks := range map[string]func(string) bool{
		"every file asks": everyFile,
		"one file asks":   func(name string) bool { return name == "file0.ts" },
		"another asks":    func(name string) bool { return name == fmt.Sprintf("file%d.ts", readingFiles-1) },
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			graph := readingGraph(test)
			record := &readingRecord{}
			subject := rule_testing.EntryOf(test, readingRule(graph, record, asks, nil))
			for range 2 {
				// The second walk of a graph finds the read made and makes none.
				if _, walkError := graph.Walk(context.Background(), graph.ProjectFiles(),
					[]rule.Entry{subject}); walkError != nil {
					test.Fatal(walkError)
				}
			}
			requireEachReadOnce(test, graph, record)
			if owners := len(ownedFiles(test, graph)); record.asked == 0 || record.readers != owners {
				test.Errorf("%d files were answered by %d readers, not %d", record.asked, record.readers, owners)
			}
			for sourceFile, readOn := range record.readOn {
				if readOn[0] != ownerOf(graph, sourceFile) {
					test.Errorf("%s was read on a checker that does not own it", sourceFile.FileName())
				}
			}
		})
	}
}

// A walk whose rules ask for nothing reads nothing, so an index no file needs costs nothing.
func TestNoFileIsReadUntilARuleAsks(test *testing.T) {
	test.Parallel()
	graph := readingGraph(test)
	record := &readingRecord{}
	subject := readingRule(graph, record, func(string) bool { return false }, nil)
	if _, walkError := graph.Walk(context.Background(), graph.ProjectFiles(),
		[]rule.Entry{rule_testing.EntryOf(test, subject)}); walkError != nil {
		test.Fatal(walkError)
	}
	if len(record.readOn) != 0 || record.readers != 0 {
		test.Errorf("%d files were read by %d readers with no rule asking", len(record.readOn), record.readers)
	}
}

// No file is read on a checker before that checker has checked every file it reports, so no reader's question can
// reach a file's type errors (#hd4yar8).
func TestEachCheckerChecksItsFilesBeforeItReads(test *testing.T) {
	test.Parallel()
	graph := readingGraph(test)
	graph.FusedCheck = program.NewFusedCheck()
	owned := ownedFiles(test, graph)
	record := &readingRecord{}
	subject := readingRule(graph, record, everyFile, func(typeChecker *checker.Checker, sourceFile *ast.SourceFile) {
		for _, each := range owned[typeChecker] {
			if !graph.FusedCheck.HasChecked(each) {
				test.Errorf("%s was read before its checker checked %s", sourceFile.FileName(), each.FileName())
			}
		}
	})
	if _, walkError := graph.Walk(context.Background(), graph.ProjectFiles(),
		[]rule.Entry{rule_testing.EntryOf(test, subject)}); walkError != nil {
		test.Fatal(walkError)
	}
	requireEachReadOnce(test, graph, record)
}

// A file whose checker no worker walks on is read on a worker's own checker, and its owner is asked nothing, since
// the owner may check its files only after the walk (FusedCheck.DiagnosticParts).
func TestAFileNoWorkerWalksIsReadOffItsOwner(test *testing.T) {
	test.Parallel()
	graph := readingGraph(test)
	walked := ownerOf(graph, graph.ProjectFiles()[0])
	var files []*ast.SourceFile
	for _, sourceFile := range graph.ProjectFiles() {
		if ownerOf(graph, sourceFile) == walked {
			files = append(files, sourceFile)
		}
	}
	if len(files) == readingFiles {
		test.Fatal("one checker owns every file, so no file is left unwalked")
	}
	record := &readingRecord{}
	if _, walkError := graph.Walk(context.Background(), files,
		[]rule.Entry{rule_testing.EntryOf(test, readingRule(graph, record, everyFile, nil))}); walkError != nil {
		test.Fatal(walkError)
	}
	requireEachReadOnce(test, graph, record)
	for sourceFile, readOn := range record.readOn {
		if readOn[0] != walked {
			test.Errorf("%s was read on a checker no worker walks on", sourceFile.FileName())
		}
	}
}

// Under WalkOnForeignCheckers a file is checked and walked on a checker that does not own it, and is read there.
func TestAForeignWalkReadsEachFileWhereItIsWalked(test *testing.T) {
	test.Parallel()
	graph := readingGraph(test)
	graph.WalkOnForeignCheckers = true
	record := &readingRecord{}
	if _, walkError := graph.Walk(context.Background(), graph.ProjectFiles(),
		[]rule.Entry{rule_testing.EntryOf(test, readingRule(graph, record, everyFile, nil))}); walkError != nil {
		test.Fatal(walkError)
	}
	requireEachReadOnce(test, graph, record)
	for sourceFile, readOn := range record.readOn {
		if readOn[0] == ownerOf(graph, sourceFile) {
			test.Errorf("%s was read on its owner, which this walk never uses for it", sourceFile.FileName())
		}
	}
}

// A reader that panics ends the read for every rule waiting on it: each asking file names the crash, and the walk
// finishes rather than waiting on files no one will read.
func TestAPanickingReaderCrashesEachFileThatAsks(test *testing.T) {
	test.Parallel()
	graph := readingGraph(test)
	record := &readingRecord{}
	subject := readingRule(graph, record, everyFile, func(_ *checker.Checker, sourceFile *ast.SourceFile) {
		if strings.HasSuffix(sourceFile.FileName().AsString(), "/file7.ts") {
			panic("no reading of file7")
		}
	})
	result, walkError := graph.Walk(context.Background(), graph.ProjectFiles(),
		[]rule.Entry{rule_testing.EntryOf(test, subject)})
	if walkError != nil {
		test.Fatal(walkError)
	}
	if crashes := len(result.Coverage.RulesCrashed); crashes != readingFiles || record.asked != 0 {
		test.Errorf("%d of %d asking files crashed and %d were answered", crashes, readingFiles, record.asked)
	}
	for _, crash := range result.Coverage.RulesCrashed {
		if !strings.Contains(fmt.Sprint(crash), "no reading of file7") {
			test.Fatalf("a crash does not say why: %v", crash)
		}
	}
}

// A reader's panic ends no ask while another checker's reader is still reading: the readers read through the asking
// file's view of the program, which is over once that file is.
func TestAPanickingReaderEndsNoAskWhileAnotherReads(test *testing.T) {
	test.Parallel()
	graph := readingGraph(test)
	owned := ownedFiles(test, graph)
	panicking := ownerOf(graph, graph.ProjectFiles()[0])
	begun, panicked, answered := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var panicOnce sync.Once
	var waitOnce sync.Once
	var answerOnce sync.Once
	var endedEarly atomic.Bool
	reads := &rule.FileReads{Files: graph.ProjectFiles()}
	reads.NewReader = func(typeChecker *checker.Checker) func(sourceFile *ast.SourceFile) {
		return func(*ast.SourceFile) {
			if typeChecker == panicking {
				// Not before another checker's reader has begun, or there is none for the panic to leave behind.
				<-begun
				panicOnce.Do(func() { close(panicked) })
				panic("the first checker reads nothing")
			}
			waitOnce.Do(func() {
				close(begun)
				<-panicked
				// An ask that ended with the panic is answered at once, and one that waits is not answered at all while
				// this reader runs, so only the wrong answer is ever early and the right one costs the wait.
				select {
				case <-answered:
					endedEarly.Store(true)
				case <-time.After(200 * time.Millisecond):
				}
			})
		}
	}
	subject := rule.Rule[rule.NoOptions]{
		Name:             "test/reads-each-file",
		NeedsTypeChecker: true,
		ProgramReads:     rule.ReadsOtherFiles,
		Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
			defer answerOnce.Do(func() { close(answered) })
			ruleContext.ReadEachFile(reads)
			return nil
		},
	}
	if _, walkError := graph.Walk(context.Background(), graph.ProjectFiles(),
		[]rule.Entry{rule_testing.EntryOf(test, subject)}); walkError != nil {
		test.Fatal(walkError)
	}
	if endedEarly.Load() {
		test.Errorf("a file that asked was over while one of %d checkers was still reading for it", len(owned))
	}
}

// Without a walk around it, a rule's ask reads every file through the checker it was handed, once.
func TestAnAskWithNoWalkReadsEachFileOnTheRulesChecker(test *testing.T) {
	test.Parallel()
	graph := readingGraph(test)
	record := &readingRecord{}
	subject := graph.ProjectFiles()[0]
	typeChecker, release := graph.CheckerForFile(context.Background(), subject)
	defer release()
	bound := readingRule(graph, record, everyFile, nil)
	for range 2 {
		bound.Run(rule.Context{SourceFile: subject, TypeChecker: typeChecker}, rule.Given[rule.NoOptions]{})
	}
	for _, sourceFile := range graph.ProjectFiles() {
		if len(record.readOn[sourceFile]) != 1 || record.ownerRead[sourceFile] {
			test.Errorf("%s was read %d times, by its owner: %t; no walk shared the files out", sourceFile.FileName(),
				len(record.readOn[sourceFile]), record.ownerRead[sourceFile])
		}
	}
	if record.asked != 2 || record.readers != 1 {
		test.Errorf("%d asks were answered by %d readers, not 2 by 1", record.asked, record.readers)
	}
}
