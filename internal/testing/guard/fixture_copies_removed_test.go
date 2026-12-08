package guard

import (
	"fmt"
	"go/ast"
	"path/filepath"
	"slices"
	"testing"
)

// fixtureCopyImportPath is the package that copies fixtures outside the repository, whose Remove every test package's
// TestMain calls.
const fixtureCopyImportPath = "github.com/system-inc/cohere/internal/testing/fixture_copy"

// fixtureCopyPackage is that package's name, which its own TestMain calls Remove bare inside.
const fixtureCopyPackage = "fixture_copy"

// Every test package removes the fixture copies its process made once its tests have run: its TestMain calls
// fixture_copy.Remove in a statement after the first that calls its suite's Run. A copy sits under the temporary
// folder, write-protected, so one left behind outlives the run and is no use to the next. There is no list of the
// packages that copy, since any package's test can reach analysistest.TestData through a helper, so the rule holds
// for every test package and a package that comes to copy needs no edit here.
//
// Read from the syntax alone (unremovedFixtureCopies), over the same directories as the seal: a directory with no
// TestMain, or more than one, is the seal's rule to refuse, so only a directory with exactly one is read here.
func TestEveryTestPackageRemovesItsFixtureCopiesAfterItsTestsRun(test *testing.T) {
	test.Parallel()
	root, absolutePathError := filepath.Abs(filepath.Join("..", "..", ".."))
	if absolutePathError != nil {
		test.Fatal(absolutePathError)
	}
	removing, refusals, readError := unremovedFixtureCopies(root)
	if readError != nil {
		test.Fatal(readError)
	}
	for _, refusal := range refusals {
		test.Errorf("%s: its fixture copies would outlive the run under the temporary folder; call "+
			"fixture_copy.Remove after `code := suite.Run()`, writing its error and exiting 2 as the seal does",
			refusal)
	}
	if len(removing) < sealedTestDirectoriesFloor {
		test.Fatalf("read %d test directories removing their copies under %s, want at least %d", len(removing), root,
			sealedTestDirectoriesFloor)
	}
	for _, witness := range []string{"internal/go_language/rules/byte_slice_write_string",
		"internal/testing/fixture_copy"} {
		if !slices.Contains(removing, witness) {
			test.Errorf("the walk under %s never read %s removing its copies, so it read the wrong tree", root,
				witness)
		}
	}
}

// copiesRemoval is where a TestMain calls fixture_copy's Remove against the statement that runs its tests.
type copiesRemoval string

const (
	removesAfterRun  copiesRemoval = "RemovesAfterRun"
	removesBeforeRun copiesRemoval = "RemovesBeforeRun"
	neverRemoves     copiesRemoval = "NeverRemoves"
)

// unremovedFixtureCopies reads every directory of the module at root holding test files (readTestDirectories), and
// returns the directories whose one TestMain removes the fixture copies after its tests run, and a refusal naming
// each other directory with one TestMain and why.
func unremovedFixtureCopies(root string) ([]string, []string, error) {
	files, directories, readError := readTestDirectories(root)
	if readError != nil {
		return nil, nil, readError
	}
	removing := []string{}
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
		if len(mains) != 1 {
			continue
		}
		switch testMainCopiesRemoval(mainFiles[0], mains[0]) {
		case removesAfterRun:
			removing = append(removing, directory.relative)
		case removesBeforeRun:
			refusals = append(refusals, fmt.Sprintf("%s: %s: TestMain calls fixture_copy.Remove only before the "+
				"statement that runs its tests", directory.relative, fileLine(files, mains[0].Pos())))
		case neverRemoves:
			refusals = append(refusals, fmt.Sprintf("%s: %s: TestMain never calls fixture_copy.Remove",
				directory.relative, fileLine(files, mains[0].Pos())))
		}
	}
	return removing, refusals, nil
}

// testMainCopiesRemoval reads where function, file's TestMain, calls fixture_copy's Remove, through any name file
// imports it as or bare inside fixture_copy itself, against the first statement of its body that calls its
// `*testing.M`'s Run: a Remove in that statement or before it runs while tests may still copy, so only one in a later
// statement is read as after. A call inside a function literal runs only if the literal is called, so it isn't read
// as one (statementCalls). A TestMain that runs its tests only through a helper of its own is read by its Remove
// alone, as the seal's rule reads its Seal.
func testMainCopiesRemoval(file *ast.File, function *ast.FuncDecl) copiesRemoval {
	if function.Body == nil {
		return neverRemoves
	}
	fixtureCopyNames := importNames(file, fixtureCopyImportPath)
	isRemove := func(call *ast.CallExpr) bool {
		if identifier, isIdentifier := call.Fun.(*ast.Ident); isIdentifier {
			return file.Name.Name == fixtureCopyPackage && identifier.Name == "Remove"
		}
		return isPackageCall(call, fixtureCopyNames, "Remove")
	}
	suite := ""
	if parameters := function.Type.Params.List; len(parameters) == 1 && len(parameters[0].Names) == 1 {
		suite = parameters[0].Names[0].Name
	}
	isRun := func(call *ast.CallExpr) bool {
		return suite != "" && isPackageCall(call, map[string]bool{suite: true}, "Run")
	}
	runs := slices.ContainsFunc(function.Body.List, func(statement ast.Stmt) bool {
		return statementCalls(statement, isRun)
	})
	ran := false
	removal := neverRemoves
	for _, statement := range function.Body.List {
		removes := statementCalls(statement, isRemove)
		switch {
		case removes && (ran || !runs):
			return removesAfterRun
		case removes:
			removal = removesBeforeRun
		}
		ran = ran || statementCalls(statement, isRun)
	}
	return removal
}
