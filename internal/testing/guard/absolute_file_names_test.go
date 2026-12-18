package guard

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// No rule tests a source file's absolute name for text, and this is what makes that structural rather than remembered.
//
// The findings cache replays a checkout's findings when the same checkout is copied to another path (#1285). That is
// sound only while no cached verdict reads the part of a file's path above the project root, and a rule that tests
// the absolute name for `/tests/`, an owner folder, a settings pattern or `/node_modules/` reads exactly that part:
// base/consistency-no-bare-throw exempted every file under a directory named tests, so the same project recorded
// under /tmp/tests and replayed under /tmp/elsewhere read 0 findings where a run without the cache reported one. A
// rule tests rule.Context.FilePathFromRoot, or rule.PathFromRoot for a path it holds, and asks the program, not the
// path, whether a file is an installed package (#cqzwpnc).
//
// It reads every package under internal/typescript_language but the host packages (hostPackages) from source with
// its types, as the syntax tree write scan does. A source file's absolute name is what a file's FileName or PathKey
// answers, and a resolved module's ResolvedFileName. It is followed through conversions, concatenation, any call
// outside the scanned packages that returns text built from it, locals, struct fields, map keys, ranges over it, what
// a function or a literal held in a local returns, and a helper's parameters and receiver, to a fixed point across the
// packages. What it reports is a test of such a value against text: a substring, prefix, suffix, position or count
// test, a regular expression, path.Match or filepath.Match, the boundaries rule's glob, a list of its folders searched,
// and `==`, `!=` or a switch of one of its folders against constant text.
//
// A test every location reads alike is not reported: one against another absolute path (the project root, a
// directory rule.OptionsBase names, another file), a suffix that can only match within the base name, a last index of
// a slash or a dot, and the empty string. A path from the root, a base name, an extension, a path made relative to a
// directory, a prefix cut that the code computed, and a slice starting at a computed position hold no absolute name.
//
// Two tests read the absolute name and are not reported, since each is sound for the cache. One is in code reached
// only from rules declaring ReadsFileLocation, or whose program fingerprint calls a locationKeys helper that holds the
// path the verdict turns on (#5esed6j), whose findings the cache keys on where the project sits. The other is
// below a function's gate on the program's answer that the compiler found the file by searching node_modules
// (installedGate), where the path below the last node_modules folder names the package wherever the checkout sits.
//
// Known limits: it is flow-insensitive, so a variable assigned an absolute name on any path holds one on all; it is
// context-insensitive, so a helper's result holds a path for every caller once one caller hands it one, which clears
// once that caller moves to a path from the root; a call through a function value handed in or an interface is not
// followed into its body; and the project root's own text tested for a pattern is not reported, only a file's name.
//
// It cannot see a path test the compiler makes for a rule. tsgo decides a resolved module's IsExternalLibraryImport
// from its absolute path (module/resolver.go:1379, and :1429 for a type reference), so under a folder named
// node_modules above the root every relative import reads as a package's, and a rule reading the flag reads where
// the checkout sits. Eight sites read it: nexus/consistency_require_test_beside_subject.go,
// nexus/test_material_reach.go, nexus/boundary_no_worker_translations_import.go, boundaries/dependencies.go,
// base/boundary_no_module_worker_import.go, nexus/next_configuration_closure.go,
// nexus/concurrency_no_check_then_write.go and next_configuration/react_compiler.go. #4xwym8y moves them to the
// program's answer for the resolved file, Program.IsSourceFileFromExternalLibrary, which is never true of a file the
// tsconfig names and which the findings key carries for every other file.
func TestRulesTestAFilesPathFromTheRootNeverItsAbsoluteName(test *testing.T) {
	test.Parallel()
	root, absolutePathError := filepath.Abs("../../..")
	if absolutePathError != nil {
		test.Fatal(absolutePathError)
	}
	scan := absoluteFileNameScan{root: root}
	loaded := lintPackages(test, rulesTree, guardOverlay(test))
	requireEveryRulePackage(test, loaded)
	for _, lintPackage := range loaded {
		if len(lintPackage.Errors) > 0 {
			test.Fatalf("loading %s: %v", lintPackage.ImportPath, lintPackage.Errors[0])
		}
		packagePath, _, _ := strings.Cut(lintPackage.ImportPath, " ")
		label := strings.TrimPrefix(packagePath, "github.com/system-inc/cohere/internal/typescript_language/")
		scan.add(label, lintPackage.FileSet, lintPackage.TypeInformation, lintPackage.Syntax)
	}
	scan.run()
	// Hundreds of places read a source file's name today. A scan that saw a handful stopped resolving the ast
	// package's types and would pass on nothing.
	if scan.sources < 100 {
		test.Fatalf("the scan found %d reads of a source file's name, too few to be every rule", scan.sources)
	}
	for _, site := range scan.findings {
		test.Errorf("%s, a test that reads the directories above the project root, so its verdict depends on where "+
			"the checkout sits and the findings cache replays one location's answer at another; test "+
			"ruleContext.FilePathFromRoot() or rule.PathFromRoot, or ask the program whether a file is an installed "+
			"package (#cqzwpnc)", site)
	}
}

