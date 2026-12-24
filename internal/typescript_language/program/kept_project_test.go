package program_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// keptProject is a project walked again and again with what each walk keeps, through the cache table's own files.
type keptProject struct {
	test  *testing.T
	root  string
	table string
	// loads is how many walks read the parts from disk, loadTakes how long each read is held up, and isWalking whether
	// a walk is under way, since a run records holding the table's lock and a read there would wait on itself.
	loads     int
	loadTakes time.Duration
	isWalking atomic.Bool
	// isSingle has each walk use one checker.
	isSingle bool
	// drops names the sections a walk fails to write, as one stopped before them would.
	dropsFindings, dropsParts bool
	// walksTwice has a cached walk walk its graph again before anything is written.
	walksTwice bool
	// before, when set, walks a cached walk's graph first, with no cache, as another of a run's walks may.
	before func(graph *program.Graph)
	// fix, when set, edits Paint.ts after a walk, which then walks it and Also.ts again before anything is written.
	fix func()
}

func newKeptProject(test *testing.T, files map[string]string) *keptProject {
	test.Helper()
	written := maps.Clone(files)
	written["tsconfig.json"] = minimalConfiguration
	return &keptProject{test: test, root: writeProject(test, written), table: test.TempDir()}
}

// read is the named sections of what the last walk kept, nothing before the first.
func (project *keptProject) read(sections program.CacheTableSections, anchor program.PathAnchor) *program.CacheTable {
	table, readError := program.ReadCacheTable(project.table, program.CacheTableIdentity{}, sections, anchor)
	if readError != nil && !errors.Is(readError, os.ErrNotExist) {
		project.test.Errorf("what the last walk kept: %v", readError)
	}
	return table
}

// packs is each file of parts the walks left, in name order.
func (project *keptProject) packs() []string {
	project.test.Helper()
	names, globError := filepath.Glob(filepath.Join(project.table, "parts-*.pack"))
	if globError != nil {
		project.test.Fatal(globError)
	}
	return names
}

// readParts is the parts the last walk kept, for a walk to read.
func (project *keptProject) readParts(anchor program.PathAnchor) *program.KeptPartsSection {
	project.loads++
	time.Sleep(project.loadTakes)
	parts := project.read(program.CacheTableSections{Parts: true}, anchor).Parts
	if !project.isWalking.Load() {
		project.test.Error("the parts were read after the walk, where a run holds the table's lock")
	}
	return parts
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

// build is the project's graph, with no cache.
func (project *keptProject) build() *program.Graph {
	project.test.Helper()
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: filepath.Join(project.root, "tsconfig.json"),
		CurrentDirectory:      project.root,
		SingleThreaded:        project.isSingle,
	})
	if buildError != nil {
		project.test.Fatal(buildError)
	}
	return graph
}

// walkOf is one walk of files.
//
// Mutates: run says what the walk read and judged
func (project *keptProject) walkOf(graph *program.Graph, files []*ast.SourceFile, run *exportsRun) program.Result {
	project.test.Helper()
	project.isWalking.Store(true)
	defer project.isWalking.Store(false)
	result, walkError := graph.Walk(
		context.Background(),
		files,
		rule_testing.EntriesOf(project.test, exportsRule(graph, run)),
	)
	if walkError != nil {
		project.test.Fatal(walkError)
	}
	// A rule that crashes reports nothing, cached or not, so the two would agree and show nothing.
	if run.panics == "" && !run.questionsPanic && len(result.Coverage.RulesCrashed) != 0 {
		project.test.Fatalf("the rule crashed: %+v", result.Coverage.RulesCrashed)
	}
	return result
}

// walk walks the project, with what the last walk kept and keeping what this one does when isCached.
//
// Mutates: run says what the walk read and judged
func (project *keptProject) walk(run *exportsRun, isCached bool) (program.Result, *exportsRun) {
	project.test.Helper()
	graph := project.build()
	anchor := program.NewPathAnchor(project.root)
	if isCached && project.before != nil {
		project.before(graph)
	}
	if isCached {
		graph.Shapes, _ = graph.FileShapes(nil)
		findings := project.read(program.CacheTableSections{Findings: true}, anchor).Findings
		graph.FindingsReuse = program.NewFindingsReuse([sha256.Size]byte{9}, findings, anchor)
		graph.FindingsReuse.KeepParts(func() *program.KeptPartsSection { return project.readParts(anchor) })
	}
	result := project.walkOf(graph, graph.ProjectFiles(), run)
	if isCached && project.walksTwice {
		result = project.walkOf(graph, graph.ProjectFiles(), run)
	}
	if isCached && project.fix != nil {
		// As the fix phase does: the graph is built again over what it wrote, and shares the caches of the one before.
		project.fix()
		rebuilt := project.build()
		rebuilt.Shapes, _ = rebuilt.FileShapes(graph.Shapes)
		rebuilt.FindingsReuse = graph.FindingsReuse
		fixed := slices.DeleteFunc(slices.Clone(rebuilt.ProjectFiles()), func(sourceFile *ast.SourceFile) bool {
			return !slices.Contains([]string{"Also.ts", "Paint.ts"}, filepath.Base(sourceFile.FileName().AsString()))
		})
		project.walkOf(rebuilt, fixed, &exportsRun{})
	}
	if isCached {
		table := program.NewCacheTable()
		table.Findings, table.Parts = graph.FindingsReuse.Recorded(), graph.FindingsReuse.RecordedParts()
		sections := program.CacheTableSections{
			Findings: !project.dropsFindings && table.Findings != nil,
			Parts:    !project.dropsParts && table.Parts != nil,
		}
		if writeError := program.WriteCacheTable(
			project.table,
			table,
			program.CacheTableIdentity{},
			sections,
			anchor,
		); writeError != nil {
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
		project.test.Errorf("%s: read %v and judged %v, want %v and %v",
			step, warmRun.read, warmRun.judged, read, judged)
	}
	return warmRun
}
