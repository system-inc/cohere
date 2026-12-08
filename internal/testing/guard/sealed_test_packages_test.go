package guard

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// ownGoCacheImportPath is the seal's import path, whose Seal every test package's TestMain calls.
const ownGoCacheImportPath = "github.com/system-inc/cohere/internal/testing/own_go_cache"

// sealedTestDirectoriesFloor is fewer sealed test directories than the module holds, so a walk that reads fewer read
// too little to judge: the module held 465 when the guard was written.
const sealedTestDirectoriesFloor = 400

// sealedTestDirectoriesWitnesses are directories the walk must judge, or it read the wrong tree: build_dependence,
// whose fixture builds once copied the environment at init and failed every test under a planted `GOCACHEPROG`, and
// own_go_cache, which calls its own Seal bare.
var sealedTestDirectoriesWitnesses = []string{"internal/go_language/build_dependence", "internal/testing/own_go_cache"}

// Every test package of the module seals the machine's Go configuration away before its tests run, since a test never
// reads the machine's configuration (#v0ncj77): its TestMain calls own_go_cache.Seal before it runs the suite, so no
// go command a test starts reads a runner's cache program, the person's `GOFLAGS` or the account's go env file. With
// a runner's program inherited, every go command a test starts is served through it or fails when it can't start.
// There is no list of exceptions, so a test package added without the seal is refused here rather than on a runner.
//
// Read from the syntax alone (unsealedTestMains): every directory holding test files, outside libraries/, modules/,
// testdata and dot directories, and any module of its own, declares exactly one TestMain among them, and a statement
// of its body calls Seal before the first that calls its suite's Run.
func TestEveryTestPackageSealsItsGoConfigurationBeforeItsTestsRun(test *testing.T) {
	test.Parallel()
	root, absolutePathError := filepath.Abs(filepath.Join("..", "..", ".."))
	if absolutePathError != nil {
		test.Fatal(absolutePathError)
	}
	sealed, refusals, readError := unsealedTestMains(root)
	if readError != nil {
		test.Fatal(readError)
	}
	for _, refusal := range refusals {
		test.Errorf("%s: its tests would run with the machine's Go configuration, a runner's cache program among it; "+
			"give the package a TestMain that calls own_go_cache.Seal before `os.Exit(suite.Run())`", refusal)
	}
	if len(sealed) < sealedTestDirectoriesFloor {
		test.Fatalf("read %d sealed test directories under %s, want at least %d", len(sealed), root,
			sealedTestDirectoriesFloor)
	}
	for _, witness := range sealedTestDirectoriesWitnesses {
		if !slices.Contains(sealed, witness) {
			test.Errorf("the walk under %s never read %s sealed, so it read the wrong tree", root, witness)
		}
	}
}

// No test package copies the process's environment at its init, a top-level variable's initializer or an init
// function, since those run before TestMain seals the process: the go commands the copy later feeds read the
// machine's cache program anyway. build_dependence's fixture builds did, and failed every test on Pupa under a planted
// `GOCACHEPROG` (#v0ncj77). A read of one named variable, os.Getenv, carries no Go configuration and is let be.
//
// Read from the syntax alone (environmentCopiesAtInit): a call of os.Environ, or of a function of the same package
// that makes one, followed through the package's functions it calls in turn, the package's test files and its own
// files read together, as a test file can call either.
func TestNoTestPackageCopiesTheEnvironmentBeforeItsTestMainSeals(test *testing.T) {
	test.Parallel()
	root, absolutePathError := filepath.Abs(filepath.Join("..", "..", ".."))
	if absolutePathError != nil {
		test.Fatal(absolutePathError)
	}
	read, refusals, readError := environmentCopiesAtInit(root)
	if readError != nil {
		test.Fatal(readError)
	}
	for _, refusal := range refusals {
		test.Errorf("%s: a copy made at init holds the machine's Go configuration the seal takes away; make it in "+
			"TestMain once own_go_cache.Seal has run, or in the test that uses it", refusal)
	}
	if len(read) < sealedTestDirectoriesFloor {
		test.Fatalf("read %d test directories under %s, want at least %d", len(read), root,
			sealedTestDirectoriesFloor)
	}
	for _, witness := range sealedTestDirectoriesWitnesses {
		if !slices.Contains(read, witness) {
			test.Errorf("the walk under %s never read %s, so it read the wrong tree", root, witness)
		}
	}
}

