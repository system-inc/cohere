package program_test

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/incremental"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// incrementalConfiguration turns on the two options the incremental machinery needs. Everything else
// matches minimalConfiguration, so a difference in findings is a difference the machinery caused
// rather than a difference in how the program was configured.
const incrementalConfiguration = `{
    "compilerOptions": {
        "target": "ES2022",
        "module": "esnext",
        "moduleResolution": "bundler",
        "strict": true,
        "noEmit": true,
        "incremental": true,
        "tsBuildInfoFile": "./tsconfig.tsbuildinfo"
    },
    "include": ["./*.ts"]
}`

// messagesOf renders diagnostics into a comparable form. Comparing pointers would compare
// identity rather than content, and two runs never share pointers.
//
// The identity is file, code, and position rather than message text: MessageText is empty for
// a compiler diagnostic (the text is assembled at render time from a key and args), so keying
// on it would make every diagnostic compare equal and every comparison here vacuous.
func messagesOf(diagnostics []*ast.Diagnostic) []string {
	rendered := make([]string, 0, len(diagnostics))
	for _, diagnostic := range diagnostics {
		name := ""
		if file := diagnostic.File(); file != nil {
			name = filepath.Base(file.FileName().AsString())
		}
		rendered = append(rendered, fmt.Sprintf("%s:%d:TS%d", name, diagnostic.Pos(), diagnostic.Code()))
	}
	return rendered
}

// TestIncrementalProgramSkipsUnchangedFiles is the control, and it is deliberately not a test
// of the incremental path. TestIncrementalDiagnosticsSurvivesAChange below is that.
//
// This one never writes a build info, so nothing here is served from a cache: every leg runs
// the full pass, and leg one's assertion that ReadBuildInformationProgram returns nil holds on every
// run rather than only the first. That is the point. It establishes what the plant-and-heal
// harness reports with no cache involved, which is the baseline the cached path has to
// reproduce exactly.
//
// Keeping a no-cache control matters more here than it usually would: the failure this domain
// exists to prevent is a cache that reports a clean tree forever, and a suite where every test
// runs through the cache cannot tell that from a genuinely clean fixture.
func TestIncrementalProgramSkipsUnchangedFiles(test *testing.T) {
	test.Parallel()
	directory := writeProject(test, map[string]string{
		"tsconfig.json": incrementalConfiguration,
		"clean.ts":      "export const value: number = 1;\n",
	})

	build := func() *program.Graph {
		test.Helper()
		graph, buildError := program.Build(program.Options{
			ConfigurationFileName: "tsconfig.json",
			CurrentDirectory:      directory,
		})
		if buildError != nil {
			test.Fatalf("building: %v", buildError)
		}
		return graph
	}

	// The host has to be the one the program was built with. The build info's paths resolve
	// relative to it, so a fresh host would resolve them elsewhere and report everything as
	// changed, which looks like a cold cache rather than like a bug.
	readBuildInformation := func(graph *program.Graph) *incremental.Program {
		if graph.CompilerHost == nil {
			test.Fatal("Graph.CompilerHost is nil; the incremental path cannot be reached without it")
		}
		reader := incremental.NewBuildInformationReader(graph.CompilerHost)
		return incremental.ReadBuildInformationProgram(graph.Configuration, reader, graph.CompilerHost)
	}

	// Leg one: cold. No build info exists, so ReadBuildInformationProgram must return nil, and that
	// nil means rebuild-everything rather than an error.
	//
	// Nothing in this test writes one, so this also holds on every later leg, which is what
	// makes the rest a no-cache baseline.
	cold := build()
	if previous := readBuildInformation(cold); previous != nil {
		test.Fatal("a build info was found before any run wrote one; the temporary project is dirty " +
			"and every later leg would be measured against the wrong state")
	}
	coldFindings := messagesOf(cold.AllDiagnostics(context.Background()))

	// The clean fixture must produce nothing, or the later legs cannot tell a real finding from
	// pre-existing noise.
	if len(coldFindings) != 0 {
		test.Fatalf("the clean fixture produced %d findings, so this test cannot distinguish a "+
			"planted error from existing ones: %v", len(coldFindings), coldFindings)
	}

	// Leg two: plant an error and confirm a fresh build finds it. This proves the fixture and
	// the harness can produce a finding at all, which is what makes leg three's result mean
	// something. Without it, a silent leg three is indistinguishable from a broken detector.
	plantedPath := filepath.Join(directory, "planted.ts")
	if writeError := os.WriteFile(
		plantedPath,
		[]byte("export const broken: number = \"a string\";\n"),
		0o644,
	); writeError != nil {
		test.Fatalf("planting: %v", writeError)
	}

	planted := build()
	plantedFindings := messagesOf(planted.AllDiagnostics(context.Background()))
	if len(plantedFindings) == 0 {
		test.Fatal("a deliberate type error produced no findings; this harness cannot detect a " +
			"regression and a clean result from it would be vacuous")
	}
	test.Logf("control: planted error found, %d finding(s): %v", len(plantedFindings), plantedFindings)

	// Leg three: remove the error and confirm the findings clear. A cache that never
	// invalidates would keep reporting the planted error here, and a cache that reports
	// nothing regardless would have failed leg two.
	if removeError := os.Remove(plantedPath); removeError != nil {
		test.Fatalf("removing the planted file: %v", removeError)
	}

	healed := build()
	healedFindings := messagesOf(healed.AllDiagnostics(context.Background()))
	if len(healedFindings) != 0 {
		test.Fatalf("after removing the planted error the findings did not clear, which is a stale "+
			"result rather than a clean tree: %v", healedFindings)
	}
}

