package driver

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"slices"
	"strings"
	"testing"
)

// packageStateLeftOut is each package-level variable this package's own code writes, and why it is not run state a
// test restores. A run's state is a field of cohereInvocation (#5e6zvke), so a variable a run writes is named here
// only when every run would write it the same.
var packageStateLeftOut = map[string]string{
	"memoryPolicyApplied": "set by ApplyMemoryPolicy alone, which main calls and no test does; a test binary's " +
		"policy sets no collector, so it stays false",
	"memoryCollecting": "set by collectForManyRecords alone, which turns the collector on only where " +
		"ApplyMemoryPolicy ran, which no test does; so it stays false in a test binary",
	"memoryLiftedRoom": "set by memoryPolicy.choose alone, after a collection under a policy that was applied, " +
		"which a test does only in a child of its own; the two tests that call it put it back",
	"memoryHighestRoom": "set by memoryPolicy.choose alone, as memoryLiftedRoom is, and put back by the same tests",
	"readinessLoaded":   "its once loads the readiness set the binary holds, the same answer for every test",
	"globalMemoryStatus": "on Windows the lazy procedure finds GlobalMemoryStatusEx in kernel32 once, the same " +
		"procedure for every run",
	// Not run state: what it answers depends on nothing a run is handed.
	"folderRuleNames": "the same answer in every run, since it reads only the rule names compiled into the binary",
}

// invocationStateLeftOut is each field of cohereInvocation that packageState leaves out, and why a test needs no
// restore of it.
var invocationStateLeftOut = map[string]string{
	"programBuilds": "program_build_test.go is the one test that records a build, and resetProgramBuilds puts the " +
		"record back after it; every other test reads it as no build left it, which holds while that stays the one",
	"profileFile": "only main's run opens it, for --profile, and finishProcess closes it, and no test calls either",
	// The run's onces fire once for testInvocation, the run the in-process tests share, as the package's onces fired
	// once for the test process before they were the run's; a once cannot be put back, and none is restored.
	"prepareCacheDirectoryOnce": "a once, which testInvocation's in-process runs share as they shared the package's",
	"yield":                     "a once over the environment, which restore arms afresh with it (armOnces)",
	"swiftVersionOutput":        "a once over the environment, which restore arms afresh with it (armOnces)",
	"environmentLock":           "the lock capture and restore hold over environment, which holds nothing to restore",
	"afterBuild":                "set by a test on an invocation of its own (inProcessRun.afterBuild), never on testInvocation",
	"afterSettings":             "set as afterBuild is, by a test on an invocation of its own (inProcessRun.afterSettings)",
	"libraryParses": "set on the invocation a test's run in process makes for itself (runRequestForTest), never on " +
		"testInvocation, and what it shares is the same parse for every run",
	"stdinCheckers": "set by a batch on the invocations of its records alone, which no test's in-process run is, and " +
		"each of those is made afresh",
	"listener": "watched only for a request that hands StopUnheard, which main's alone does, and settled only by a " +
		"run handed a verdict descriptor, which a test hands an invocation it makes afresh",
	"stdinShared": "set by a batch on the invocations of its records alone, which no test's in-process run is",
	"tableWaits": "how long the run waited for its cache directories' locks, and no in-process run of " +
		"testInvocation's waits for one: a test that holds a lock runs an invocation of its own",
	"progress": "made with the invocation over the stderr it was handed; testInvocation's runs share it as they " +
		"shared dispatch.Report, each run that resolves a Swift binary setting its verbosity first",
}

// packageSeams is each package-level variable of this package's own code that only tests write, swapping it on
// purpose, and how each such test restores it. A seam is never run state: no function body outside a test writes it.
var packageSeams = map[string]string{
	"newIgnoreScope":                "discovery's tests swap it with neverDescended, and put both back with test.Cleanup",
	"neverDescended":                "discovery's tests swap it with newIgnoreScope, and put both back with test.Cleanup",
	"parallelFormatWorkers":         "the fix tests set a width of format workers, and put it back by defer",
	"swiftBinaryPlatform":           "the Swift binary tests name a platform, and put it back with test.Cleanup",
	"resolveDevelopmentSwiftBinary": "the program build test swaps the resolver, and puts it back with test.Cleanup",
	"runStdinFilesInvocation":       "the stdin files test wraps how a record is run, and puts it back with test.Cleanup",
}

