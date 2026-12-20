package guard

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// flagPackageApart are the names package flag declares that never touch the process's own set, flag.CommandLine:
// the types, the constructor of a set of one's own, ContinueOnError, ErrHelp, and UnquoteUsage, which reads a flag it
// is handed. Every other name the package declares is CommandLine or works on it: flag.String, flag.Bool, flag.Int
// and the rest of the definitions, flag.Var and flag.Func, flag.Parse, flag.Args, flag.Arg, flag.NArg, flag.Lookup,
// flag.Visit, flag.VisitAll, flag.Set, flag.Usage, flag.PrintDefaults. Or it ends the process from beneath main:
// ExitOnError exits through os.Exit inside the standard library on a refused flag or `-h`, and PanicOnError panics
// there, so a set of one's own must continue on its error and hand the run an error to return.
var flagPackageApart = map[string]bool{
	"Flag": true, "FlagSet": true, "Value": true, "Getter": true, "ErrorHandling": true, "NewFlagSet": true,
	"ContinueOnError": true, "ErrHelp": true, "UnquoteUsage": true,
}

// A run's flags are its own (#5e6zvke): the run, in internal/driver, defines, parses and reads them on a flag set
// it builds (newRunFlags), so a run can be called twice in one process, as the seam `run(arguments, environment,
// streams)` will be by tests running cohere in process. A flag defined on flag.CommandLine is defined once per process,
// and the second run panics on its redefinition; one read from it reads whatever the last parse left there.
//
// This reads every Go file of command/cohere, internal/process_boundary, internal/driver and the public package at the
// module's root that is not a test and names, by path and line, each use of a name package flag declares outside
// flagPackageApart, under whatever name the file imports the package by, a function value as much as a call. A dot
// import of package flag is named too, since its names then read bare, and so is a flag.NewFlagSet whose error handling
// is anything but flag.ContinueOnError, such as ExitOnError's value spelled as a number or held in a variable. A set's
// Init can change its handling too; the guard does not follow that method, which nothing in either calls.
func TestCoheresRunUsesNoProcessFlag(test *testing.T) {
	test.Parallel()
	root, absolutePathError := filepath.Abs(filepath.Join("..", "..", ".."))
	if absolutePathError != nil {
		test.Fatal(absolutePathError)
	}
	// The binary's main and the process boundary read no flag of their own, and the run, in internal/driver, defines
	// its flags on its own set. Each directory has a floor of files it must have read: a walk that read too few would
	// pass over code nobody read, and internal/driver holds well over a hundred.
	for _, guarded := range []struct {
		directory string
		floor     int
	}{{"command/cohere", 1}, {processBoundaryDirectory, 1}, {"internal/driver", 100}, {".", 1}} {
		uses, read, readError := readProcessFlagUses(root, guarded.directory)
		if readError != nil {
			test.Fatal(readError)
		}
		if read < guarded.floor {
			test.Fatalf("read %d Go files in %s, too few to be the command", read, guarded.directory)
		}
		if len(uses) > 0 {
			test.Errorf(
				"%d uses of the process's own flag set in %s, which a second run in one process panics on "+
					"or reads stale, or of an error handling that ends the process beneath main: define and read the "+
					"flag on the run's own set (newRunFlags), continuing on its error, or hand the value to the code "+
					"that needs it:\n  %s",
				len(uses),
				guarded.directory,
				strings.Join(uses, "\n  "),
			)
		}
	}
}

// The guard names each use of the process's set under any name package flag is imported by, and leaves a set of the
// file's own, its methods, the package's types and constants, and test files alone.
func TestTheFlagGuardTellsTheProcessSetFromARunsOwn(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeFixture(test, root, "command/tool/main.go", `package main

import (
	"flag"
	"fmt"
	options "flag"
)

var verbose = flag.Bool("verbose", false, "say more") // want

func run(arguments []string) error {
	commandLine := flag.NewFlagSet("tool", flag.ContinueOnError)
	name := commandLine.String("name", "", "a name")
	if parseError := commandLine.Parse(arguments); parseError != nil && parseError != flag.ErrHelp {
		return parseError
	}
	commandLine.Visit(func(set *flag.Flag) { fmt.Println(set.Name) })
	_ = commandLine.Args()
	options.Parse() // want
	_ = flag.Args() // want
	usage := flag.Usage // want
	_, _ = name, usage
	_ = flag.NewFlagSet("exits", flag.ExitOnError) // want, twice
	_ = flag.NewFlagSet("panics", options.PanicOnError) // want, twice
	_ = flag.NewFlagSet("exits by number", 1) // want
	handling := flag.ContinueOnError
	_ = flag.NewFlagSet("held", handling) // want
	return nil
}
`)
	writeFixture(test, root, "command/tool/other.go", `package other

import . "flag"

var _ = NewFlagSet
`)
	writeFixture(test, root, "command/tool/main_test.go", `package main

import "flag"

var _ = flag.CommandLine
`)
	uses, read, readError := readProcessFlagUses(root, "command/tool")
	if readError != nil {
		test.Fatal(readError)
	}
	want := []string{
		"command/tool/main.go:9: flag.Bool",
		"command/tool/main.go:19: flag.Parse",
		"command/tool/main.go:20: flag.Args",
		"command/tool/main.go:21: flag.Usage",
		"command/tool/main.go:23: flag.ExitOnError",
		"command/tool/main.go:23: flag.NewFlagSet without flag.ContinueOnError",
		"command/tool/main.go:24: flag.NewFlagSet without flag.ContinueOnError",
		"command/tool/main.go:24: flag.PanicOnError",
		"command/tool/main.go:25: flag.NewFlagSet without flag.ContinueOnError",
		"command/tool/main.go:27: flag.NewFlagSet without flag.ContinueOnError",
		"command/tool/other.go:3: a dot import of flag",
	}
	if strings.Join(uses, "\n") != strings.Join(want, "\n") || read != 2 {
		test.Errorf("read %d files and found\n  %s\nwant 2 files and\n  %s", read, strings.Join(uses, "\n  "),
			strings.Join(want, "\n  "))
	}
}

