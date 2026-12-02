package load

import (
	"go/ast"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"golang.org/x/tools/go/packages"

	"github.com/system-inc/cohere/internal/go_language/load/load_testing"
	"github.com/system-inc/cohere/internal/testing/go_root"
)

// cgoFixtures are the cgo loads of load_testing.CgoFixtureFiles, written and loaded once per test binary. A project
// with cgo of its own has its cgo translated, so project is loaded with package "C" faked by the tests alone, to judge
// that load on the project's own cgo package too. linux is loaded for linux with cgo on, as the probe that settled the
// boundary loaded it. The tests share these loads and only read them, in parallel; none hands one to an analyzer,
// which lets a dependency's syntax and type information go once its last action has finished, and the tests that do
// live in load_analyzed with loads of their own.
var cgoFixtures struct {
	once    sync.Once
	root    string
	project *Loaded
	linux   *Loaded
	failure error
}

// loadedCgoFixtures writes and loads the cgo fixtures on first use and returns the root they were written under.
func loadedCgoFixtures(test *testing.T) string {
	test.Helper()

	cgoFixtures.once.Do(func() {
		cgoFixtures.root, cgoFixtures.failure = os.MkdirTemp("", "cohere-go-language-load-cgo-")
		if cgoFixtures.failure != nil {
			return
		}
		for name, contents := range load_testing.CgoFixtureFiles() {
			path := filepath.Join(cgoFixtures.root, filepath.FromSlash(name))
			if cgoFixtures.failure = os.MkdirAll(filepath.Dir(path), 0o755); cgoFixtures.failure != nil {
				return
			}
			if cgoFixtures.failure = os.WriteFile(path, []byte(contents), 0o644); cgoFixtures.failure != nil {
				return
			}
		}
		cgoFixtures.project, cgoFixtures.failure = loadWorkspace(filepath.Join(cgoFixtures.root, "project"),
			[]string{"./..."}, load_testing.CgoEnvironment, nil, false, Caching{}, nil)
		if cgoFixtures.failure != nil {
			return
		}
		cgoFixtures.linux, cgoFixtures.failure = Packages(filepath.Join(cgoFixtures.root, "linux"),
			[]string{"./..."}, load_testing.CgoEnvironment, nil)
	})
	if cgoFixtures.failure != nil {
		test.Fatalf("loading the cgo fixtures: %v", cgoFixtures.failure)
	}
	return cgoFixtures.root
}

// A dependency's `_C_` call, whose type the faked package "C" leaves invalid, is withheld: no diagnostic, and the
// file, its package and the one error counted.
func TestADependencysCgoTypeErrorIsWithheldAndCounted(test *testing.T) {
	test.Parallel()

	root := loadedCgoFixtures(test)
	dependencyFile := filepath.Join(root, "dependency", "dependency.go")
	want := []Withheld{{Package: "example.com/dependency", File: dependencyFile, Errors: 1}}
	if !slices.Equal(cgoFixtures.project.WithheldInDependencyCgo, want) {
		test.Fatalf("want withheld %+v, got %+v", want, cgoFixtures.project.WithheldInDependencyCgo)
	}
	for _, diagnostic := range cgoFixtures.project.Diagnostics {
		if diagnostic.File == dependencyFile {
			test.Errorf("the withheld error is a diagnostic too: %+v", diagnostic)
		}
	}
}

// A type error in a dependency with cgo files whose expression reaches nothing of them is the dependency's own,
// so it stays a diagnostic, reported where it is, and nothing of it is withheld.
func TestADependencysTypeErrorThatReachesNoCgoIsADiagnostic(test *testing.T) {
	test.Parallel()

	root := loadedCgoFixtures(test)
	plainFile := filepath.Join(root, "dependency", "other", "other.go")
	var found []Diagnostic
	for _, diagnostic := range cgoFixtures.project.Diagnostics {
		if diagnostic.File == plainFile {
			found = append(found, diagnostic)
		}
	}
	if len(found) != 1 || found[0].Kind != KindType || found[0].Line != 7 {
		test.Fatalf("want one type diagnostic at %s:7, got %+v (all: %+v)", plainFile, found,
			cgoFixtures.project.Diagnostics)
	}
	for _, withheld := range cgoFixtures.project.WithheldInDependencyCgo {
		if withheld.File == plainFile {
			test.Errorf("an error that reaches no cgo file was withheld: %+v", withheld)
		}
	}
}