// packageStateFile is the file that declares packageState, whose capture and restore the guard reads.
const packageStateFile = "package_state_test.go"

// failedImporter refuses every import, so the guard type-checks this package's own files and reads no other: the
// checker resolves which name a write reaches by scope, which needs no other package, and an imported name it
// cannot type stays an import, never a package-level variable of this one.
type failedImporter struct{}

// Import refuses path.
func (failedImporter) Import(path string) (*types.Package, error) {
	return nil, errors.New("the guard reads no package but this one: " + path)
}

// parsedPackage is every .go file in the directory the test runs in, this package's own and nothing else: its code
// for every platform, since a file built only for another platform writes state there, and its tests, whose writes
// tell a seam.
func parsedPackage(test *testing.T, fileSet *token.FileSet) []*ast.File {
	test.Helper()
	entries, readError := os.ReadDir(".")
	if readError != nil {
		test.Fatal(readError)
	}
	var files []*ast.File
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") {
			continue
		}
		file, parseError := parser.ParseFile(fileSet, entry.Name(), nil, parser.SkipObjectResolution)
		if parseError != nil {
			test.Fatal(parseError)
		}
		files = append(files, file)
	}
	return files
}

// isTestFile reports whether position is in one of the package's test files.
func isTestFile(fileSet *token.FileSet, position token.Pos) bool {
	return strings.HasSuffix(fileSet.Position(position).Filename, "_test.go")
}

// checkedPackage type-checks files with no import resolved, keeping what the checker could resolve. Its errors, every
// imported name and every platform's second declaration of a name, are expected, and dropped.
func checkedPackage(fileSet *token.FileSet, files []*ast.File) (*types.Package, *types.Info) {
	information := &types.Info{
		Uses:       map[*ast.Ident]types.Object{},
		Defs:       map[*ast.Ident]types.Object{},
		Types:      map[ast.Expr]types.TypeAndValue{},
		Selections: map[*ast.SelectorExpr]*types.Selection{},
	}
	configuration := types.Config{Importer: failedImporter{}, Error: func(error) {
		// Dropped: an Error function keeps the checker going past the first error, and each is one named above.
	}}
	// Ignored: every error is the expected one the comment above names, and the information holds what resolved.
	checked, _ := configuration.Check("main", fileSet, files, information)
	return checked, information
}

// importedMethodCall is the hand's decision on one method call the guard cannot see into.
type importedMethodCall struct {
	// writes is whether the call writes the variable it is made on.
	writes bool
	// why is the method's receiver, which decides it.
	why string
}

// onceDoWrites is why a sync.Once's Do writes the once it is called on.
const onceDoWrites = "sync.Once's Do has a pointer receiver and marks the once done"

// importedMethodCalls is each method call on a package-level variable, or on a local holding a reference into one,
// whose method the guard cannot see, since its receiver's type is another package's and the guard imports none, keyed
// `variable.Method` by the package-level variable the call reaches, as the type checker resolves it, never by what
// the call's receiver is named. Each says from the method's receiver whether the call writes the variable, and one
// that does counts as a write like any other. A key whose variable is no package-level variable of the package's
// code fails, so an exemption cannot name what the guard never resolves.
var importedMethodCalls = map[string]importedMethodCall{
	"readinessLoaded.Do":        {writes: true, why: onceDoWrites},
	"memoryPolicyApplied.Store": {writes: true, why: "atomic.Bool's Store sets the flag, once, from ApplyMemoryPolicy"},
	"memoryPolicyApplied.Load":  {writes: false, why: "atomic.Bool's Load only reads the flag"},
	"memoryCollecting.Store":    {writes: true, why: "atomic.Bool's Store sets the flag, from collectForManyRecords"},
	"memoryCollecting.Load":     {writes: false, why: "atomic.Bool's Load only reads the flag"},
	"memoryLiftedRoom.Store":    {writes: true, why: "atomic.Uint64's Store sets the room, in a test's cleanup"},
	"memoryLiftedRoom.Swap":     {writes: true, why: "atomic.Uint64's Swap sets the room, from memoryPolicy.choose"},
	"memoryLiftedRoom.Load":     {writes: false, why: "atomic.Uint64's Load only reads the room"},
	"memoryHighestRoom.Store":   {writes: true, why: "atomic.Uint64's Store sets the room, from memoryPolicy.choose"},
	"memoryHighestRoom.Load":    {writes: false, why: "atomic.Uint64's Load only reads the room"},
	"globalMemoryStatus.Call": {writes: true, why: "syscall.LazyProc's Call has a pointer receiver, and finds the " +
		"procedure into it the first time"},
}