// TestBuildInformationReaderReturnsNilBeforeAnyBuild pins the contract a caller is most likely to get
// wrong: nil is "no previous state", not "an error occurred". A caller that treats it as a
// failure reports an error on every first run.
func TestBuildInformationReaderReturnsNilBeforeAnyBuild(test *testing.T) {
	test.Parallel()
	directory := writeProject(test, map[string]string{
		"tsconfig.json": incrementalConfiguration,
		"main.ts":       "export const value: number = 1;\n",
	})

	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: "tsconfig.json",
		CurrentDirectory:      directory,
	})
	if buildError != nil {
		test.Fatalf("building: %v", buildError)
	}
	if graph.CompilerHost == nil {
		test.Fatal("Graph.CompilerHost is nil; the incremental path cannot be reached without it")
	}

	reader := incremental.NewBuildInformationReader(graph.CompilerHost)
	if previous := incremental.ReadBuildInformationProgram(
		graph.Configuration,
		reader,
		graph.CompilerHost,
	); previous != nil {
		test.Fatal("ReadBuildInformationProgram returned a program with no build info on disk")
	}
}

// TestIncrementalDiagnosticsSurvivesAChange is the real test the control above is a control
// for, and the only one that can tell a working cache from a permanently-stale one.
//
// Four legs, and leg three is the one that matters:
//
//	cold          no build info, full pass, clean tree
//	write         a build info lands on disk
//	warm dirty    a violation planted AFTER the write is still found
//	warm clean    removing it clears the findings again
//
// A cache that never invalidates passes cold, write, and warm-clean, and fails warm-dirty.
// That is precisely why cold-equals-warm is not the shape used: a stale cache reporting
// yesterday's clean tree is the fastest run we would ever measure.
func TestIncrementalDiagnosticsSurvivesAChange(test *testing.T) {
	test.Parallel()
	directory := writeProject(test, map[string]string{
		"tsconfig.json": incrementalConfiguration,
		"clean.ts":      "export const value: number = 1;\n",
	})

	build := func() *program.Graph {
		test.Helper()
		graph, buildError := program.Build(program.Options{
			ConfigurationFileName: "tsconfig.json",
			CurrentDirectory:      directory,
		})
		if buildError != nil {
			test.Fatalf("building: %v", buildError)
		}
		return graph
	}

	backgroundContext := context.Background()
	cacheDirectory := test.TempDir()

	// Leg one: cold. No build info yet, so this is the full pass.
	cold := build()
	findings := messagesOf(cold.IncrementalDiagnostics(backgroundContext, testBuildInformationStore(cacheDirectory)))
	if len(findings) != 0 {
		test.Fatalf("the clean fixture produced %d findings, so no later leg can distinguish a "+
			"planted error from existing noise: %v", len(findings), findings)
	}

	// Leg two: write the build info, and confirm it actually reached disk. Skipping this
	// check would let every later leg run cold while appearing to test a cache.
	coldSession := cold.NewIncrementalSession(testBuildInformationStore(cacheDirectory))
	if coldSession == nil {
		test.Fatal("NewIncrementalSession returned nil on an incremental config")
	}
	coldSession.Diagnostics(backgroundContext)
	if diagnostics := coldSession.Write(backgroundContext); len(diagnostics) != 0 {
		test.Fatalf("writing the build info reported %d diagnostics: %v",
			len(diagnostics), messagesOf(diagnostics))
	}
	buildInformationPath := keptBuildInformation(test, cacheDirectory)
	written, statError := os.Stat(buildInformationPath)
	if statError != nil {
		test.Fatalf("no build info on disk after WriteBuildInfo, so every warm leg below would "+
			"silently run cold: %v", statError)
	}
	if written.Size() == 0 {
		test.Fatal("the build info is empty, which reads as a successful write and behaves as no cache")
	}
	test.Logf("build info written, %d bytes", written.Size())

	// Leg three: plant a violation only once the build info is written, then run warm. This is
	// the case a stale cache fails. The file is new, so the cache has never seen it, and a
	// cache that trusts its snapshot over the filesystem reports nothing here.
	plantedPath := filepath.Join(directory, "planted.ts")
	if writeError := os.WriteFile(
		plantedPath,
		[]byte("export const broken: number = \"a string\";\n"),
		0o644,
	); writeError != nil {
		test.Fatalf("planting: %v", writeError)
	}

	warmDirty := build()
	dirtyFindings := messagesOf(
		warmDirty.IncrementalDiagnostics(backgroundContext, testBuildInformationStore(cacheDirectory)),
	)
	if len(dirtyFindings) == 0 {
		test.Fatal("a violation planted after the build info was written was NOT found on a warm " +
			"run. That is a stale cache reporting a clean tree, which is the exact failure this " +
			"whole domain exists to prevent")
	}
	test.Logf("warm run found the planted violation: %v", dirtyFindings)

	// Leg four: remove it and confirm the findings clear rather than persisting.
	if removeError := os.Remove(plantedPath); removeError != nil {
		test.Fatalf("removing the planted file: %v", removeError)
	}
	rewriteSession := warmDirty.NewIncrementalSession(testBuildInformationStore(cacheDirectory))
	if rewriteSession == nil {
		test.Fatal("NewIncrementalSession returned nil on the rewrite")
	}
	rewriteSession.Diagnostics(backgroundContext)
	if diagnostics := rewriteSession.Write(backgroundContext); len(diagnostics) != 0 {
		test.Fatalf("rewriting the build info reported diagnostics: %v", messagesOf(diagnostics))
	}

	warmClean := build()
	cleanFindings := messagesOf(
		warmClean.IncrementalDiagnostics(backgroundContext, testBuildInformationStore(cacheDirectory)),
	)
	if len(cleanFindings) != 0 {
		test.Fatalf("after removing the planted error the warm run still reports findings, which "+
			"is a stale result rather than a clean tree: %v", cleanFindings)
	}
}

