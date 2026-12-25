//go:build unix

package whole_tree_readers

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"testing"
)

// endsItsLog says whether file declares a TestMain that hands test_log.End what the tests' run returned, by itself or
// through test_log.Trim: a call of End with a call of a method named Run inside its arguments, both spelled as every
// TestMain of ours spells them.
func endsItsLog(file *ast.File) bool {
	ends := false
	for _, declaration := range file.Decls {
		function, isFunction := declaration.(*ast.FuncDecl)
		if !isFunction || function.Recv != nil || function.Name.Name != "TestMain" || function.Body == nil {
			continue
		}
		ast.Inspect(function.Body, func(node ast.Node) bool {
			call, isCall := node.(*ast.CallExpr)
			if !isCall || !isSelected(call.Fun, "test_log", "End") {
				return true
			}
			for _, argument := range call.Args {
				ast.Inspect(argument, func(inner ast.Node) bool {
					if run, isRun := inner.(*ast.CallExpr); isRun && isSelected(run.Fun, "", "Run") {
						ends = true
					}
					return true
				})
			}
			return true
		})
	}
	return ends
}

// isSelected says whether expression is name selected from a name spelled receiver, or from any name when receiver is
// empty.
func isSelected(expression ast.Expr, receiver string, name string) bool {
	selector, isSelector := expression.(*ast.SelectorExpr)
	if !isSelector || selector.Sel.Name != name {
		return false
	}
	from, isName := selector.X.(*ast.Ident)
	return isName && (receiver == "" || from.Name == receiver)
}

// Every keyed reader's TestMain ends its test log (#r0g1nrp). One that doesn't leaves a log the proof can't tell from
// one cut short, so its every due run keeps no pass and refuses the job, which this says before a landing does.
func TestEveryKeyedWholeTreeReaderEndsItsTestLog(test *testing.T) {
	test.Parallel()
	keyed := 0
	for _, reader := range Readers {
		if !reader.Keyed {
			continue
		}
		keyed++
		names, globError := filepath.Glob(filepath.Join(filepath.FromSlash(moduleRoot),
			filepath.FromSlash(reader.Directory), "*_test.go"))
		if globError != nil {
			test.Fatal(globError)
		}
		ends := false
		for _, name := range names {
			file, parseError := parser.ParseFile(token.NewFileSet(), name, nil, parser.SkipObjectResolution)
			if parseError != nil {
				test.Fatal(parseError)
			}
			ends = ends || endsItsLog(file)
		}
		if !ends {
			test.Errorf("no TestMain of %s ends its test log, so no proof can tell it whole: write "+
				"`code := test_log.End(suite.Run(), os.Stderr)`", reader.Directory)
		}
	}
	// A guard that read nothing would pass for the wrong reason.
	if keyed == 0 {
		test.Fatal("no reader is keyed")
	}
}

// The finder takes End around the run, alone or around Trim, and nothing else: not a TestMain that only runs its
// tests, one that trims alone, one that ends a log with a code of its own, another package's End, or an End outside
// TestMain.
func TestTheLogEndFinderSeesOnlyAnEndedRun(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		function, body string
		ends           bool
	}{
		{"TestMain", "os.Exit(test_log.End(suite.Run(), os.Stderr))", true},
		{"TestMain", "os.Exit(test_log.End(test_log.Trim(suite.Run(), os.Stderr), os.Stderr))", true},
		{"TestMain", "os.Exit(suite.Run())", false},
		{"TestMain", "os.Exit(test_log.Trim(suite.Run(), os.Stderr))", false},
		{"TestMain", "suite.Run(); os.Exit(test_log.End(0, os.Stderr))", false},
		{"TestMain", "os.Exit(other.End(suite.Run(), os.Stderr))", false},
		{"helper", "os.Exit(test_log.End(suite.Run(), os.Stderr))", false},
	} {
		source := "package planted\n\nfunc " + row.function + "(suite *testing.M) { " + row.body + " }\n"
		file, parseError := parser.ParseFile(token.NewFileSet(), "planted_test.go", source,
			parser.SkipObjectResolution)
		if parseError != nil {
			test.Fatal(parseError)
		}
		if ends := endsItsLog(file); ends != row.ends {
			test.Errorf("%s\nreads as ending its log: %t, want %t", source, ends, row.ends)
		}
	}
}