// onceMakers are the functions of package sync that make a function holding a once: its first call runs the
// function handed to it and keeps the answer, and every later call returns that.
var onceMakers = []string{"OnceFunc", "OnceValue", "OnceValues"}

// onceMadeVariablesOf is each package-level variable files declare whose initializer is a call of one of onceMakers
// in package sync, the package resolved by the type checker from the file's import rather than by the name it is
// imported under.
func onceMadeVariablesOf(files []*ast.File, information *types.Info) map[*types.Var]bool {
	made := map[*types.Var]bool{}
	for _, file := range files {
		for _, declaration := range file.Decls {
			general, isGeneral := declaration.(*ast.GenDecl)
			if !isGeneral || general.Tok != token.VAR {
				continue
			}
			for _, spec := range general.Specs {
				value, isValue := spec.(*ast.ValueSpec)
				if !isValue || len(value.Names) != len(value.Values) {
					continue
				}
				for index, initializer := range value.Values {
					call, isCall := ast.Unparen(initializer).(*ast.CallExpr)
					if !isCall {
						continue
					}
					maker, isSelector := ast.Unparen(call.Fun).(*ast.SelectorExpr)
					if !isSelector || !slices.Contains(onceMakers, maker.Sel.Name) {
						continue
					}
					holder, isIdentifier := maker.X.(*ast.Ident)
					if !isIdentifier {
						continue
					}
					imported, isImport := information.Uses[holder].(*types.PkgName)
					variable, isVariable := information.Defs[value.Names[index]].(*types.Var)
					if isImport && imported.Imported().Path() == "sync" && isVariable {
						made[variable] = true
					}
				}
			}
		}
	}
	return made
}

// variableWrites is where function bodies write one package-level variable, in the package's own code and in its
// tests.
type variableWrites struct {
	fromCode  []string
	fromTests []string
}

