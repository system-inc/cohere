package adamic

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// outsideRead is the name a walk's reads give the files outside its project, however many there are.
const outsideRead = "every declaration outside"

// keptCopyWalk is one walk of the rule: what it found, which files it read for its index and which it judged, each file
// named from the project's root and in order.
type keptCopyWalk struct {
	findings []string
	reported []string
	read     []string
	judged   []string
}

// keptCopyCache is a cache table on disk and which of its two halves a walk reads from it.
type keptCopyCache struct {
	directory               string
	withoutFindings         bool
	walksOnForeignCheckers  bool
	keepsNothingForTheNext  bool
	readsNothingFromTheLast bool
}

// walkKeptCopies walks a program at root with the rule alone, over what cache holds and leaving it what this walk keeps,
// or over no cache at all where cache is nil.
func walkKeptCopies(test *testing.T, graph *program.Graph, root string, cache *keptCopyCache) keptCopyWalk {
	test.Helper()
	var walked keptCopyWalk
	var mutex sync.Mutex
	nameOf := func(fileName string) string {
		name, isInside := strings.CutPrefix(fileName, filepath.ToSlash(root)+"/")
		if !isInside || strings.HasPrefix(name, "node_modules/") {
			return outsideRead
		}
		return name
	}
	noted := map[*rule.FileReads]bool{}
	watched := func(ruleContext rule.Context) rule.Context {
		readFiles := ruleContext.ReadFiles
		ruleContext.ReadFiles = func(reads *rule.FileReads) {
			mutex.Lock()
			if !noted[reads] {
				noted[reads] = true
				for _, sourceFile := range reads.Files {
					walked.read = append(walked.read, nameOf(sourceFile.FileName().AsString()))
				}
			}
			mutex.Unlock()
			readFiles(reads)
		}
		return ruleContext
	}
	subject := NoPrototypeMemberCopy
	subject.Run = func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		mutex.Lock()
		walked.judged = append(walked.judged, nameOf(ruleContext.SourceFile.FileName().AsString()))
		mutex.Unlock()
		return NoPrototypeMemberCopy.Run(watched(ruleContext), options)
	}
	subject.AnswerKept = func(
		ruleContext rule.Context,
		options rule.Given[rule.NoOptions],
		asked []byte,
	) ([sha256.Size]byte, bool) {
		return NoPrototypeMemberCopy.AnswerKept(watched(ruleContext), options, asked)
	}

	anchor := program.NewPathAnchor(root)
	identity := program.CacheTableIdentity{}
	if cache != nil {
		graph.WalkOnForeignCheckers = cache.walksOnForeignCheckers
		graph.Shapes, _ = graph.FileShapes(nil)
		var last *program.CacheTable
		if !cache.readsNothingFromTheLast {
			last, _ = program.ReadCacheTable(cache.directory, identity,
				program.CacheTableSections{Findings: true, Parts: true}, anchor)
		}
		if last == nil {
			last = program.NewCacheTable()
		}
		if cache.withoutFindings {
			last.Findings = nil
		}
		graph.FindingsReuse = program.NewFindingsReuse([sha256.Size]byte{7}, last.Findings, anchor)
		graph.FindingsReuse.KeepParts(func() *program.KeptPartsSection { return last.Parts })
	}
	result, walkError := graph.Walk(context.Background(), graph.ProjectFiles(),
		[]rule.Entry{rule_testing.EntryOf(test, subject)})
	if walkError != nil {
		test.Fatalf("walking: %v", walkError)
	}
	if cache != nil && !cache.keepsNothingForTheNext {
		table := program.NewCacheTable()
		table.Findings, table.Parts = graph.FindingsReuse.Recorded(), graph.FindingsReuse.RecordedParts()
		sections := program.CacheTableSections{Findings: true, Parts: table.Parts != nil}
		if writeError := program.WriteCacheTable(cache.directory, table, identity, sections, anchor); writeError != nil {
			test.Fatal(writeError)
		}
	}
	for _, diagnostic := range result.Diagnostics {
		name := nameOf(diagnostic.SourceFile.FileName().AsString())
		walked.reported = append(walked.reported, name)
		walked.findings = append(walked.findings, fmt.Sprintf("%s %d-%d %s: %s", name, diagnostic.Range.Pos(),
			diagnostic.Range.End(), diagnostic.Message.Id, diagnostic.Message.Description))
	}
	for _, crash := range result.Coverage.RulesCrashed {
		test.Errorf("the rule crashed: %+v", crash)
	}
	for _, names := range []*[]string{&walked.findings, &walked.reported, &walked.read, &walked.judged} {
		slices.Sort(*names)
		*names = slices.Compact(*names)
	}
	return walked
}

