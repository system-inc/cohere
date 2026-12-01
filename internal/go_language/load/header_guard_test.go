package load

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/parser"
	"go/types"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
)

// stringOnlyPackages are the packages whose every function reads and writes values alone, never a file, the working
// directory or the environment, so the guard lets a function that reaches cohere's tree call any of them, and reads no
// path in what is passed to them. testing is among them but for Chdir, which the guard refuses in every test, and fmt
// but for its readers, which streamReaders refuses.
var stringOnlyPackages = []string{
	"bytes", "cmp", "errors", "fmt", "go/ast", "go/token", "maps", "math", "slices", "sort", "strconv", "strings",
	"sync", "sync/atomic", "testing", "time", "unicode", "unicode/utf8",
}

// stringOnlyFunctions are the functions of io, encoding/json and reflect that a function reaching cohere's tree calls
// today, which read and write values alone, each with why. Those packages are no string only package: io and
// encoding/json read whatever reader they are handed, a file opened on the tree among them, and reflect calls a
// method by its name, so each of their functions is held to the lists by name.
var stringOnlyFunctions = map[string]string{
	"encoding/json.Marshal":            "it encodes a value it is handed",
	"reflect.DeepEqual":                "it compares two values",
	"reflect.ValueOf":                  "it wraps a value",
	"reflect.New":                      "it makes a zero value of a type",
	"reflect.MakeMapWithSize":          "it makes an empty map of a type",
	"(*reflect.MapIter).Next":          "it steps through a map",
	"(*reflect.MapIter).Key":           "it reads a map's key",
	"(*reflect.MapIter).Value":         "it reads a map's element",
	"(reflect.StructField).IsExported": "it reads a field's name",
	"(reflect.Type).Elem":              "it reads a type",
	"(reflect.Type).Field":             "it reads a struct's field",
	"(reflect.Type).Key":               "it reads a map's key type",
	"(reflect.Value).CanSet":           "it reads whether a value is addressable",
	"(reflect.Value).Elem":             "it reads what a pointer or an interface holds",
	"(reflect.Value).Field":            "it reads a struct's field",
	"(reflect.Value).Index":            "it reads a slice's element",
	"(reflect.Value).Interface":        "it unwraps a value",
	"(reflect.Value).IsNil":            "it reads whether a value is nil",
	"(reflect.Value).Kind":             "it reads a value's kind",
	"(reflect.Value).Len":              "it reads a length",
	"(reflect.Value).MapRange":         "it starts a step through a map",
	"(reflect.Value).NumField":         "it counts a struct's fields",
	"(reflect.Value).Set":              "it sets a value",
	"(reflect.Value).SetMapIndex":      "it sets a map's element",
	"(reflect.Value).SetString":        "it sets a string",
	"(reflect.Value).String":           "it reads a string",
	"(reflect.Value).Type":             "it reads a value's type",
}

// streamReaders are the functions the guard refuses a function reaching cohere's tree, whatever list names them or
// whatever the differential compares, each with why: each reads all a reader holds, or calls a function the guard
// never sees, so a test calling one through a file of the tree reads its body.
var streamReaders = map[string]string{
	"io.ReadAll":                   "it reads a reader to its end",
	"io.ReadFull":                  "it reads a reader into a buffer",
	"io.ReadAtLeast":               "it reads a reader into a buffer",
	"io.Copy":                      "it copies a reader to its end",
	"io.CopyN":                     "it copies a reader's first bytes",
	"io.CopyBuffer":                "it copies a reader to its end",
	"fmt.Fscan":                    "it scans values from a reader",
	"fmt.Fscanf":                   "it scans values from a reader",
	"fmt.Fscanln":                  "it scans values from a reader",
	"encoding/json.NewDecoder":     "its decoder reads a reader",
	"(reflect.Value).Call":         "it calls a function value the guard never sees",
	"(reflect.Value).CallSlice":    "it calls a function value the guard never sees",
	"(reflect.Value).MethodByName": "it takes a method by its name, which the guard never sees",
}

// valueOnly reports whether callee reads and writes values alone, a string only package's function or one
// stringOnlyFunctions names, and never one streamReaders refuses.
func valueOnly(callee *types.Func) bool {
	if streamReaders[callee.FullName()] != "" {
		return false
	}
	return slices.Contains(stringOnlyPackages, callee.Pkg().Path()) || stringOnlyFunctions[callee.FullName()] != ""
}

// filePrimitivePackages are the packages whose functions read or write the file or directory their arguments name,
// whatever it is, so the header differential's run of one over its laid copy proves nothing of another call: none is
// derived as compared (treeGuard.comparedSide), and each needs treeCallees' reason or a pair.
var filePrimitivePackages = []string{"io/fs", "os", "os/exec", "path/filepath"}

