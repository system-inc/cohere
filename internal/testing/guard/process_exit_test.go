package guard

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// cohereModule is the import path every package of this repository's own is under, its nested modules among them,
// each in the directory its path names below the module's root.
const cohereModule = "github.com/system-inc/cohere"

// childRoot is cohere-go's root, the child's own process and never a run's: main dispatches the go-language verb
// before run, so a run starts cohere-go as a process of its own, and go_language.Main refuses a second call in one
// process anyway. The walk from command/cohere stops at this package. A package under its path that something else
// imports, as internal/front_door imports contract and project to read the child's records, runs in the front door's
// process, and is read.
const childRoot = "internal/go_language"

// processExits are the calls that end the process from wherever they stand, by the import path that declares them:
// no deferred call runs, and nothing above them is returned to. log.Panic and its kin are left out, since a panic
// unwinds and can be recovered.
var processExits = map[string][]string{
	"os":      {"Exit"},
	"syscall": {"Exit"},
	"log":     {"Fatal", "Fatalf", "Fatalln"},
}

// Only cohere's func main ends the process (#5e6zvke). A run, in internal/front_door, returns its exit code up to main,
// and main alone calls os.Exit, so a run can be called and returned from in one process, as front_door.RunRequest is by
// tests running cohere in process. One exit beneath main makes the run uncallable twice, and nothing about the call
// says so.
//
// This reads every Go file that is not a test in command/cohere, the binary, and in every package of ours it imports,
// directly or not, internal/front_door the run among them, which holds no func main of its own, the imports followed
// through go/parser alone, every build's file included whatever its build tags. Each use of os.Exit, syscall.Exit,
// log.Fatal, log.Fatalf or log.Fatalln outside command/cohere's func main is named by path and line, a function value
// as much as a call, since a value can be called later. A dot import of one of those packages is named too, since its
// exits then read as bare names.
//
// The walk stops at internal/go_language, the child's root (childRoot): cohere-go is its own process, so what only
// the root reaches never runs inside a run, and its exits, the checker and diff copied from x/tools among them, are
// the child's. A package under the root's path that the front door imports itself is read, and its exits fail here.
func TestOnlyCoheresMainExitsTheProcess(test *testing.T) {
	test.Parallel()
	root, absolutePathError := filepath.Abs(filepath.Join("..", "..", ".."))
	if absolutePathError != nil {
		test.Fatal(absolutePathError)
	}
	reading, readError := readProcessExits(root, "command/cohere", childRoot, true)
	if readError != nil {
		test.Fatal(readError)
	}
	// A walk that lost the imports, or main, would pass over code nobody read. It reaches 99 packages today, the
	// child's several hundred left behind childRoot, so the floor leaves room for packages to merge and still fails a
	// walk that lost its imports, which reads a handful.
	if reading.packages < 90 {
		test.Fatalf("the walk from command/cohere reached %d packages of ours, too few to be what cohere imports",
			reading.packages)
	}
	if reading.inMain == 0 {
		test.Fatal("command/cohere's func main holds no exit the walk could see, so it did not read main")
	}
	// The public package at the module's root, which a program embedding a run calls, is a second starting point: it
	// returns its exit code as the run does, and holds no func main.
	embedder, embedderError := readProcessExits(root, ".", childRoot, false)
	if embedderError != nil {
		test.Fatal(embedderError)
	}
	for _, exit := range embedder.exits {
		if !slices.Contains(reading.exits, exit) {
			reading.exits = append(reading.exits, exit)
		}
	}
	if len(reading.exits) > 0 {
		test.Errorf(
			"%d calls end the process beneath cohere's func main, so a run that reaches one can never return to its "+
				"caller: return the exit code up to main instead, which ends the process through finishProcess:\n  %s",
			len(reading.exits),
			strings.Join(reading.exits, "\n  "),
		)
	}
}

