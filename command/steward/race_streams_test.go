package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"golang.org/x/tools/go/packages"

	"github.com/system-inc/cohere/command/steward/internal/integrate_copy_paths"
	"github.com/system-inc/cohere/internal/testing/build_inputs"
)

// packageWideStreamsPath is the package whose Output and Errors are the streams a person reads from cohere's commands:
// bufio.Writers only one goroutine may write, so two tests writing them at once race (#bnabymg).
const packageWideStreamsPath = "github.com/system-inc/cohere/internal/command_line/streams"

// fixtureStreamsPath is the race_streams fixture's stand-in for packageWideStreamsPath.
const fixtureStreamsPath = "github.com/system-inc/cohere/command/steward/testdata/race_streams/streams"

// packageWideStreams are the names of the streams package's objects a function reaches the streams by: its two
// streams, read, and Finish, called or handed on, which flushes them.
var packageWideStreams = []string{"Output", "Errors", "Finish"}

// packageCallGraph is a package's functions and methods as the gate's -race build compiles them on every platform the
// gate runs (integrate_copy_paths.Platforms), with raceGateContext's cgo on and race tag, of its test files and the
// rest alike: a file only one platform compiles, a `_linux_test.go` or one under `//go:build linux`, is read beside the
// rest. A function calls each function or method of the package its body names, under any platform's build, a
// function literal's body counting as its enclosing function's and a function named as a value counting as called,
// since it may be called later. Calls through an interface, and code of other packages, are not followed.
type packageCallGraph struct {
	// calls is each function's callees of the package, in the order its body names them.
	calls map[*types.Func][]*types.Func
	// streams is each function whose own body names Output, Errors or Finish of the streams package, by object, with
	// the first it names as a path names it, `streams.Output`.
	streams map[*types.Func]string
	// parallel is every test of the package that runs in parallel (parallelTest).
	parallel []parallelTest
	// tests is every top-level test of the package's test files, by name.
	tests map[string]*types.Func
	// declared is every function and method of the package's files that are no test files, by its file's name and its
	// own as a site names them (concurrencySites), `<file>:<function>`.
	declared map[string]*types.Func
	// main is the package's main function, nil when it has none.
	main *types.Func
}

// packageCallGraphReading is one read of a package's packageCallGraph, made once per test process however many tests
// ask for it, since a read types the package and every package it imports: the guard that no parallel test reaches the
// streams and the -race list's record of sites only a child reaches (childOnlyRefusals) read the same one.
type packageCallGraphReading struct {
	once    sync.Once
	graph   *packageCallGraph
	failure error
}

// packageCallGraphReadings is each packageCallGraphReading, by the package's directory, whole, and its streams'
// import path.
var packageCallGraphReadings sync.Map

// packageCallGraphOf is the packageCallGraph of the package at directory, its streams those of the package at
// streamsPath.
func packageCallGraphOf(test *testing.T, directory string, streamsPath string) *packageCallGraph {
	test.Helper()
	// The load types every file the package's test binary is built from on each platform, which go list names in a
	// process of its own: recorded for each, so a file added to a package any platform's binary links, one only a
	// `_linux.go` file imports among them, reruns the guard (#tbhxvrw, #2dg96q1).
	for _, platform := range integrate_copy_paths.Platforms {
		build_inputs.RecordFor(test, raceGatePlatform(platform), directory, "-tags",
			strings.Join(raceGateContext.BuildTags, ","), "-test", ".")
	}
	// Keyed by the directory's whole path, so a package named from two places is read once.
	absolute, absoluteError := filepath.Abs(directory)
	if absoluteError != nil {
		test.Fatal(absoluteError)
	}
	value, _ := packageCallGraphReadings.LoadOrStore(absolute+"\x00"+streamsPath, &packageCallGraphReading{})
	reading, isReading := value.(*packageCallGraphReading)
	if !isReading {
		// Invariant: packageCallGraphReadings holds nothing but what this function stores in it.
		test.Fatalf("packageCallGraphReadings holds a %T", value)
	}
	reading.once.Do(func() {
		reading.graph, reading.failure = readPackageCallGraph(directory, streamsPath)
	})
	if reading.failure != nil {
		test.Fatalf("typing %s's calls: %v", directory, reading.failure)
	}
	return reading.graph
}