// workingDirectorySpellers are the functions that name the working directory, load's own in the tree, or a source
// file's path, which the guard refuses in every test: each is a way to cohere's tree past coheresRoot.
var workingDirectorySpellers = []string{"os.Getwd", "os.Chdir", "runtime.Caller", "runtime.Callers"}

// treeGuard is what the guard of load's tests holds a package's test files to: the one function of them that spells
// cohere's root, and what a function that reaches it may call
// (TestEveryLoadTestReachesCoheresTreeOnlyThroughHeaderReaders).
type treeGuard struct {
	// rootHelper is the name of the one function of the test files that spells cohere's root.
	rootHelper string

	// comparedSide is the function of the test files the header differential runs over cohere's root and over its
	// laid copy's (readTreeSide), comparing what each reads. Every function outside the test files its closure calls
	// or takes as a value, but a file primitive's (filePrimitivePackages), is compared over the copy, so a function
	// reaching the root may call it unnamed. It must reach no root itself, reading the root it is given.
	comparedSide string

	// callees are each function outside the test files, the differential compares none of, that a function reaching
	// the root may call or take as a value, by types.Func's full name, with the header reader it reaches or why it
	// reads no Go file.
	callees map[string]string

	// pairs are a function of the test files and a function outside them that it alone of the functions reaching the
	// root may call, as `caller -> callee`, the caller named as callerName names it, each with why.
	pairs map[string]string

	// absolutes are the functions of the test files but rootHelper that may call filepath.Abs, which makes a path
	// relative to the working directory one of the tree, each with why.
	absolutes map[string]string

	// treeTests is how many test functions reach the root at least, so a guard that read the wrong package fails.
	treeTests int
}

// The guard of load's own tests (#11p0bcc): load is keyed on each Go file's header alone, so a test of load that read a
// body of cohere's tree would pass green over a body edit nothing reran. Every function of load's test files that
// reaches cohere's tree reaches it through coheresRoot, the one function that spells its root, and calls nothing but
// what the header differential compares over its laid copy (readTreeSide's closure), the functions treeCallees names
// with the header reader each reaches or why it reads no Go file, and the pairs treePairs names. Three rules, each a
// finding naming the function, what it calls and where:
//   - one root: no test spells the working directory or a source file's path (workingDirectorySpellers, testing's
//     Chdir, `PWD`), makes a relative path absolute (filepath.Abs) but coheresRoot and the functions treeAbsolutes
//     names, or passes a path that starts above load's directory to anything that could read it, but into testdata;
//   - the tree's closure: every function of the test files that reaches coheresRoot, through any chain of the test
//     files' functions and package variables, and every function of the test files those call, calls or takes as a
//     value nothing outside the test files but a string only package's function or one stringOnlyFunctions names, a
//     go/parser parse whose mode is a constant reading the package clause or the imports alone, a function
//     readTreeSide's closure calls (but a file primitive's, filePrimitivePackages), which the differential compares
//     over the copy, a function treeCallees names, or the one callee treePairs lets a caller have; never a reader
//     streamReaders refuses, whatever names it, and never a function value the test files don't declare, a field of
//     another package's type or of load's own, a package variable outside the test files, or a parameter a function
//     outside them hands its argument, called or taken;
//   - no thin pass: at least the seven tests that read cohere's tree reach it, the differential's side reaches no
//     root of its own and a tree test runs it, and every entry of treeCallees, treePairs and treeAbsolutes is used and
//     none of treeCallees is one the differential compares, so a stale entry is refused too.
//
// It reads the test files' syntax with their types, which go/packages loads in load's directory under the environment
// load's other go children run with: about 1 s with the build cache warm and about 17 s cold on a loaded Mac, paid only
// when the integrate job's cache is cold.
//
// What it can't see:
//   - inside the functions treeCallees names, which it trusts by name: none of them is run over the copy.
//   - a compared function called another way than the differential calls it: the copy proves what it reads under the
//     differential's arguments, cohere's root and every build cohere-go checks it with, and a tree test that called it
//     under another build or another mode reads alike only as far as the two calls read alike.
//   - a reader past the span that records what the tail can't stand in for, such as whether a file declares
//     `func main`: it agrees with the differential on today's bodies and could disagree after a body edit nothing
//     reran. The closure rule keeps such a reader out of load's tests; it can't keep it out of the readers it trusts.
//   - cohere's root reached another way than the rules spell: an absolute path written out, a path climbed with
//     filepath.Dir from one go answered (`go env GOWORK`, go list -m's Dir), or a reader of the test files' own
//     directory, whose Go files the key reads whole by their content, never by their header (#7b9japd): the test
//     binary's hash alone would miss an edit to a comment, which leaves the binary byte-identical.
func TestEveryLoadTestReachesCoheresTreeOnlyThroughHeaderReaders(test *testing.T) {
	test.Parallel()
	for callee, reason := range treeCallees {
		reaches := strings.HasPrefix(reason, "no Go file: ")
		for _, reader := range headerReaders {
			reaches = reaches || strings.Contains(reason, reader)
		}
		if !reaches {
			test.Errorf("treeCallees names %s for %q, which names no header reader and says it reads no Go file",
				callee, reason)
		}
	}
	loaded := loadedTestVariant(test, ".", nil, loadPackagePath)
	guard := treeGuard{rootHelper: "coheresRoot", comparedSide: "readTreeSide", callees: treeCallees, pairs: treePairs,
		absolutes: treeAbsolutes, treeTests: 7}
	found, treeTests := guard.findings(loaded)
	for _, finding := range found {
		test.Error(finding)
	}
	test.Logf("%d tests reach cohere's tree: %s", len(treeTests), strings.Join(treeTests, " "))
}