// The guard names each exit beneath main, under any name its package is imported by, and leaves main's own, a
// method named main, the panics, and what only the child's root reaches, while a package under the root's path that
// the front door imports itself is named.
func TestTheExitGuardTellsMainFromBelowIt(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeFixture(test, root, "command/tool/main.go", `package main

import (
	"log"
	"os"

	"github.com/system-inc/cohere/internal/child/records"
	"github.com/system-inc/cohere/internal/helper"
)

func main() {
	defer func() { os.Exit(0) }()
	log.Fatal(helper.Run())
	os.Exit(1)
}

type runner struct{}

func (runner) main() {
	os.Exit(2) // want
}

func run() {
	log.Panicf("a panic unwinds")
	exit := os.Exit // want
	exit(3)
	records.Read()
}
`)
	writeFixture(test, root, "command/tool/main_test.go", `package main

import "os"

func TestMain() { os.Exit(0) }
`)
	writeFixture(test, root, "internal/helper/helper.go", `package helper

import (
	standardLog "log"
	. "os"
	"syscall"

	"github.com/system-inc/cohere/internal/child"
)

func Run() error {
	standardLog.Fatalln("below main") // want
	syscall.Exit(4) // want
	return child.Main()
}

var _ = Getpid
`)
	writeFixture(test, root, "internal/child/child.go", `package child

import (
	"log"

	"github.com/system-inc/cohere/internal/child/check"
)

func Main() error {
	check.Merge()
	log.Fatal("the child's own")
	return nil
}
`)
	writeFixture(test, root, "internal/child/check/check.go", `package check

import "log"

func Merge() { log.Fatalf("the child's own, reached only through it") }
`)
	writeFixture(test, root, "internal/child/records/records.go", `package records

import "os"

func Read() { os.Exit(6) }
`)
	writeFixture(test, root, "internal/unimported/unimported.go", `package unimported

import "os"

func Never() { os.Exit(5) }
`)
	reading, readError := readProcessExits(root, "command/tool", "internal/child", true)
	if readError != nil {
		test.Fatal(readError)
	}
	want := []string{
		"command/tool/main.go:20: os.Exit",
		"command/tool/main.go:25: os.Exit",
		"internal/child/records/records.go:5: os.Exit",
		"internal/helper/helper.go:5: a dot import of os",
		"internal/helper/helper.go:12: log.Fatalln",
		"internal/helper/helper.go:13: syscall.Exit",
	}
	if strings.Join(reading.exits, "\n") != strings.Join(want, "\n") {
		test.Errorf("found exits\n  %s\nwant\n  %s", strings.Join(reading.exits, "\n  "), strings.Join(want, "\n  "))
	}
	if reading.packages != 3 || reading.inMain != 3 {
		test.Errorf("read %d packages with %d exits in main, want 3 packages and 3 exits in main", reading.packages,
			reading.inMain)
	}
}

// The walk from the public package at the module's root lets no func main off (#kvxzwaa): that package is a library
// a host calls, so a function there named main is a function like any other, and its exit and its read of the process
// are named. Read as a binary's, the same file's main is allowed, so the flag, not the name, is what decides.
func TestAnEmbeddersMainIsGuardedLikeAnyOtherFunction(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeFixture(test, root, "embed.go", `package embed

import "os"

func main() {
	_ = os.Getenv("HOST") // want
	os.Exit(1) // want
}
`)
	for _, read := range []struct {
		name      string
		holdsMain bool
		exits     []string
		reads     []string
	}{
		{
			name:  "as the library it is",
			exits: []string{"./embed.go:7: os.Exit"},
			reads: []string{"./embed.go: main: os.Getenv(\"HOST\")"},
		},
		{name: "as a binary's", holdsMain: true},
	} {
		test.Run(read.name, func(test *testing.T) {
			test.Parallel()
			reading, readError := readProcessExits(root, ".", "internal/child", read.holdsMain)
			if readError != nil {
				test.Fatal(readError)
			}
			if !slices.Equal(reading.exits, read.exits) {
				test.Errorf("found exits %q, want %q", reading.exits, read.exits)
			}
			reads, _, readsError := readProcessReads(root, ".", "internal/child", read.holdsMain)
			if readsError != nil {
				test.Fatal(readsError)
			}
			if !slices.Equal(reads, read.reads) {
				test.Errorf("found reads %q, want %q", reads, read.reads)
			}
		})
	}
}

