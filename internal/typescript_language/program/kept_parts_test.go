package program_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// exportsRun is one walk of exportsRule: which files it read for its index and which it judged, by base name, and how
// many files' kept questions it answered.
type exportsRun struct {
	// refuses, panics and timesOut say what goes wrong this walk: the file whose part is refused, the one whose reader
	// panics, and the one whose judging notes a pattern that ran out of time, which records nothing.
	refuses, panics, timesOut string

	mutex    sync.Mutex
	reads    *rule.FileReads
	own      map[string][]byte
	read     []string
	judged   []string
	answered int
}

// exportsRule keeps each file's constants with their types and reports on `const ask = 'name'` every file that has a
// constant of that name and its type, so its verdict rests on every file and on types imported from others.
func exportsRule(graph *program.Graph, run *exportsRun) rule.Rule[rule.NoOptions] {
	run.own = map[string][]byte{}
	return rule.Rule[rule.NoOptions]{
		Name:             "test/exports",
		NeedsTypeChecker: true,
		ProgramReads:     rule.ReadsOtherFiles,
		TypeReach:        rule.TypeReachShapes,
		ProgramFingerprint: func(rule.Program, rule.Given[rule.NoOptions]) [sha256.Size]byte {
			return [sha256.Size]byte{1}
		},
		AnswerKept: func(
			ruleContext rule.Context,
			_ rule.Given[rule.NoOptions],
			asked []byte,
		) ([sha256.Size]byte, bool) {
			_, digest := run.answer(graph, ruleContext, string(asked))
			run.mutex.Lock()
			defer run.mutex.Unlock()
			run.answered++
			return digest, true
		},
		Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
			name := filepath.Base(ruleContext.SourceFile.FileName().AsString())
			run.mutex.Lock()
			run.judged = append(run.judged, name)
			run.mutex.Unlock()
			question := ""
			var asking *ast.Node
			for _, declaration := range constantsOf(ruleContext.SourceFile) {
				if declaration.Name().Text() == "ask" {
					asking, question = declaration, declaration.Initializer().Text()
				}
			}
			if question == "" {
				if ruleContext.KeptParts != nil {
					ruleContext.KeptParts.WhenJudged(ruleContext.SourceFile, func() ([]byte, [sha256.Size]byte) {
						return nil, [sha256.Size]byte{}
					})
				}
				return nil
			}
			answer, digest := run.answer(graph, ruleContext, question)
			ruleContext.ReportNode(asking, rule.Message{Id: "exports", Description: answer})
			if name == run.timesOut {
				ruleContext.PatternTimedOut("(a+)+")
			}
			if ruleContext.KeptParts != nil {
				ruleContext.KeptParts.WhenJudged(ruleContext.SourceFile, func() ([]byte, [sha256.Size]byte) {
					return []byte(question), digest
				})
			}
			return nil
		},
	}
}

// constantsOf is each constant a file declares at its top level.
func constantsOf(sourceFile *ast.SourceFile) []*ast.Node {
	var constants []*ast.Node
	for _, statement := range sourceFile.Statements.Nodes {
		if statement.Kind == ast.KindVariableStatement {
			list := statement.AsVariableStatement().DeclarationList.AsVariableDeclarationList()
			constants = append(constants, list.Declarations.Nodes...)
		}
	}
	return constants
}

// answer is every file with a constant called name and its type, and the digest of the question and that.
func (run *exportsRun) answer(graph *program.Graph, ruleContext rule.Context, name string) (string, [sha256.Size]byte) {
	kept := ruleContext.KeptParts
	run.mutex.Lock()
	if run.reads == nil {
		files := graph.ProjectFiles()
		if kept != nil {
			files = kept.Moved()
		}
		run.reads = &rule.FileReads{Files: files, NewReader: run.reader(kept)}
	}
	run.mutex.Unlock()
	ruleContext.ReadEachFile(run.reads)
	if kept != nil {
		if _, isKept := kept.Outside(); !isKept {
			kept.KeepOutside([]byte("the libraries"))
		}
	}
	var holders []string
	for _, sourceFile := range graph.ProjectFiles() {
		base := filepath.Base(sourceFile.FileName().AsString())
		run.mutex.Lock()
		part := run.own[base]
		run.mutex.Unlock()
		if kept != nil {
			if keptPart, isKept := kept.Part(sourceFile); isKept {
				part = keptPart
			}
		}
		for _, line := range strings.Split(string(part), "\n") {
			if strings.HasPrefix(line, name+": ") {
				holders = append(holders, base+" "+line)
			}
		}
	}
	slices.Sort(holders)
	answer := strings.Join(holders, "; ")
	return answer, sha256.Sum256([]byte(fmt.Sprintf("%d %s %d %s", len(name), name, len(answer), answer)))
}