// A dependency with no cgo file has no package "C" faked, so a type error in it is its own, whatever expression it
// leaves without a type: a diagnostic, never withheld.
func TestACgoFreeDependencysTypeErrorIsADiagnostic(test *testing.T) {
	test.Parallel()

	root := loadedCgoFixtures(test)
	cgoFreeFile := filepath.Join(root, "dependency", "cgofree", "cgofree.go")
	var found []Diagnostic
	for _, diagnostic := range cgoFixtures.project.Diagnostics {
		if diagnostic.File == cgoFreeFile {
			found = append(found, diagnostic)
		}
	}
	if len(found) != 1 || found[0].Kind != KindType || found[0].Line != 4 {
		test.Fatalf("want one type diagnostic at %s:4, got %+v (all: %+v)", cgoFreeFile, found,
			cgoFixtures.project.Diagnostics)
	}
	for _, withheld := range cgoFixtures.project.WithheldInDependencyCgo {
		if withheld.File == cgoFreeFile {
			test.Errorf("a cgo-free dependency's error was withheld: %+v", withheld)
		}
	}
}

// The same call in the project's own cgo package, were it loaded from source, is the project's to fix, so it is a
// type diagnostic, reported where it is, and nothing of it is withheld.
func TestTheSameCgoTypeErrorInTheProjectIsADiagnostic(test *testing.T) {
	test.Parallel()

	root := loadedCgoFixtures(test)
	ownFile := filepath.Join(root, "project", "own", "own.go")
	var found []Diagnostic
	for _, diagnostic := range cgoFixtures.project.Diagnostics {
		if diagnostic.File == ownFile {
			found = append(found, diagnostic)
		}
	}
	if len(found) != 1 || found[0].Kind != KindType || found[0].Line != 6 ||
		!strings.Contains(found[0].Message, "invalid type") {
		test.Fatalf("want one type diagnostic at %s:6 about the invalid type, got %+v (all: %+v)", ownFile, found,
			cgoFixtures.project.Diagnostics)
	}
	for _, withheld := range cgoFixtures.project.WithheldInDependencyCgo {
		if strings.HasPrefix(withheld.File, filepath.Join(root, "project")+string(filepath.Separator)) {
			test.Errorf("a project file's error was withheld: %+v", withheld)
		}
	}
}

// The probe that settled the boundary: net and os/user for linux with cgo on wrap their C names, and exactly the
// one error each has, in net's cgo_unix.go and os/user's cgo_lookup_unix.go, is withheld, and nothing is reported.
func TestNetAndOsUserForLinuxWithholdExactlyTheirWrapperCallers(test *testing.T) {
	test.Parallel()

	loadedCgoFixtures(test)
	// load_testing.CgoEnvironment sets the target and cgo, none of which moves the root go env names.
	source := filepath.Join(go_root.GoRoot(test), "src")
	want := []Withheld{
		{Package: "net", File: filepath.Join(source, "net", "cgo_unix.go"), Errors: 1},
		{Package: "os/user", File: filepath.Join(source, "os", "user", "cgo_lookup_unix.go"), Errors: 1},
	}
	if !slices.Equal(cgoFixtures.linux.WithheldInDependencyCgo, want) {
		test.Fatalf("want withheld\n%+v\ngot\n%+v", want, cgoFixtures.linux.WithheldInDependencyCgo)
	}
	if len(cgoFixtures.linux.Diagnostics) > 0 {
		test.Fatalf("want no diagnostics, got %+v", cgoFixtures.linux.Diagnostics)
	}
	if cgoFixtures.linux.CgoTranslated {
		test.Error("a project that only reaches net had its cgo translated; only its own cgo has it translated")
	}
	if cgoFixtures.linux.WithheldDependencyCgoDeclarations == 0 {
		test.Error("no declaration of net or os/user was withheld, though their wrappers call C")
	}
}

// functionsOf is each function declared in the package path the analyzed packages reach, by name, from the
// syntax the rules are given.
func functionsOf(loaded *Loaded, path string) map[string]*ast.FuncDecl {
	functions := map[string]*ast.FuncDecl{}
	packages.Visit(loaded.Packages, nil, func(visited *packages.Package) {
		if visited.PkgPath != path {
			return
		}
		for _, file := range visited.Syntax {
			for _, declaration := range file.Decls {
				if function, isFunction := declaration.(*ast.FuncDecl); isFunction {
					functions[function.Name.Name] = function
				}
			}
		}
	})
	return functions
}