// processExitReading is what readProcessExits found: each exit beneath main as `path:line: what`, sorted, the paths
// relative to the root; how many exits stand in main; and how many packages it read.
type processExitReading struct {
	exits    []string
	inMain   int
	packages int
}

// readProcessExits reads the package in mainDirectory, relative to root, and every package of ours it imports,
// directly or not, for the exits processExits names, never descending into child or any package below it. Only the
// package in mainDirectory has a main whose exits are allowed, and only when holdsMain says it is a binary's: the
// public package at the module's root is a library, where a func main is a function like any other.
func readProcessExits(root string, mainDirectory string, child string, holdsMain bool) (processExitReading, error) {
	reading := processExitReading{}
	packages, walkError := walkOurPackages(root, mainDirectory, child, func(found ourFile) error {
		exits, inMain, fileError := processExitsOf(found.files, found.file, found.relative,
			holdsMain && found.directory == mainDirectory)
		reading.exits = append(reading.exits, exits...)
		reading.inMain += inMain
		return fileError
	})
	if walkError != nil {
		return reading, walkError
	}
	reading.packages = packages
	sort.Slice(reading.exits, func(first int, second int) bool {
		return processExitLess(reading.exits[first], reading.exits[second])
	})
	return reading, nil
}

// ourFile is one Go file a walk of our packages read: its package's directory and its own path, both relative to
// the root, and its syntax, positioned in files. A walk's files are shared by every guard that walks from the same
// start (ourWalks), so a guard reads them and never writes them.
type ourFile struct {
	directory string
	relative  string
	file      *ast.File
	files     *token.FileSet
}

// ourWalk is one walk of our packages: each file it read that is not a test, in the order it read them, how many
// packages it read, and why it stopped, when it did.
type ourWalk struct {
	once     sync.Once
	files    []ourFile
	packages int
	failure  error
}

// ourWalks holds each walk of our packages this test binary made, by root, start and child. The guards beneath
// cohere's run each walked command/cohere and the module's root package for themselves: eight walks of about 99
// packages each, every file parsed whole, where two distinct walks ever occur (#3tz0apw). So each distinct walk is
// read once per test binary and shared, and the guards only read what they are handed.
var ourWalks = struct {
	sync.Mutex
	byStart map[string]*ourWalk
}{byStart: map[string]*ourWalk{}}

// walkOurPackages hands visit each file that is not a test of the package in mainDirectory, relative to root, and of
// every package of ours it imports, directly or not, the imports followed through go/parser alone, every build's file
// included whatever its build tags, never descending into child or any package below it. It returns how many packages
// it read.
func walkOurPackages(root string, mainDirectory string, child string, visit func(found ourFile) error) (int, error) {
	key := strings.Join([]string{root, mainDirectory, child}, "\x00")
	ourWalks.Lock()
	walk := ourWalks.byStart[key]
	if walk == nil {
		walk = &ourWalk{}
		ourWalks.byStart[key] = walk
	}
	ourWalks.Unlock()

	walk.once.Do(func() { walk.files, walk.packages, walk.failure = readOurPackages(root, mainDirectory, child) })
	if walk.failure != nil {
		return walk.packages, walk.failure
	}
	for _, found := range walk.files {
		if visitError := visit(found); visitError != nil {
			return walk.packages, visitError
		}
	}
	return walk.packages, nil
}