// reader reads one file's constants and keeps them.
func (run *exportsRun) reader(kept rule.KeptParts) func(*checker.Checker) func(*ast.SourceFile) {
	return func(typeChecker *checker.Checker) func(sourceFile *ast.SourceFile) {
		return func(sourceFile *ast.SourceFile) {
			base := filepath.Base(sourceFile.FileName().AsString())
			if base == run.panics {
				panic("the reader of " + base)
			}
			var part strings.Builder
			for _, declaration := range constantsOf(sourceFile) {
				declared := typeChecker.TypeToString(typeChecker.GetTypeAtLocation(declaration.Name()))
				fmt.Fprintf(&part, "%s: %s\n", declaration.Name().Text(), declared)
			}
			run.mutex.Lock()
			run.read = append(run.read, base)
			run.own[base] = []byte(part.String())
			run.mutex.Unlock()
			switch {
			case kept == nil:
			case base == run.refuses:
				kept.Refuse(sourceFile)
			default:
				kept.Keep(sourceFile, []byte(part.String()))
			}
		}
	}
}

// keptProject is a project walked again and again with what each walk keeps, through the cache table's own files.
type keptProject struct {
	test  *testing.T
	root  string
	table string
	// loads is how many walks read the parts from disk, and workers how many checkers each walk has, zero for the
	// compiler's own count.
	loads    int
	isSingle bool
	// drops names the sections a walk fails to write, as one stopped before them would.
	dropsFindings, dropsParts bool
}

func newKeptProject(test *testing.T, files map[string]string) *keptProject {
	test.Helper()
	files["tsconfig.json"] = minimalConfiguration
	return &keptProject{test: test, root: writeProject(test, files), table: test.TempDir()}
}

// write puts text in the file called name, or deletes it for no text.
func (project *keptProject) write(name string, text string) {
	project.test.Helper()
	path := filepath.Join(project.root, name)
	if text == "" {
		if removeError := os.Remove(path); removeError != nil {
			project.test.Fatal(removeError)
		}
		return
	}
	if writeError := os.WriteFile(path, []byte(text), 0o644); writeError != nil {
		project.test.Fatal(writeError)
	}
}

// walk walks the project, with what the last walk kept and keeping what this one does when isCached.
func (project *keptProject) walk(run *exportsRun, isCached bool) (program.Result, *exportsRun) {
	project.test.Helper()
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: filepath.Join(project.root, "tsconfig.json"),
		CurrentDirectory:      project.root,
		SingleThreaded:        project.isSingle,
	})
	if buildError != nil {
		project.test.Fatal(buildError)
	}
	anchor := program.NewPathAnchor(project.root)
	identity := program.CacheTableIdentity{}
	if isCached {
		table, _ := program.ReadCacheTable(project.table, identity, program.CacheTableSections{Findings: true}, anchor)
		graph.Shapes, _ = graph.FileShapes(nil)
		graph.FindingsReuse = program.NewFindingsReuse([sha256.Size]byte{9}, table.Findings, anchor)
		graph.FindingsReuse.KeepParts(func() *program.KeptPartsSection {
			project.loads++
			kept, _ := program.ReadCacheTable(project.table, identity, program.CacheTableSections{Parts: true}, anchor)
			return kept.Parts
		})
	}
	result, walkError := graph.Walk(
		context.Background(),
		graph.ProjectFiles(),
		rule_testing.EntriesOf(project.test, exportsRule(graph, run)),
	)
	if walkError != nil {
		project.test.Fatal(walkError)
	}
	if isCached {
		table := program.NewCacheTable()
		table.Findings, table.Parts = graph.FindingsReuse.Recorded(), graph.FindingsReuse.RecordedParts()
		if writeError := program.WriteCacheTable(project.table, table, identity, program.CacheTableSections{
			Findings: !project.dropsFindings,
			Parts:    !project.dropsParts && table.Parts != nil,
		}, anchor); writeError != nil {
			project.test.Fatal(writeError)
		}
	}
	slices.Sort(run.read)
	slices.Sort(run.judged)
	return result, run
}