// loadedTestVariant is the package at packagePath in directory with its test files, type-checked, as go/packages loads
// it under the environment load's other go children run with plus environment.
func loadedTestVariant(test *testing.T, directory string, environment []string, packagePath string) *packages.Package {
	test.Helper()
	loaded, loadError := packages.Load(&packages.Config{
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax | packages.NeedTypes |
			packages.NeedTypesInfo,
		Tests: true,
		Dir:   directory,
		Env:   goEnvironmentOf(test, directory, environment).fullEnvironment,
	}, ".")
	if loadError != nil {
		test.Fatal(loadError)
	}
	for _, each := range loaded {
		// The test variant, which go/packages names by the package's path and the test binary's in brackets.
		if each.PkgPath != packagePath || !strings.Contains(each.ID, " [") {
			continue
		}
		if len(each.Errors) > 0 {
			test.Fatalf("%s's tests type-check with errors: %v", packagePath, each.Errors)
		}
		return each
	}
	test.Fatalf("go/packages gave no test variant of %s", packagePath)
	return nil
}

// findings are each place loaded's test files break the guard's rules, sorted, and none when they keep them, and the
// tests that reach the root, sorted.
func (guard treeGuard) findings(loaded *packages.Package) ([]string, []string) {
	info := loaded.TypesInfo
	where := func(node ast.Node) string {
		position := loaded.Fset.Position(node.Pos())
		return fmt.Sprintf("%s:%d:%d", filepath.Base(position.Filename), position.Line, position.Column)
	}
	// callerName is a function of the test files by its name, a method by its receiver's type and its name.
	callerName := func(function *types.Func) string {
		return strings.ReplaceAll(function.Origin().FullName(), loaded.PkgPath+".", "")
	}
	declarations := map[*types.Func]*ast.FuncDecl{}
	initializers := map[*types.Var][]ast.Expr{}
	callees := map[*ast.Ident]*ast.CallExpr{}
	// The names written to rather than read, an assignment's left side or a composite literal's field, and the
	// selection each selector's name makes, which names a field by the type it is reached through.
	written := map[*ast.Ident]bool{}
	selections := map[*ast.Ident]*types.Selection{}
	// The parameters of the test files' functions: a declared function's by the function, and a function literal's,
	// whose arguments a caller outside the test files may hand it.
	parameterOwners := map[*types.Var]*types.Func{}
	literalParameters := map[*types.Var]bool{}
	for _, file := range loaded.Syntax {
		if !strings.HasSuffix(loaded.Fset.Position(file.Package).Filename, "_test.go") {
			continue
		}
		for _, declaration := range file.Decls {
			switch declared := declaration.(type) {
			case *ast.FuncDecl:
				if function, isFunction := info.Defs[declared.Name].(*types.Func); isFunction {
					declarations[function] = declared
					for _, field := range declared.Type.Params.List {
						for _, name := range field.Names {
							if parameter, isParameter := info.Defs[name].(*types.Var); isParameter {
								parameterOwners[parameter] = function
							}
						}
					}
				}
			case *ast.GenDecl:
				for _, specification := range declared.Specs {
					values, isValues := specification.(*ast.ValueSpec)
					if !isValues {
						continue
					}
					for _, name := range values.Names {
						// A package variable's whole initializer is read for each name, which reads a pair's
						// initializer twice and misses nothing.
						if variable, isVariable := info.Defs[name].(*types.Var); isVariable {
							initializers[variable] = values.Values
						}
					}
				}
			}
		}
		ast.Inspect(file, func(node ast.Node) bool {
			switch spelled := node.(type) {
			case *ast.CallExpr:
				if name := calledName(spelled.Fun); name != nil {
					callees[name] = spelled
				}
			case *ast.AssignStmt:
				for _, left := range spelled.Lhs {
					if name := calledName(left); name != nil {
						written[name] = true
					}
				}
			case *ast.KeyValueExpr:
				if name, isName := spelled.Key.(*ast.Ident); isName {
					written[name] = true
				}
			case *ast.SelectorExpr:
				if selection := info.Selections[spelled]; selection != nil {
					selections[spelled.Sel] = selection
				}
			case *ast.FuncLit:
				for _, field := range spelled.Type.Params.List {
					for _, name := range field.Names {
						if parameter, isParameter := info.Defs[name].(*types.Var); isParameter {
							literalParameters[parameter] = true
						}
					}
				}
			}
			return true
		})
	}
	// takenAsValue are the test files' functions some name takes as a value rather than calls, which a function
	// outside the test files may then call with arguments of its own.
	takenAsValue := map[*types.Func]bool{}
	for identifier, used := range info.Uses {
		function, isFunction := used.(*types.Func)
		if isFunction && declarations[function.Origin()] != nil && callees[identifier] == nil {
			takenAsValue[function.Origin()] = true
		}
	}
	// declaredByTests reports whether the test files declare variable and hand it its every value: a package
	// variable, a local, a field of their types, or a parameter of a function of theirs only their own calls call.
	declaredByTests := func(variable *types.Var) bool {
		// A generic type's field is declared once, on its origin.
		origin := variable.Origin()
		if origin.Pkg() != loaded.Types ||
			!strings.HasSuffix(loaded.Fset.Position(origin.Pos()).Filename, "_test.go") ||
			literalParameters[origin] {
			return false
		}
		owner := parameterOwners[origin]
		return owner == nil || !takenAsValue[owner]
	}
	// outsideName names a variable the test files don't declare: a field by the type it is reached through, a package
	// variable by its package, and a parameter handed by a function outside the test files by its name.
	outsideName := func(identifier *ast.Ident, variable *types.Var) string {
		if selection := selections[identifier]; selection != nil && variable.IsField() {
			return fmt.Sprintf("(%s).%s", types.TypeString(selection.Recv(), nil), variable.Name())
		}
		if variable.Pkg() != nil && variable.Parent() == variable.Pkg().Scope() {
			return variable.Pkg().Path() + "." + variable.Name()
		}
		return "the parameter " + variable.Name()
	}
	var found []string

	// Rule one, over every function and package variable of the test files.
	usedAbsolutes := map[string]bool{}
	checkSpelling := func(enclosing string, node ast.Node) {
		ast.Inspect(node, func(node ast.Node) bool {
			call, isCall := node.(*ast.CallExpr)
			if !isCall {
				return true
			}
			name := calledName(call.Fun)
			if name == nil {
				return true
			}
			function, isFunction := info.Uses[name].(*types.Func)
			if !isFunction || function.Pkg() == nil {
				return true
			}
			full := function.Origin().FullName()
			isChdir := function.Pkg().Path() == "testing" && function.Name() == "Chdir"
			if slices.Contains(workingDirectorySpellers, full) || isChdir {
				found = append(found, fmt.Sprintf("%s: %s spells the working directory through %s", where(call),
					enclosing, full))
			}
			if (full == "os.Getenv" || full == "os.LookupEnv") && len(call.Args) == 1 &&
				constantString(info, call.Args[0]) == "PWD" {
				found = append(found, fmt.Sprintf("%s: %s reads the working directory from PWD", where(call),
					enclosing))
			}
			if full == "path/filepath.Abs" && enclosing != guard.rootHelper {
				if guard.absolutes[enclosing] == "" {
					found = append(found, fmt.Sprintf("%s: %s makes a path absolute, which only %s and the functions "+
						"treeAbsolutes names may", where(call), enclosing, guard.rootHelper))
				}
				usedAbsolutes[enclosing] = true
			}
			if valueOnly(function.Origin()) || enclosing == guard.rootHelper {
				return true
			}
			arguments := call.Args
			// A path joined onto another is relative to that one; only the first part can start above.
			if (full == "path/filepath.Join" || full == "path.Join") && len(arguments) > 1 {
				arguments = arguments[:1]
			}
			for index, argument := range arguments {
				written := literalString(argument)
				segments := strings.Split(written, "/")
				if segments[0] != ".." {
					continue
				}
				for len(segments) > 0 && segments[0] == ".." {
					segments = segments[1:]
				}
				next := ""
				if len(segments) > 0 {
					next = segments[0]
				} else if index+1 < len(call.Args) {
					next = literalString(call.Args[index+1])
				}
				if next != "testdata" {
					found = append(found, fmt.Sprintf("%s: %s passes %q, a path above its directory, to %s",
						where(argument), enclosing, written, full))
				}
			}
			return true
		})
	}
	for function, declaration := range declarations {
		checkSpelling(callerName(function), declaration)
	}
	for variable, values := range initializers {
		for _, value := range values {
			checkSpelling(variable.Name(), value)
		}
	}

	// Rule two: the functions that reach the root, and everything of the test files they call.
	root, isRoot := loaded.Types.Scope().Lookup(guard.rootHelper).(*types.Func)
	if !isRoot || declarations[root] == nil {
		return append(found, fmt.Sprintf("the test files declare no function %s", guard.rootHelper)), nil
	}
	// references are the functions of the test files each function of them names, through package variables too.
	references := map[*types.Func][]*types.Func{}
	for function, declaration := range declarations {
		read := map[*types.Var]bool{}
		var visit func(node ast.Node)
		visit = func(node ast.Node) {
			ast.Inspect(node, func(node ast.Node) bool {
				identifier, isIdentifier := node.(*ast.Ident)
				if !isIdentifier {
					return true
				}
				switch used := info.Uses[identifier].(type) {
				case *types.Func:
					if declarations[used.Origin()] != nil {
						references[function] = append(references[function], used.Origin())
					}
				case *types.Var:
					if values, isInitialized := initializers[used]; isInitialized && !read[used] {
						read[used] = true
						for _, value := range values {
							visit(value)
						}
					}
				}
				return true
			})
		}
		visit(declaration)
	}
	reaching := map[*types.Func]bool{root: true}
	for changed := true; changed; {
		changed = false
		for function := range declarations {
			if reaching[function] {
				continue
			}
			for _, referenced := range references[function] {
				if reaching[referenced] {
					reaching[function], changed = true, true
					break
				}
			}
		}
	}
	var treeTests []string
	closure := map[*types.Func]bool{}
	var pending []*types.Func
	for function := range reaching {
		if strings.HasPrefix(function.Name(), "Test") {
			treeTests = append(treeTests, function.Name())
		}
		pending = append(pending, function)
	}
	for len(pending) > 0 {
		function := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if closure[function] {
			continue
		}
		closure[function] = true
		pending = append(pending, references[function]...)
	}
	if len(treeTests) < guard.treeTests {
		found = append(found, fmt.Sprintf("%d tests reach %s, fewer than %d, so the guard read the wrong package",
			len(treeTests), guard.rootHelper, guard.treeTests))
	}
	// eachCallee calls visit with each function outside the test files function calls or takes as a value, a value
	// only one's (valueOnly) and a header parse's left out, and outside with each function value the test files don't
	// declare that it calls through or takes, through package variables too.
	eachCallee := func(function *types.Func, visit func(identifier *ast.Ident, callee *types.Func),
		outside func(identifier *ast.Ident, variable *types.Var)) {
		read := map[*types.Var]bool{}
		var inspect func(node ast.Node)
		inspect = func(node ast.Node) {
			ast.Inspect(node, func(node ast.Node) bool {
				identifier, isIdentifier := node.(*ast.Ident)
				if !isIdentifier {
					return true
				}
				switch used := info.Uses[identifier].(type) {
				case *types.Func:
					callee := used.Origin()
					if declarations[callee] != nil || callee.Pkg() == nil || valueOnly(callee) ||
						headerParse(info, callee, callees[identifier]) {
						return true
					}
					visit(identifier, callee)
				case *types.Var:
					// A function value set from outside, a field of go/build.Context or a package variable of load's
					// own, is a call the guard can't follow to what it reads.
					_, isFunction := used.Type().Underlying().(*types.Signature)
					if isFunction && !written[identifier] && !declaredByTests(used) {
						outside(identifier, used)
					}
					if values, isInitialized := initializers[used]; isInitialized && !read[used] {
						read[used] = true
						for _, value := range values {
							inspect(value)
						}
					}
				}
				return true
			})
		}
		inspect(declarations[function])
	}

	// What the differential compares over its copy: every callee of its side's closure but a file primitive's.
	compared := map[string]bool{}
	side, isSide := loaded.Types.Scope().Lookup(guard.comparedSide).(*types.Func)
	if !isSide || declarations[side] == nil {
		found = append(found, fmt.Sprintf("the test files declare no function %s", guard.comparedSide))
	} else {
		if reaching[side] {
			found = append(found, fmt.Sprintf("%s reaches %s, so the differential compares no copy through it: it "+
				"reads the root it is given", guard.comparedSide, guard.rootHelper))
		}
		if !closure[side] {
			found = append(found, fmt.Sprintf("no function reaching %s runs %s, so nothing is compared over a copy",
				guard.rootHelper, guard.comparedSide))
		}
		sideClosure := map[*types.Func]bool{}
		pending = []*types.Func{side}
		for len(pending) > 0 {
			function := pending[len(pending)-1]
			pending = pending[:len(pending)-1]
			if sideClosure[function] {
				continue
			}
			sideClosure[function] = true
			pending = append(pending, references[function]...)
		}
		for function := range sideClosure {
			eachCallee(function, func(_ *ast.Ident, callee *types.Func) {
				if !slices.Contains(filePrimitivePackages, callee.Pkg().Path()) {
					compared[callee.FullName()] = true
				}
			}, func(*ast.Ident, *types.Var) { /* The closure's own walk refuses a function value from outside. */ })
		}
	}

	usedCallees := map[string]bool{}
	usedPairs := map[string]bool{}
	for function := range closure {
		caller := callerName(function)
		eachCallee(function, func(identifier *ast.Ident, callee *types.Func) {
			full := callee.FullName()
			if reason := streamReaders[full]; reason != "" {
				found = append(found, fmt.Sprintf("%s: %s reaches cohere's tree and calls %s, which streamReaders "+
					"refuses: %s", where(identifier), caller, full, reason))
				return
			}
			if pair := caller + " -> " + full; guard.pairs[pair] != "" {
				usedPairs[pair] = true
				return
			}
			if guard.callees[full] != "" {
				usedCallees[full] = true
				return
			}
			if compared[full] {
				return
			}
			found = append(found, fmt.Sprintf("%s: %s reaches cohere's tree and calls %s, which the differential "+
				"does not compare and treeCallees does not name", where(identifier), caller, full))
		}, func(identifier *ast.Ident, variable *types.Var) {
			taken := "takes"
			if callees[identifier] != nil {
				taken = "calls through"
			}
			found = append(found, fmt.Sprintf("%s: %s reaches cohere's tree and %s %s, a function value the test "+
				"files don't declare, which the guard can't follow", where(identifier), caller, taken,
				outsideName(identifier, variable)))
		})
	}
	for _, name := range slices.Sorted(maps.Keys(guard.callees)) {
		if compared[name] {
			found = append(found, fmt.Sprintf("treeCallees names %s, which the differential compares over its copy",
				name))
		}
	}

	// Rule three's stale entries.
	for _, entry := range []struct {
		list  string
		names map[string]string
		used  map[string]bool
	}{{"treeCallees", guard.callees, usedCallees}, {"treePairs", guard.pairs, usedPairs},
		{"treeAbsolutes", guard.absolutes, usedAbsolutes}} {
		for _, name := range slices.Sorted(maps.Keys(entry.names)) {
			if !entry.used[name] {
				found = append(found, fmt.Sprintf("%s names %s, which nothing uses", entry.list, name))
			}
		}
	}
	slices.Sort(found)
	slices.Sort(treeTests)
	return found, treeTests
}