// expectKeptFindings holds an index joined from kept parts to one read from every file: a second walk in another folder,
// judging every file over the parts the first kept and reading none itself, finds what a walk with no cache does. It
// asks this of the copy rule's fixtures alone, those run under ruleName.
func expectKeptFindings(test *testing.T, ruleName string, files map[string]string, configuration string) {
	test.Helper()
	if ruleName != NoPrototypeMemberCopy.Name {
		return
	}
	cache := &keptCopyCache{directory: test.TempDir()}
	walk := func(directory string, cache *keptCopyCache) keptCopyWalk {
		test.Helper()
		graph := indexGraph(test, files, indexBuild{directory: directory, configuration: configuration})
		return walkKeptCopies(test, graph, string(graph.Program.GetCurrentDirectory()), cache)
	}
	truth := walk("truth", nil)
	first := walk("first", cache)
	cache.withoutFindings = true
	kept := walk("another/deeper", cache)
	for name, walked := range map[string]keptCopyWalk{"that keeps parts": first, "over kept parts": kept} {
		if !slices.Equal(walked.findings, truth.findings) {
			test.Errorf("a walk %s finds\n%q\nand one with no cache\n%q", name, walked.findings, truth.findings)
		}
	}
	if len(kept.read) != 0 || !slices.Equal(kept.judged, truth.judged) {
		test.Errorf("over kept parts the walk read %q and judged %q, want none and %q", kept.read, kept.judged,
			truth.judged)
	}
}

// keptCopies is a project the rule walks again and again, each walk over what the last one kept.
type keptCopies struct {
	test  *testing.T
	root  string
	cache *keptCopyCache
	// every is each file of the project.
	every []string
}

// newKeptCopies writes a project of files under configuration.
func newKeptCopies(test *testing.T, configuration string, files map[string]string) *keptCopies {
	test.Helper()
	// The compiler names an installed package's file by its real path, and macOS's temporary directory is a link.
	root, linkError := filepath.EvalSymlinks(test.TempDir())
	if linkError != nil {
		test.Fatal(linkError)
	}
	copies := &keptCopies{test: test, root: root, cache: &keptCopyCache{directory: test.TempDir()}}
	writeAdamicSupport(test)(root)
	copies.write(map[string]string{"tsconfig.json": configuration})
	copies.write(files)
	return copies
}

// write puts each text in the file of its name, and deletes a file whose text is empty.
func (copies *keptCopies) write(edit map[string]string) {
	copies.test.Helper()
	for name, text := range edit {
		path := filepath.Join(copies.root, filepath.FromSlash(name))
		if text == "" {
			if removeError := os.Remove(path); removeError != nil {
				copies.test.Fatal(removeError)
			}
			continue
		}
		if createDirectoryError := os.MkdirAll(filepath.Dir(path), 0o755); createDirectoryError != nil {
			copies.test.Fatal(createDirectoryError)
		}
		if writeError := os.WriteFile(path, []byte(text), 0o644); writeError != nil {
			copies.test.Fatal(writeError)
		}
	}
}

// walk builds the project and walks it, over the cache or over none.
func (copies *keptCopies) walk(cache *keptCopyCache) keptCopyWalk {
	copies.test.Helper()
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: filepath.Join(copies.root, "tsconfig.json"),
		CurrentDirectory:      copies.root,
		LibraryParses:         indexLibraryParses,
	})
	if buildError != nil {
		copies.test.Fatalf("build: %v", buildError)
	}
	copies.every = nil
	for _, sourceFile := range graph.ProjectFiles() {
		name, _ := strings.CutPrefix(sourceFile.FileName().AsString(), filepath.ToSlash(copies.root)+"/")
		copies.every = append(copies.every, name)
	}
	slices.Sort(copies.every)
	return walkKeptCopies(copies.test, graph, copies.root, cache)
}