// A dependency's function whose body reaches its cgo files, a `_C_` wrapper and its caller, comes to the rules
// without its body, counted, and every other function keeps it: the dependency's plain one, the cgo-free
// dependency's one though its body holds an expression without a type, and every function of the project's own cgo
// package, which is the project's to check.
func TestADependencysFunctionsThatReachCgoComeWithoutTheirBodies(test *testing.T) {
	test.Parallel()

	loadedCgoFixtures(test)
	if cgoFixtures.project.WithheldDependencyCgoDeclarations != 3 {
		test.Errorf("want 3 declarations withheld, got %d", cgoFixtures.project.WithheldDependencyCgoDeclarations)
	}
	dependency := functionsOf(cgoFixtures.project, "example.com/dependency")
	other := functionsOf(cgoFixtures.project, "example.com/dependency/other")
	cgoFree := functionsOf(cgoFixtures.project, "example.com/dependency/cgofree")
	own := functionsOf(cgoFixtures.project, "example.com/project/own")
	for _, expected := range []struct {
		function *ast.FuncDecl
		name     string
		bodied   bool
	}{
		{dependency["Count"], "the dependency's Count", false},
		{dependency["_C_count"], "the dependency's _C_count", false},
		{other["_C_one"], "the dependency's _C_one", false},
		{other["Plain"], "the dependency's Plain", true},
		{cgoFree["Broken"], "the cgo-free dependency's Broken", true},
		{own["Count"], "the project's Count", true},
		{own["_C_count"], "the project's _C_count", true},
	} {
		if expected.function == nil {
			test.Errorf("%s is not in the load", expected.name)
		} else if bodied := expected.function.Body != nil; bodied != expected.bodied {
			test.Errorf("%s has a body %t, want %t", expected.name, bodied, expected.bodied)
		}
	}
}

// A load that withholds nothing says so with an empty list, never nil, which would read as not counted.
func TestALoadWithNothingWithheldSaysSo(test *testing.T) {
	test.Parallel()

	loadedFixtures(test)
	if withheld := fixtures.clean.WithheldInDependencyCgo; withheld == nil || len(withheld) > 0 {
		test.Fatalf("want an empty list, got %#v", withheld)
	}
}

// os/user's userBuffer and groupBuffer are initialized from cgo constants, so they reach the analyzers without
// their values, in the syntax and in TypesInfo.InitOrder both, since buildssa and buildir build the package's
// initialization from InitOrder; os/user's other variables keep theirs.
func TestOsUsersCgoInitializersLeaveTheSyntaxAndTheInitOrder(test *testing.T) {
	test.Parallel()

	loadedCgoFixtures(test)
	var osUser *packages.Package
	packages.Visit(cgoFixtures.linux.Packages, nil, func(visited *packages.Package) {
		if visited.PkgPath == "os/user" {
			osUser = visited
		}
	})
	if osUser == nil {
		test.Fatal("os/user is not in the linux load")
	}
	if osUser.TypesInfo == nil {
		test.Fatal("os/user has no type information: a test analyzed the shared load, which lets it go")
	}
	initialized := map[string]bool{}
	for _, initializer := range osUser.TypesInfo.InitOrder {
		for _, variable := range initializer.Lhs {
			initialized[variable.Name()] = true
		}
	}
	valued := map[string]bool{}
	for _, file := range osUser.Syntax {
		for _, declaration := range file.Decls {
			general, isGeneral := declaration.(*ast.GenDecl)
			if !isGeneral {
				continue
			}
			for _, specification := range general.Specs {
				if value, isValue := specification.(*ast.ValueSpec); isValue && len(value.Values) > 0 {
					for _, name := range value.Names {
						valued[name.Name] = true
					}
				}
			}
		}
	}
	for _, name := range []string{"userBuffer", "groupBuffer"} {
		if initialized[name] || valued[name] {
			test.Errorf("%s keeps its initial value: in InitOrder %t, in the syntax %t", name, initialized[name],
				valued[name])
		}
	}
	if len(initialized) == 0 {
		test.Error("os/user's InitOrder lost every initializer, those that reach no cgo too")
	}
}