// Each fixture under testdata/seal_guard is a module root holding one test package, refused by the rule its name
// says, with the reason it says, and passed by the others: a fixture any rule reads wrong shows the rule's check is
// gone or misreads. The rule that TestMain removes the fixture copies (unremovedFixtureCopies) reads only a package
// with one TestMain, so no_test_main is the TestMain rule's alone.
func TestTheSealGuardReadsEachFixtureAsItsNameSays(test *testing.T) {
	test.Parallel()
	for _, each := range []struct {
		fixture string
		// testMain is the reason unsealedTestMains refuses the fixture for, empty when it passes it.
		testMain string
		// environment is where and how environmentCopiesAtInit refuses the fixture, empty when it passes it.
		environment string
		// copies is the reason unremovedFixtureCopies refuses the fixture for, empty when it passes it.
		copies string
	}{
		{fixture: "no_test_main", testMain: ".: no TestMain among its test files"},
		{fixture: "never_seals", testMain: ".: main_test.go:12: TestMain never calls own_go_cache.Seal"},
		{fixture: "seals_after_run", testMain: ".: main_test.go:13: TestMain calls own_go_cache.Seal only once"},
		{fixture: "sealed"},
		{
			fixture: "environment_in_var",
			environment: "environment_test.go:7: var fixtureEnvironment copies the process's environment at init, " +
				"calling os.Environ",
		},
		{
			fixture: "environment_through_helper",
			environment: "environment_test.go:5: var fixtureEnvironment copies the process's environment at init, " +
				"through fixtureBuild",
		},
		{
			fixture:     "environment_in_init",
			environment: "environment_test.go:9: init copies the process's environment at init, calling os.Environ",
		},
		{
			fixture: "environment_in_called_literal",
			environment: "environment_test.go:7: var fixtureEnvironment copies the process's environment at init, " +
				"calling os.Environ",
		},
		{fixture: "getenv_in_init"},
		{fixture: "environment_in_literal"},
		{fixture: "never_removes_copies", copies: ".: main_test.go:13: TestMain never calls fixture_copy.Remove"},
		{
			fixture: "removes_copies_before_run",
			copies: ".: main_test.go:13: TestMain calls fixture_copy.Remove only before the statement that runs " +
				"its tests",
		},
	} {
		root := filepath.Join("testdata", "seal_guard", each.fixture)
		_, testMainRefusals, testMainError := unsealedTestMains(root)
		if testMainError != nil {
			test.Fatalf("%s: %v", each.fixture, testMainError)
		}
		readsAsNamed(test, each.fixture, "the TestMain rule", testMainRefusals, each.testMain)
		_, environmentRefusals, environmentError := environmentCopiesAtInit(root)
		if environmentError != nil {
			test.Fatalf("%s: %v", each.fixture, environmentError)
		}
		readsAsNamed(test, each.fixture, "the environment rule", environmentRefusals, each.environment)
		_, copiesRefusals, copiesError := unremovedFixtureCopies(root)
		if copiesError != nil {
			test.Fatalf("%s: %v", each.fixture, copiesError)
		}
		readsAsNamed(test, each.fixture, "the fixture copies rule", copiesRefusals, each.copies)
	}
}

// readsAsNamed fails test unless rule refused fixture exactly once, with a refusal starting with want, or, with want
// empty, passed it.
func readsAsNamed(test *testing.T, fixture string, rule string, refusals []string, want string) {
	test.Helper()
	if want == "" {
		for _, refusal := range refusals {
			test.Errorf("%s: %s refused a fixture it should pass: %s", fixture, rule, refusal)
		}
		return
	}
	if len(refusals) != 1 || !strings.HasPrefix(refusals[0], want) {
		test.Errorf("%s: %s refused it %q, want once, starting %q", fixture, rule, refusals, want)
	}
}

// testDirectory is one directory of a module holding test files, every Go file in it read as syntax.
type testDirectory struct {
	// relative is the directory's path from the module's root, slash-separated, `.` for the root itself.
	relative string
	files    []testDirectoryFile
}