// The scan's positive and negative control: a fixture holding each shape of the test it reports, each marked with the
// function it must name, beside the same tests on a path from the root it must not report. Type-checked against the
// same packages the rules are, so it cannot pass by resolving nothing.
func TestTheAbsoluteFileNameScanNamesTheFixturesTests(test *testing.T) {
	test.Parallel()

	root, absolutePathError := filepath.Abs("../../..")
	if absolutePathError != nil {
		test.Fatal(absolutePathError)
	}
	paths, globError := filepath.Glob(filepath.Join("testdata", "absolute_file_names", "*.go"))
	if globError != nil {
		test.Fatal(globError)
	}
	if len(paths) == 0 {
		test.Fatal("no fixture under testdata/absolute_file_names, so the scan was checked against nothing")
	}

	var loadedTypes []*types.Package
	for _, lintPackage := range lintPackages(test, rulesTree, guardOverlay(test)) {
		loadedTypes = append(loadedTypes, lintPackage.Types)
	}
	imported := importsOf(loadedTypes)
	for _, loadedType := range loadedTypes {
		if loadedType != nil && imported[loadedType.Path()] == nil {
			imported[loadedType.Path()] = loadedType
		}
	}
	fileSet := token.NewFileSet()
	scan := absoluteFileNameScan{root: root}
	wanted := map[string]map[int]string{}
	for _, path := range paths {
		source, readError := os.ReadFile(path)
		if readError != nil {
			test.Fatal(readError)
		}
		absolute, absoluteError := filepath.Abs(path)
		if absoluteError != nil {
			test.Fatal(absoluteError)
		}
		file, parseError := parser.ParseFile(fileSet, absolute, source, parser.ParseComments)
		if parseError != nil {
			test.Fatal(parseError)
		}
		typeInformation := &types.Info{
			Types:      map[ast.Expr]types.TypeAndValue{},
			Defs:       map[*ast.Ident]types.Object{},
			Uses:       map[*ast.Ident]types.Object{},
			Selections: map[*ast.SelectorExpr]*types.Selection{},
			Implicits:  map[ast.Node]types.Object{},
		}
		configuration := types.Config{Importer: packageImporter(imported)}
		_, checkError := configuration.Check("fixture", fileSet, []*ast.File{file}, typeInformation)
		if checkError != nil {
			test.Fatalf("type-checking %s: %v", path, checkError)
		}
		marks := fixtureWants(source)
		if len(marks) == 0 {
			test.Fatalf("%s marks no test the scan must name, so it proves nothing", path)
		}
		relative, relativeError := filepath.Rel(root, absolute)
		if relativeError != nil {
			test.Fatal(relativeError)
		}
		wanted[filepath.ToSlash(relative)] = marks
		scan.add("fixture", fileSet, typeInformation, []*ast.File{file})
	}
	scan.run()
	if scan.sources == 0 {
		test.Fatal("the scan found no read of a source file's name in the fixture, so it resolved nothing")
	}

	found := map[string]map[int]string{}
	for _, site := range scan.findings {
		location, description, cut := strings.Cut(site, ": fixture tests the absolute file name with ")
		if !cut {
			test.Fatalf("the site %q does not say what it tests with", site)
		}
		separator := strings.LastIndex(location, ":")
		line, lineError := strconv.Atoi(location[separator+1:])
		if lineError != nil {
			test.Fatalf("the site %q names no line: %v", site, lineError)
		}
		name := location[:separator]
		if found[name] == nil {
			found[name] = map[int]string{}
		}
		found[name][line] = description
	}
	for name, marks := range wanted {
		for line, want := range marks {
			if found[name][line] != want {
				test.Errorf("%s:%d: the scan said %q, want %q", name, line, found[name][line], want)
			}
		}
		for line, function := range found[name] {
			if _, marked := marks[line]; !marked {
				test.Errorf("%s:%d: the scan named %s where the fixture tests a path every location reads alike",
					name, line, function)
			}
		}
	}
	for name := range found {
		if wanted[name] == nil {
			test.Errorf("the scan named %s, which is no fixture", name)
		}
	}
}