// packageVariableWritesOf is each package-level variable of checked's own code that a function body in files writes,
// by name, and each method call on one that the guard cannot see into, by its selector, with where each is made. A
// write is an assignment, an increment or decrement, a range assigning, or the address taken, each reaching through
// its fields and elements too; a sort, slices, maps or builtin call that writes in place what it is handed; and a
// method called on it whose receiver is a pointer, which takes its address, or a slice or map; a send on it; and a
// call of a function a sync once made (onceMadeVariablesOf), whose hidden once the first call writes. Each reaches the
// variable directly or through a local holding a reference into it (findAliases), which a write must reach through
// to land in the variable. A package-level initializer writes nothing, but a function literal inside one is a
// function body like any other.
//
// What the guard does not follow: a variable handed to a function of this package that writes it, a reference into
// one returned and written by the caller, a method value taken from an imported type, and a value receiver that
// writes through a pointer, slice or map field of its struct.
func packageVariableWritesOf(
	fileSet *token.FileSet,
	files []*ast.File,
	checked *types.Package,
	information *types.Info,
) (map[string]variableWrites, map[string][]string) {
	reader := &writeReader{fileSet: fileSet, checked: checked, information: information,
		aliases: map[*types.Var]*types.Var{}}
	reader.findAliases(files)
	onceMade := onceMadeVariablesOf(files, information)
	writes := map[string]variableWrites{}
	undecided := map[string][]string{}
	note := func(variable *types.Var, at ast.Node) {
		written := writes[variable.Name()]
		position := fileSet.Position(at.Pos()).String()
		if isTestFile(fileSet, at.Pos()) {
			written.fromTests = append(written.fromTests, position)
		} else {
			written.fromCode = append(written.fromCode, position)
		}
		writes[variable.Name()] = written
	}
	// record notes a write to location, which through an aliasing local lands in the variable only when it reaches
	// memory the local shares.
	record := func(location ast.Expr) {
		if variable, shared := reader.rootOf(location); variable != nil && shared {
			note(variable, location)
		}
	}
	// recordHanded notes a write into what operand holds, which an aliasing local shares by being one.
	recordHanded := func(operand ast.Expr) {
		if variable, _ := reader.rootOf(operand); variable != nil {
			note(variable, operand)
		}
	}
	inspectBody := func(body *ast.BlockStmt) {
		ast.Inspect(body, func(node ast.Node) bool {
			switch typed := node.(type) {
			case *ast.AssignStmt:
				// A short declaration declares its new names and assigns its old ones, which are locals of the
				// same scope, never a package-level variable.
				if typed.Tok != token.DEFINE {
					for _, written := range typed.Lhs {
						record(written)
					}
				}
			case *ast.IncDecStmt:
				record(typed.X)
			case *ast.RangeStmt:
				if typed.Tok == token.ASSIGN {
					for _, written := range []ast.Expr{typed.Key, typed.Value} {
						if written != nil {
							record(written)
						}
					}
				}
			case *ast.UnaryExpr:
				if typed.Op == token.AND {
					record(typed)
				}
			case *ast.SendStmt:
				recordHanded(typed.Chan)
			case *ast.CallExpr:
				// A function a once made holds the once's state, which its first call writes.
				if called, isIdentifier := ast.Unparen(typed.Fun).(*ast.Ident); isIdentifier {
					if variable := reader.packageVariableOf(called); variable != nil && onceMade[variable] {
						note(variable, typed)
					}
				}
				if reader.mutatingCallee(typed) && len(typed.Args) > 0 {
					handed := typed.Args[0]
					// sort.Sort and sort.Stable are handed the slice inside a conversion the guard may not see.
					if conversion, isCall := handed.(*ast.CallExpr); isCall && len(conversion.Args) == 1 {
						handed = conversion.Args[0]
					}
					recordHanded(handed)
				}
				if selector, isSelector := ast.Unparen(typed.Fun).(*ast.SelectorExpr); isSelector {
					if _, decided := reader.methodWrites(selector); !decided {
						if variable, _ := reader.rootOf(selector.X); variable != nil {
							key := variable.Name() + "." + selector.Sel.Name
							undecided[key] = append(undecided[key], fileSet.Position(selector.Pos()).String())
							if importedMethodCalls[key].writes {
								note(variable, selector)
							}
						}
					}
				}
			case *ast.SelectorExpr:
				// A method call or method value: either takes the receiver as the method declares it.
				if writes, _ := reader.methodWrites(typed); writes {
					recordHanded(typed.X)
				}
			}
			return true
		})
	}
	for _, file := range files {
		ast.Inspect(file, func(node ast.Node) bool {
			switch typed := node.(type) {
			case *ast.FuncDecl:
				if typed.Body != nil {
					inspectBody(typed.Body)
				}
				return false
			case *ast.FuncLit:
				inspectBody(typed.Body)
				return false
			}
			return true
		})
	}
	return writes, undecided
}

// stateFunctionNamed is the declaration of the function or method name in packageStateFile, one of files, or nil.
func stateFunctionNamed(fileSet *token.FileSet, files []*ast.File, name string) *ast.FuncDecl {
	for _, file := range files {
		if fileSet.Position(file.Package).Filename != packageStateFile {
			continue
		}
		for _, declaration := range file.Decls {
			if function, isFunction := declaration.(*ast.FuncDecl); isFunction && function.Name.Name == name {
				return function
			}
		}
	}
	return nil
}

// invocationFieldsOf is the name of each field cohereInvocation, declared in checked, holds.
func invocationFieldsOf(test *testing.T, checked *types.Package) []string {
	test.Helper()
	declared := checked.Scope().Lookup("cohereInvocation")
	if declared == nil {
		test.Fatal("this package declares no cohereInvocation")
	}
	structure, isStructure := declared.Type().Underlying().(*types.Struct)
	if !isStructure {
		test.Fatalf("cohereInvocation is a %s, not a struct", declared.Type().Underlying())
	}
	var names []string
	for index := range structure.NumFields() {
		names = append(names, structure.Field(index).Name())
	}
	return names
}