// requireTruth walks the project with what it kept, and fails when it reports anything a walk with no cache doesn't, or
// read or judged other files than named.
func (project *keptProject) requireTruth(step string, run *exportsRun, read []string, judged []string) *exportsRun {
	project.test.Helper()
	warm, warmRun := project.walk(run, true)
	cold, _ := project.walk(&exportsRun{}, false)
	if got, want := diagnosticKeys(warm.Diagnostics), diagnosticKeys(cold.Diagnostics); !reflect.DeepEqual(got, want) {
		project.test.Errorf("%s: a walk that keeps parts reports\n%v\nand one with no cache\n%v", step, got, want)
	}
	if !slices.Equal(warmRun.read, read) || !slices.Equal(warmRun.judged, judged) {
		project.test.Errorf("%s: read %v and judged %v, want %v and %v", step, warmRun.read, warmRun.judged, read, judged)
	}
	return warmRun
}

// keptFiles is a project where Asks.ts asks which files have a `color`, which Color.ts does, of a type Paint.ts gives.
func keptFiles() map[string]string {
	return map[string]string{
		"Asks.ts":  "export const ask = 'color';\n",
		"Color.ts": "import { paint } from './Paint';\nexport const color = paint;\n",
		"Paint.ts": "export const paint = 'red';\n",
		"Plain.ts": "export const plain = 1;\n",
	}
}

var everyKeptFile = []string{"Asks.ts", "Color.ts", "Paint.ts", "Plain.ts"}

// A file is judged again when what it asked would be answered otherwise and at no other time, and a file is read again
// only when its types moved, through every kind of edit, each held to a walk with no cache (#bhn8acw).
func TestAFileIsJudgedAgainOnlyWhenItsAnswersMove(test *testing.T) {
	test.Parallel()
	for name, isSingle := range map[string]bool{"many workers": false, "one worker": true} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			project := newKeptProject(test, keptFiles())
			project.isSingle = isSingle
			project.requireTruth("the first walk", &exportsRun{}, everyKeptFile, everyKeptFile)
			project.loads = 0
			project.requireTruth("nothing changed", &exportsRun{}, nil, nil)
			project.write("Color.ts", "import { paint } from './Paint';\n// What the shop is painted.\nexport const color = paint;\n")
			project.requireTruth("a comment", &exportsRun{}, nil, []string{"Color.ts"})
			if project.loads != 0 {
				test.Errorf("walks where no key moved read the parts %d times", project.loads)
			}
			project.write("Paint.ts", "export const paint = 5;\n")
			project.requireTruth("a type two files away", &exportsRun{}, []string{"Color.ts", "Paint.ts"},
				[]string{"Asks.ts", "Color.ts", "Paint.ts"})
			project.write("Paint.ts", "export const paint = 'red';\n")
			project.requireTruth("and back", &exportsRun{}, []string{"Color.ts", "Paint.ts"},
				[]string{"Asks.ts", "Color.ts", "Paint.ts"})
			project.write("Plain.ts", "export const plain = 2;\n")
			if run := project.requireTruth("a file nobody asked about", &exportsRun{}, []string{"Plain.ts"},
				[]string{"Plain.ts"}); run.answered != 1 {
				test.Errorf("answered %d files' questions, want the one that asked", run.answered)
			}
			project.requireTruth("nothing changed again", &exportsRun{}, nil, nil)
			project.write("Shade.ts", "export const color = true;\n")
			project.requireTruth("a file added", &exportsRun{}, []string{"Shade.ts"}, []string{"Asks.ts", "Shade.ts"})
			project.write("Shade.ts", "")
			project.requireTruth("a file deleted", &exportsRun{}, nil, []string{"Asks.ts"})
			project.write("Plain.ts", "export const ask = 'nothing';\n")
			project.requireTruth("a question with no answer", &exportsRun{}, []string{"Plain.ts"}, []string{"Plain.ts"})
			project.write("Color.ts", "export const nothing = 0;\n")
			project.requireTruth("that has one now", &exportsRun{}, []string{"Color.ts"},
				[]string{"Asks.ts", "Color.ts", "Plain.ts"})
			project.requireTruth("nothing changed at last", &exportsRun{}, nil, nil)
		})
	}
}