// TestIncrementalMatchesFullPass pins the equivalence the saving is only worth having if it
// holds: the incremental path must produce the same findings as the full one, not merely
// fewer of them faster.
func TestIncrementalMatchesFullPass(test *testing.T) {
	test.Parallel()
	directory := writeProject(test, map[string]string{
		"tsconfig.json": incrementalConfiguration,
		"clean.ts":      "export const value: number = 1;\n",
		"broken.ts":     "export const wrong: number = \"text\";\nexport const alsoWrong: string = 5;\n",
	})

	build := func() *program.Graph {
		test.Helper()
		graph, buildError := program.Build(program.Options{
			ConfigurationFileName: "tsconfig.json",
			CurrentDirectory:      directory,
		})
		if buildError != nil {
			test.Fatalf("building: %v", buildError)
		}
		return graph
	}

	backgroundContext := context.Background()
	cacheDirectory := test.TempDir()

	first := build()
	full := messagesOf(first.AllDiagnostics(backgroundContext))
	if len(full) < 2 {
		test.Fatalf("the fixture was meant to produce at least two findings and produced %d; "+
			"an equivalence test over an empty set proves nothing: %v", len(full), full)
	}
	firstSession := first.NewIncrementalSession(testBuildInformationStore(cacheDirectory))
	if firstSession == nil {
		test.Fatal("NewIncrementalSession returned nil on an incremental config")
	}
	firstSession.Diagnostics(backgroundContext)
	if diagnostics := firstSession.Write(backgroundContext); len(diagnostics) != 0 {
		test.Fatalf("writing the build info reported diagnostics: %v", messagesOf(diagnostics))
	}

	second := build()
	warm := messagesOf(second.IncrementalDiagnostics(backgroundContext, testBuildInformationStore(cacheDirectory)))

	slices.Sort(full)
	slices.Sort(warm)
	if !slices.Equal(full, warm) {
		test.Fatalf("the incremental path disagrees with the full pass.\n full: %v\n warm: %v", full, warm)
	}
	test.Logf("equivalence holds across %d findings", len(full))
}