// calledName is the name a call's function is spelled by: the name itself, a selector's last, either instantiated.
func calledName(function ast.Expr) *ast.Ident {
	switch spelled := ast.Unparen(function).(type) {
	case *ast.Ident:
		return spelled
	case *ast.SelectorExpr:
		return spelled.Sel
	case *ast.IndexExpr:
		return calledName(spelled.X)
	case *ast.IndexListExpr:
		return calledName(spelled.X)
	}
	return nil
}

// headerParse reports whether callee, called as call, is go/parser's parse of one file or one directory under a mode
// that is a constant reading the package clause or the imports alone, which reads only the header of what it parses.
func headerParse(info *types.Info, callee *types.Func, call *ast.CallExpr) bool {
	if callee.Pkg().Path() != "go/parser" || callee.Name() != "ParseFile" && callee.Name() != "ParseDir" ||
		call == nil || len(call.Args) != 4 {
		return false
	}
	mode := info.Types[call.Args[3]].Value
	if mode == nil {
		return false
	}
	value, exact := constant.Int64Val(constant.ToInt(mode))
	return exact && value&int64(parser.ImportsOnly|parser.PackageClauseOnly) != 0
}

// constantString is expression's value when it is a constant string, and empty otherwise.
func constantString(info *types.Info, expression ast.Expr) string {
	if value := info.Types[expression].Value; value != nil && value.Kind() == constant.String {
		return constant.StringVal(value)
	}
	return ""
}