// raceGatePlatform is platform as the gate's -race build compiles for it, with raceGateContext's cgo.
func raceGatePlatform(platform integrate_copy_paths.Platform) build_inputs.Platform {
	return build_inputs.Platform{OperatingSystem: platform.System, Architecture: platform.Architecture,
		CgoEnabled: raceGateContext.CgoEnabled}
}

// parallelTest is a test that runs in parallel: a top-level test whose own body calls Parallel, or a subtest, a
// function literal handed to Run, whose own body does. Its name is the test's, `TestName/subtest` for a subtest, whose
// name is read from its literal when it has one. Its reach starts at its body, a subtest's its literal's: the stream
// that body names first, when it names one, and the functions of the package it names. at is where that body starts,
// which is the same test however many platforms' builds read it.
type parallelTest struct {
	name    string
	stream  string
	callees []*types.Func
	at      sourceAt
}

// sourceAt is a place in a package's source, its file's path and its offset there: one function or test body read under
// two platforms' builds is two objects, one per build, at one place.
type sourceAt struct {
	file   string
	offset int
}

// sourceAtOf is where position lies in fileSet.
func sourceAtOf(fileSet *token.FileSet, position token.Pos) sourceAt {
	whole := fileSet.Position(position)
	return sourceAt{file: whole.Filename, offset: whole.Offset}
}

// bodyReach is what body names: the first package-wide stream, by streamNames, and every function or method of the
// packages ownTypes holds, in order, a function literal's body counting as body's.
func bodyReach(body ast.Node, information *types.Info, ownTypes map[*types.Package]bool,
	streamNames map[types.Object]string) (string, []*types.Func) {
	stream := ""
	callees := []*types.Func{}
	ast.Inspect(body, func(node ast.Node) bool {
		identifier, isIdentifier := node.(*ast.Ident)
		if !isIdentifier {
			return true
		}
		used := information.Uses[identifier]
		if named, isStream := streamNames[used]; isStream && stream == "" {
			stream = named
		}
		if called, isCalled := used.(*types.Func); isCalled && ownTypes[called.Pkg()] {
			callees = append(callees, called.Origin())
		}
		return true
	})
	return stream, callees
}

// isTestingCall is whether call calls testing's method name, on a *testing.T or any other of testing's types.
func isTestingCall(call *ast.CallExpr, information *types.Info, name string) bool {
	selector, isSelector := call.Fun.(*ast.SelectorExpr)
	if !isSelector {
		return false
	}
	method, isMethod := information.Uses[selector.Sel].(*types.Func)
	return isMethod && method.Name() == name && method.Pkg() != nil && method.Pkg().Path() == "testing"
}

// callsParallel is whether body calls testing's Parallel itself, outside the function literals it holds, as a test
// that runs in parallel does first.
func callsParallel(body ast.Node, information *types.Info) bool {
	found := false
	ast.Inspect(body, func(node ast.Node) bool {
		if _, isLiteral := node.(*ast.FuncLit); isLiteral && node != body {
			return false
		}
		if call, isCall := node.(*ast.CallExpr); isCall && isTestingCall(call, information, "Parallel") {
			found = true
		}
		return !found
	})
	return found
}

