package load

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"

	"github.com/system-inc/cohere/internal/go_language/load/tree_tests"
	"github.com/system-inc/cohere/internal/testing/build_inputs"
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
// whatever it is, so the header differential's run of one over its copy proves nothing of another call: none is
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
	// copy (readTreeSide), comparing what each reads. Every function outside the test files its closure calls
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

	// treeTests are the exact names of the test functions that reach the root, every one and none other
	// (tree_tests.Names for load's): steward runs these alone with their gate open, so a test that reached the root
	// unnamed would skip everywhere, and a name no such test has would run nothing. A guard that read the wrong
	// package finds none of them.
	treeTests []string

	// starters are the ways the test files start a go or git child, each with where it names the directory the child
	// runs in (rule four).
	starters []childStarter

	// primitives are the calls that start a child whose bodies the guard doesn't read, each with the struct its child's
	// directory is read from (childPrimitives for load's).
	primitives map[string]string

	// recorder is the function, by types.Func's full name, whose call in a function makes go's test cache key what a
	// go child of that function reads: build_inputs.Record for load's.
	recorder string
}

// childStarter is a way a go or git child is started, and where it is told the directory the child runs in: an
// argument of a function, a value a function is handed, or a field of a struct a child is started from.
type childStarter struct {
	// name is a function's full name as types.Func names it, or a struct type's as types.TypeString names it.
	name string
	// argument is the index of the function's argument that names the directory.
	argument int
	// handed is whether the function takes its child's directory from a value it is handed, a GoEnvironment or a
	// command, rather than from an argument, so its call names none: where that value was made names it.
	handed bool
	// field is the struct's field that names the directory, empty for a function.
	field string
	// unsetHere is whether a struct made with its field unset starts its child in the test's working directory: an
	// exec.Cmd and a go/packages Config are made to start one. A GoEnvironment is made as an answer alone too, so only
	// a value written in its field is read.
	unsetHere bool
	// constructors are the functions that make the struct with its field unset, each by its full name.
	constructors []string
}

// childPrimitives are the calls that start a go or git child whose bodies the guard doesn't read, each with the struct
// whose field names the child's directory: os/exec's command, run in its Cmd's Dir, and go/packages' load, which runs
// go list in its Config's Dir. Every function of load and project whose body reaches one is a starter (rule four).
var childPrimitives = map[string]string{
	"os/exec.Command":                     "os/exec.Cmd",
	"os/exec.CommandContext":              "os/exec.Cmd",
	"golang.org/x/tools/go/packages.Load": "golang.org/x/tools/go/packages.Config",
}

// childStarters are every way load's test files can start a go or git child (rule four of
// TestEveryLoadTestReachesCoheresTreeOnlyThroughHeaderReaders): every function of load and project whose body reaches
// a child primitive (childPrimitives), with the argument it is told its child's directory by or as handed it, and every
// struct whose field a child's directory is read from, the primitives' own among them. The guard reads each function's
// body and holds the list to it both ways, so a starter left off, one at the wrong argument, and one that starts no
// child are each refused. A function of the test files that hands its own parameter on to one is a starter too, at
// that parameter, which the guard derives.
var childStarters = []childStarter{
	// load's, which run go env, go list and go/packages' load, told their directory by an argument.
	{name: loadPackagePath + ".Packages"},
	{name: loadPackagePath + ".PackagesCached"},
	{name: loadPackagePath + ".PackagesOverlapping"},
	{name: loadPackagePath + ".PackagesPlaced"},
	{name: loadPackagePath + ".PackagesWithOverlay"},
	{name: loadPackagePath + ".PackagesWithRootSyntax"},
	{name: loadPackagePath + ".ReadGoEnvironment"},
	{name: loadPackagePath + ".ReadGoEnvironmentTelling"},
	{name: loadPackagePath + ".askGoEnvironment"},
	{name: loadPackagePath + ".goListPrinter", argument: 1},
	{name: loadPackagePath + ".goOutput", argument: 1},
	{name: loadPackagePath + ".listCompiled", argument: 1},
	{name: loadPackagePath + ".listWithGoList", argument: 1},
	{name: loadPackagePath + ".loadWorkspace"},
	{name: loadPackagePath + ".runGoEnvironment"},
	{name: loadPackagePath + ".runList", argument: 1},
	// load's handed their directory in a GoEnvironment, or in the command they run aside.
	{name: "(*" + loadPackagePath + ".GoEnvironment).BuildListFailed", handed: true},
	{name: "(*" + loadPackagePath + ".GoEnvironment).FetchListerState", handed: true},
	{name: "(*" + loadPackagePath + ".GoEnvironment).ListEarly", handed: true},
	{name: "(*" + loadPackagePath + ".GoEnvironment).ReadFoldersEarly", handed: true},
	{name: "(*" + loadPackagePath + ".listerState).fetch", handed: true},
	{name: "(*" + loadPackagePath + ".listerState).ran", handed: true},
	{name: "(*" + loadPackagePath + ".workspaceSumGuard).output", handed: true},
	{name: "(*" + loadPackagePath + ".workspaceSumGuard).runAside", handed: true},
	{name: loadPackagePath + ".cachedList", handed: true},
	{name: loadPackagePath + ".list", handed: true},
	{name: loadPackagePath + ".listBehind", handed: true},
	{name: loadPackagePath + ".listInProcess", handed: true},
	{name: loadPackagePath + ".loadUnder", handed: true},
	{name: loadPackagePath + ".newInProcessLister", handed: true},
	{name: loadPackagePath + ".readGoState", handed: true},
	{name: loadPackagePath + ".storedList", handed: true},
	// project's, which run go tool dist list and git, told their directory by an argument.
	{name: projectPackagePath + ".GitlinksOf"},
	{name: projectPackagePath + ".IndexEntries"},
	{name: projectPackagePath + ".ListPorts"},
	{name: projectPackagePath + ".ReadPorts"},
	{name: projectPackagePath + ".ReadWorkspace"},
	{name: projectPackagePath + ".ReadWorkspaceThrough", argument: 1},
	{name: projectPackagePath + ".WhollyIgnored"},
	{name: projectPackagePath + ".gitOutput"},
	{name: projectPackagePath + ".gitlinks"},
	// The structs a child's directory is read from: the primitives' and load's own.
	{name: "golang.org/x/tools/go/packages.Config", field: "Dir", unsetHere: true},
	{
		name:         "os/exec.Cmd",
		field:        "Dir",
		unsetHere:    true,
		constructors: []string{"os/exec.Command", "os/exec.CommandContext"},
	},
	{name: loadPackagePath + ".GoEnvironment", field: "workspace"},
}