// testBuildInformationStore keeps a session's build info in directory under one fixed binary identity, a test's own.
func testBuildInformationStore(directory string) program.BuildInformationStore {
	return program.BuildInformationStore{Directory: directory, Binary: "a test's binary"}
}

// keptBuildInformation is the one build info a session kept in cacheDirectory, failing the test when there is none or
// more.
func keptBuildInformation(test *testing.T, cacheDirectory string) string {
	test.Helper()
	kept, globError := filepath.Glob(filepath.Join(cacheDirectory, "*.tsbuildinfo"))
	if globError != nil || len(kept) != 1 {
		test.Fatalf("the cache directory holds %d build infos, want one, so every warm leg would run cold (glob: %v)",
			len(kept), globError)
	}
	return kept[0]
}

// treeContents is every file under directory by its path from there, with its bytes.
func treeContents(test *testing.T, directory string) map[string]string {
	test.Helper()
	contents := map[string]string{}
	walkError := filepath.WalkDir(directory, func(path string, entry fs.DirEntry, entryError error) error {
		if entryError != nil || entry.IsDir() {
			return entryError
		}
		text, readError := os.ReadFile(path)
		if readError != nil {
			return readError
		}
		relative, relativeError := filepath.Rel(directory, path)
		if relativeError != nil {
			return relativeError
		}
		contents[filepath.ToSlash(relative)] = string(text)
		return nil
	})
	if walkError != nil {
		test.Fatalf("walking %s: %v", directory, walkError)
	}
	return contents
}

// A checker never writes into the tree it judges, whatever the config says of building. A composite config without
// noEmit asks tsc for JavaScript, declarations and a build info beside it or under its outDir, and the session's
// write went through the compiler's emit, which honoured all of it: a run left main.js, main.d.ts and
// tsconfig.tsbuildinfo in the project. The session keeps its build info in the cache directory alone, and the
// project, its outDir's sibling folder included, is byte for byte what it was.
func TestTheTypeCheckWritesNothingIntoTheProject(test *testing.T) {
	test.Parallel()
	cases := map[string]string{
		"composite beside its config": `{"compilerOptions":{"composite":true,"declaration":true,"strict":true},` +
			`"include":["project/main.ts"]}`,
		"composite with an outDir outside its folder": `{"compilerOptions":{"composite":true,"declaration":true,` +
			`"strict":true,"rootDir":".","outDir":"../out/project"},"include":["main.ts"]}`,
		"incremental without noEmit": `{"compilerOptions":{"incremental":true,"strict":true,"sourceMap":true},` +
			`"include":["main.ts"]}`,
	}
	for name, configuration := range cases {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			// The walk covers the folder above the project too, where an outDir of ../out would land.
			parent := test.TempDir()
			directory := filepath.Join(parent, "project")
			files := map[string]string{"main.ts": "export const answer: number = 42;\n"}
			if strings.Contains(configuration, "project/main.ts") {
				directory = parent
				files = map[string]string{"project/main.ts": "export const answer: number = 42;\n"}
			}
			files["tsconfig.json"] = configuration
			for fileName, text := range files {
				path := filepath.Join(directory, fileName)
				if createDirectoryError := os.MkdirAll(filepath.Dir(path), 0o755); createDirectoryError != nil {
					test.Fatal(createDirectoryError)
				}
				if writeError := os.WriteFile(path, []byte(text), 0o644); writeError != nil {
					test.Fatal(writeError)
				}
			}
			before := treeContents(test, parent)

			graph, buildError := program.Build(
				program.Options{ConfigurationFileName: "tsconfig.json", CurrentDirectory: directory},
			)
			if buildError != nil {
				test.Fatalf("building: %v", buildError)
			}
			cacheDirectory := test.TempDir()
			session := graph.NewIncrementalSession(testBuildInformationStore(cacheDirectory))
			if session == nil {
				test.Fatal("NewIncrementalSession returned nil on an incremental config, so nothing was written " +
					"anywhere and the tree's silence proves nothing")
			}
			session.Diagnostics(context.Background())
			if diagnostics := session.Write(context.Background()); len(diagnostics) != 0 {
				test.Fatalf("writing the build info reported diagnostics: %v", messagesOf(diagnostics))
			}
			keptBuildInformation(test, cacheDirectory)

			after := treeContents(test, parent)
			for path := range after {
				if _, existed := before[path]; !existed {
					test.Errorf("the type check wrote %s into the tree it judged", path)
				}
			}
			for path, text := range before {
				if after[path] != text {
					test.Errorf("the type check changed or removed %s", path)
				}
			}
		})
	}
}