// expect walks the project over what the last walk kept. It fails when the walk finds anything one with no cache
// doesn't, reports other files than reported, or reads or judges other files than named, nil for each file of the
// project.
func (copies *keptCopies) expect(step string, reported []string, read []string, judged []string) {
	copies.test.Helper()
	kept, truth := copies.walk(copies.cache), copies.walk(nil)
	if !slices.Equal(kept.findings, truth.findings) {
		copies.test.Errorf("%s: over what was kept the walk finds\n%q\nand one with no cache\n%q", step, kept.findings,
			truth.findings)
	}
	if !slices.Equal(truth.reported, reported) {
		copies.test.Errorf("%s: a walk with no cache reports %q, want %q, so the step proves nothing", step,
			truth.reported, reported)
	}
	if read == nil {
		read = append(slices.Clone(copies.every), outsideRead)
		slices.Sort(read)
	}
	if judged == nil {
		judged = copies.every
	}
	if !slices.Equal(kept.read, read) || !slices.Equal(kept.judged, judged) {
		copies.test.Errorf("%s: read %q and judged %q, want %q and %q", step, kept.read, kept.judged, read, judged)
	}
}

// The files the rows share: a copy of a Style any caller may give, in a file that imports Style alone, a class whose
// `width` is a field or an accessor, and a site carrying one of its values to a Style.
const (
	keptStyle = "export interface Style {\n\twidth: number;\n}\n"
	keptCopy  = "import type { Style } from './Style.ts';\n" +
		"export function copied(style: Style): object {\n\treturn { ...style };\n}\n"
	keptField    = "export class Lazy {\n\twidth: number = 1;\n}\n"
	keptAccessor = "export class Lazy {\n\tget width(): number {\n\t\treturn 1;\n\t}\n}\n"
	keptText     = "export class Lazy {\n\tget width(): string {\n\t\treturn 'wide';\n\t}\n}\n"
	keptSite     = "import { Lazy } from './Lazy.ts';\nimport type { Style } from './Style.ts';\n" +
		"export const styled: Style | Lazy = new Lazy();\n"
)

// keptCopyFiles is a project with no site, and Lazy as class writes it.
func keptCopyFiles(class string) map[string]string {
	return map[string]string{
		"Copy.ts": keptCopy, "Lazy.ts": class, "Plain.ts": "export const plain = 1;\n", "Style.ts": keptStyle,
	}
}

// none is no file, where nil is every one.
var none = []string{}

// TestAnEditThatMovesNoAnswerJudgesNoOtherCopy: a comment reads no file and judges its own alone, one in a file others
// import too, and a file nothing asked about is read and judged alone.
func TestAnEditThatMovesNoAnswerJudgesNoOtherCopy(test *testing.T) {
	test.Parallel()
	copies := newKeptCopies(test, adamicConfiguration, keptCopyFiles(keptAccessor))
	copies.expect("the first walk", nil, nil, nil)
	copies.expect("nothing changed", nil, none, none)
	copies.write(map[string]string{"Style.ts": "// A style.\n" + keptStyle})
	copies.expect("a comment in a file the copy imports", nil, none, []string{"Style.ts"})
	copies.write(map[string]string{"Plain.ts": "export const plain = 'one';\n"})
	copies.expect("a type nothing asked about", nil, []string{"Plain.ts"}, []string{"Plain.ts"})
	copies.expect("nothing changed again", nil, none, none)
}

