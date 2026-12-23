package program_test

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// exportsRun is one walk of exportsRule: which files it read for its index and which it judged, by base name, and how
// many files' kept questions it answered.
type exportsRun struct {
	// refuses, panics and timesOut say what goes wrong this walk: the file whose part is refused, the one whose reader
	// panics, and the one whose judging notes a pattern that ran out of time, which records nothing.
	refuses, panics, timesOut string
	// questionsPanic says the rule panics as it gives what a file asked.
	questionsPanic bool
	// remembers, when set, is the answer to every question, given without opening a part.
	remembers string
	// isGuarded has the rule name settingsGuardName among its Guards, and every answer say whether it is trusted.
	isGuarded bool

	mutex    sync.Mutex
	reads    *rule.FileReads
	own      map[string][]byte
	outside  []string
	read     []string
	judged   []string
	answered int
	// readsOutside is how many times the files that aren't the project's were read.
	readsOutside int
}

// exportsRuleName is exportsRule's name, which settings give it a severity by.
const exportsRuleName = "test/exports"

// exportsRule keeps each file's constants with their types and reports on `const ask = 'name'` every file that has a
// constant of that name and its type, so its verdict rests on every file and on types imported from others.
//
// Mutates: run says what the walk read and judged
func exportsRule(graph *program.Graph, run *exportsRun) rule.Rule[rule.NoOptions] {
	run.own = map[string][]byte{}
	var guards []string
	if run.isGuarded {
		guards = []string{settingsGuardName}
	}
	return rule.Rule[rule.NoOptions]{
		Name:             exportsRuleName,
		Guards:           guards,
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
					if run.questionsPanic {
						panic("the questions of " + name)
					}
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
	if run.remembers != "" {
		return run.remembers, sha256.Sum256([]byte(run.remembers))
	}
	kept := ruleContext.KeptParts
	run.mutex.Lock()
	if run.reads == nil {
		files, isOutsideKept := slices.Clone(graph.ProjectFiles()), false
		if kept != nil {
			files = kept.Moved()
			_, isOutsideKept = kept.Outside()
		}
		var outside []*ast.SourceFile
		if !isOutsideKept {
			outside = outsideFiles(graph)
			run.readsOutside++
		}
		run.reads = &rule.FileReads{Files: append(files, outside...), NewReader: run.reader(kept, outside)}
	}
	run.mutex.Unlock()
	ruleContext.ReadEachFile(run.reads)
	holders := run.outsideHolders(kept, name)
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
	if run.isGuarded {
		said := rulePlaceTrusts
		if weakened, isLess := ruleContext.RuleLessSevereSomewhere(settingsGuardName); isLess {
			said = weakened.Said("it")
		}
		answer += ", the guard: " + said
	}
	return answer, sha256.Sum256([]byte(fmt.Sprintf("%d %s %d %s", len(name), name, len(answer), answer)))
}

// outsideHolders is each constant called name of a file that isn't the project's, with its type.
func (run *exportsRun) outsideHolders(kept rule.KeptParts, name string) []string {
	run.mutex.Lock()
	defer run.mutex.Unlock()
	slices.Sort(run.outside)
	part := []byte(strings.Join(run.outside, ""))
	if kept != nil {
		if keptPart, isKept := kept.Outside(); isKept {
			part = keptPart
		} else {
			kept.KeepOutside(part)
		}
	}
	var holders []string
	for _, line := range strings.Split(string(part), "\n") {
		if strings.HasPrefix(line, name+": ") {
			holders = append(holders, "a package's "+line)
		}
	}
	return holders
}

// outsideFiles are the program's files that aren't the project's, but for the compiler's own libraries.
func outsideFiles(graph *program.Graph) []*ast.SourceFile {
	projectFiles := graph.ProjectFiles()
	var outside []*ast.SourceFile
	for _, sourceFile := range graph.SourceFiles() {
		isLibrary := graph.Program.IsSourceFileDefaultLibrary(sourceFile.PathKey())
		if !isLibrary && !slices.Contains(projectFiles, sourceFile) {
			outside = append(outside, sourceFile)
		}
	}
	return outside
}

// reader reads one file's constants and keeps them.
func (run *exportsRun) reader(
	kept rule.KeptParts,
	outside []*ast.SourceFile,
) func(*checker.Checker) func(*ast.SourceFile) {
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
			if slices.Contains(outside, sourceFile) {
				run.mutex.Lock()
				defer run.mutex.Unlock()
				run.outside = append(run.outside, part.String())
				return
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
			project.write("Color.ts", "import { paint } from './Paint';\n// The shop.\nexport const color = paint;\n")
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

// A rule that asks about a guard is told the same of it as it answers a kept file's questions as when it judged the
// file (#pkjhz78). So the file replays while nothing it asked moved, with the guard trusted and with it only warning
// somewhere, and is judged again when the guard is turned down for another file, and when it is turned back up.
func TestAGuardAskedAboutInAKeptAnswerIsAnsweredAsInTheWalk(test *testing.T) {
	test.Parallel()
	project := newKeptProject(test, keptFiles())
	project.isGuarded = true
	replays := func(step string, plain string) {
		test.Helper()
		project.write("Plain.ts", "export const plain = "+plain+";\n")
		moved := []string{"Plain.ts"}
		if run := project.requireTruth(step, &exportsRun{}, moved, moved); run.answered != 1 {
			test.Errorf("%s: answered %d files' questions, want the one that asked", step, run.answered)
		}
	}
	project.requireTruth("the first walk", &exportsRun{}, everyKeptFile, everyKeptFile)
	replays("the guard trusted and a file nobody asked about moved", "2")

	project.guardWarnsIn = "Plain.ts"
	project.requireTruth("the guard only warns for a file nobody asked about", &exportsRun{}, everyKeptFile,
		everyKeptFile)
	replays("the guard warning and a file nobody asked about moved", "3")

	project.guardWarnsIn = ""
	project.requireTruth("the guard an error again", &exportsRun{}, everyKeptFile, everyKeptFile)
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

	project.write("Paint.ts", "export const paint = true;\n")
	project.walk(&exportsRun{remembers: "Color.ts color: 5"}, true)
	project.requireTruth("after a walk that read none of what moved", &exportsRun{}, []string{"Color.ts", "Paint.ts"},
		[]string{"Asks.ts"})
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
					got, want := diagnosticKeys(warm.Diagnostics), diagnosticKeys(cold.Diagnostics)
					if !reflect.DeepEqual(got, want) {
						test.Errorf("paint = %s, %s: %v, want %v", paint, step, got, want)
					}
				}
			}
		})
	}
}