// testDirectoryFile is one Go file of a testDirectory, parsed under its path from the module's root.
type testDirectoryFile struct {
	syntax *ast.File
	test   bool
}

// readTestDirectories reads every directory of the module at root that holds test files, with each Go file in it, as
// go reads them: files whose name begins with `.` or `_` aren't the package's. libraries/ and modules/ hold modules
// of their own, and every directory holding a go.mod below root is one too; testdata and dot directories hold
// fixtures, caches and other trees, so none of them is read. Positions in files name each file from root.
func readTestDirectories(root string) (*token.FileSet, []testDirectory, error) {
	files := token.NewFileSet()
	directories := []testDirectory{}
	walkError := filepath.WalkDir(root, func(native string, entry fs.DirEntry, pathError error) error {
		if pathError != nil {
			return pathError
		}
		if !entry.IsDir() {
			return nil
		}
		relativeNative, relativeError := filepath.Rel(root, native)
		if relativeError != nil {
			return relativeError
		}
		relative := filepath.ToSlash(relativeNative)
		if relative != "." && (strings.HasPrefix(entry.Name(), ".") || entry.Name() == "testdata" ||
			relative == "libraries" || relative == "modules") {
			return filepath.SkipDir
		}
		entries, readDirectoryError := os.ReadDir(native)
		if readDirectoryError != nil {
			return readDirectoryError
		}
		if relative != "." && slices.ContainsFunc(entries, func(each fs.DirEntry) bool {
			return each.Name() == "go.mod" && !each.IsDir()
		}) {
			return filepath.SkipDir
		}
		if !slices.ContainsFunc(entries, func(each fs.DirEntry) bool {
			return !each.IsDir() && isPackageGoFile(each.Name()) && strings.HasSuffix(each.Name(), "_test.go")
		}) {
			return nil
		}
		directory := testDirectory{relative: relative}
		for _, each := range entries {
			if each.IsDir() || !isPackageGoFile(each.Name()) {
				continue
			}
			source, readError := os.ReadFile(filepath.Join(native, each.Name()))
			if readError != nil {
				return readError
			}
			parsed, parseError := parser.ParseFile(files, path.Join(relative, each.Name()), source,
				parser.SkipObjectResolution)
			if parseError != nil {
				return parseError
			}
			directory.files = append(directory.files,
				testDirectoryFile{syntax: parsed, test: strings.HasSuffix(each.Name(), "_test.go")})
		}
		directories = append(directories, directory)
		return nil
	})
	return files, directories, walkError
}

// isPackageGoFile reports whether a file named name is one of its directory's Go files, as go reads them.
func isPackageGoFile(name string) bool {
	return strings.HasSuffix(name, ".go") && !strings.HasPrefix(name, ".") && !strings.HasPrefix(name, "_")
}

// sealOrder is where a TestMain calls own_go_cache's Seal against the statement that runs its tests.
type sealOrder string

const (
	sealsBeforeRun sealOrder = "SealsBeforeRun"
	sealsAfterRun  sealOrder = "SealsAfterRun"
	neverSeals     sealOrder = "NeverSeals"
)

