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
	"testing"
)

// processStreams are the process's own standard streams, by the import path that declares them: the files os holds,
// and the buffered pair package streams writes through over them.
var processStreams = map[string][]string{
	"os": {"Stdin", "Stdout", "Stderr"},
	"github.com/system-inc/cohere/internal/command_line/streams": {"Output", "Errors"},
}

// A run's streams are its own (#5e6zvke): command/cohere prints through the run's streams (runStreams), and the run
// cache's tee records a run by pointing the run's own file variables at its pipes, so two runs in one process never
// write into each other's recording. One write to the process's stream from beneath main writes around the run's
// recording, and one swap of os.Stdout or os.Stderr swaps every run's.
//
// This reads every Go file of command/cohere that is not a test and names, by path and line, each use of os.Stdin,
// os.Stdout, os.Stderr, streams.Output or streams.Errors outside func main, under whatever name the file imports the
// package by, a reference as much as a call. main hands the process's streams to the run it starts and to the
// cohere-go child mode, and nothing else may name them. A dot import of either package is named too.
func TestCoheresRunUsesNoProcessStream(test *testing.T) {
	test.Parallel()
	root, absolutePathError := filepath.Abs(filepath.Join("..", "..", ".."))
	if absolutePathError != nil {
		test.Fatal(absolutePathError)
	}
	reading, readError := readProcessStreamUses(root, "command/cohere")
	if readError != nil {
		test.Fatal(readError)
	}
	// A walk that read too few files, or missed main, would pass over code nobody read.
	if reading.read < 100 {
		test.Fatalf("read %d Go files in command/cohere, too few to be the command", reading.read)
	}
	if reading.inMain == 0 {
		test.Fatal("command/cohere's func main names no process stream the walk could see, so it did not read main")
	}
	if len(reading.uses) > 0 {
		test.Errorf(
			"%d uses of the process's own streams beneath cohere's func main, which write around the run's recording "+
				"or swap every run's: print through the run's streams (activeStreams), and hand a child the run's "+
				"files:\n  %s",
			len(reading.uses),
			strings.Join(reading.uses, "\n  "),
		)
	}
}

// The guard names each use of the process's streams outside main, under any name its package is imported by, and
// leaves main's own, a method named main, the run's own streams and test files alone.
func TestTheStreamGuardTellsTheProcessStreamsFromARunsOwn(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeFixture(test, root, "command/tool/main.go", `package main

import (
	"fmt"
	"os"

	output "github.com/system-inc/cohere/internal/command_line/streams"
)

type runStreams struct{ errors *os.File }

var active = runStreams{}

func main() {
	active = runStreams{errors: os.Stderr}
	os.Exit(output.Finish(run(os.Stdin, os.Stdout)))
}

func (runStreams) main() {
	fmt.Fprintln(os.Stdout, "a method named main") // want
}

func run(input *os.File, standardOutput *os.File) int {
	fmt.Fprintln(active.errors, "the run's own")
	fmt.Fprintln(output.Errors, "the process's") // want
	writer := output.Output // want
	_, _ = input, standardOutput
	_ = writer
	return 0
}
`)
	writeFixture(test, root, "command/tool/other.go", `package main

import . "os"

var _ = Getpid
`)
	writeFixture(test, root, "command/tool/main_test.go", `package main

import "os"

var _ = os.Stdout
`)
	reading, readError := readProcessStreamUses(root, "command/tool")
	if readError != nil {
		test.Fatal(readError)
	}
	want := []string{
		"command/tool/main.go:20: os.Stdout",
		"command/tool/main.go:25: streams.Errors",
		"command/tool/main.go:26: streams.Output",
		"command/tool/other.go:3: a dot import of os",
	}
	if strings.Join(reading.uses, "\n") != strings.Join(want, "\n") || reading.read != 2 || reading.inMain != 3 {
		test.Errorf("read %d files, %d uses in main, and found\n  %s\nwant 2 files, 3 in main and\n  %s", reading.read,
			reading.inMain, strings.Join(reading.uses, "\n  "), strings.Join(want, "\n  "))
	}
}

// processStreamReading is what readProcessStreamUses found: each use outside main as `path:line: what`, sorted, how
// many stand in main, and how many files it read.
type processStreamReading struct {
	uses   []string
	inMain int
	read   int
}

// readProcessStreamUses reads every Go file in directory, relative to root, that is not a test, for the process
// streams processStreams names.
func readProcessStreamUses(root string, directory string) (processStreamReading, error) {
	reading := processStreamReading{}
	paths, globError := filepath.Glob(filepath.Join(root, filepath.FromSlash(directory), "*.go"))
	if globError != nil {
		return reading, globError
	}
	files := token.NewFileSet()
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		parsed, parseError := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
		if parseError != nil {
			return reading, parseError
		}
		reading.read++
		relative := directory + "/" + filepath.Base(path)
		// The local name each package of processStreams goes by in this file.
		streamPackages := map[string]string{}
		for _, spec := range parsed.Imports {
			importPath, unquoteError := strconv.Unquote(spec.Path.Value)
			if unquoteError != nil {
				return reading, fmt.Errorf("reading an import path in %s: %w", relative, unquoteError)
			}
			if _, isStreamPackage := processStreams[importPath]; !isStreamPackage {
				continue
			}
			name := filepath.Base(importPath)
			if spec.Name != nil {
				name = spec.Name.Name
			}
			if name == "." {
				reading.uses = append(reading.uses, fmt.Sprintf("%s:%d: a dot import of %s", relative,
					files.Position(spec.Pos()).Line, importPath))
				continue
			}
			streamPackages[name] = importPath
		}
		for _, declaration := range parsed.Decls {
			function, isFunction := declaration.(*ast.FuncDecl)
			inMain := isFunction && function.Recv == nil && function.Name.Name == "main"
			ast.Inspect(declaration, func(node ast.Node) bool {
				selector, isSelector := node.(*ast.SelectorExpr)
				if !isSelector {
					return true
				}
				owner, isIdentifier := selector.X.(*ast.Ident)
				if !isIdentifier {
					return true
				}
				importPath, isStreamPackage := streamPackages[owner.Name]
				if !isStreamPackage || !slices.Contains(processStreams[importPath], selector.Sel.Name) {
					return true
				}
				if inMain {
					reading.inMain++
					return true
				}
				reading.uses = append(reading.uses, fmt.Sprintf("%s:%d: %s.%s", relative,
					files.Position(selector.Pos()).Line, filepath.Base(importPath), selector.Sel.Name))
				return true
			})
		}
	}
	sort.Slice(reading.uses, func(first int, second int) bool {
		return processExitLess(reading.uses[first], reading.uses[second])
	})
	return reading, nil
}