// TestACopyIsJudgedAgainWhenAFarFileMovesItsAnswer: one row for each question a copy asks of the index. A file the
// copy never imports moves the answer, and the finding comes, then goes when the edit is undone. Each edited file and
// its importers are read, and no other.
func TestACopyIsJudgedAgainWhenAFarFileMovesItsAnswer(test *testing.T) {
	test.Parallel()
	card := "export interface CardProperties {\n\ttitle: string;\n\tonCopy?: () => void;\n}\n" +
		"export function Card(properties: CardProperties): JSX.Element {\n\treturn <div {...properties} />;\n}\n"
	for name, row := range map[string]struct {
		configuration string
		files         map[string]string
		edit          map[string]string
		// undo is the edit that takes edit back.
		undo     map[string]string
		reported []string
		// moved is the files edit moves, and unmoved the ones undo does.
		moved   []string
		unmoved []string
		judged  []string
		undone  []string
	}{
		"which classes hold an accessor: a class starts to": {
			files:    withFiles(keptCopyFiles(keptField), map[string]string{"Site.ts": keptSite}),
			edit:     map[string]string{"Lazy.ts": keptAccessor},
			undo:     map[string]string{"Lazy.ts": keptField},
			reported: []string{"Copy.ts"},
			moved:    []string{"Lazy.ts", "Site.ts"},
			unmoved:  []string{"Lazy.ts", "Site.ts"},
			judged:   []string{"Copy.ts", "Lazy.ts", "Site.ts"},
			undone:   []string{"Copy.ts", "Lazy.ts", "Site.ts"},
		},
		"whether a class reaches the type: a road in a file nobody imports": {
			files:    keptCopyFiles(keptAccessor),
			edit:     map[string]string{"Site.ts": keptSite},
			undo:     map[string]string{"Site.ts": ""},
			reported: []string{"Copy.ts"},
			moved:    []string{"Site.ts"},
			unmoved:  none,
			judged:   []string{"Copy.ts", "Site.ts"},
			undone:   []string{"Copy.ts"},
		},
		"whether a class fits the type: its accessor is retyped": {
			files:    withFiles(keptCopyFiles(keptText), map[string]string{"Site.ts": keptSite}),
			edit:     map[string]string{"Lazy.ts": keptAccessor},
			undo:     map[string]string{"Lazy.ts": keptText},
			reported: []string{"Copy.ts"},
			moved:    []string{"Lazy.ts", "Site.ts"},
			unmoved:  []string{"Lazy.ts", "Site.ts"},
			judged:   []string{"Copy.ts", "Lazy.ts", "Site.ts"},
			undone:   []string{"Copy.ts", "Lazy.ts", "Site.ts"},
		},
		"how a function is used: a component is called in a new file": {
			configuration: jsxConfiguration(test),
			files: withFiles(reactDeclarations, map[string]string{
				"Card.tsx": card,
				"Page.tsx": "import { Card } from './Card.tsx';\nexport const page = <Card title=\"one\" />;\n",
			}),
			// The program loads the new file after jsx.d.ts. Loaded before it, the file would bring Card.tsx in ahead of the
			// globals, and a file's key holds the order the program loaded what its types can depend on.
			edit: map[string]string{
				"later.ts": "import { Card } from './Card.tsx';\nexport const called = Card({ title: 'one' });\n",
			},
			undo:     map[string]string{"later.ts": ""},
			reported: []string{"Card.tsx"},
			moved:    []string{"later.ts"},
			unmoved:  none,
			judged:   []string{"Card.tsx", "later.ts"},
			undone:   []string{"Card.tsx"},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			configuration := row.configuration
			if configuration == "" {
				configuration = adamicConfiguration
			}
			copies := newKeptCopies(test, configuration, row.files)
			copies.expect("before", nil, nil, nil)
			copies.write(row.edit)
			copies.expect("the edit", row.reported, row.moved, row.judged)
			copies.write(row.undo)
			copies.expect("the edit undone", nil, row.unmoved, row.undone)
			copies.expect("nothing changed", nil, none, none)
		})
	}
}

// TestACopysAnswersFollowAMovedFile: a file renamed is a file deleted and another added. A site that moves carries the
// same road, so the copy holds, and a class that moves is another class, so the copy is judged.
func TestACopysAnswersFollowAMovedFile(test *testing.T) {
	test.Parallel()
	copies := newKeptCopies(test, adamicConfiguration,
		withFiles(keptCopyFiles(keptAccessor), map[string]string{"Site.ts": keptSite}))
	copies.expect("before", []string{"Copy.ts"}, nil, nil)
	copies.write(map[string]string{"Site.ts": "", "Moved.ts": keptSite})
	copies.expect("the site moved", []string{"Copy.ts"}, []string{"Moved.ts"}, []string{"Moved.ts"})
	copies.write(map[string]string{
		"Lazy.ts": "", "Slow.ts": keptAccessor, "Moved.ts": strings.Replace(keptSite, "./Lazy.ts", "./Slow.ts", 1),
	})
	copies.expect("the class moved", []string{"Copy.ts"}, []string{"Moved.ts", "Slow.ts"},
		[]string{"Copy.ts", "Moved.ts", "Slow.ts"})
}