// invocationFieldsIn is each field of cohereInvocation, one of fields, that a selector under node names on a variable
// holding one, but for a field a method is called on, or, when assignedOnly, that an assignment under node writes so,
// sorted, once each.
func invocationFieldsIn(information *types.Info, fields []string, node ast.Node, assignedOnly bool) []string {
	var names []string
	// A field a method is called on, as capture and restore lock environmentLock, is held, not read or put back.
	receivers := map[ast.Expr]bool{}
	ast.Inspect(node, func(current ast.Node) bool {
		if call, isCall := current.(*ast.CallExpr); isCall {
			if method, isSelector := call.Fun.(*ast.SelectorExpr); isSelector {
				receivers[method.X] = true
			}
		}
		return true
	})
	ast.Inspect(node, func(current ast.Node) bool {
		var candidates []ast.Expr
		switch typed := current.(type) {
		case *ast.AssignStmt:
			candidates = typed.Lhs
		case *ast.SelectorExpr:
			if !assignedOnly && !receivers[typed] {
				candidates = []ast.Expr{typed}
			}
		}
		for _, candidate := range candidates {
			selector, isSelector := candidate.(*ast.SelectorExpr)
			if !isSelector {
				continue
			}
			holder, isIdentifier := selector.X.(*ast.Ident)
			if !isIdentifier {
				continue
			}
			held, isVariable := information.Uses[holder].(*types.Var)
			field, isField := information.Uses[selector.Sel].(*types.Var)
			if isVariable && isInvocation(held.Type()) && isField && field.IsField() &&
				slices.Contains(fields, field.Name()) {
				names = append(names, field.Name())
			}
		}
		return true
	})
	slices.Sort(names)
	return slices.Compact(names)
}

// restoredFromElsewhere is each assignment in restore of a field of cohereInvocation, one of fields, from anything but
// the same field of the state restore is called on, as a sentence saying so. A restore that assigns
// `testInvocation.summaryWritten = true` names the field and puts back nothing.
func restoredFromElsewhere(information *types.Info, fields []string, restore *ast.FuncDecl) []string {
	if restore.Recv == nil || len(restore.Recv.List) != 1 || len(restore.Recv.List[0].Names) != 1 {
		return []string{"restore has no one named receiver to put each field back from"}
	}
	state := restore.Recv.List[0].Names[0].Name
	var mismatches []string
	ast.Inspect(restore.Body, func(node ast.Node) bool {
		assignment, isAssignment := node.(*ast.AssignStmt)
		if !isAssignment {
			return true
		}
		for index, written := range assignment.Lhs {
			field := invocationFieldsIn(information, fields, written, false)
			if len(field) != 1 {
				continue
			}
			value, fromState := "a call's results", false
			if len(assignment.Rhs) == len(assignment.Lhs) {
				value = types.ExprString(assignment.Rhs[index])
				if selector, isSelector := assignment.Rhs[index].(*ast.SelectorExpr); isSelector {
					holder, isIdentifier := selector.X.(*ast.Ident)
					fromState = isIdentifier && holder.Name == state && selector.Sel.Name == field[0]
				}
			}
			if !fromState {
				mismatches = append(mismatches, fmt.Sprintf("restore assigns testInvocation.%s from %s, not %s.%s",
					field[0], value, state, field[0]))
			}
		}
		return true
	})
	return mismatches
}

// isInvocation reports whether selected is cohereInvocation or a pointer to it.
func isInvocation(selected types.Type) bool {
	held := selected
	if pointer, isPointer := selected.(*types.Pointer); isPointer {
		held = pointer.Elem()
	}
	named, isNamed := held.(*types.Named)
	return isNamed && named.Obj().Name() == "cohereInvocation"
}