// A walk that couldn't keep every part says so by leaving out the hash that spares the next one asking, and the next
// reads the file again and answers as a walk with no cache does.
func TestAPartThatCantBeKeptIsReadAgain(test *testing.T) {
	test.Parallel()
	project := newKeptProject(test, keptFiles())
	project.requireTruth("Color.ts refused", &exportsRun{refuses: "Color.ts"}, everyKeptFile, everyKeptFile)
	run := project.requireTruth("nothing changed", &exportsRun{}, []string{"Color.ts"}, nil)
	if run.answered != 1 {
		test.Errorf("answered %d files' questions, want the one that asked, since a part was missing", run.answered)
	}
	project.requireTruth("every part in hand", &exportsRun{}, nil, nil)

	project.write("Paint.ts", "export const paint = 5;\n")
	project.walk(&exportsRun{panics: "Color.ts"}, true)
	project.requireTruth("after a reader panicked", &exportsRun{}, []string{"Color.ts"}, []string{"Asks.ts"})
}

// A file whose rules ran again and recorded nothing keeps its old entry, whose answers are another run's. The next walk
// judges it, though no key moved since.
func TestAnOldEntrysAnswersNeverPassForThisRuns(test *testing.T) {
	test.Parallel()
	project := newKeptProject(test, keptFiles())
	project.requireTruth("the first walk", &exportsRun{}, everyKeptFile, everyKeptFile)
	project.write("Paint.ts", "export const paint = 5;\n")
	project.walk(&exportsRun{timesOut: "Asks.ts"}, true)
	project.requireTruth("after a pattern ran out of time", &exportsRun{}, nil, []string{"Asks.ts"})
}

// The parts and the findings are two files, and a run stopped between them leaves one a run ahead of the other. Neither
// order replays a finding a walk with no cache wouldn't make.
func TestPartsAndFindingsARunApartReplayNothingStale(test *testing.T) {
	test.Parallel()
	for name, stop := range map[string]func(project *keptProject, isStopped bool){
		"the findings behind": func(project *keptProject, isStopped bool) { project.dropsFindings = isStopped },
		"the parts behind":    func(project *keptProject, isStopped bool) { project.dropsParts = isStopped },
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			project := newKeptProject(test, keptFiles())
			project.walk(&exportsRun{}, true)
			for _, paint := range []string{"5", "true", "'red'"} {
				project.write("Paint.ts", "export const paint = "+paint+";\n")
				stop(project, true)
				project.walk(&exportsRun{}, true)
				stop(project, false)
				for _, step := range []string{"the next walk", "and the one after"} {
					warm, _ := project.walk(&exportsRun{}, true)
					cold, _ := project.walk(&exportsRun{}, false)
					if got, want := diagnosticKeys(warm.Diagnostics), diagnosticKeys(cold.Diagnostics); !reflect.DeepEqual(got, want) {
						test.Errorf("paint = %s, %s: %v, want %v", paint, step, got, want)
					}
				}
			}
		})
	}
}

// A tree copied with its cache keeps every part, since each file is named from the root, and a part that names the root
// is kept in no tree.
func TestACopiedTreeKeepsItsParts(test *testing.T) {
	test.Parallel()
	project := newKeptProject(test, keptFiles())
	project.walk(&exportsRun{}, true)
	kept, readError := os.ReadFile(filepath.Join(project.table, "parts.gob"))
	if readError != nil {
		test.Fatal(readError)
	}
	if bytes.Contains(kept, []byte(project.root)) {
		test.Error("the parts on disk name the project's root")
	}
	copied := newKeptProject(test, keptFiles())
	copied.table = project.table
	copied.write("Plain.ts", "export const plain = 2;\n")
	copied.requireTruth("a copy with an edit", &exportsRun{}, []string{"Plain.ts"}, []string{"Plain.ts"})

	named := newKeptProject(test, keptFiles())
	named.write("Paint.ts", "export const paint = '"+filepath.ToSlash(named.root)+"';\n")
	named.walk(&exportsRun{}, true)
	_, run := named.walk(&exportsRun{}, true)
	if !slices.Equal(run.read, []string{"Color.ts", "Paint.ts"}) {
		test.Errorf("read %v again, want the two files whose part names the root", run.read)
	}
}