// parallelSubtests is every subtest under body, a function literal handed to testing's Run, that runs in parallel,
// each named under name, and the parallel subtests under each subtest in turn.
func parallelSubtests(body ast.Node, name string, fileSet *token.FileSet, information *types.Info,
	ownTypes map[*types.Package]bool, streamNames map[types.Object]string) []parallelTest {
	found := []parallelTest{}
	ast.Inspect(body, func(node ast.Node) bool {
		call, isCall := node.(*ast.CallExpr)
		if !isCall || len(call.Args) != 2 || !isTestingCall(call, information, "Run") {
			return true
		}
		literal, isLiteral := call.Args[1].(*ast.FuncLit)
		if !isLiteral {
			return true
		}
		subtest := name + "/(named as it runs)"
		if label, isLabel := call.Args[0].(*ast.BasicLit); isLabel && label.Kind == token.STRING {
			if unquoted, unquoteError := strconv.Unquote(label.Value); unquoteError == nil {
				subtest = name + "/" + unquoted
			}
		}
		if callsParallel(literal.Body, information) {
			stream, callees := bodyReach(literal.Body, information, ownTypes, streamNames)
			found = append(found, parallelTest{name: subtest, stream: stream, callees: callees,
				at: sourceAtOf(fileSet, literal.Body.Pos())})
		}
		found = append(found, parallelSubtests(literal.Body, subtest, fileSet, information, ownTypes, streamNames)...)
		// Its body was read above, under its own name.
		return false
	})
	return found
}

// parallelStreamReachers is every test of the package at directory, as the gate's -race builds compile it, that runs
// in parallel (parallelTest) and reaches the package-wide streams of the package at streamsPath through the package's
// own calls, each with one shortest way it does: the test, each function of the package it passes through, and the
// stream, as `streams.Output`. Its count is how many tests run in parallel, reaching or not.
func parallelStreamReachers(test *testing.T, directory string, streamsPath string) (map[string][]string, int) {
	test.Helper()
	graph := packageCallGraphOf(test, directory, streamsPath)
	reachers := map[string][]string{}
	for _, parallel := range graph.parallel {
		if parallel.stream != "" {
			reachers[parallel.name] = []string{parallel.name, parallel.stream}
			continue
		}
		path := shortestPath(parallel.callees, graph.calls, func(function *types.Func) bool {
			_, reads := graph.streams[function]
			return reads
		})
		if path != nil {
			reachers[parallel.name] = append(append([]string{parallel.name}, pathNames(path)...),
				graph.streams[path[len(path)-1]])
		}
	}
	return reachers, len(graph.parallel)
}