// TestARoadHoldsWhenItsFilesLoadInAnotherOrder: the compiler lists a union of two files' types with no name in the order
// the program loaded the files in, which a new file importing them the other way round changes. Lazy reaches Style by a
// tuple of such a union, from one file to it and from another on, and the copy is reported before the new file, with it
// and after. A file's key holds the order of the files it depends on, so both files are read again, and no other.
func TestARoadHoldsWhenItsFilesLoadInAnotherOrder(test *testing.T) {
	test.Parallel()
	imports := "import { apple } from './Apple.ts';\nimport { zebra } from './Zebra.ts';\n"
	copies := newKeptCopies(test, adamicConfiguration, withFiles(keptCopyFiles(keptAccessor),
		withFiles(namelessFiles, map[string]string{
			"First.ts": imports + "import { Lazy } from './Lazy.ts';\n" +
				"export const first: [typeof apple | typeof zebra] | Lazy = new Lazy();\n",
			"Second.ts": imports + "import type { Style } from './Style.ts';\n" +
				"declare const pair: [typeof apple | typeof zebra];\nexport const second: Style | typeof pair = pair;\n",
		})))
	copies.expect("before", []string{"Copy.ts"}, nil, nil)
	copies.write(map[string]string{
		"Ahead.ts": "import { zebra } from './Zebra.ts';\nimport { apple } from './Apple.ts';\n" +
			"export const ahead = [zebra, apple];\n",
	})
	copies.expect("the two loaded the other way round", []string{"Copy.ts"},
		[]string{"Ahead.ts", "First.ts", "Second.ts"}, []string{"Ahead.ts", "First.ts", "Second.ts"})
	copies.write(map[string]string{"Ahead.ts": ""})
	copies.expect("and back", []string{"Copy.ts"}, []string{"First.ts", "Second.ts"}, []string{"First.ts", "Second.ts"})
}

// TestACopyIsJudgedAgainWhenAManifestMoves: whether a package can name a type is no question, so a manifest judges
// every file, over the parts already kept.
func TestACopyIsJudgedAgainWhenAManifestMoves(test *testing.T) {
	test.Parallel()
	outer := func(dependencies string) string {
		return `{ "name": "outer", "types": "index.d.ts", "dependencies": ` + dependencies + ` }`
	}
	copies := newKeptCopies(test, adamicConfiguration, map[string]string{
		"node_modules/carrier/package.json": `{ "name": "carrier", "types": "index.d.ts" }`,
		"node_modules/carrier/index.d.ts":   "export declare class Carrier {\n\tget cause(): string;\n}\n",
		"node_modules/outer/package.json":   outer("{}"),
		"node_modules/outer/index.d.ts":     "export declare function defaults(): ErrorOptions;\n",
		"Copy.ts":                           "import { defaults } from 'outer';\nexport const copy = { ...defaults() };\n",
		"Other.ts":                          "import type { Carrier } from 'carrier';\nexport type Carried = Carrier;\n",
	})
	copies.expect("before", nil, nil, nil)
	copies.write(map[string]string{"node_modules/outer/package.json": outer(`{ "carrier": "1.0.0" }`)})
	copies.expect("a dependency", []string{"Copy.ts"}, none, nil)
	copies.write(map[string]string{"node_modules/outer/package.json": outer("{}")})
	copies.expect("the dependency gone", nil, none, nil)
}

// TestASourceFileOutsideTheProjectIsReadEveryTime: a source file the configuration doesn't name may import the
// project's own, so what it says can move while its own text, which is all the outside's key holds of it, doesn't. Here
// what a function of the project's returns decides whether such a file carries a Lazy to Style.
func TestASourceFileOutsideTheProjectIsReadEveryTime(test *testing.T) {
	test.Parallel()
	configuration := strings.Replace(adamicConfiguration, `"include": ["**/*.ts"]`, `"include": ["source/**/*.ts"]`, 1)
	if configuration == adamicConfiguration {
		test.Fatal("adamicConfiguration no longer includes its files as this setup expects")
	}
	made := func(value string) string {
		return "import { Lazy } from './Lazy.ts';\nexport function made() {\n\treturn " + value +
			";\n}\nexport const lazy = new Lazy().width;\n"
	}
	copies := newKeptCopies(test, configuration, map[string]string{
		"source/Copy.ts":  keptCopy,
		"source/Lazy.ts":  keptAccessor,
		"source/Style.ts": keptStyle,
		"source/Made.ts":  made("{ width: 1 }"),
		"source/Uses.ts":  "import { styled } from '../other/Site.ts';\nexport const used = styled;\n",
		"other/Site.ts": "import { made } from '../source/Made.ts';\nimport type { Style } from '../source/Style.ts';\n" +
			"export const styled: Style = made();\n",
	})
	outside := "other/Site.ts"
	every := []string{
		outsideRead, outside, "source/Copy.ts", "source/Lazy.ts", "source/Made.ts", "source/Style.ts", "source/Uses.ts",
	}
	copies.expect("before", nil, every, nil)
	copies.write(map[string]string{"source/Made.ts": made("new Lazy()")})
	copies.expect("what the outside file carries moved", []string{"source/Copy.ts"},
		[]string{outside, "source/Made.ts", "source/Uses.ts"},
		[]string{"source/Copy.ts", "source/Made.ts", "source/Uses.ts"})
}