// literalString is expression's value when it is a string literal, slash separated, and empty otherwise.
func literalString(expression ast.Expr) string {
	literal, isLiteral := ast.Unparen(expression).(*ast.BasicLit)
	if !isLiteral {
		return ""
	}
	unquoted, unquoteError := strconv.Unquote(literal.Value)
	if unquoteError != nil {
		return ""
	}
	return filepath.ToSlash(unquoted)
}

// plantedFiles are a package of planted test files, whose root helper spells a path above it as coheresRoot does,
// and whose tests reach that root, or a fixture, or the working directory, in each spelling the guard reads.
var plantedFiles = map[string]string{
	"go.mod": "module example.com/planted\n\ngo 1.27\n",
	"planted.go": "package planted\n\n" +
		"// List stands for a reader treeCallees names.\nfunc List(directory string) {}\n\n" +
		"// Unnamed stands for a function no list names.\nfunc Unnamed(directory string) {}\n\n" +
		"// Paired stands for a function one caller alone may call.\nfunc Paired(directory string) {}\n\n" +
		"// Compared stands for a function the differential compares over its copy, which a list names too.\n" +
		"func Compared(directory string) {}\n\n" +
		"// Derived stands for a function the differential compares over its copy, which no list names.\n" +
		"func Derived(directory string) {}\n\n" +
		"// Host stands for a type outside the test files whose field holds a reader.\n" +
		"type Host struct{ Open func(string) }\n\n" +
		"// Opener stands for a package variable outside the test files that holds a reader.\n" +
		"var Opener = func(string) {}\n\n" +
		"// Hand stands for a function that hands a callback of the test files a reader of its own.\n" +
		"func Hand(use func(read func(string))) { use(Unnamed) }\n",
	"planted_test.go": `package planted

import (
	"encoding/json"
	"fmt"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func coheresRoot(test *testing.T) string {
	root, _ := filepath.Abs(filepath.Join("..", ".."))
	return root
}

var readWhole = func(file string) { _, _ = os.ReadFile(file) }

type reader struct{}

func (reader) read(file string) { _, _ = os.Open(file) }

func readSide(root string) {
	Compared(root)
	Derived(root)
	_, _ = os.ReadFile(root)
}

func TestReachesTheTree(test *testing.T) {
	root := coheresRoot(test)
	readSide(root)
	Compared(root)
	Derived(root)
	List(root)
	Unnamed(root)
	Paired(root)
	header(root)
	readWhole(root)
	reader{}.read(root)
	_, _ = parser.ParseFile(token.NewFileSet(), root, nil, parser.ImportsOnly|parser.ParseComments)
	_, _ = parser.ParseFile(token.NewFileSet(), root, nil, 0)
	open := os.ReadFile
	_ = open
	_ = strings.Repeat(root, 1)
	Host{}.Open(root)
	Opener(root)
	Hand(func(read func(string)) { read(root) })
	_, _ = io.ReadAll(strings.NewReader(root))
	_, _ = fmt.Fscan(strings.NewReader(root))
	_ = json.NewDecoder(strings.NewReader(root))
	_ = reflect.ValueOf(reader{}).MethodByName(root).Call(nil)
}

func header(root string) {
	mode := parser.PackageClauseOnly
	_, _ = parser.ParseFile(token.NewFileSet(), root, nil, mode)
	Paired(root)
}

func TestReadsAFixture(test *testing.T) {
	directory := test.TempDir()
	_, _ = os.ReadFile(filepath.Join(directory, "fixture.go"))
	_, _ = os.ReadFile(filepath.Join("..", "testdata", "fixture.go"))
	_, _ = os.ReadFile("../testdata/fixture.go")
	_ = strings.ReplaceAll("../outside", "a", "b")
	_ = filepath.Join(directory, "..")
	_, _ = filepath.Abs(directory)
}

func TestSpellsTheWorkingDirectory(test *testing.T) {
	_, _ = os.Getwd()
	_, _, _, _ = runtime.Caller(0)
	_ = os.Getenv("PWD")
	test.Chdir(test.TempDir())
	_, _ = os.ReadFile("../../go.work")
	_ = filepath.Join("..", "..", "go.work")
	_, _ = filepath.Abs(".")
}
`,
}