// readPackageCallGraph is the packageCallGraph of the package at directory, its streams those of the package at
// streamsPath, read by typing the package under the gate's -race build on each of integrate_copy_paths.Platforms in
// turn. A file more than one platform compiles is read once: each of its functions and parallel tests is the first
// build's object for it, by where it lies, and each later build adds the calls it resolves the file's names to, so a
// name each platform declares a function of its own for calls both.
func readPackageCallGraph(directory string, streamsPath string) (*packageCallGraph, error) {
	absolute, absoluteError := filepath.Abs(directory)
	if absoluteError != nil {
		return nil, absoluteError
	}
	packageDirectory, statError := os.Stat(absolute)
	if statError != nil {
		return nil, statError
	}
	graph := &packageCallGraph{calls: map[*types.Func][]*types.Func{}, streams: map[*types.Func]string{},
		tests: map[string]*types.Func{}, declared: map[string]*types.Func{}}
	// Each function of the package's, and each parallel test's place in graph.parallel, by where it lies.
	functions := map[sourceAt]*types.Func{}
	parallelIndexes := map[sourceAt]int{}
	for _, platform := range integrate_copy_paths.Platforms {
		typed, typingError := typeOwnPackages(absolute, packageDirectory, streamsPath, platform)
		if typingError != nil {
			return nil, fmt.Errorf("under %s/%s: %w", platform.System, platform.Architecture, typingError)
		}
		for _, listed := range typed.own {
			// first is the graph's object for function, the first build's to read where it lies.
			first := func(function *types.Func) *types.Func {
				at := sourceAtOf(listed.Fset, function.Pos())
				if known, isKnown := functions[at]; isKnown {
					return known
				}
				functions[at] = function
				return function
			}
			// joined is calls with each of callees it doesn't already hold after it, each as the graph's object.
			joined := func(calls []*types.Func, callees []*types.Func) []*types.Func {
				all := slices.Clone(calls)
				for _, callee := range callees {
					if known := first(callee); !slices.Contains(all, known) {
						all = append(all, known)
					}
				}
				return all
			}
			// addParallel adds parallel to graph.parallel, or, when an earlier build read it, joins its reach to that
			// one's.
			addParallel := func(parallel parallelTest) {
				index, isKnown := parallelIndexes[parallel.at]
				if !isKnown {
					parallelIndexes[parallel.at] = len(graph.parallel)
					parallel.callees = joined([]*types.Func{}, parallel.callees)
					graph.parallel = append(graph.parallel, parallel)
					return
				}
				if graph.parallel[index].stream == "" {
					graph.parallel[index].stream = parallel.stream
				}
				graph.parallel[index].callees = joined(graph.parallel[index].callees, parallel.callees)
			}
			for _, file := range listed.Syntax {
				fileName := filepath.Base(listed.Fset.Position(file.Package).Filename)
				isTestFile := strings.HasSuffix(fileName, "_test.go")
				for _, declaration := range file.Decls {
					function, isFunction := declaration.(*ast.FuncDecl)
					if !isFunction || function.Body == nil {
						continue
					}
					typedFunction, isDeclaredFunction := listed.TypesInfo.Defs[function.Name].(*types.Func)
					if !isDeclaredFunction {
						continue
					}
					declared := first(typedFunction)
					stream, callees := bodyReach(function.Body, listed.TypesInfo, typed.ownTypes, typed.streamNames)
					if _, isKnown := graph.streams[declared]; !isKnown && stream != "" {
						graph.streams[declared] = stream
					}
					graph.calls[declared] = joined(graph.calls[declared], callees)
					name := function.Name.Name
					if !isTestFile {
						graph.declared[fileName+":"+declarationName(function)] = declared
						if listed.Name == "main" && function.Recv == nil && name == "main" {
							graph.main = declared
						}
						continue
					}
					if function.Recv != nil || !strings.HasPrefix(name, "Test") || name == "TestMain" {
						continue
					}
					graph.tests[name] = declared
					if callsParallel(function.Body, listed.TypesInfo) {
						addParallel(parallelTest{name: name, stream: stream, callees: callees,
							at: sourceAtOf(listed.Fset, function.Body.Pos())})
					}
					for _, subtest := range parallelSubtests(function.Body, name, listed.Fset, listed.TypesInfo,
						typed.ownTypes, typed.streamNames) {
						addParallel(subtest)
					}
				}
			}
		}
	}
	return graph, nil
}

// ownPackagesTyping is one platform's typing of a package (typeOwnPackages).
type ownPackagesTyping struct {
	// own is the package's own packages, typed with their bodies.
	own []*packages.Package
	// ownTypes is each of own's types.
	ownTypes map[*types.Package]bool
	// streamNames is the streams' objects, each named as a path names it, `streams.Output`.
	streamNames map[types.Object]string
}

