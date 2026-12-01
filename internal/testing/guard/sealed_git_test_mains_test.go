package guard

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/build_inputs"
	"github.com/system-inc/cohere/modules/go_listing"
)

// goLanguageProject is the package whose `git ls-files` at a go.work's root (gitlink.go) is cohere-go's git child.
const goLanguageProject = "github.com/system-inc/cohere/internal/go_language/project"

// sealedGitPackage is the seal every TestMain here calls.
const sealedGitPackage = "github.com/system-inc/cohere/internal/testing/sealed_git"

// Every test package whose test binary links internal/go_language/project calls sealed_git.Seal from its TestMain
// (#wdmpaxs). The project's `git ls-files` sets no environment of its own, so a test that reaches it, in process or
// through a cohere child, runs a git that reads whatever the test process inherited: the machine's global and system
// git configuration, which sign, hook and ignore as the person set them.
//
// Which packages link it is go list's answer, every test binary of the module and what it links, so a package that
// comes to reach the project through load, the pipeline or the run in internal/front_door is judged without an edit
// here. Only those packages' test files are read, as syntax: the seal is a call of Seal, through whatever name the file
// imports sealed_git as, anywhere in the body of a TestMain declared with no receiver. A listing that judged no
// internal/go_language, whose TestMain sealed git first, read nothing.
func TestEveryTestBinaryLinkingTheProjectSealsGit(test *testing.T) {
	test.Parallel()
	module, absolutePathError := filepath.Abs(filepath.Join("..", "..", ".."))
	if absolutePathError != nil {
		test.Fatal(absolutePathError)
	}
	judged := testPackagesLinking(test, module, goLanguageProject)
	if !slices.ContainsFunc(judged, func(listed go_listing.Package) bool {
		return listed.ImportPath == "github.com/system-inc/cohere/internal/go_language"
	}) {
		test.Fatalf("go list names %d test binaries linking %s and internal/go_language is not among them, so the "+
			"listing read nothing", len(judged), goLanguageProject)
	}
	for _, listed := range judged {
		sealed := false
		for _, name := range slices.Concat(listed.TestGoFiles, listed.XTestGoFiles) {
			fileSet := token.NewFileSet()
			file, parseError := parser.ParseFile(fileSet, listed.Path(name), nil, parser.SkipObjectResolution)
			if parseError != nil {
				test.Fatal(parseError)
			}
			sealed = sealed || testMainSealsGit(file)
		}
		if !sealed {
			test.Errorf("%s's test binary links %s, whose git child reads the machine's git configuration unless "+
				"the test process seals it: call sealed_git.Seal from the package's TestMain, giving it one "+
				"(`os.Exit(suite.Run())` after the call) if it has none", listed.ImportPath, goLanguageProject)
		}
	}
}

// The seal is read as a call of Seal through any name sealed_git is imported as, in a statement of a TestMain with no
// receiver before the one that runs the tests; a call in another function, a method named TestMain, another package's
// Seal, one after Run or beside it, and one inside a function literal are not one.
func TestTheGitSealGuardReadsEachSpellingOfTheCall(test *testing.T) {
	test.Parallel()
	for _, each := range []struct {
		name   string
		source string
		sealed bool
	}{
		{name: "the package's own name", sealed: true, source: `package planted
import ("os"; "testing"; "github.com/system-inc/cohere/internal/testing/sealed_git")
func TestMain(suite *testing.M) {
	if sealError := sealed_git.Seal(); sealError != nil { panic(sealError) }
	os.Exit(suite.Run())
}`},
		{name: "a name of the file's own", sealed: true, source: `package planted
import ("testing"; seal "github.com/system-inc/cohere/internal/testing/sealed_git")
func TestMain(suite *testing.M) { _ = seal.Seal(); suite.Run() }`},
		{name: "another function", source: `package planted
import ("testing"; "github.com/system-inc/cohere/internal/testing/sealed_git")
func TestMain(suite *testing.M) { suite.Run() }
func helper() { _ = sealed_git.Seal() }`},
		{name: "a method named TestMain", source: `package planted
import ("testing"; "github.com/system-inc/cohere/internal/testing/sealed_git")
type holder struct{}
func (holder) TestMain(suite *testing.M) { _ = sealed_git.Seal() }`},
		{name: "another package's Seal", source: `package planted
import ("testing"; sealed_git "example.com/other")
func TestMain(suite *testing.M) { _ = sealed_git.Seal() }`},
		{name: "after Run", source: `package planted
import ("os"; "testing"; "github.com/system-inc/cohere/internal/testing/sealed_git")
func TestMain(suite *testing.M) {
	code := suite.Run()
	_ = sealed_git.Seal()
	os.Exit(code)
}`},
		{name: "in the statement that runs the tests", source: `package planted
import ("os"; "testing"; "github.com/system-inc/cohere/internal/testing/sealed_git")
func TestMain(suite *testing.M) { os.Exit(max(suite.Run(), len(sealed_git.Seal().Error()))) }`},
		{name: "inside a function literal never called", source: `package planted
import ("os"; "testing"; "github.com/system-inc/cohere/internal/testing/sealed_git")
func TestMain(suite *testing.M) {
	seal := func() { _ = sealed_git.Seal() }
	_ = seal
	os.Exit(suite.Run())
}`},
		{name: "no TestMain", source: `package planted
import ("testing"; "github.com/system-inc/cohere/internal/testing/sealed_git")
func TestSomething(test *testing.T) { _ = sealed_git.Seal() }`},
	} {
		file, parseError := parser.ParseFile(token.NewFileSet(), "planted_test.go", each.source,
			parser.SkipObjectResolution)
		if parseError != nil {
			test.Fatalf("%s: %v", each.name, parseError)
		}
		if sealed := testMainSealsGit(file); sealed != each.sealed {
			test.Errorf("%s: read as sealed %t, want %t", each.name, sealed, each.sealed)
		}
	}
}