// The guard sees each spelling of a way to the tree and nothing else: a test that reaches the root helper, and every
// function of the test files it reaches, a method and a package variable's function among them, is held to the list,
// a header parse passing and a parse of a whole file, a parse whose mode is no constant and a reader taken as a value
// refused; a call through a field outside the test files, a package variable outside them and a parameter a function
// outside them hands its argument is refused, and so is each reader streamReaders names, io's, fmt's, encoding/json's
// and reflect's; a function the compared side calls passes unnamed but a file primitive's, and a list that names one
// is refused; a test of a fixture reads what it likes, into testdata too; every spelling of the working directory and
// a path above it is refused anywhere; and an entry nothing uses is stale.
func TestTheTreeGuardSeesEachSpelling(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	writeListingFiles(test, directory, plantedFiles)
	loaded := loadedTestVariant(test, directory, []string{"GOWORK=off"}, "example.com/planted")
	guard := treeGuard{
		rootHelper:   "coheresRoot",
		comparedSide: "readSide",
		callees: map[string]string{
			"example.com/planted.List":     "planted",
			"example.com/planted.Compared": "planted",
			"path/filepath.Abs":            "planted",
			"path/filepath.Join":           "planted",
			"example.com/planted.Gone":     "planted",
			"example.com/planted.Hand":     "planted",
		},
		pairs: map[string]string{
			"header -> example.com/planted.Paired": "planted",
			"TestReadsAFixture -> os.Getwd":        "planted",
		},
		absolutes: map[string]string{"TestReadsAFixture": "planted", "TestGone": "planted"},
		treeTests: 1,
	}
	found, treeTests := guard.findings(loaded)
	unnamed := ", which the differential does not compare and treeCallees does not name"
	outside := ", a function value the test files don't declare, which the guard can't follow"
	refused := ", which streamReaders refuses: "
	want := []string{
		"planted_test.go:22:47: TestReachesTheTree reaches cohere's tree and calls os.ReadFile" + unnamed,
		"planted_test.go:26:45: (reader).read reaches cohere's tree and calls os.Open" + unnamed,
		"planted_test.go:31:12: readSide reaches cohere's tree and calls os.ReadFile" + unnamed,
		"planted_test.go:40:2: TestReachesTheTree reaches cohere's tree and calls example.com/planted.Unnamed" +
			unnamed,
		"planted_test.go:41:2: TestReachesTheTree reaches cohere's tree and calls example.com/planted.Paired" + unnamed,
		"planted_test.go:46:16: TestReachesTheTree reaches cohere's tree and calls go/parser.ParseFile" + unnamed,
		"planted_test.go:47:13: TestReachesTheTree reaches cohere's tree and calls os.ReadFile" + unnamed,
		"planted_test.go:50:9: TestReachesTheTree reaches cohere's tree and calls through " +
			"(example.com/planted.Host).Open" + outside,
		"planted_test.go:51:2: TestReachesTheTree reaches cohere's tree and calls through example.com/planted.Opener" +
			outside,
		"planted_test.go:52:33: TestReachesTheTree reaches cohere's tree and calls through the parameter read" +
			outside,
		"planted_test.go:53:12: TestReachesTheTree reaches cohere's tree and calls io.ReadAll" + refused +
			"it reads a reader to its end",
		"planted_test.go:54:13: TestReachesTheTree reaches cohere's tree and calls fmt.Fscan" + refused +
			"it scans values from a reader",
		"planted_test.go:55:11: TestReachesTheTree reaches cohere's tree and calls encoding/json.NewDecoder" +
			refused + "its decoder reads a reader",
		"planted_test.go:56:32: TestReachesTheTree reaches cohere's tree and calls (reflect.Value).MethodByName" +
			refused + "it takes a method by its name, which the guard never sees",
		"planted_test.go:56:51: TestReachesTheTree reaches cohere's tree and calls (reflect.Value).Call" + refused +
			"it calls a function value the guard never sees",
		"planted_test.go:61:16: header reaches cohere's tree and calls go/parser.ParseFile" + unnamed,
		"planted_test.go:76:9: TestSpellsTheWorkingDirectory spells the working directory through os.Getwd",
		"planted_test.go:77:15: TestSpellsTheWorkingDirectory spells the working directory through runtime.Caller",
		"planted_test.go:78:6: TestSpellsTheWorkingDirectory reads the working directory from PWD",
		"planted_test.go:79:2: TestSpellsTheWorkingDirectory spells the working directory through (*testing.T).Chdir",
		"planted_test.go:80:21: TestSpellsTheWorkingDirectory passes \"../../go.work\", a path above its directory, " +
			"to os.ReadFile",
		"planted_test.go:81:20: TestSpellsTheWorkingDirectory passes \"..\", a path above its directory, to " +
			"path/filepath.Join",
		"planted_test.go:82:9: TestSpellsTheWorkingDirectory makes a path absolute, which only coheresRoot and the " +
			"functions treeAbsolutes names may",
		"treeAbsolutes names TestGone, which nothing uses",
		"treeCallees names example.com/planted.Compared, which the differential compares over its copy",
		"treeCallees names example.com/planted.Gone, which nothing uses",
		"treePairs names TestReadsAFixture -> os.Getwd, which nothing uses",
	}
	if !slices.Equal(found, want) || !slices.Equal(treeTests, []string{"TestReachesTheTree"}) {
		test.Errorf("found\n%s\nwith tests %v reaching the root, want\n%s", strings.Join(found, "\n"), treeTests,
			strings.Join(want, "\n"))
	}
}