// typeOwnPackages types the package at absolute, whose directory is packageDirectory, as the gate's -race build
// compiles it on platform, its streams those of the package at streamsPath.
func typeOwnPackages(absolute string, packageDirectory os.FileInfo, streamsPath string,
	platform integrate_copy_paths.Platform) (*ownPackagesTyping, error) {
	// The files parsed with their bodies, and whether each directory go list names a file in is the package's, its
	// links followed, so a package read through a linked path still keeps its own bodies. A directory named as
	// absolute is the package's as text; any other is when it is the same directory as absolute's, its links followed
	// by the stat. Nothing is resolved, since resolving a path stats every directory from `/` down, the repository's
	// root among them, and Go's test cache keys a directory's stat on its size and time, so a new entry at the root
	// would rerun every test that reads the graph. A stat of a package's own directory is one Record already makes.
	// The load parses files on goroutines of its own, hence the lock.
	var parsedLock sync.Mutex
	withBodies := map[string]bool{}
	ownDirectories := map[string]bool{absolute: true}
	isOwnDirectory := func(fileDirectory string) bool {
		parsedLock.Lock()
		defer parsedLock.Unlock()
		own, known := ownDirectories[fileDirectory]
		if !known {
			fileInformation, fileStatError := os.Stat(fileDirectory)
			own = fileStatError == nil && os.SameFile(fileInformation, packageDirectory)
			ownDirectories[fileDirectory] = own
		}
		return own
	}
	loaded, loadError := packages.Load(&packages.Config{
		Mode:       packages.LoadAllSyntax,
		Dir:        absolute,
		Env:        append(os.Environ(), raceGatePlatform(platform).Environment()...),
		BuildFlags: []string{"-tags=" + strings.Join(raceGateContext.BuildTags, ",")},
		Tests:      true,
		// A file of another package is typed by its declarations alone: the graph is the package's own bodies, and
		// the rest's would only slow the load.
		ParseFile: func(fileSet *token.FileSet, name string, source []byte) (*ast.File, error) {
			file, parseError := parser.ParseFile(fileSet, name, source, parser.SkipObjectResolution)
			if file == nil {
				return file, parseError
			}
			if isOwnDirectory(filepath.Dir(name)) {
				parsedLock.Lock()
				withBodies[name] = true
				parsedLock.Unlock()
				return file, parseError
			}
			for _, declaration := range file.Decls {
				if function, isFunction := declaration.(*ast.FuncDecl); isFunction {
					function.Body = nil
				}
			}
			return file, parseError
		},
	}, ".")
	if loadError != nil {
		return nil, loadError
	}
	// The package's own are its test variant and its external test package, or the package itself when it has no
	// test files of its own: go test's binary links those, and the test main go generates is no code of the package's.
	varied := map[string]bool{}
	for _, listed := range loaded {
		if strings.HasSuffix(listed.ID, "]") {
			varied[listed.PkgPath] = true
		}
	}
	own := []*packages.Package{}
	ownTypes := map[*types.Package]bool{}
	for _, listed := range loaded {
		if strings.HasSuffix(listed.ID, ".test") || (!strings.HasSuffix(listed.ID, "]") && varied[listed.PkgPath]) {
			continue
		}
		// A package that didn't type is one whose reach can't be judged.
		for _, packageError := range listed.Errors {
			return nil, fmt.Errorf("%s doesn't type: %w", listed.ID, packageError)
		}
		// A file of the package's read without its bodies would leave its calls out, and a guard reading no call
		// would pass for the wrong reason.
		for _, name := range listed.CompiledGoFiles {
			if !withBodies[name] {
				return nil, fmt.Errorf("%s's %s was read without its bodies", listed.ID, name)
			}
		}
		own = append(own, listed)
		ownTypes[listed.Types] = true
	}
	// The streams' objects, each named as a path names it, as the import of each own package that imports them
	// resolves them.
	streamNames := map[types.Object]string{}
	for _, listed := range own {
		imported, imports := listed.Imports[streamsPath]
		if !imports {
			continue
		}
		for _, name := range packageWideStreams {
			if object := imported.Types.Scope().Lookup(name); object != nil {
				streamNames[object] = imported.Types.Name() + "." + name
			}
		}
	}
	return &ownPackagesTyping{own: own, ownTypes: ownTypes, streamNames: streamNames}, nil
}

// shortestPath is one shortest way from one of starts to a function ends is true of through calls, each function in
// turn from the start, or nil when none reaches one.
func shortestPath(starts []*types.Func, calls map[*types.Func][]*types.Func,
	ends func(*types.Func) bool) []*types.Func {
	cameFrom := map[*types.Func]*types.Func{}
	queue := []*types.Func{}
	for _, start := range starts {
		if _, seen := cameFrom[start]; !seen {
			cameFrom[start] = nil
			queue = append(queue, start)
		}
	}
	for ; len(queue) > 0; queue = queue[1:] {
		current := queue[0]
		if ends(current) {
			path := []*types.Func{}
			for step := current; step != nil; step = cameFrom[step] {
				path = append(path, step)
			}
			slices.Reverse(path)
			return path
		}
		for _, called := range calls[current] {
			if _, seen := cameFrom[called]; !seen {
				cameFrom[called] = current
				queue = append(queue, called)
			}
		}
	}
	return nil
}