// readOurPackages is the walk walkOurPackages shares: each file that is not a test of the package in mainDirectory
// and of every package of ours it imports, never descending into child, in the order it read them, and how many
// packages it read.
func readOurPackages(root string, mainDirectory string, child string) ([]ourFile, int, error) {
	var read []ourFile
	packages := 0
	files := token.NewFileSet()
	visited := map[string]bool{}
	pending := []string{mainDirectory}
	for len(pending) > 0 {
		directory := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if visited[directory] {
			continue
		}
		visited[directory] = true
		paths, globError := filepath.Glob(filepath.Join(root, filepath.FromSlash(directory), "*.go"))
		if globError != nil {
			return read, packages, globError
		}
		inDirectory := 0
		for _, path := range paths {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			parsed, parseError := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
			if parseError != nil {
				return read, packages, parseError
			}
			inDirectory++
			found := ourFile{
				directory: directory,
				relative:  directory + "/" + filepath.Base(path),
				file:      parsed,
				files:     files,
			}
			read = append(read, found)
			for _, spec := range parsed.Imports {
				importPath, unquoteError := strconv.Unquote(spec.Path.Value)
				if unquoteError != nil {
					return read, packages, fmt.Errorf("reading an import path in %s: %w", found.relative, unquoteError)
				}
				below, isOurs := strings.CutPrefix(importPath, cohereModule+"/")
				if !isOurs || visited[below] || below == child {
					continue
				}
				pending = append(pending, below)
			}
		}
		if inDirectory == 0 {
			return read, packages, fmt.Errorf(
				"%s holds no Go file that is not a test, so the import of it was not followed", directory)
		}
		packages++
	}
	return read, packages, nil
}

// processExitLess orders two `path:line: what` entries by path, then by line as a number.
func processExitLess(first string, second string) bool {
	firstPath, firstRest, _ := strings.Cut(first, ":")
	secondPath, secondRest, _ := strings.Cut(second, ":")
	if firstPath != secondPath {
		return firstPath < secondPath
	}
	firstLine, _, _ := strings.Cut(firstRest, ":")
	secondLine, _, _ := strings.Cut(secondRest, ":")
	firstNumber, firstError := strconv.Atoi(firstLine)
	secondNumber, secondError := strconv.Atoi(secondLine)
	if firstError != nil || secondError != nil {
		return first < second
	}
	return firstNumber < secondNumber
}

// processExitsOf is each exit in one file outside func main as `relative:line: what`, and how many stand in func
// main, which counts only when the file is in the main package being guarded.
func processExitsOf(
	files *token.FileSet,
	file *ast.File,
	relative string,
	holdsGuardedMain bool,
) (exits []string, inMain int, readError error) {
	// The local name each exiting package goes by in this file.
	exitingNames := map[string]string{}
	for _, spec := range file.Imports {
		importPath, unquoteError := strconv.Unquote(spec.Path.Value)
		if unquoteError != nil {
			return nil, 0, fmt.Errorf("reading an import path in %s: %w", relative, unquoteError)
		}
		if _, exiting := processExits[importPath]; !exiting {
			continue
		}
		name := importPath
		if spec.Name != nil {
			name = spec.Name.Name
		}
		if name == "." {
			exits = append(exits, fmt.Sprintf("%s:%d: a dot import of %s", relative,
				files.Position(spec.Pos()).Line, importPath))
			continue
		}
		exitingNames[name] = importPath
	}
	for _, declaration := range file.Decls {
		function, isFunction := declaration.(*ast.FuncDecl)
		allowed := holdsGuardedMain && isFunction && function.Recv == nil && function.Name.Name == "main"
		ast.Inspect(declaration, func(node ast.Node) bool {
			selector, isSelector := node.(*ast.SelectorExpr)
			if !isSelector {
				return true
			}
			owner, isIdentifier := selector.X.(*ast.Ident)
			if !isIdentifier {
				return true
			}
			importPath, exiting := exitingNames[owner.Name]
			if !exiting || !slices.Contains(processExits[importPath], selector.Sel.Name) {
				return true
			}
			if allowed {
				inMain++
				return true
			}
			exits = append(exits, fmt.Sprintf("%s:%d: %s.%s", relative, files.Position(selector.Pos()).Line,
				importPath, selector.Sel.Name))
			return true
		})
	}
	return exits, inMain, nil
}