// TestAPartAnotherCheckerReadIsntKept: a checker that doesn't own a file may infer its types otherwise, so what it
// reads serves its own walk and is read again by the next.
func TestAPartAnotherCheckerReadIsntKept(test *testing.T) {
	test.Parallel()
	copies := newKeptCopies(test, adamicConfiguration,
		withFiles(keptCopyFiles(keptAccessor), map[string]string{"Site.ts": keptSite}))
	copies.cache.walksOnForeignCheckers = true
	copies.expect("on other checkers", []string{"Copy.ts"}, nil, nil)
	copies.cache.walksOnForeignCheckers = false
	copies.expect("on their own", []string{"Copy.ts"}, copies.every, none)
	copies.expect("nothing changed", []string{"Copy.ts"}, none, none)
}

// TestACopyInAGlobalScriptIsJudgedEveryTime: any file can call a script's function with nothing imported, and no
// question asks who does, so a script whose copy rests on its callers is judged on every walk.
func TestACopyInAGlobalScriptIsJudgedEveryTime(test *testing.T) {
	test.Parallel()
	configuration := strings.Replace(adamicConfiguration, `"noEmit": true,`,
		`"noEmit": true, "moduleDetection": "legacy",`, 1)
	copies := newKeptCopies(test, configuration, map[string]string{
		"Merged.ts": "interface Held {\n\tnext(): number;\n}\nfunction merged(held: Held): object {\n\treturn { ...held };\n}\n",
		"Calls.ts":  "merged({ next: () => 2 });\n",
		"Plain.ts":  "export const plain = 1;\n",
	})
	copies.expect("before", nil, nil, nil)
	copies.expect("nothing changed", nil, none, []string{"Merged.ts"})
}

// fakeKeptParts is what a run kept of each file, by its name, and of the outside, with nothing more to keep.
type fakeKeptParts struct {
	rule.KeptParts
	parts   map[string][]byte
	outside []byte
}

func (kept *fakeKeptParts) Moved() []*ast.SourceFile { return nil }

func (kept *fakeKeptParts) Part(sourceFile *ast.SourceFile) ([]byte, bool) {
	part, isKept := kept.parts[sourceFile.FileName().AsString()]
	return part, isKept
}

func (kept *fakeKeptParts) Outside() ([]byte, bool) { return kept.outside, true }

// TestADamagedPartIsReadAgain cuts one kept part's bytes short, and the index reads that file and no other.
func TestADamagedPartIsReadAgain(test *testing.T) {
	test.Parallel()
	graph := indexGraph(test, keptCopyFiles(keptAccessor), indexBuild{checkers: 1})
	walkProbe(test, graph, func(ruleContext rule.Context) {
		reading := newFlowReading(ruleContext.TypeChecker, ruleContext.Program)
		kept := &fakeKeptParts{parts: map[string][]byte{}, outside: (&copyPart{}).encode()}
		for _, sourceFile := range graph.ProjectFiles() {
			part := reading.partOf(sourceFile)
			kept.parts[sourceFile.FileName().AsString()] = part.encode()
		}
		if reads := newCopyIndexBuild(ruleContext.Program, kept).reads.Files; len(reads) != 0 {
			test.Fatalf("with every part kept, %d files are read", len(reads))
		}
		damaged := graph.ProjectFiles()[0].FileName().AsString()
		kept.parts[damaged] = kept.parts[damaged][:len(kept.parts[damaged])-1]
		reads := newCopyIndexBuild(ruleContext.Program, kept).reads.Files
		if len(reads) != 1 || reads[0].FileName().AsString() != damaged {
			test.Errorf("with %s's part cut short, %d files are read", damaged, len(reads))
		}
		kept.outside = kept.outside[:len(kept.outside)-1]
		if reads := newCopyIndexBuild(ruleContext.Program, kept).reads.Files; len(reads) < 2 {
			test.Error("with the outside part cut short, nothing outside is read")
		}
	})
}