// pathNames is each function of path as a path names it (functionName).
func pathNames(path []*types.Func) []string {
	names := make([]string, len(path))
	for index, function := range path {
		names[index] = functionName(function)
	}
	return names
}

// functionName is a function's name as a path names it, `Type.method` for a method.
func functionName(function *types.Func) string {
	signature, isSignature := function.Type().(*types.Signature)
	if !isSignature || signature.Recv() == nil {
		return function.Name()
	}
	receiver := signature.Recv().Type()
	if pointer, isPointer := receiver.(*types.Pointer); isPointer {
		receiver = pointer.Elem()
	}
	if named, isNamed := receiver.(*types.Named); isNamed {
		return named.Obj().Name() + "." + function.Name()
	}
	return function.Name()
}

// No test of steward that runs in parallel reaches the package-wide streams, streams.Output, streams.Errors or
// streams.Finish, through the package's own calls: they are bufio.Writers only one goroutine may write, and two
// parallel tests writing them race, as two did on Home (#bnabymg) and two on a 64-core box (#fk3108s). A code path a
// test runs hands it a writer of the test's own instead, and production hands it the streams. A serial test may
// reach them: go runs a package's parallel tests only once every serial one has returned, so a serial test meets no
// other test at the streams.
func TestNoParallelTestReachesThePackageWideStreams(test *testing.T) {
	test.Parallel()
	reachers, parallel := parallelStreamReachers(test, ".", packageWideStreamsPath)
	// A guard that read no parallel test would pass for the wrong reason.
	if parallel == 0 {
		test.Fatal("no test of steward reads as running in parallel")
	}
	for _, name := range slices.Sorted(maps.Keys(reachers)) {
		test.Errorf("%s runs in parallel and reaches the package-wide streams: %s. Hand the code it runs a writer "+
			"of the test's own, or run it serially, saying why", name, strings.Join(reachers[name], " -> "))
	}
}

// The guard reads which parallel tests reach the package-wide streams from the typed code: a test reaches them by
// reading Output or Errors or calling Finish, in its own body or through the package's functions and methods, of its
// test files or not, called, handed on as a value, or called from a closure. A test runs in parallel when its own body
// calls Parallel, and a subtest when its literal's body does, its reach its literal's alone. The code is every
// platform's the gate runs: a test in a file only linux/amd64 compiles is read, and so is a call only linux/amd64's
// build resolves to a function that reaches them. A serial test or subtest, one that reaches nothing, and one that
// writes only a variable of the package's own that shares the streams' name are not read.
func TestParallelStreamReachersAreReadFromTheTypedCode(test *testing.T) {
	test.Parallel()
	reachers, _ := parallelStreamReachers(test, filepath.Join("testdata", "race_streams"), fixtureStreamsPath)
	want := map[string][]string{
		"TestDirect":                {"TestDirect", "streams.Output"},
		"TestThroughAHelper":        {"TestThroughAHelper", "say", "streams.Output"},
		"TestThroughAMethod":        {"TestThroughAMethod", "reporter.report", "streams.Errors"},
		"TestThroughAFunctionValue": {"TestThroughAFunctionValue", "say", "streams.Output"},
		"TestThroughAMethodValue":   {"TestThroughAMethodValue", "reporter.report", "streams.Errors"},
		"TestThroughAClosure":       {"TestThroughAClosure", "finish", "streams.Finish"},
		"TestThroughAPlatformsOwnFunction": {"TestThroughAPlatformsOwnFunction", "sayOnThisPlatform",
			"streams.Errors"},
		"TestOnLinux": {"TestOnLinux", "say", "streams.Output"},
		"TestSerialWithAParallelSubtest/writes": {"TestSerialWithAParallelSubtest/writes", "say",
			"streams.Output"},
	}
	if !reflect.DeepEqual(reachers, want) {
		test.Errorf("the fixture's parallel stream reachers read %v, want %v", reachers, want)
	}
}