// testPackagesLinking is every package of the module at root whose test binary links target, as go list's plain
// listing of it, with its directory and test files, from one go list run whose inputs are recorded so Go's test cache
// keys the result on every file the listing reads.
func testPackagesLinking(test *testing.T, root string, target string) []go_listing.Package {
	test.Helper()
	build_inputs.Record(test, root, "-test", "./...")
	arguments, argumentsError := go_listing.Arguments(go_listing.Request{
		Tests: true,
		// A worktree's VCS state can't be read in every checkout, and listing what links needs none of it.
		WithoutVersionControl: true,
		Fields:                []string{"ImportPath", "Name", "ForTest", "Dir", "TestGoFiles", "XTestGoFiles", "Deps"},
		Patterns:              []string{"./..."},
	})
	if argumentsError != nil {
		test.Fatal(argumentsError)
	}
	command := exec.Command("go", arguments...)
	command.Dir = root
	listed, listError := go_listing.Run(command)
	if listError != nil {
		test.Fatal(listError)
	}
	// A test main's Deps are everything its binary links, the package's own tests and their imports included, and
	// target among them may be its test variant, "target [p.test]", when the tests are target's own or import it.
	isTarget := func(dependency string) bool {
		owner, _, _ := strings.Cut(dependency, " ")
		return owner == target
	}
	linking := map[string]bool{}
	for _, each := range listed {
		if each.IsTestMain() && slices.ContainsFunc(each.Deps, isTarget) {
			linking[strings.TrimSuffix(each.ImportPath, ".test")] = true
		}
	}
	packages := []go_listing.Package{}
	for _, each := range listed {
		if linking[each.ImportPath] {
			packages = append(packages, each)
		}
	}
	return packages
}

// testMainSealsGit reports whether file declares a TestMain, with no receiver, whose body calls sealed_git's Seal in a
// statement before the first that calls its `*testing.M`'s Run: a Seal after Run, or in the same statement, runs once
// the tests have, and one inside a function literal runs only if the literal is called, so neither is read as one.
// A TestMain that calls Run only through a helper of its own is read by its Seal alone.
func testMainSealsGit(file *ast.File) bool {
	sealedGitNames := importNames(file, sealedGitPackage)
	for _, declaration := range file.Decls {
		function, isFunction := declaration.(*ast.FuncDecl)
		if !isFunction || function.Recv != nil || function.Name.Name != "TestMain" || function.Body == nil {
			continue
		}
		suite := ""
		if parameters := function.Type.Params.List; len(parameters) == 1 && len(parameters[0].Names) == 1 {
			suite = parameters[0].Names[0].Name
		}
		for _, statement := range function.Body.List {
			seals, runs := statementCalls(statement, func(call *ast.CallExpr) bool {
				return isPackageCall(call, sealedGitNames, "Seal")
			}), statementCalls(statement, func(call *ast.CallExpr) bool {
				return suite != "" && isPackageCall(call, map[string]bool{suite: true}, "Run")
			})
			if runs {
				break
			}
			if seals {
				return true
			}
		}
	}
	return false
}

// statementCalls reports whether statement makes a call matching is when it runs, never looking inside a function
// literal, whose body runs only when something calls it.
func statementCalls(statement ast.Stmt, is func(*ast.CallExpr) bool) bool {
	found := false
	ast.Inspect(statement, func(node ast.Node) bool {
		if _, isLiteral := node.(*ast.FuncLit); isLiteral || found {
			return false
		}
		if call, isCall := node.(*ast.CallExpr); isCall && is(call) {
			found = true
		}
		return !found
	})
	return found
}