// recordName is build_inputs.Record, which opens in the test's own process every file a go build from a directory
// reads, so go's test cache keys the test on each.
const recordName = "github.com/system-inc/cohere/internal/testing/build_inputs.Record"

// The guard of load's own tests (#11p0bcc): load is keyed on each Go file's header alone, so a test of load that read a
// body of cohere's tree would pass green over a body edit nothing reran. Every function of load's test files that
// reaches cohere's tree reaches it through coheresRoot, the one function that spells its root, and calls nothing but
// what the header differential compares over its copy (readTreeSide's closure), the functions treeCallees names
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
//   - no thin pass: the tests that reach cohere's tree are exactly tree_tests.Names, which steward runs apart with
//     their gate open (#unexpl1), the differential's side reaches no root of its own and a tree test runs it, and
//     every entry of treeCallees, treePairs and treeAbsolutes is used and none of treeCallees is one the differential
//     compares, so a stale entry is refused too;
//   - no child in the tree: load's other tests run in Tests under go's own key, which holds only what the test's own
//     process reads, so a go or git child they start must run in a directory of their own. No function of the test
//     files but those that reach the root hands a child starter (childStarters, and every function of the test files
//     that passes its own parameter on to one) a directory made from a path relative to load's own, a constant or one
//     made absolute, cleaned or joined onto, through any local it is given, or makes a go/packages Config or an
//     exec.Cmd with its Dir unset, unless the same function calls build_inputs.Record, which opens what the child reads
//     in the test's own process. The starters are held to load's and project's bodies both ways: every function there
//     whose body reaches a child primitive (childPrimitives) is listed, at the argument its child's directory is made
//     from or as handed it, every one listed starts a child, and every struct a child's directory is read from is
//     listed, so a starter left off, misplaced or stale is refused.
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
//   - a child's directory made another way than rule four follows, which lands the child in the tree as a relative
//     path would: a variable left empty or a field holding one, a path climbed with filepath.Dir or from one go
//     answered, one a function of the test files hands back, or a field of a struct written out with no keys. Rule four
//     follows a directory through path functions' first argument (pathFunctions), locals, parameters, and a field of a
//     struct written out with its key, a table a test ranges over among them.
//   - a struct a child starts from that rule four doesn't see made: an exec.Cmd or a Config made with new or declared
//     with var, one in a package variable's initializer, and a GoEnvironment made with its workspace unset, since
//     tests make one as an answer alone; and a function that makes two exec.Cmd and sets the Dir of one passes both.
//   - a child started through a call the guard can't name: an interface's method, a method expression, whose
//     arguments sit one place over, a function value, or a package variable's function; and a body it doesn't read,
//     a package's but load's and project's.
//   - which directory Record recorded: a function that calls it is passed for every child it starts.
//   - a test that reaches the root through an interface's method, which the names check can't follow, so it would
//     skip in Tests and never run keyed with nothing said.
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
	// go/packages' go list, and the go env before it, run in load's own directory, reading cohere's go.work, its
	// go.mod files and the sources of load's dependencies in processes of their own, so go's test cache keys this test
	// on them through Record (rule four).
	build_inputs.Record(test, ".", "-test", ".")
	loaded := loadedTestVariant(test, ".", nil, loadPackagePath)
	guard := treeGuard{rootHelper: "coheresRoot", comparedSide: "readTreeSide", callees: treeCallees, pairs: treePairs,
		absolutes: treeAbsolutes, treeTests: tree_tests.Names, starters: childStarters, primitives: childPrimitives,
		recorder: recordName}
	// project's bodies too, whose functions start go tool dist list and git ls-files for load's tests.
	found, treeTests := guard.findings(loaded, loadedPackage(test, ".", projectPackagePath))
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