// unsealedTestMains reads every directory of the module at root holding test files (readTestDirectories), and returns
// the directories whose test files declare exactly one TestMain, with no receiver, that seals before its tests run,
// and a refusal naming each other directory and why.
func unsealedTestMains(root string) ([]string, []string, error) {
	files, directories, readError := readTestDirectories(root)
	if readError != nil {
		return nil, nil, readError
	}
	sealed := []string{}
	refusals := []string{}
	for _, directory := range directories {
		mains := []*ast.FuncDecl{}
		mainFiles := []*ast.File{}
		for _, file := range directory.files {
			if !file.test {
				continue
			}
			for _, declaration := range file.syntax.Decls {
				function, isFunction := declaration.(*ast.FuncDecl)
				if isFunction && function.Recv == nil && function.Name.Name == "TestMain" {
					mains = append(mains, function)
					mainFiles = append(mainFiles, file.syntax)
				}
			}
		}
		if len(mains) == 0 {
			refusals = append(refusals, directory.relative+": no TestMain among its test files")
			continue
		}
		if len(mains) > 1 {
			lines := []string{}
			for _, function := range mains {
				lines = append(lines, fileLine(files, function.Pos()))
			}
			refusals = append(refusals, fmt.Sprintf("%s: %d TestMain declarations among its test files, at %s",
				directory.relative, len(mains), strings.Join(lines, ", ")))
			continue
		}
		switch testMainSealOrder(mainFiles[0], mains[0]) {
		case sealsBeforeRun:
			sealed = append(sealed, directory.relative)
		case sealsAfterRun:
			refusals = append(refusals, fmt.Sprintf("%s: %s: TestMain calls own_go_cache.Seal only once a statement "+
				"has run its tests", directory.relative, fileLine(files, mains[0].Pos())))
		case neverSeals:
			refusals = append(refusals, fmt.Sprintf("%s: %s: TestMain never calls own_go_cache.Seal",
				directory.relative, fileLine(files, mains[0].Pos())))
		}
	}
	return sealed, refusals, nil
}

// testMainSealOrder reads where function, file's TestMain, calls own_go_cache's Seal, through any name file imports
// it as or bare inside own_go_cache itself, against the first statement of its body that calls its `*testing.M`'s
// Run: a Seal in that statement or after it runs once the tests have. A call inside a function literal runs only if
// the literal is called, so it isn't read as one (statementCalls). A TestMain that runs its tests only through a
// helper of its own is read by its Seal alone.
func testMainSealOrder(file *ast.File, function *ast.FuncDecl) sealOrder {
	if function.Body == nil {
		return neverSeals
	}
	ownGoCacheNames := importNames(file, ownGoCacheImportPath)
	isSeal := func(call *ast.CallExpr) bool {
		if identifier, isIdentifier := call.Fun.(*ast.Ident); isIdentifier {
			return file.Name.Name == ownGoCachePackage && identifier.Name == "Seal"
		}
		return isPackageCall(call, ownGoCacheNames, "Seal")
	}
	suite := ""
	if parameters := function.Type.Params.List; len(parameters) == 1 && len(parameters[0].Names) == 1 {
		suite = parameters[0].Names[0].Name
	}
	isRun := func(call *ast.CallExpr) bool {
		return suite != "" && isPackageCall(call, map[string]bool{suite: true}, "Run")
	}
	ran := false
	for _, statement := range function.Body.List {
		if statementCalls(statement, isRun) {
			ran = true
		}
		if statementCalls(statement, isSeal) {
			if ran {
				return sealsAfterRun
			}
			return sealsBeforeRun
		}
	}
	return neverSeals
}

// environmentCopiesAtInit reads every directory of the module at root holding test files (readTestDirectories), and
// returns them and a refusal naming each top-level variable whose initializer, and each init function whose body,
// copies the process's environment when the package initializes (packageEnvironmentCopies).
func environmentCopiesAtInit(root string) ([]string, []string, error) {
	files, directories, readError := readTestDirectories(root)
	if readError != nil {
		return nil, nil, readError
	}
	read := []string{}
	refusals := []string{}
	for _, directory := range directories {
		read = append(read, directory.relative)
		packages := map[string][]*ast.File{}
		for _, file := range directory.files {
			packages[file.syntax.Name.Name] = append(packages[file.syntax.Name.Name], file.syntax)
		}
		for _, name := range slices.Sorted(maps.Keys(packages)) {
			refusals = append(refusals, packageEnvironmentCopies(files, packages[name])...)
		}
	}
	return read, refusals, nil
}