// readProcessFlagUses reads every Go file in directory, relative to root, that is not a test, and returns each use of
// the process's flag set as `path:line: what`, sorted, and how many files it read.
func readProcessFlagUses(root string, directory string) (uses []string, read int, readError error) {
	paths, globError := filepath.Glob(filepath.Join(root, filepath.FromSlash(directory), "*.go"))
	if globError != nil {
		return nil, 0, globError
	}
	files := token.NewFileSet()
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		parsed, parseError := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
		if parseError != nil {
			return nil, read, parseError
		}
		read++
		fileUses, fileError := processFlagUsesOf(files, parsed, directory+"/"+filepath.Base(path))
		if fileError != nil {
			return nil, read, fileError
		}
		uses = append(uses, fileUses...)
	}
	// By text first, so two uses on one line keep one order, then stably by path and line.
	sort.Strings(uses)
	sort.SliceStable(uses, func(first int, second int) bool { return processExitLess(uses[first], uses[second]) })
	return uses, read, nil
}

// processFlagUsesOf is each use of the process's flag set in one file, as `relative:line: what`.
func processFlagUsesOf(files *token.FileSet, file *ast.File, relative string) ([]string, error) {
	uses := []string{}
	// The local names package flag goes by in this file.
	flagNames := map[string]bool{}
	for _, spec := range file.Imports {
		importPath, unquoteError := strconv.Unquote(spec.Path.Value)
		if unquoteError != nil {
			return nil, fmt.Errorf("reading an import path in %s: %w", relative, unquoteError)
		}
		if importPath != "flag" {
			continue
		}
		name := importPath
		if spec.Name != nil {
			name = spec.Name.Name
		}
		if name == "." {
			uses = append(uses, fmt.Sprintf("%s:%d: a dot import of flag", relative, files.Position(spec.Pos()).Line))
			continue
		}
		flagNames[name] = true
	}
	ast.Inspect(file, func(node ast.Node) bool {
		selector, isSelector := node.(*ast.SelectorExpr)
		if !isSelector {
			return true
		}
		owner, isIdentifier := selector.X.(*ast.Ident)
		if !isIdentifier || !flagNames[owner.Name] || flagPackageApart[selector.Sel.Name] {
			return true
		}
		uses = append(uses, fmt.Sprintf("%s:%d: flag.%s", relative, files.Position(selector.Pos()).Line,
			selector.Sel.Name))
		return true
	})
	ast.Inspect(file, func(node ast.Node) bool {
		call, isCall := node.(*ast.CallExpr)
		if !isCall || !isFlagSelector(call.Fun, flagNames, "NewFlagSet") {
			return true
		}
		if len(call.Args) != 2 || !isFlagSelector(call.Args[1], flagNames, "ContinueOnError") {
			uses = append(uses, fmt.Sprintf("%s:%d: flag.NewFlagSet without flag.ContinueOnError", relative,
				files.Position(call.Pos()).Line))
		}
		return true
	})
	return uses, nil
}

// isFlagSelector reports whether expression is name selected from package flag, under one of the file's flagNames.
func isFlagSelector(expression ast.Expr, flagNames map[string]bool, name string) bool {
	selector, isSelector := ast.Unparen(expression).(*ast.SelectorExpr)
	if !isSelector || selector.Sel.Name != name {
		return false
	}
	owner, isIdentifier := selector.X.(*ast.Ident)
	return isIdentifier && flagNames[owner.Name]
}

// writeFixture writes contents to relative below root, making its directories, for a guard's planted tree.
func writeFixture(test *testing.T, root string, relative string, contents string) {
	test.Helper()
	path := filepath.Join(root, filepath.FromSlash(relative))
	if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if writeError := os.WriteFile(path, []byte(contents), 0o600); writeError != nil {
		test.Fatal(writeError)
	}
}