// A tree copied with its cache keeps every part, since each file is named from the root, and a part or a question that
// names the root is kept in no tree.
func TestACopiedTreeKeepsItsParts(test *testing.T) {
	test.Parallel()
	project := newKeptProject(test, keptFiles())
	project.walk(&exportsRun{}, true)
	for _, name := range append(project.packs(), filepath.Join(project.table, "parts.gob")) {
		kept, readError := os.ReadFile(name)
		if readError != nil {
			test.Fatal(readError)
		}
		if bytes.Contains(kept, []byte(project.root)) {
			test.Errorf("%s names the project's root", filepath.Base(name))
		}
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

	asking := newKeptProject(test, keptFiles())
	asking.write("Asks.ts", "export const ask = '"+filepath.ToSlash(asking.root)+"/Color.ts';\n")
	asking.walk(&exportsRun{}, true)
	asking.requireTruth("a question that names the root", &exportsRun{}, []string{"Asks.ts"}, []string{"Asks.ts"})
}

// A walk is done reading what the last run kept when it ends: the read begun for a moved key though no file asked, and
// the one a file's new questions are recorded beside, though judging it opened no part. Read later, while the run holds
// the table's lock, either would wait on itself.
func TestAWalkEndsWithItsPartsRead(test *testing.T) {
	test.Parallel()
	project := newKeptProject(test, map[string]string{"Plain.ts": "export const plain = 1;\n"})
	project.walk(&exportsRun{}, true)
	project.loadTakes = 100 * time.Millisecond
	project.write("Plain.ts", "export const plain = 2;\n")
	project.loads = 0
	project.walk(&exportsRun{}, true)
	if project.loads != 1 {
		test.Errorf("read the parts %d times with a key moved, want once", project.loads)
	}

	asking := newKeptProject(test, keptFiles())
	asking.walk(&exportsRun{}, true)
	asking.write("Asks.ts", "// What color is it?\nexport const ask = 'color';\n")
	asking.loads = 0
	asking.walk(&exportsRun{remembers: "Color.ts color: \"red\""}, true)
	if asking.loads != 1 {
		test.Errorf("read the parts %d times to record new questions beside them, want once", asking.loads)
	}
	asking.requireTruth("the walk after", &exportsRun{}, nil, nil)
}

// The files that aren't the project's have one part, read again when any of them moves and at no other time. Every file
// is read again beside it, since any may see what one of them declares.
func TestThePartForPackagesIsReadAgainWhenOneMoves(test *testing.T) {
	test.Parallel()
	files := keptFiles()
	files["Shelf.ts"] = "import { color } from 'shelf';\nexport const shelf = color;\n"
	files["node_modules/shelf/package.json"] = "{ \"name\": \"shelf\", \"types\": \"index.d.ts\" }\n"
	files["node_modules/shelf/index.d.ts"] = "export declare const color: Oak;\n" +
		"type Oak = 'oak';\ntype Pine = 'pine';\n"
	project := newKeptProject(test, files)
	everyFile := []string{"Asks.ts", "Color.ts", "Paint.ts", "Plain.ts", "Shelf.ts"}
	project.requireTruth("the first walk", &exportsRun{}, everyFile, everyFile)
	project.write("Plain.ts", "export const plain = 2;\n")
	if run := project.requireTruth("a project file moved", &exportsRun{}, []string{"Plain.ts"},
		[]string{"Plain.ts"}); run.readsOutside != 0 {
		test.Errorf("read the packages %d times, though none moved", run.readsOutside)
	}
	project.write("node_modules/shelf/index.d.ts",
		"export declare const color: Pine;\ntype Oak = 'oak';\ntype Pine = 'pine';\n")
	if run := project.requireTruth("a package moved", &exportsRun{}, everyFile, everyFile); run.readsOutside != 1 {
		test.Errorf("read the packages %d times, want once", run.readsOutside)
	}
}

// A run that fixes a file walks it again in a graph built anew, and the files it doesn't walk there keep answers given
// before the fix. The next walk asks their questions again, though that graph read every part and no key moved since.
func TestAnswersFromBeforeAFixAreAskedAgain(test *testing.T) {
	test.Parallel()
	files := keptFiles()
	files["Also.ts"] = "export const ask = 'color';\n"
	project := newKeptProject(test, files)
	project.fix = func() { project.write("Paint.ts", "export const paint = 5;\n") }
	project.walk(&exportsRun{}, true)
	project.fix = nil
	warm, _ := project.walk(&exportsRun{}, true)
	cold, _ := project.walk(&exportsRun{}, false)
	if got, want := diagnosticKeys(warm.Diagnostics), diagnosticKeys(cold.Diagnostics); !reflect.DeepEqual(got, want) {
		test.Errorf("after a fix a walk that keeps parts reports\n%v\nand one with no cache\n%v", got, want)
	}
}

// A module outside the project shows the types of a project file it imports, so the part for such files is read again
// when that file moves, though no file outside did.
func TestThePartForOutsideModulesFollowsWhatTheyImport(test *testing.T) {
	test.Parallel()
	files := keptFiles()
	files["Shelf.ts"] = "import { color } from './shared/Shade';\nexport const shelf = color;\n"
	files["shared/Shade.ts"] = "import { paint } from '../Paint';\nexport const color = paint;\n"
	project := newKeptProject(test, files)
	everyFile := []string{"Asks.ts", "Color.ts", "Paint.ts", "Plain.ts", "Shelf.ts"}
	project.requireTruth("the first walk", &exportsRun{}, everyFile, everyFile)
	project.write("Paint.ts", "export const paint = 5;\n")
	moved := []string{"Color.ts", "Paint.ts", "Shelf.ts"}
	if run := project.requireTruth("a file one of them imports", &exportsRun{}, moved,
		append([]string{"Asks.ts"}, moved...)); run.readsOutside != 1 {
		test.Errorf("read the files outside %d times, want once", run.readsOutside)
	}
	project.requireTruth("nothing changed", &exportsRun{}, nil, nil)
}

// A rule that panics as it gives its questions is named as a crash on that file, the run goes on, and the next judges
// the file again.
func TestAPanicGivingQuestionsIsTheRulesCrash(test *testing.T) {
	test.Parallel()
	project := newKeptProject(test, keptFiles())
	result, _ := project.walk(&exportsRun{questionsPanic: true}, true)
	if crashes := result.Coverage.RulesCrashed; len(crashes) != 1 || filepath.Base(crashes[0].FileName) != "Asks.ts" {
		test.Errorf("crashes %+v, want the rule's on Asks.ts alone", crashes)
	}
	project.requireTruth("the walk after", &exportsRun{}, nil, []string{"Asks.ts"})
}

// A part read again with the bytes it had is written nowhere, though its key moved, and one that changed is written
// alone.
func TestOnlyAPartThatChangedIsWrittenAgain(test *testing.T) {
	test.Parallel()
	project := newKeptProject(test, keptFiles())
	project.walk(&exportsRun{}, true)
	first := project.packs()
	project.write("Paint.ts", "export const paint = 'red';\nexport type Paint = typeof paint;\n")
	project.requireTruth("a type nobody keeps", &exportsRun{}, []string{"Color.ts", "Paint.ts"},
		[]string{"Color.ts", "Paint.ts"})
	if again := project.packs(); len(first) != 1 || !slices.Equal(first, again) {
		test.Errorf("packs %v, want the one there was, %v", again, first)
	}
	project.write("Plain.ts", "export const plain = 2;\n")
	project.requireTruth("a part that changed", &exportsRun{}, []string{"Plain.ts"}, []string{"Plain.ts"})
	if again := project.packs(); len(again) != 2 {
		test.Errorf("packs %v, want one more", again)
	}
	project.requireTruth("nothing changed", &exportsRun{}, nil, nil)
}

// A walk that lost the parts reads every file again, and one it can't keep leaves the next walk asking, though every
// key held all along.
func TestARefusalIsRememberedThoughEveryKeyHeld(test *testing.T) {
	test.Parallel()
	project := newKeptProject(test, keptFiles())
	project.walk(&exportsRun{}, true)
	for _, name := range append(project.packs(), filepath.Join(project.table, "parts.gob")) {
		if removeError := os.Remove(name); removeError != nil {
			test.Fatal(removeError)
		}
	}
	project.write("Asks.ts", "// What color is it?\nexport const ask = 'color';\n")
	project.requireTruth("the parts gone and one refused", &exportsRun{refuses: "Color.ts"}, everyKeptFile,
		[]string{"Asks.ts"})
	if run := project.requireTruth("the walk after", &exportsRun{}, []string{"Color.ts"}, nil); run.answered != 1 {
		test.Errorf("answered %d files' questions, want the one that asked, since a part was missing", run.answered)
	}
}

// A graph walked twice, with the file that asks recording nothing either time, never gives its old findings the new
// answers.
func TestAnOldEntryTakesNoAnswersOfAnEarlierWalk(test *testing.T) {
	test.Parallel()
	project := newKeptProject(test, keptFiles())
	project.walk(&exportsRun{}, true)
	project.write("Paint.ts", "export const paint = 5;\n")
	project.walksTwice = true
	project.walk(&exportsRun{timesOut: "Asks.ts"}, true)
	project.walksTwice = false
	project.requireTruth("the walk after", &exportsRun{}, nil, []string{"Asks.ts"})
}
