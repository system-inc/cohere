package program

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// compilerFiles is the compiler's Go files in one of its folders, parsed, its tests left out.
func compilerFiles(test *testing.T, folder string) []*ast.File {
	test.Helper()
	// Named from here and not from the repository's root, whose every new file would then run the package again.
	names, globError := filepath.Glob(filepath.Join("../../../libraries/typescript_go/tsc/internal", folder, "*.go"))
	if globError != nil {
		test.Fatal(globError)
	}
	var files []*ast.File
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, parseError := parser.ParseFile(token.NewFileSet(), name, nil, parser.SkipObjectResolution)
		if parseError != nil {
			test.Fatal(parseError)
		}
		files = append(files, file)
	}
	if len(files) == 0 {
		test.Fatalf("no file of the compiler's %s, so this read nothing", folder)
	}
	return files
}

// messageCodes is the code of each of the compiler's messages, by the name its source gives it.
func messageCodes(test *testing.T) map[string]int32 {
	test.Helper()
	codes := map[string]int32{}
	for _, file := range compilerFiles(test, "diagnostics") {
		ast.Inspect(file, func(node ast.Node) bool {
			declared, isDeclared := node.(*ast.ValueSpec)
			if !isDeclared || len(declared.Names) != 1 || len(declared.Values) != 1 {
				return true
			}
			ast.Inspect(declared.Values[0], func(inner ast.Node) bool {
				field, isField := inner.(*ast.KeyValueExpr)
				if !isField {
					return true
				}
				key, isNamed := field.Key.(*ast.Ident)
				number, isLiteral := field.Value.(*ast.BasicLit)
				if isNamed && isLiteral && key.Name == "code" {
					code, codeError := strconv.ParseInt(number.Value, 10, 32)
					if codeError != nil {
						test.Fatal(codeError)
					}
					codes[declared.Names[0].Name] = int32(code)
				}
				return true
			})
			return false
		})
	}
	return codes
}

// selectsIn is the name each selector under node ends in, for those whose left side is an identifier called of, or any
// for no name.
func selectsIn(node ast.Node, of string) []string {
	var names []string
	ast.Inspect(node, func(inner ast.Node) bool {
		if selector, isSelector := inner.(*ast.SelectorExpr); isSelector {
			if left, isNamed := selector.X.(*ast.Ident); of == "" || isNamed && left.Name == of {
				names = append(names, selector.Sel.Name)
			}
		}
		return true
	})
	return names
}

// errorsOfWhoeverAsked is the messages a function of the checker's puts at the node it was looking at
// (Checker.currentNode), named in the call or through a variable that may hold it, and how many calls it puts there
// with a message it doesn't name.
func errorsOfWhoeverAsked(function *ast.FuncDecl) (messages []string, unnamed int) {
	isAsker := map[string]bool{}
	messagesOf := map[string][]string{}
	ast.Inspect(function, func(node ast.Node) bool {
		assigned, isAssigned := node.(*ast.AssignStmt)
		if !isAssigned || len(assigned.Lhs) != len(assigned.Rhs) {
			return true
		}
		for index, left := range assigned.Lhs {
			if name, isNamed := left.(*ast.Ident); isNamed {
				isAsker[name.Name] = isAsker[name.Name] ||
					slices.Contains(selectsIn(assigned.Rhs[index], ""), "currentNode")
				messagesOf[name.Name] = append(messagesOf[name.Name], selectsIn(assigned.Rhs[index], "diagnostics")...)
			}
		}
		return true
	})
	ast.Inspect(function, func(node ast.Node) bool {
		call, isCall := node.(*ast.CallExpr)
		if !isCall {
			return true
		}
		called := ""
		switch name := call.Fun.(type) {
		case *ast.Ident:
			called = name.Name
		case *ast.SelectorExpr:
			called = name.Sel.Name
		}
		if called == "AddRelatedInfo" {
			// A note beside an error that is put somewhere else.
			return false
		}
		if !regexp.MustCompile(`(?i)^error|diagnosticForNode$`).MatchString(called) {
			return true
		}
		isAtAsker := false
		var named []string
		for _, argument := range call.Args {
			switch argument := argument.(type) {
			case *ast.Ident:
				isAtAsker = isAtAsker || isAsker[argument.Name]
				named = append(named, messagesOf[argument.Name]...)
			case *ast.SelectorExpr:
				isAtAsker = isAtAsker || argument.Sel.Name == "currentNode"
				named = append(named, selectsIn(argument, "diagnostics")...)
			}
		}
		if isAtAsker && len(named) == 0 {
			unnamed++
		}
		if isAtAsker {
			messages = append(messages, named...)
		}
		return true
	})
	return messages, unnamed
}

// Every error the checker puts at whatever it was looking at is one a rule is stopped for and a run keeps nothing of,
// and there is no other but the one of a body too large to follow. So a compiler that gives up at a new place turns
// this red until somebody says which it is (#yt7tswg).
func TestEachErrorOfWhoeverAskedIsAGivenUpCode(test *testing.T) {
	test.Parallel()
	codes := messageCodes(test)
	found := map[int32]bool{}
	for _, file := range compilerFiles(test, "checker") {
		for _, declaration := range file.Decls {
			function, isFunction := declaration.(*ast.FuncDecl)
			if !isFunction {
				continue
			}
			messages, unnamed := errorsOfWhoeverAsked(function)
			if unnamed > 0 {
				test.Errorf("%s puts an error at whoever asked with a message this can't read", function.Name.Name)
			}
			// A body too large is an error of the body, but the checker then follows no reference in any body.
			if function.Name.Name == "reportFlowControlError" {
				messages = append(messages, selectsIn(function, "diagnostics")...)
			}
			for _, message := range messages {
				if codes[message] == 0 {
					test.Errorf("%s raises %s, whose code wasn't found", function.Name.Name, message)
				}
				found[codes[message]] = true
			}
		}
	}
	if got, want := slices.Sorted(maps.Keys(found)), slices.Sorted(maps.Keys(givenUpCodes)); !slices.Equal(got, want) {
		test.Errorf("the checker puts %v at whoever asked, and givenUpCodes holds %v", got, want)
	}
}

// The compiler marks each limit it stops at in its trace. Each is one that raises an error of givenUpCodes, or one that
// says nothing, which givenUpCodes tells of.
func TestEachLimitTheCheckerTracesIsKnown(test *testing.T) {
	test.Parallel()
	known := []string{
		"checkCrossProductUnion",             // TS2590
		"checkTypeRelatedTo",                 // TS2859
		"getTypeAtFlowNode",                  // TS2563
		"instantiateType",                    // TS2589, TS5114, TS5115
		"recursiveTypeRelatedTo",             // says nothing
		"removeSubtypes",                     // TS2590
		"traceUnionsOrIntersectionsTooLarge", // a note of a large comparison, which goes on
		"typeRelatedToDiscriminatedType",     // says nothing
	}
	var limits []string
	for _, file := range compilerFiles(test, "checker") {
		ast.Inspect(file, func(node ast.Node) bool {
			if literal, isLiteral := node.(*ast.BasicLit); isLiteral {
				if limit, isLimit := strings.CutSuffix(strings.Trim(literal.Value, `"`), "_DepthLimit"); isLimit {
					limits = append(limits, limit)
				}
			}
			return true
		})
	}
	slices.Sort(limits)
	if limits = slices.Compact(limits); !slices.Equal(limits, known) {
		test.Errorf("the checker traces these limits: %v, and these are known: %v", limits, known)
	}
}