// loadedPackage is the package at packagePath, its own files alone, type-checked, as go/packages loads it in directory
// under the environment load's other go children run with.
func loadedPackage(test *testing.T, directory string, packagePath string) *packages.Package {
	test.Helper()
	loaded, loadError := packages.Load(&packages.Config{
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax | packages.NeedTypes |
			packages.NeedTypesInfo,
		Dir: directory,
		Env: goEnvironmentOf(test, directory, nil).fullEnvironment,
	}, packagePath)
	if loadError != nil {
		test.Fatal(loadError)
	}
	if len(loaded) != 1 {
		test.Fatalf("go/packages loaded %s as %d packages", packagePath, len(loaded))
	}
	if len(loaded[0].Errors) > 0 {
		test.Fatalf("%s type-checks with errors: %v", packagePath, loaded[0].Errors)
	}
	return loaded[0]
}

// findings are each place loaded's test files break the guard's rules, sorted, and none when they keep them, and the
// tests that reach the root, sorted. Rule four reads loaded's own bodies and others' too, each a package whose
// functions start children.
func (guard treeGuard) findings(loaded *packages.Package, others ...*packages.Package) ([]string, []string) {
	typeInformation := loaded.TypesInfo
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
				if function, isFunction := typeInformation.Defs[declared.Name].(*types.Func); isFunction {
					declarations[function] = declared
					for _, field := range declared.Type.Params.List {
						for _, name := range field.Names {
							if parameter, isParameter := typeInformation.Defs[name].(*types.Var); isParameter {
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
						if variable, isVariable := typeInformation.Defs[name].(*types.Var); isVariable {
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
				if selection := typeInformation.Selections[spelled]; selection != nil {
					selections[spelled.Sel] = selection
				}
			case *ast.FuncLit:
				for _, field := range spelled.Type.Params.List {
					for _, name := range field.Names {
						if parameter, isParameter := typeInformation.Defs[name].(*types.Var); isParameter {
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
	for identifier, used := range typeInformation.Uses {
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
			function, isFunction := typeInformation.Uses[name].(*types.Func)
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
				constantString(typeInformation, call.Args[0]) == "PWD" {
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
				switch used := typeInformation.Uses[identifier].(type) {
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
	for _, name := range treeTests {
		if !slices.Contains(guard.treeTests, name) {
			found = append(found, fmt.Sprintf("%s reaches %s, which tree_tests.Names leaves out, so it would skip in "+
				"Tests and never run where its gate is open", name, guard.rootHelper))
		}
	}
	for _, name := range guard.treeTests {
		if !slices.Contains(treeTests, name) {
			found = append(found, fmt.Sprintf("tree_tests.Names names %s, which no test reaching %s has, so steward "+
				"would run a test that never reads the tree, or none", name, guard.rootHelper))
		}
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
				switch used := typeInformation.Uses[identifier].(type) {
				case *types.Func:
					callee := used.Origin()
					if declarations[callee] != nil || callee.Pkg() == nil || valueOnly(callee) ||
						headerParse(typeInformation, callee, callees[identifier]) {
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

	found = append(found, guard.childrenInTheTree(loaded, others, reaching)...)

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

// childSite is where a function names the directory of a child a starter starts: directory, or nil for a struct made
// with its field unset, at the node at.
type childSite struct {
	at        ast.Node
	starter   string
	directory ast.Expr
}

// childBody is a function whose body rule four reads: its declaration, the types it was read with and where, and
// whether it is the test files'.
type childBody struct {
	declaration     *ast.FuncDecl
	typeInformation *types.Info
	fileSet         *token.FileSet
	test            bool
}

// directoryOrigin is what a child's directory is made from: the indexes of its function's parameters, the fields of a
// struct of the read packages it is read from, by `<type>.<field>`, and whether a path relative to the working
// directory, load's own.
type directoryOrigin struct {
	parameters map[int]bool
	fields     map[string]bool
	relative   bool
}

// pathFunctions are the functions a directory is followed through to their first argument: each makes a path of it,
// cleaned, joined below it or made absolute, which is as relative to load's own directory as that argument is.
var pathFunctions = []string{"path/filepath.Abs", "path/filepath.Join", "path/filepath.Clean",
	"path/filepath.EvalSymlinks", "path.Join", "path.Clean"}

// childrenInTheTree are rule four's findings over loaded's files and others', each a package whose body the guard
// reads: each place a function of the test files that reaches no root (reaching are those that do) starts a go or
// git child in a directory made from a path relative to load's own, or from a struct made with its directory unset,
// with no call of the recorder beside it; and each way the guard's starters disagree with the bodies they name.
func (guard treeGuard) childrenInTheTree(loaded *packages.Package, others []*packages.Package,
	reaching map[*types.Func]bool) []string {
	var found []string
	whereIn := func(fileSet *token.FileSet, node ast.Node) string {
		position := fileSet.Position(node.Pos())
		return fmt.Sprintf("%s:%d:%d", filepath.Base(position.Filename), position.Line, position.Column)
	}
	// bodies are every function read, by its full name, and read the packages whose non-test functions are held to the
	// list.
	bodies := map[string]childBody{}
	read := map[string]bool{loaded.PkgPath: true}
	for index, each := range append([]*packages.Package{loaded}, others...) {
		read[each.PkgPath] = true
		for _, file := range each.Syntax {
			test := strings.HasSuffix(each.Fset.Position(file.Package).Filename, "_test.go")
			if test && index > 0 {
				continue
			}
			for _, declaration := range file.Decls {
				function, isFunction := declaration.(*ast.FuncDecl)
				if !isFunction || function.Body == nil {
					continue
				}
				if defined, isDefined := each.TypesInfo.Defs[function.Name].(*types.Func); isDefined {
					bodies[defined.FullName()] = childBody{declaration: function, typeInformation: each.TypesInfo,
						fileSet: each.Fset, test: test}
				}
			}
		}
	}
	reachingNames := map[string]bool{}
	for function := range reaching {
		reachingNames[function.FullName()] = true
	}
	// The list's function starters by name, and its structs by type.
	listed := map[string]childStarter{}
	structs := map[string]childStarter{}
	constructed := map[string]string{}
	for _, starter := range guard.starters {
		if starter.field == "" {
			listed[starter.name] = starter
			continue
		}
		if !structSeen(loaded, others, starter) {
			found = append(found, fmt.Sprintf("childStarters names %s, which has no field %s the guard sees",
				starter.name, starter.field))
		}
		structs[starter.name] = starter
		for _, constructor := range starter.constructors {
			constructed[constructor] = starter.name
		}
	}
	// assigned are the values each local of a body is given, read once a body.
	assigned := map[string]map[*types.Var][]ast.Expr{}
	assignedIn := func(name string) map[*types.Var][]ast.Expr {
		if values, isRead := assigned[name]; isRead {
			return values
		}
		body := bodies[name]
		values := map[*types.Var][]ast.Expr{}
		give := func(identifier *ast.Ident, value ast.Expr) {
			if variable, isVariable := body.typeInformation.ObjectOf(
				identifier,
			).(*types.Var); isVariable && value != nil {
				values[variable] = append(values[variable], value)
			}
		}
		ast.Inspect(body.declaration, func(node ast.Node) bool {
			switch spelled := node.(type) {
			case *ast.AssignStmt:
				for index, left := range spelled.Lhs {
					identifier, isIdentifier := left.(*ast.Ident)
					if !isIdentifier {
						continue
					}
					// A call handing back several values gives its first to the first name: a path, for every path
					// function that hands back an error beside it.
					switch {
					case len(spelled.Rhs) == len(spelled.Lhs):
						give(identifier, spelled.Rhs[index])
					case len(spelled.Rhs) == 1 && index == 0:
						give(identifier, spelled.Rhs[0])
					}
				}
			case *ast.ValueSpec:
				for index, identifier := range spelled.Names {
					switch {
					case len(spelled.Values) == len(spelled.Names):
						give(identifier, spelled.Values[index])
					case len(spelled.Values) == 1 && index == 0:
						give(identifier, spelled.Values[0])
					}
				}
			case *ast.RangeStmt:
				// A range's value is an element of what it ranges over, which an index of it stands for.
				if identifier, isIdentifier := spelled.Value.(*ast.Ident); isIdentifier {
					give(identifier, &ast.IndexExpr{X: spelled.X})
				}
			}
			return true
		})
		assigned[name] = values
		return values
	}
	// literalsOf are the struct literals expression, a value in the body named name, may be: one written out, one a
	// local is given, or an element of a slice, array or map written out, as a table a test ranges over is.
	var literalsOf func(name string, expression ast.Expr, seen map[*types.Var]bool) []*ast.CompositeLit
	literalsOf = func(name string, expression ast.Expr, seen map[*types.Var]bool) []*ast.CompositeLit {
		var literals []*ast.CompositeLit
		switch spelled := ast.Unparen(expression).(type) {
		case *ast.CompositeLit:
			literals = append(literals, spelled)
		case *ast.UnaryExpr:
			literals = literalsOf(name, spelled.X, seen)
		case *ast.Ident:
			variable, isVariable := bodies[name].typeInformation.Uses[spelled].(*types.Var)
			if !isVariable || seen[variable] {
				return nil
			}
			seen[variable] = true
			for _, value := range assignedIn(name)[variable] {
				literals = append(literals, literalsOf(name, value, seen)...)
			}
		case *ast.IndexExpr:
			for _, container := range literalsOf(name, spelled.X, seen) {
				for _, element := range container.Elts {
					if pair, isPair := element.(*ast.KeyValueExpr); isPair {
						element = pair.Value
					}
					literals = append(literals, literalsOf(name, element, seen)...)
				}
			}
		}
		return literals
	}
	// originOf is what expression, a directory in the body named name, is made from.
	var originOf func(name string, expression ast.Expr, seen map[*types.Var]bool) directoryOrigin
	originOf = func(name string, expression ast.Expr, seen map[*types.Var]bool) directoryOrigin {
		origin := directoryOrigin{parameters: map[int]bool{}, fields: map[string]bool{}}
		if expression == nil {
			return origin
		}
		body := bodies[name]
		unparenthesized := ast.Unparen(expression)
		if value := body.typeInformation.Types[unparenthesized].Value; value != nil && value.Kind() == constant.String {
			origin.relative = !filepath.IsAbs(constant.StringVal(value))
			return origin
		}
		switch spelled := unparenthesized.(type) {
		case *ast.CallExpr:
			callee, isFunction := body.typeInformation.Uses[calledName(spelled.Fun)].(*types.Func)
			if isFunction && slices.Contains(pathFunctions, callee.FullName()) && len(spelled.Args) > 0 {
				return originOf(name, spelled.Args[0], seen)
			}
		case *ast.Ident:
			variable, isVariable := body.typeInformation.Uses[spelled].(*types.Var)
			if !isVariable || seen[variable] {
				return origin
			}
			seen[variable] = true
			if defined, isDefined := body.typeInformation.Defs[body.declaration.Name].(*types.Func); isDefined {
				for index := range defined.Signature().Params().Len() {
					if defined.Signature().Params().At(index) == variable {
						origin.parameters[index] = true
					}
				}
			}
			for _, value := range assignedIn(name)[variable] {
				from := originOf(name, value, seen)
				maps.Copy(origin.parameters, from.parameters)
				maps.Copy(origin.fields, from.fields)
				origin.relative = origin.relative || from.relative
			}
		case *ast.SelectorExpr:
			selection := body.typeInformation.Selections[spelled]
			if selection == nil || selection.Kind() != types.FieldVal {
				return origin
			}
			// A field of a struct written out in the body, by its key.
			for _, literal := range literalsOf(name, spelled.X, map[*types.Var]bool{}) {
				for _, element := range literal.Elts {
					pair, isPair := element.(*ast.KeyValueExpr)
					if !isPair {
						continue
					}
					if key, isKey := pair.Key.(*ast.Ident); isKey && key.Name == spelled.Sel.Name {
						from := originOf(name, pair.Value, seen)
						maps.Copy(origin.parameters, from.parameters)
						origin.relative = origin.relative || from.relative
					}
				}
			}
			if body.test {
				return origin
			}
			receiver := selection.Recv()
			if pointer, isPointer := receiver.(*types.Pointer); isPointer {
				receiver = pointer.Elem()
			}
			if named, isNamed := receiver.(*types.Named); isNamed && named.Obj().Pkg() != nil &&
				read[named.Obj().Pkg().Path()] {
				origin.fields[types.TypeString(named, nil)+"."+spelled.Sel.Name] = true
			}
		}
		return origin
	}
	// derived are the arguments each function is told its child's directory by, read from its body: a parameter it
	// hands on to a starter, followed through paths and locals; and fields are the struct fields a child's directory is
	// read from in the read packages' own bodies. starts are the functions whose body reaches a child primitive.
	derived := map[string]map[int]bool{}
	fields := map[string]bool{}
	starts := map[string]bool{}
	// sitesOf is every childSite of the body named name, and whether it calls the recorder.
	sitesOf := func(name string) ([]childSite, bool) {
		body := bodies[name]
		var sites []childSite
		recorded := false
		made := map[string]ast.Node{}
		set := map[string]bool{}
		ast.Inspect(body.declaration, func(node ast.Node) bool {
			switch spelled := node.(type) {
			case *ast.CallExpr:
				callee, isFunction := body.typeInformation.Uses[calledName(spelled.Fun)].(*types.Func)
				if !isFunction {
					return true
				}
				full := callee.Origin().FullName()
				recorded = recorded || full == guard.recorder
				indexes := maps.Clone(derived[full])
				if starter, isStarter := listed[full]; isStarter && !starter.handed {
					if indexes == nil {
						indexes = map[int]bool{}
					}
					indexes[starter.argument] = true
				}
				for index := range indexes {
					if index < len(spelled.Args) {
						sites = append(sites, childSite{at: spelled.Args[index], starter: full,
							directory: spelled.Args[index]})
					}
				}
				if typeName := constructed[full]; typeName != "" && made[typeName] == nil {
					made[typeName] = spelled
				}
			case *ast.CompositeLit:
				typeName := types.TypeString(body.typeInformation.TypeOf(spelled), nil)
				starter, isStarter := structs[typeName]
				if !isStarter {
					return true
				}
				site := childSite{at: spelled, starter: typeName}
				for _, element := range spelled.Elts {
					pair, isPair := element.(*ast.KeyValueExpr)
					if !isPair {
						continue
					}
					if key, isKey := pair.Key.(*ast.Ident); isKey && key.Name == starter.field {
						site.at, site.directory = pair.Value, pair.Value
					}
				}
				if site.directory != nil || starter.unsetHere {
					sites = append(sites, site)
				}
			case *ast.AssignStmt:
				if len(spelled.Rhs) != len(spelled.Lhs) {
					return true
				}
				for index, left := range spelled.Lhs {
					selector, isSelector := left.(*ast.SelectorExpr)
					if !isSelector || body.typeInformation.Selections[selector] == nil {
						continue
					}
					receiver := body.typeInformation.Selections[selector].Recv()
					if pointer, isPointer := receiver.(*types.Pointer); isPointer {
						receiver = pointer.Elem()
					}
					typeName := types.TypeString(receiver, nil)
					if starter, isStarter := structs[typeName]; isStarter && selector.Sel.Name == starter.field {
						set[typeName] = true
						sites = append(sites, childSite{at: spelled.Rhs[index], starter: typeName,
							directory: spelled.Rhs[index]})
					}
				}
			}
			return true
		})
		for typeName, at := range made {
			if !set[typeName] {
				sites = append(sites, childSite{at: at, starter: typeName})
			}
		}
		return sites, recorded
	}
	for changed := true; changed; {
		changed = false
		for name, body := range bodies {
			sites, _ := sitesOf(name)
			for _, site := range sites {
				origin := originOf(name, site.directory, map[*types.Var]bool{})
				for index := range origin.parameters {
					if !derived[name][index] {
						if derived[name] == nil {
							derived[name] = map[int]bool{}
						}
						derived[name][index], changed = true, true
					}
				}
				if !body.test {
					maps.Copy(fields, origin.fields)
				}
			}
			if starts[name] {
				continue
			}
			ast.Inspect(body.declaration, func(node ast.Node) bool {
				call, isCall := node.(*ast.CallExpr)
				if !isCall {
					return true
				}
				callee, isFunction := body.typeInformation.Uses[calledName(call.Fun)].(*types.Func)
				if isFunction && (guard.primitives[callee.Origin().FullName()] != "" ||
					starts[callee.Origin().FullName()]) {
					starts[name], changed = true, true
				}
				return true
			})
		}
	}

	// Each child of a test file's function that reaches no root, started in load's own directory unrecorded.
	for name, body := range bodies {
		if !body.test || reachingNames[name] {
			continue
		}
		sites, recorded := sitesOf(name)
		if recorded {
			continue
		}
		caller := strings.ReplaceAll(name, loaded.PkgPath+".", "")
		for _, site := range sites {
			if site.directory == nil {
				found = append(found, fmt.Sprintf("%s: %s makes %s with its %s unset, so its child runs in load's "+
					"own directory in cohere's tree, which go's test cache never keys: set it to a fixture's "+
					"directory, or call %s in %s", whereIn(body.fileSet, site.at), caller, site.starter,
					structs[site.starter].field, guard.recorder, caller))
				continue
			}
			if originOf(name, site.directory, map[*types.Var]bool{}).relative {
				found = append(found, fmt.Sprintf("%s: %s starts %s's child in %s, made from a path relative to "+
					"load's own directory in cohere's tree, which go's test cache never keys: hand it a fixture's "+
					"directory, or call %s in %s", whereIn(body.fileSet, site.at), caller, site.starter,
					types.ExprString(site.directory), guard.recorder, caller))
			}
		}
	}

	// The list held to the bodies: every read function that starts a child is on it, at the argument it is told its
	// child's directory by or as handed it, every function on it starts one, and every struct a child's directory is
	// read from, a primitive's or a read package's, is on it, and none other.
	for _, name := range slices.Sorted(maps.Keys(bodies)) {
		body := bodies[name]
		if body.test || !starts[name] || guard.primitives[name] != "" {
			continue
		}
		at := whereIn(body.fileSet, body.declaration.Name)
		starter, isListed := listed[name]
		arguments := slices.Sorted(maps.Keys(derived[name]))
		switch {
		case !isListed:
			found = append(found, fmt.Sprintf("%s: %s starts a go or git child, and childStarters doesn't name it, "+
				"told its directory by its arguments %v", at, name, arguments))
		case starter.handed && len(arguments) > 0:
			found = append(found, fmt.Sprintf("%s: childStarters names %s as handed its child's directory, which its "+
				"arguments %v name", at, name, arguments))
		case !starter.handed && !derived[name][starter.argument]:
			found = append(found, fmt.Sprintf("%s: childStarters names %s at its argument %d, which names no child's "+
				"directory: its arguments %v do", at, name, starter.argument, arguments))
		}
	}
	for _, starter := range guard.starters {
		if starter.field != "" {
			continue
		}
		if _, isRead := bodies[starter.name]; !isRead || !starts[starter.name] {
			found = append(found, fmt.Sprintf("childStarters names %s, which starts no child the guard reads",
				starter.name))
		}
	}
	wanted := maps.Clone(fields)
	for _, typeName := range slices.Compact(slices.Sorted(maps.Values(guard.primitives))) {
		if starter, isStruct := structs[typeName]; isStruct {
			wanted[typeName+"."+starter.field] = true
		} else {
			found = append(found, fmt.Sprintf("childStarters names no field of %s, which a child primitive starts "+
				"its child from", typeName))
		}
	}
	for _, field := range slices.Sorted(maps.Keys(wanted)) {
		cut := strings.LastIndex(field, ".")
		if starter, isStruct := structs[field[:cut]]; !isStruct || starter.field != field[cut+1:] {
			found = append(found, fmt.Sprintf("%s names a child's directory, and childStarters doesn't name it", field))
		}
	}
	for _, starter := range guard.starters {
		if starter.field != "" && !wanted[starter.name+"."+starter.field] {
			found = append(found, fmt.Sprintf("childStarters names %s.%s, which names no child's directory the "+
				"guard reads", starter.name, starter.field))
		}
	}
	return found
}

// structSeen reports whether starter names a struct type of loaded, a package it imports, or one of others, with the
// starter's field.
func structSeen(loaded *packages.Package, others []*packages.Package, starter childStarter) bool {
	cut := strings.LastIndex(starter.name, ".")
	if cut < 0 {
		return false
	}
	scopes := map[string]*types.Scope{loaded.PkgPath: loaded.Types.Scope()}
	for _, imported := range loaded.Types.Imports() {
		scopes[imported.Path()] = imported.Scope()
	}
	for _, other := range others {
		scopes[other.PkgPath] = other.Types.Scope()
	}
	scope := scopes[starter.name[:cut]]
	if scope == nil {
		return false
	}
	typeName, isTypeName := scope.Lookup(starter.name[cut+1:]).(*types.TypeName)
	if !isTypeName {
		return false
	}
	structure, isStruct := typeName.Type().Underlying().(*types.Struct)
	if !isStruct {
		return false
	}
	for index := range structure.NumFields() {
		if structure.Field(index).Name() == starter.field {
			return true
		}
	}
	return false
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
func headerParse(typeInformation *types.Info, callee *types.Func, call *ast.CallExpr) bool {
	if callee.Pkg().Path() != "go/parser" || callee.Name() != "ParseFile" && callee.Name() != "ParseDir" ||
		call == nil || len(call.Args) != 4 {
		return false
	}
	mode := typeInformation.Types[call.Args[3]].Value
	if mode == nil {
		return false
	}
	value, exact := constant.Int64Val(constant.ToInt(mode))
	return exact && value&int64(parser.ImportsOnly|parser.PackageClauseOnly) != 0
}

// constantString is expression's value when it is a constant string, and empty otherwise.
func constantString(typeInformation *types.Info, expression ast.Expr) string {
	if value := typeInformation.Types[expression].Value; value != nil && value.Kind() == constant.String {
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
	"planted.go": "package planted\n\nimport \"os/exec\"\n\n" +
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
		"func Hand(use func(read func(string))) { use(Unnamed) }\n\n" +
		"// Start stands for a function that starts a child in the directory it is handed.\n" +
		"func Start(directory string) { run(directory) }\n\n" +
		"// run starts a go child in directory.\n" +
		"func run(directory string) {\n\tcommand := exec.Command(\"go\", \"env\")\n\tcommand.Dir = directory\n" +
		"\t_ = command\n}\n\n" +
		"// Config stands for a struct a child is started from, which runs it in its Dir.\n" +
		"type Config struct{ Dir string }\n\n" +
		"// Run starts its child in its Dir.\nfunc (config Config) Run() { run(config.Dir) }\n\n" +
		"// Unlisted stands for a function that starts a child, which childStarters leaves out.\n" +
		"func Unlisted(directory string) { Start(directory) }\n\n" +
		"// Misplaced stands for a function childStarters names at another argument than its directory's.\n" +
		"func Misplaced(name string, directory string) { Start(directory) }\n\n" +
		"// Handed stands for a function childStarters names as handed its directory, which an argument names.\n" +
		"func Handed(directory string) { Start(directory) }\n\n" +
		"// Options stands for a struct a primitive starts its child from, which childStarters leaves out.\n" +
		"type Options struct{ Dir string }\n\n" +
		"// Launch stands for a primitive whose body the guard doesn't read.\nfunc Launch(options Options) {}\n\n" +
		"// Record stands for build_inputs.Record.\nfunc Record(directory string) {}\n",
	// Rule four's: a test that reaches the root and tree_tests.Names leaves out, and starts a child in the package's
	// own directory, which reaching the root allows; then children started in the package's own directory, by a
	// starter, by a function of the test files handing its parameter on, by a struct with its Dir constant or unset, by
	// an exec.Cmd from either constructor with its Dir unset or constant, and in a testdata directory climbed to
	// through filepath.Abs or a directory joined onto `.`; then the same recorded, and the same in a fixture's
	// directory or an absolute one.
	"planted_children_test.go": `package planted

import (
	"os/exec"
	"path/filepath"
	"testing"
)

func TestAlsoReachesTheTree(test *testing.T) { Start(coheresRoot(test)); Start(".") }

func startIn(directory string) { Start(directory) }

func TestStartsInItsOwnDirectory(test *testing.T) {
	Start(".")
	startIn("")
	_ = &Config{Dir: "."}
	_ = Config{}
	_ = exec.Command("git", "status")
}

func TestStartsGoInItsOwnDirectory(test *testing.T) {
	command := exec.Command("go", "env")
	command.Dir = "."
}

func TestStartsRecorded(test *testing.T) {
	Record(".")
	Start(".")
	_ = Config{}
	_ = exec.Command("go", "env")
}

func TestStartsInAFixture(test *testing.T) {
	directory := test.TempDir()
	Start(directory)
	startIn(test.TempDir())
	_ = Config{Dir: directory}
	command := exec.Command("go", "env")
	command.Dir = directory
	Start("/elsewhere")
}

func TestStartsWithAContextInItsOwnDirectory(test *testing.T) {
	_ = exec.CommandContext(test.Context(), "go", "env")
}

func TestStartsInATestdataFixture(test *testing.T) {
	fixture, _ := filepath.Abs(filepath.Join("..", "testdata", "x"))
	Start(fixture)
	Start(filepath.Join(".", "x"))
	for _, each := range []struct{ directory string }{{directory: fixture}} {
		Start(each.directory)
	}
}
`,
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
// a path above it is refused anywhere; an entry nothing uses is stale; a test that reaches the root and the list of
// tree tests leaves out is refused, and so is a listed name no such test has; and a child started in the package's own
// directory, by a starter, a function handing its parameter on, a struct or an exec.Cmd, or in one climbed to from it,
// is refused unless its function records, while one in a fixture's directory passes; and the starters are held to the
// bodies they name: one that starts a child unlisted, one listed at another argument than its directory's, one listed
// as handed its directory that an argument names, one that starts none, and a primitive's struct unlisted are each
// refused.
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
			"example.com/planted.Start":    "planted",
		},
		pairs: map[string]string{
			"header -> example.com/planted.Paired": "planted",
			"TestReadsAFixture -> os.Getwd":        "planted",
		},
		absolutes: map[string]string{"TestReadsAFixture": "planted", "TestGone": "planted",
			"TestStartsInATestdataFixture": "planted"},
		treeTests: []string{"TestReachesTheTree", "TestGone"},
		starters: []childStarter{
			{name: "example.com/planted.Start"},
			{name: "example.com/planted.run"},
			{name: "(example.com/planted.Config).Run", handed: true},
			{name: "example.com/planted.Misplaced"},
			{name: "example.com/planted.Handed", handed: true},
			{name: "example.com/planted.Gone"},
			{name: "example.com/planted.Config", field: "Dir", unsetHere: true},
			{name: "os/exec.Cmd", field: "Dir", unsetHere: true,
				constructors: []string{"os/exec.Command", "os/exec.CommandContext"}},
		},
		primitives: map[string]string{"os/exec.Command": "os/exec.Cmd", "os/exec.CommandContext": "os/exec.Cmd",
			"example.com/planted.Launch": "example.com/planted.Options"},
		recorder: "example.com/planted.Record",
	}
	found, treeTests := guard.findings(loaded)
	unnamed := ", which the differential does not compare and treeCallees does not name"
	outside := ", a function value the test files don't declare, which the guard can't follow"
	refused := ", which streamReaders refuses: "
	ownDirectory := ", made from a path relative to load's own directory in cohere's tree, which go's test cache " +
		"never keys: hand it a fixture's directory, or call example.com/planted.Record in "
	unset := " unset, so its child runs in load's own directory in cohere's tree, which go's test cache never keys: " +
		"set it to a fixture's directory, or call example.com/planted.Record in "
	want := []string{
		"TestAlsoReachesTheTree reaches coheresRoot, which tree_tests.Names leaves out, so it would skip in Tests " +
			"and never run where its gate is open",
		"childStarters names example.com/planted.Gone, which starts no child the guard reads",
		"childStarters names no field of example.com/planted.Options, which a child primitive starts its child from",
		"planted.go:46:6: example.com/planted.Unlisted starts a go or git child, and childStarters doesn't name it, " +
			"told its directory by its arguments [0]",
		"planted.go:49:6: childStarters names example.com/planted.Misplaced at its argument 0, which names no " +
			"child's directory: its arguments [1] do",
		"planted.go:52:6: childStarters names example.com/planted.Handed as handed its child's directory, which its " +
			"arguments [0] name",
		"planted_children_test.go:14:8: TestStartsInItsOwnDirectory starts example.com/planted.Start's child in " +
			"\".\"" + ownDirectory + "TestStartsInItsOwnDirectory",
		"planted_children_test.go:15:10: TestStartsInItsOwnDirectory starts example.com/planted.startIn's child in " +
			"\"\"" + ownDirectory + "TestStartsInItsOwnDirectory",
		"planted_children_test.go:16:19: TestStartsInItsOwnDirectory starts example.com/planted.Config's child in " +
			"\".\"" + ownDirectory + "TestStartsInItsOwnDirectory",
		"planted_children_test.go:17:6: TestStartsInItsOwnDirectory makes example.com/planted.Config with its Dir" +
			unset + "TestStartsInItsOwnDirectory",
		"planted_children_test.go:18:6: TestStartsInItsOwnDirectory makes os/exec.Cmd with its Dir" + unset +
			"TestStartsInItsOwnDirectory",
		"planted_children_test.go:23:16: TestStartsGoInItsOwnDirectory starts os/exec.Cmd's child in \".\"" +
			ownDirectory + "TestStartsGoInItsOwnDirectory",
		"planted_children_test.go:44:6: TestStartsWithAContextInItsOwnDirectory makes os/exec.Cmd with its Dir" +
			unset + "TestStartsWithAContextInItsOwnDirectory",
		"planted_children_test.go:49:8: TestStartsInATestdataFixture starts example.com/planted.Start's child in " +
			"fixture" + ownDirectory + "TestStartsInATestdataFixture",
		"planted_children_test.go:50:8: TestStartsInATestdataFixture starts example.com/planted.Start's child in " +
			"filepath.Join(\".\", \"x\")" + ownDirectory + "TestStartsInATestdataFixture",
		"planted_children_test.go:52:9: TestStartsInATestdataFixture starts example.com/planted.Start's child in " +
			"each.directory" + ownDirectory + "TestStartsInATestdataFixture",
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
		"tree_tests.Names names TestGone, which no test reaching coheresRoot has, so steward would run a test that " +
			"never reads the tree, or none",
	}
	if !slices.Equal(found, want) ||
		!slices.Equal(treeTests, []string{"TestAlsoReachesTheTree", "TestReachesTheTree"}) {
		test.Errorf("found\n%s\nwith tests %v reaching the root, want\n%s", strings.Join(found, "\n"), treeTests,
			strings.Join(want, "\n"))
	}
}
