package main

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// binaries-changed counts release.go and what it imports as what a release is built by, and not the rest of steward
// (binaries_changed.go). That holds only while nothing else of package main runs before runRelease and touches what a
// build inherits: the process's environment and its working directory, which packaging's go build and SwiftPM read.
// So main hands the command line to runRelease and does nothing first, and nothing in the package runs at start-up.

// processSetters are the calls that change what a build started later inherits.
var processSetters = map[string]bool{"Setenv": true, "Unsetenv": true, "Clearenv": true, "Chdir": true}

// packageMainFiles parses every non-test file of package main.
func packageMainFiles(test *testing.T) (*token.FileSet, []*ast.File) {
	test.Helper()
	names, globError := filepath.Glob("*.go")
	if globError != nil {
		test.Fatal(globError)
	}
	files := token.NewFileSet()
	parsed := []*ast.File{}
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, parseError := parser.ParseFile(files, name, nil, 0)
		if parseError != nil {
			test.Fatal(parseError)
		}
		parsed = append(parsed, file)
	}
	return files, parsed
}

// settersIn names each call in node that changes the process's environment or working directory.
func settersIn(node ast.Node) []string {
	found := []string{}
	ast.Inspect(node, func(child ast.Node) bool {
		call, isCall := child.(*ast.CallExpr)
		if !isCall {
			return true
		}
		selector, isSelector := call.Fun.(*ast.SelectorExpr)
		if !isSelector {
			return true
		}
		if receiver, isName := selector.X.(*ast.Ident); isName && receiver.Name == "os" &&
			processSetters[selector.Sel.Name] {
			found = append(found, "os."+selector.Sel.Name)
		}
		return true
	})
	return found
}

// printed is node as gofmt writes it.
func printed(test *testing.T, files *token.FileSet, node ast.Node) string {
	test.Helper()
	buffer := &bytes.Buffer{}
	if printError := printer.Fprint(buffer, files, node); printError != nil {
		test.Fatal(printError)
	}
	return buffer.String()
}

func TestNothingRunsBeforeAReleaseThatChangesWhatItBuildsWith(test *testing.T) {
	test.Parallel()

	files, parsed := packageMainFiles(test)
	functions := map[string]*ast.FuncDecl{}
	for _, file := range parsed {
		for _, declaration := range file.Decls {
			switch declared := declaration.(type) {
			case *ast.FuncDecl:
				if declared.Recv == nil && declared.Name.Name == "init" {
					test.Errorf("%s declares an init, which runs before every verb, release included",
						files.Position(declared.Pos()).Filename)
				}
				if declared.Recv == nil {
					functions[declared.Name.Name] = declared
				}
			case *ast.GenDecl:
				// A package variable's initializer runs at start-up, before main.
				if setters := settersIn(declared); len(setters) != 0 {
					test.Errorf("%s sets %v in a package variable's initializer, which runs before every verb",
						files.Position(declared.Pos()).Filename, setters)
				}
			}
		}
	}

	for _, name := range []string{"main", "finishedExitCode"} {
		if function := functions[name]; function == nil {
			test.Fatalf("package main has no %s to read", name)
		} else if setters := settersIn(function); len(setters) != 0 {
			test.Errorf("%s calls %v, which a release would inherit", name, setters)
		}
	}
	if got := printed(test, files, functions["main"].Body); !strings.Contains(got,
		"os.Exit(finishedExitCode(runCommandLine))") || strings.Count(got, "\n") != 2 {
		test.Errorf("main is no longer the one call os.Exit(finishedExitCode(runCommandLine)):\n%s", got)
	}

	commandLine := functions["runCommandLine"]
	if commandLine == nil {
		test.Fatal("package main has no runCommandLine to read")
	}
	releaseCases := 0
	for _, statement := range commandLine.Body.List {
		chooser, isSwitch := statement.(*ast.SwitchStmt)
		if !isSwitch {
			if setters := settersIn(statement); len(setters) != 0 {
				test.Errorf("runCommandLine calls %v before it chooses a verb", setters)
			}
			continue
		}
		for _, clause := range chooser.Body.List {
			choice, isCase := clause.(*ast.CaseClause)
			if !isCase {
				continue
			}
			for _, word := range choice.List {
				if printed(test, files, word) != `"release"` {
					continue
				}
				releaseCases++
				if len(choice.List) != 1 || len(choice.Body) != 1 ||
					printed(test, files, choice.Body[0]) != "return runRelease(os.Args[1:])" {
					test.Errorf("runCommandLine's release case does more than return runRelease(os.Args[1:])")
				}
			}
		}
		break
	}
	if releaseCases != 1 {
		test.Errorf("runCommandLine has %d release cases, where it hands the one to runRelease", releaseCases)
	}

	// The test reads the files of this directory, so it runs from command/steward, as go test runs it.
	if _, statError := os.Stat("release.go"); statError != nil {
		test.Fatalf("no release.go beside the test: %v", statError)
	}
}
