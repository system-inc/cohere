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
// path in what is passed to them. testing is among them but for Chdir, which the guard refuses in every test.
var stringOnlyPackages = []string{
	"bytes", "cmp", "encoding/json", "errors", "fmt", "go/ast", "go/token", "io", "maps", "math", "reflect", "slices",
	"sort", "strconv", "strings", "sync", "sync/atomic", "testing", "time", "unicode", "unicode/utf8",
}

// workingDirectorySpellers are the functions that name the working directory, load's own in the tree, or a source
// file's path, which the guard refuses in every test: each is a way to cohere's tree past coheresRoot.
var workingDirectorySpellers = []string{"os.Getwd", "os.Chdir", "runtime.Caller", "runtime.Callers"}

// treeGuard is what the guard of load's tests holds a package's test files to: the one function of them that spells
// cohere's root, and what a function that reaches it may call
// (TestEveryLoadTestReachesCoheresTreeOnlyThroughHeaderReaders).
type treeGuard struct {
	// rootHelper is the name of the one function of the test files that spells cohere's root.
	rootHelper string

	// callees are each function outside the test files that a function reaching the root may call or take as a
	// value, by types.Func's full name, with the header reader it reaches or why it reads no Go file.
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
// the readers the header differential runs (headerReaders), through the functions treeCallees names, or what reads no
// Go file. Three rules, each a finding naming the function, what it calls and where:
//   - one root: no test spells the working directory or a source file's path (workingDirectorySpellers, testing's
//     Chdir, `PWD`), makes a relative path absolute (filepath.Abs) but coheresRoot and the functions treeAbsolutes
//     names, or passes a path that starts above load's directory to anything that could read it, but into testdata;
//   - the tree's closure: every function of the test files that reaches coheresRoot, through any chain of the test
//     files' functions and package variables, and every function of the test files those call, calls or takes as a
//     value nothing outside the test files but a string only package (stringOnlyPackages), a go/parser parse whose
//     mode is a constant reading the package clause or the imports alone, a function treeCallees names, or the one
//     callee treePairs lets a caller have;
//   - no thin pass: at least the seven tests that read cohere's tree reach it, and every entry of treeCallees,
//     treePairs and treeAbsolutes is used, so a stale entry is refused too.
//
// It reads the test files' syntax with their types, which go/packages loads in load's directory under the environment
// load's other go children run with: about 1 s with the build cache warm and about 17 s cold on a loaded Mac, paid only
// when the integrate job's cache is cold.
//
// What it can't see:
//   - inside the functions treeCallees names, which it trusts by name. A reader among them that came to read a body is
//     red in the header differential only when what it reads past the span differs between the body and the
//     differential's tail; one that names no Go file today (project.TakeCensus, ReadGoEnvironment) is red in neither.
//   - a reader past the span that records what the tail can't stand in for, such as whether a file declares
//     `func main`: it agrees with the differential on today's bodies and could disagree after a body edit nothing
//     reran. The closure rule keeps such a reader out of load's tests; it can't keep it out of the readers it trusts.
//   - cohere's root reached another way than the rules spell: an absolute path written out, a path climbed with
//     filepath.Dir from one go answered (`go env GOWORK`, go list -m's Dir), or a reader of the test files' own
//     directory, whose files are load's test binary's and so keyed by its hash.
func TestEveryLoadTestReachesCoheresTreeOnlyThroughHeaderReaders(test *testing.T) {
	test.Parallel()
	for callee, reason := range treeCallees {
		reaches := strings.HasPrefix(reason, "no Go file: ")
		for reader := range headerReaders {
			reaches = reaches || strings.Contains(reason, reader)
		}
		if !reaches {
			test.Errorf("treeCallees names %s for %q, which names no header reader and says it reads no Go file",
				callee, reason)
		}
	}
	loaded := loadedTestVariant(test, ".", nil, loadPackagePath)
	guard := treeGuard{rootHelper: "coheresRoot", callees: treeCallees, pairs: treePairs, absolutes: treeAbsolutes,
		treeTests: 7}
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
	for _, file := range loaded.Syntax {
		if !strings.HasSuffix(loaded.Fset.Position(file.Package).Filename, "_test.go") {
			continue
		}
		for _, declaration := range file.Decls {
			switch declared := declaration.(type) {
			case *ast.FuncDecl:
				if function, isFunction := info.Defs[declared.Name].(*types.Func); isFunction {
					declarations[function] = declared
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
			if call, isCall := node.(*ast.CallExpr); isCall {
				if name := calledName(call.Fun); name != nil {
					callees[name] = call
				}
			}
			return true
		})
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
			if slices.Contains(stringOnlyPackages, function.Pkg().Path()) || enclosing == guard.rootHelper {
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
	usedCallees := map[string]bool{}
	usedPairs := map[string]bool{}
	for function := range closure {
		caller := callerName(function)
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
					callee := used.Origin()
					if declarations[callee] != nil || callee.Pkg() == nil ||
						slices.Contains(stringOnlyPackages, callee.Pkg().Path()) {
						return true
					}
					full := callee.FullName()
					if headerParse(info, callee, callees[identifier]) {
						return true
					}
					if pair := caller + " -> " + full; guard.pairs[pair] != "" {
						usedPairs[pair] = true
						return true
					}
					if guard.callees[full] != "" {
						usedCallees[full] = true
						return true
					}
					found = append(found, fmt.Sprintf("%s: %s reaches cohere's tree and calls %s, which treeCallees "+
						"does not name", where(identifier), caller, full))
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
		visit(declarations[function])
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
		"// Paired stands for a function one caller alone may call.\nfunc Paired(directory string) {}\n",
	"planted_test.go": `package planted

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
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

func TestReachesTheTree(test *testing.T) {
	root := coheresRoot(test)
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
// refused; a test of a fixture reads what it likes, into testdata too; every spelling of the working directory and a
// path above it is refused anywhere; and an entry nothing uses is stale.
func TestTheTreeGuardSeesEachSpelling(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	writeListingFiles(test, directory, plantedFiles)
	loaded := loadedTestVariant(test, directory, []string{"GOWORK=off"}, "example.com/planted")
	guard := treeGuard{
		rootHelper: "coheresRoot",
		callees: map[string]string{
			"example.com/planted.List": "planted",
			"path/filepath.Abs":        "planted",
			"path/filepath.Join":       "planted",
			"example.com/planted.Gone": "planted",
		},
		pairs: map[string]string{
			"header -> example.com/planted.Paired": "planted",
			"TestReadsAFixture -> os.Getwd":        "planted",
		},
		absolutes: map[string]string{"TestReadsAFixture": "planted", "TestGone": "planted"},
		treeTests: 1,
	}
	found, treeTests := guard.findings(loaded)
	unnamed := ", which treeCallees does not name"
	want := []string{
		"planted_test.go:18:47: TestReachesTheTree reaches cohere's tree and calls os.ReadFile" + unnamed,
		"planted_test.go:22:45: (reader).read reaches cohere's tree and calls os.Open" + unnamed,
		"planted_test.go:27:2: TestReachesTheTree reaches cohere's tree and calls example.com/planted.Unnamed" +
			unnamed,
		"planted_test.go:28:2: TestReachesTheTree reaches cohere's tree and calls example.com/planted.Paired" + unnamed,
		"planted_test.go:33:16: TestReachesTheTree reaches cohere's tree and calls go/parser.ParseFile" + unnamed,
		"planted_test.go:34:13: TestReachesTheTree reaches cohere's tree and calls os.ReadFile" + unnamed,
		"planted_test.go:41:16: header reaches cohere's tree and calls go/parser.ParseFile" + unnamed,
		"planted_test.go:56:9: TestSpellsTheWorkingDirectory spells the working directory through os.Getwd",
		"planted_test.go:57:15: TestSpellsTheWorkingDirectory spells the working directory through runtime.Caller",
		"planted_test.go:58:6: TestSpellsTheWorkingDirectory reads the working directory from PWD",
		"planted_test.go:59:2: TestSpellsTheWorkingDirectory spells the working directory through (*testing.T).Chdir",
		"planted_test.go:60:21: TestSpellsTheWorkingDirectory passes \"../../go.work\", a path above its directory, " +
			"to os.ReadFile",
		"planted_test.go:61:20: TestSpellsTheWorkingDirectory passes \"..\", a path above its directory, to " +
			"path/filepath.Join",
		"planted_test.go:62:9: TestSpellsTheWorkingDirectory makes a path absolute, which only coheresRoot and the " +
			"functions treeAbsolutes names may",
		"treeAbsolutes names TestGone, which nothing uses",
		"treeCallees names example.com/planted.Gone, which nothing uses",
		"treePairs names TestReadsAFixture -> os.Getwd, which nothing uses",
	}
	if !slices.Equal(found, want) || !slices.Equal(treeTests, []string{"TestReachesTheTree"}) {
		test.Errorf("found\n%s\nwith tests %v reaching the root, want\n%s", strings.Join(found, "\n"), treeTests,
			strings.Join(want, "\n"))
	}
}