// A run's state is a field of cohereInvocation (#5e6zvke), and every field is one packageState captures from
// testInvocation and restores, or one invocationStateLeftOut names with why no test restores it (#9b9d4x3), so a new
// field cannot leak from one serial test into the parallel ones without the guard going red. Every package-level
// variable this package's own code writes from a function body is one packageStateLeftOut names with why it is not
// run state, so state a run writes cannot go back to the package without the guard going red either. Every other
// package-level variable a test writes is a seam packageSeams names, which the package's own code never writes. Each
// list holds only names that still are fields, or package-level variables written so, so none goes stale, and
// packageState's restore assigns each field its capture reads. The guard reads this package's own files and nothing
// else, so the test cache keys on what it read (#0zdyk51).
func TestEveryPackageVariableARunWritesIsRestoredOrLeftOutForAReason(test *testing.T) {
	test.Parallel()

	fileSet := token.NewFileSet()
	files := parsedPackage(test, fileSet)
	checked, information := checkedPackage(fileSet, files)
	writes, undecided := packageVariableWritesOf(fileSet, files, checked, information)
	fields := invocationFieldsOf(test, checked)

	capture := stateFunctionNamed(fileSet, files, "capturePackageState")
	restore := stateFunctionNamed(fileSet, files, "restore")
	if capture == nil || restore == nil {
		test.Fatalf("%s declares no capturePackageState or no restore", packageStateFile)
	}
	captured := invocationFieldsIn(information, fields, capture.Body, false)
	restored := invocationFieldsIn(information, fields, restore.Body, true)
	if !slices.Equal(captured, restored) {
		test.Errorf("capturePackageState reads %v, and restore assigns %v", captured, restored)
	}
	for _, mismatch := range restoredFromElsewhere(information, fields, restore) {
		test.Error(mismatch)
	}

	for _, field := range fields {
		_, isLeftOut := invocationStateLeftOut[field]
		isCaptured := slices.Contains(captured, field)
		switch {
		case !isCaptured && !isLeftOut:
			test.Errorf("cohereInvocation's %s is run state, which packageState neither captures nor "+
				"invocationStateLeftOut names", field)
		case isCaptured && isLeftOut:
			test.Errorf("cohereInvocation's %s is captured in packageState and named in invocationStateLeftOut; "+
				"keep one", field)
		}
	}
	for field := range invocationStateLeftOut {
		if !slices.Contains(fields, field) {
			test.Errorf("invocationStateLeftOut names %s, which is no field of cohereInvocation", field)
		}
	}

	for name, written := range writes {
		_, isLeftOut := packageStateLeftOut[name]
		_, isSeam := packageSeams[name]
		switch {
		case len(written.fromCode) > 0 && !isLeftOut:
			test.Errorf("%s is a package-level variable written at %v, which is run state for cohereInvocation, or "+
				"one packageStateLeftOut names with why it is not", name, written.fromCode)
		case len(written.fromCode) == 0 && !isLeftOut && !isSeam:
			test.Errorf("%s is a package-level variable only tests write, at %v, which packageSeams does not name",
				name, written.fromTests)
		}
	}
	for call, positions := range undecided {
		if _, isDecided := importedMethodCalls[call]; !isDecided {
			test.Errorf("%s, at %v, calls a method the guard cannot see on a package-level variable: say in "+
				"importedMethodCalls whether its receiver writes it", call, positions)
		}
	}
	for call := range importedMethodCalls {
		if len(undecided[call]) == 0 {
			test.Errorf("importedMethodCalls names %s, which no function body calls on a package-level variable", call)
		}
		root, _, _ := strings.Cut(call, ".")
		declared, isVariable := checked.Scope().Lookup(root).(*types.Var)
		if !isVariable || isTestFile(fileSet, declared.Pos()) {
			test.Errorf("importedMethodCalls names %s, whose root %s is no package-level variable of this package's "+
				"code, so the call it exempts is not the one it names", call, root)
		}
	}
	for name := range packageStateLeftOut {
		if len(writes[name].fromCode) == 0 {
			test.Errorf("packageStateLeftOut names %s, which no function body of this package's code writes", name)
		}
	}
	for name := range packageSeams {
		switch {
		case len(writes[name].fromCode) > 0:
			test.Errorf("packageSeams names %s, which this package's code writes at %v: it is run state",
				name, writes[name].fromCode)
		case len(writes[name].fromTests) == 0:
			test.Errorf("packageSeams names %s, which no test writes as a package-level variable", name)
		}
	}
}