// packageEnvironmentCopies is a refusal, by `file:line`, for each top-level variable of one package's files whose
// initializer, and each init function whose body, calls os.Environ, through any name its file imports os as, or a
// function of the package that does, followed through the package's functions each calls in turn. Only a plain call
// of a package-level function is followed, never a method. A function literal's body runs only when it's called, so
// one is read only where it's called as it's built (runningCalls).
func packageEnvironmentCopies(files *token.FileSet, syntax []*ast.File) []string {
	// Every function of the package by name, a name declared in more than one file, as under build constraints,
	// copying if any of its declarations does.
	type packageFunction struct {
		copiesDirectly bool
		calls          []string
	}
	functions := map[string][]packageFunction{}
	for _, file := range syntax {
		osNames := importNames(file, "os")
		for _, declaration := range file.Decls {
			function, isFunction := declaration.(*ast.FuncDecl)
			if !isFunction || function.Recv != nil || function.Name.Name == "init" || function.Body == nil {
				continue
			}
			read := packageFunction{}
			runningCalls(function.Body, func(call *ast.CallExpr) {
				read.copiesDirectly = read.copiesDirectly || isPackageCall(call, osNames, "Environ")
				if called := calledName(call); called != "" {
					read.calls = append(read.calls, called)
				}
			})
			functions[function.Name.Name] = append(functions[function.Name.Name], read)
		}
	}
	// The functions that copy, grown from those that copy directly by each function that calls one, until a pass
	// adds none, so a cycle of calls is read whole.
	copying := map[string]bool{}
	for grown := true; grown; {
		grown = false
		for name, declarations := range functions {
			if copying[name] {
				continue
			}
			for _, declaration := range declarations {
				if declaration.copiesDirectly || slices.ContainsFunc(declaration.calls, func(called string) bool {
					return copying[called]
				}) {
					copying[name] = true
					grown = true
					break
				}
			}
		}
	}
	refusals := []string{}
	for _, file := range syntax {
		osNames := importNames(file, "os")
		// copyIn says how running node copies the environment, empty when it doesn't.
		copyIn := func(node ast.Node) string {
			how := ""
			runningCalls(node, func(call *ast.CallExpr) {
				switch {
				case how != "":
				case isPackageCall(call, osNames, "Environ"):
					how = "calling os.Environ"
				case copying[calledName(call)]:
					how = "through " + calledName(call)
				}
			})
			return how
		}
		for _, declaration := range file.Decls {
			switch typed := declaration.(type) {
			case *ast.GenDecl:
				if typed.Tok != token.VAR {
					continue
				}
				for _, specification := range typed.Specs {
					variable, isVariable := specification.(*ast.ValueSpec)
					if !isVariable {
						continue
					}
					for _, value := range variable.Values {
						if how := copyIn(value); how != "" {
							refusals = append(refusals, fmt.Sprintf("%s: var %s copies the process's environment at "+
								"init, %s", fileLine(files, variable.Pos()), variable.Names[0].Name, how))
							break
						}
					}
				}
			case *ast.FuncDecl:
				if typed.Recv != nil || typed.Name.Name != "init" || typed.Body == nil {
					continue
				}
				if how := copyIn(typed.Body); how != "" {
					refusals = append(refusals, fmt.Sprintf("%s: init copies the process's environment at init, %s",
						fileLine(files, typed.Pos()), how))
				}
			}
		}
	}
	return refusals
}

// runningCalls visits every call running node makes, as written. A function literal's body is read only where the
// literal is called as it's built, `func() { ... }()`: one built and kept runs only when something calls it.
func runningCalls(node ast.Node, visit func(*ast.CallExpr)) {
	ast.Inspect(node, func(visited ast.Node) bool {
		switch typed := visited.(type) {
		case *ast.FuncLit:
			return false
		case *ast.CallExpr:
			visit(typed)
			if literal, isLiteral := ast.Unparen(typed.Fun).(*ast.FuncLit); isLiteral {
				runningCalls(literal.Body, visit)
			}
		}
		return true
	})
}

// calledName is the name call calls a plain function by, `helper()` or `helper[T]()`, and empty for any other call:
// a method, a function of another package, a function value an expression makes.
func calledName(call *ast.CallExpr) string {
	called := ast.Unparen(call.Fun)
	switch typed := called.(type) {
	case *ast.IndexExpr:
		called = typed.X
	case *ast.IndexListExpr:
		called = typed.X
	}
	if identifier, isIdentifier := called.(*ast.Ident); isIdentifier {
		return identifier.Name
	}
	return ""
}

// fileLine is position's `file:line`, its file named as it was parsed.
func fileLine(files *token.FileSet, position token.Pos) string {
	resolved := files.Position(position)
	return fmt.Sprintf("%s:%d", resolved.Filename, resolved.Line)
}
