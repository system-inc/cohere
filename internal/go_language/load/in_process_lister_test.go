package load

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/project"
)

// listedModuleFiles are a module with what go list's answer turns on: a test-only import of the standard library, an
// external test, a command, an internal package, a module replaced into a directory of the tree and one it requires,
// marked `// indirect` though the module imports it, embedded files by name, by directory and with `all:`, files the
// build constraints leave out, a directory every file of which they leave out, one of tests alone, a cgo package and a
// standard one with cgo files of its own, and the directories go's walk never enters.
var listedModuleFiles = map[string]string{
	"go.mod": "module example.com/listed\n\ngo 1.27\n\nrequire (\n\texample.com/dependency v1.0.0 // indirect\n" +
		"\texample.com/transitive v1.0.0 // indirect\n)\n\nreplace (\n" +
		"\texample.com/dependency => ./dependency_module\n\texample.com/transitive => ./transitive_module\n)\n",
	"listed.go": "package listed\n\nimport (\n\t_ \"embed\"\n\t\"net/http\"\n\n" +
		"\t\"example.com/dependency\"\n\t\"example.com/listed/internal/helper\"\n)\n\n" +
		"//go:embed data.txt static all:hidden\nvar files string\n\n" +
		"// Serve is a handler.\nfunc Serve() http.Handler { _ = dependency.D(); _ = helper.H(); return nil }\n",
	"listed_test.go": "package listed\n\nimport (\n\t\"testing\"\n\t\"testing/fstest\"\n)\n\n" +
		"func TestServe(test *testing.T) { _ = fstest.MapFS{} }\n",
	"external_test.go": "package listed_test\n\nimport (\n\t\"testing\"\n\t\"testing/iotest\"\n\n" +
		"\t\"example.com/listed\"\n)\n\nfunc TestExternal(test *testing.T) { _ = iotest.ErrTimeout; _ = listed.Serve }\n",
	"only_windows.go":    "package listed\n",
	"ignored.go":         "//go:build ignore\n\npackage listed\n",
	"data.txt":           "data\n",
	"static/a.txt":       "a\n",
	"static/.hidden.txt": "hidden\n",
	"static/_under.txt":  "under\n",
	"hidden/.dot.txt":    "dot\n",
	"hidden/plain.txt":   "plain\n",

	"internal/helper/helper.go": "package helper\n\n// H is one.\nfunc H() int { return 1 }\n",
	"command/tool/main.go": "package main\n\nimport (\n\t\"os/user\"\n\n\t\"example.com/dependency\"\n)\n\n" +
		"func main() { _, _ = user.Current(); _ = dependency.D() }\n",
	"testsonly/only_test.go":        "package testsonly\n\nimport \"testing\"\n\nfunc TestOnly(test *testing.T) {}\n",
	"allignored/ignored.go":         "//go:build ignore\n\npackage allignored\n",
	"cgo/cgo.go":                    "package cgo\n\n// int one(void) { return 1; }\nimport \"C\"\n\n// One is one.\nfunc One() int { return int(C.one()) }\n",
	"testdata/skipped.go":           "package skipped\n",
	"_skipped/skipped.go":           "package skipped\n",
	".skipped/skipped.go":           "package skipped\n",
	"documents/readme.md":           "# Not a package\n",
	"scripts/vendor/tool.js":        "// A vendor directory with no Go in it.\n",
	"scripts/vendor/inner/inner.go": "package inner\n",
	"dependency_module/go.mod":      "module example.com/dependency\n\ngo 1.27\n\nrequire example.com/transitive v1.0.0\n",
	"dependency_module/dependency.go": "package dependency\n\nimport \"example.com/transitive\"\n\n" +
		"// D is one.\nfunc D() int { return transitive.T() }\n",
	"transitive_module/go.mod":        "module example.com/transitive\n\ngo 1.27\n",
	"transitive_module/transitive.go": "package transitive\n\n// T is one.\nfunc T() int { return 1 }\n",
}

// listedWorkspaceFiles are a go.work of three modules, one nested in another and one whose path is below another's,
// so a module pattern reaches into a module of its own and the walk of `./...` stops at each.
var listedWorkspaceFiles = map[string]string{
	"go.work": "go 1.27\n\nuse (\n\t.\n\t./shim\n\t./shim/nested\n)\n",
	"go.mod":  "module example.com/root\n\ngo 1.27\n",
	"root.go": "package root\n\nimport (\n\t\"example.com/shim\"\n\t\"example.com/shim/nested\"\n)\n\n" +
		"// R is two.\nfunc R() int { return shim.S() + nested.N() }\n",
	"shim/go.mod":           "module example.com/shim\n\ngo 1.27\n",
	"shim/shim.go":          "package shim\n\nimport \"example.com/shim/inner\"\n\n// S is one.\nfunc S() int { return inner.I() }\n",
	"shim/inner/inner.go":   "package inner\n\n// I is one.\nfunc I() int { return 1 }\n",
	"shim/nested/go.mod":    "module example.com/shim/nested\n\ngo 1.27\n",
	"shim/nested/nested.go": "package nested\n\n// N is one.\nfunc N() int { return 1 }\n",
}

// pathBelowWorkspaceFiles are a go.work of a program and a compiler, and a shim the program replaces into the tree
// whose module path is below the compiler's and whose directory isn't: go matches `example.com/compiler/...` against
// every module of the build, the shim's among them, and `./compiler/...` against the compiler's alone.
var pathBelowWorkspaceFiles = map[string]string{
	"go.work": "go 1.27\n\nuse (\n\t./program\n\t./compiler\n)\n",
	"program/go.mod": "module example.com/program\n\ngo 1.27\n\nrequire example.com/compiler/shim v0.0.0\n\n" +
		"replace example.com/compiler/shim => ../replaced/shim\n",
	"program/main.go":          "package main\n\nimport \"example.com/compiler/shim\"\n\nfunc main() { shim.S() }\n",
	"compiler/go.mod":          "module example.com/compiler\n\ngo 1.27\n",
	"compiler/parse/parse.go":  "package parse\n\n// P is one.\nfunc P() int { return 1 }\n",
	"replaced/shim/go.mod":     "module example.com/compiler/shim\n\ngo 1.27\n",
	"replaced/shim/shim.go":    "package shim\n\n// S is one.\nfunc S() int { return 1 }\n",
	"replaced/shim/more/of.go": "package more\n\n// M is one.\nfunc M() int { return 1 }\n",
}

// binaryOnlyModuleFiles are a module whose command imports a package marked binary-only.
var binaryOnlyModuleFiles = map[string]string{
	"go.mod":       "module example.com/binary\n\ngo 1.27\n",
	"main.go":      "package main\n\nimport _ \"example.com/binary/only\"\n\nfunc main() {}\n",
	"only/only.go": "//go:binary-only-package\n\npackage only\n",
}

// The in-process lister's answer is go list's, package for package and field for field, in go list's order, on a
// module under each cgo setting and on a workspace, so the load cannot tell which of the two listed.
func TestInProcessListingIsGoListsAnswer(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name        string
		files       map[string]string
		environment []string
		patterns    []string

		// testOnly is a package only the roots' tests import, which go list must have listed for the second
		// listing to be compared at all.
		testOnly string
	}{
		{"ModuleWithCgo", listedModuleFiles, []string{"GOWORK=off", "CGO_ENABLED=1"}, []string{"./..."},
			"testing/fstest"},
		{"ModuleWithoutCgo", listedModuleFiles, []string{"GOWORK=off", "CGO_ENABLED=0"}, []string{"./..."},
			"testing/fstest"},
		{"Workspace", listedWorkspaceFiles, nil, []string{"./...", "./shim/...", "./shim/nested/..."}, ""},
		{"WorkspaceByModulePath", listedWorkspaceFiles, nil, []string{"./...", "example.com/shim/...",
			"example.com/shim/nested/..."}, ""},
		{"WorkspaceWithAPathBelowAModules", pathBelowWorkspaceFiles, nil, []string{"./program/...",
			"./compiler/..."}, ""},
		{"ModuleSubtree", listedModuleFiles, []string{"GOWORK=off", "CGO_ENABLED=0"}, []string{"./internal/...",
			"./command/..."}, ""},
		// One directory each, as the editor's save lists its file's package: the module's own, with its tests, one
		// below it, and in a workspace one inside a module nested in another.
		{"ModuleDirectory", listedModuleFiles, []string{"GOWORK=off", "CGO_ENABLED=0"}, []string{"."},
			"testing/fstest"},
		{"ModuleSubdirectory", listedModuleFiles, []string{"GOWORK=off", "CGO_ENABLED=0"},
			[]string{"./internal/helper"}, ""},
		{"WorkspaceDirectory", listedWorkspaceFiles, nil, []string{"./shim/inner", "./shim/nested"}, ""},
		// A package marked `//go:binary-only-package`, which go list lists as any other, with no error: only a build
		// refuses it, since Go 1.13. BinaryOnly is no field the load reads, so the two answers are alike (#531bmmg).
		{"BinaryOnly", binaryOnlyModuleFiles, []string{"GOWORK=off", "CGO_ENABLED=0"}, []string{"./..."}, ""},
	}
	for _, each := range cases {
		test.Run(each.name, func(test *testing.T) {
			test.Parallel()
			directory := test.TempDir()
			writeListingFiles(test, directory, each.files)
			goList := requireGoListsAnswer(test, directory, each.environment, each.patterns)
			if each.testOnly != "" && !goList.testOnly[each.testOnly] {
				test.Errorf(
					"go list did not list %s for the tests alone: %v",
					each.testOnly,
					sortedKeys(goList.testOnly),
				)
			}
		})
	}
}

// The same holds on cohere's own repository, listed as cohere-go lists it: the workspace's patterns and environment
// from project.ReadWorkspace, every package of cohere, its dependencies and the standard library.
func TestInProcessListingIsGoListsAnswerOnCohere(test *testing.T) {
	test.Parallel()
	root := coheresRoot(test)
	workspace, workspaceError := project.ReadWorkspace(root)
	if workspaceError != nil {
		test.Fatal(workspaceError)
	}
	requireGoListsAnswer(test, workspace.Root, workspace.Environment(), workspace.Patterns())
}

// requireGoListsAnswer fails unless the in-process lister answers in directory and its answer is go list's, and
// returns go list's.
func requireGoListsAnswer(test *testing.T, directory string, extra []string, patterns []string) *listing {
	test.Helper()
	goEnvironment := goEnvironmentOf(test, directory, extra)
	inProcess, doubt := listInProcess(goEnvironment, patterns, nil, nil, nil, nil)
	if doubt != "" {
		test.Fatalf("the in-process lister did not answer: %s", doubt)
	}
	goList, listError := listWithGoList(goEnvironment.guard, directory, goEnvironment.fullEnvironment, patterns,
		nil)
	if listError != nil {
		test.Fatal(listError)
	}
	if len(inProcess.packages) != len(goList.packages) {
		test.Errorf("listed %d packages, go list %d", len(inProcess.packages), len(goList.packages))
	}
	for index := range min(len(inProcess.packages), len(goList.packages)) {
		listed, wanted := inProcess.packages[index], goList.packages[index]
		if listed.ImportPath != wanted.ImportPath {
			test.Fatalf("package %d is %s, go list's is %s", index, listed.ImportPath, wanted.ImportPath)
		}
		if !reflect.DeepEqual(listed, wanted) {
			test.Errorf("%s differs from go list's: %s", listed.ImportPath, fieldDifferences(listed, wanted))
		}
	}
	if !reflect.DeepEqual(inProcess.roots, goList.roots) || !reflect.DeepEqual(inProcess.testOnly, goList.testOnly) {
		test.Errorf("roots %v and test-only %v, go list's %v and %v", sortedKeys(inProcess.roots),
			sortedKeys(inProcess.testOnly), sortedKeys(goList.roots), sortedKeys(goList.testOnly))
	}
	if len(goList.roots) == 0 {
		test.Error("go list listed no roots, so the comparison proves nothing")
	}
	return goList
}

// fieldDifferences names each field of two listed packages that differs, with both values.
func fieldDifferences(listed *listedPackage, wanted *listedPackage) string {
	var differences []string
	listedValue, wantedValue := reflect.ValueOf(listed).Elem(), reflect.ValueOf(wanted).Elem()
	for index := range listedValue.NumField() {
		left, right := listedValue.Field(index), wantedValue.Field(index)
		if reflect.DeepEqual(left.Interface(), right.Interface()) {
			continue
		}
		differences = append(differences, listedValue.Type().Field(index).Name+": "+asJson(left)+", go list's "+
			asJson(right))
	}
	return strings.Join(differences, "; ")
}

// asJson is value as JSON, or as Go prints it when it has no JSON form, so a difference is always shown.
func asJson(value reflect.Value) string {
	encoded, encodeError := json.Marshal(value.Interface())
	if encodeError != nil {
		return fmt.Sprintf("%+v", value.Interface())
	}
	return string(encoded)
}

// What go list would report as an error, and what the lister does not carry, is a doubt, never a listing of its
// own: each module here is one such thing, and the lister answers none of them, so go list does.
func TestInProcessListingDoubtsWhatItDoesNotCarry(test *testing.T) {
	test.Parallel()
	module := "module example.com/doubted\n\ngo 1.27\n"
	cases := []struct {
		name        string
		files       map[string]string
		environment []string

		// reason is a piece of the doubt, so each module is proven doubted for its own reason and not another's.
		reason string
	}{
		{
			"MissingImport",
			map[string]string{"go.mod": module, "a.go": "package a\n\nimport _ \"example.com/missing\"\n"},
			nil,
			"example.com/missing is in 0 modules",
		},
		{"Cycle", map[string]string{
			"go.mod": module,
			"a/a.go": "package a\n\nimport _ \"example.com/doubted/b\"\n",
			"b/b.go": "package b\n\nimport _ \"example.com/doubted/a\"\n",
		}, nil, "in an import cycle"},
		{"InternalFromOutside", map[string]string{
			"go.mod":            module,
			"a/internal/x/x.go": "package x\n",
			"b/b.go":            "package b\n\nimport _ \"example.com/doubted/a/internal/x\"\n",
		}, nil, "an internal package of another tree"},
		{
			"Vendor",
			map[string]string{"go.mod": module, "a.go": "package a\n", "vendor/modules.txt": ""},
			nil,
			"vendor directory",
		},
		{
			"IgnoreDirective",
			map[string]string{"go.mod": module + "\nignore ./unused\n", "a.go": "package a\n"},
			nil,
			"an ignore or a godebug directive",
		},
		{"EmbedMatchesNothing", map[string]string{
			"go.mod": module,
			"a.go":   "package a\n\nimport _ \"embed\"\n\n//go:embed missing.txt\nvar missing string\n",
		}, nil, "matches no file"},
		// cgo is named on, since -race needs it and go turns it off by default where no C compiler is on `PATH`, and
		// then go list -m fails before the lister doubts: the doubt is the flag's, whatever the machine holds.
		{
			"FlagBeyondTheLister",
			map[string]string{"go.mod": module, "a.go": "package a\n"},
			[]string{"GOFLAGS=-race", "CGO_ENABLED=1"},
			"GOFLAGS holds -race",
		},
		{"NotParsing", map[string]string{"go.mod": module, "a.go": "packge a\n"}, nil, "expected 'package'"},
		{
			"MultiplePackages",
			map[string]string{"go.mod": module, "a.go": "package a\n", "b.go": "package b\n"},
			nil,
			"found packages a (a.go) and b (b.go)",
		},
	}
	for _, each := range cases {
		test.Run(each.name, func(test *testing.T) {
			test.Parallel()
			directory := test.TempDir()
			writeListingFiles(test, directory, each.files)
			goEnvironment := goEnvironmentOf(test, directory, append([]string{"GOWORK=off"},
				each.environment...))
			listed, doubt := listInProcess(goEnvironment, []string{"./..."}, nil, nil, nil, nil)
			if doubt == "" {
				test.Fatalf("the lister answered with %d packages", len(listed.packages))
			}
			if !strings.Contains(doubt, each.reason) {
				test.Errorf("the lister doubted %q, not for %q", doubt, each.reason)
			}
		})
	}
}

// A module's pattern lists its own packages as roots and no other module's: a shim whose path is below the module's and
// whose directory isn't is listed as the dependency it is (#b4a5h7b). By module path go matches the shim too, more of
// it than the program imports, which is why no workspace is listed so.
func TestAWorkspacesPatternsMatchNoOtherModulesPackages(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	writeListingFiles(test, directory, pathBelowWorkspaceFiles)
	workspace, workspaceError := project.ReadWorkspace(directory)
	if workspaceError != nil {
		test.Fatal(workspaceError)
	}
	listed := requireGoListsAnswer(test, workspace.Root, workspace.Environment(), workspace.Patterns())
	want := []string{"example.com/compiler/parse", "example.com/program"}
	if roots := sortedKeys(listed.roots); !slices.Equal(roots, want) {
		test.Errorf("the roots are %q, want the two modules' own %q", roots, want)
	}
	if listed.byPath["example.com/compiler/shim"] == nil {
		test.Error("the shim the program imports isn't listed as its dependency")
	}
	goEnvironment := goEnvironmentOf(test, directory, nil)
	byPath, listError := listWithGoList(goEnvironment.guard, directory, goEnvironment.fullEnvironment,
		[]string{"example.com/compiler/..."}, nil)
	if listError != nil {
		test.Fatal(listError)
	}
	if !byPath.roots["example.com/compiler/shim/more"] {
		test.Errorf("by module path go's roots are %q, without the shim's, so the fixture proves nothing",
			sortedKeys(byPath.roots))
	}
}

// A go.work can use a directory above its own, or name one in full, and the lister answers a pattern written either way
// as go list does.
func TestADirectoryPatternOutsideTheRootIsGoListsAnswer(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	writeListingFiles(test, directory, pathBelowWorkspaceFiles)
	program, compiler := filepath.Join(directory, "program"), filepath.Join(directory, "compiler")
	for _, pattern := range []string{"../compiler/...", filepath.ToSlash(compiler) + "/..."} {
		listed := requireGoListsAnswer(test, program, nil, []string{pattern})
		if roots := sortedKeys(listed.roots); !slices.Equal(roots, []string{"example.com/compiler/parse"}) {
			test.Errorf("%s lists the roots %q, want the compiler's one package", pattern, roots)
		}
	}
}

// usedFiles is a workspace whose go.work uses uses, in order, each a module of one package at its root and one below
// it, named for its place among them, whose go.mod ends in ignores' lines for it.
func usedFiles(uses []string, ignores map[string]string) map[string]string {
	files := map[string]string{"go.work": "go 1.27\n\nuse (\n\t" + strings.Join(uses, "\n\t") + "\n)\n"}
	for index, use := range uses {
		name := fmt.Sprintf("used%d", index)
		files[use+"/go.mod"] = "module example.com/" + name + "\n\ngo 1.27\n" + ignores[use]
		files[use+"/used.go"] = "package " + name + "\n"
		files[use+"/below/below.go"] = "package below\n"
	}
	return files
}

// Every package of every module a go.work uses is listed, as go lists them by module path, whatever the module's
// directory is called and whichever module's `ignore` lines go would read there (#b4a5h7b). go matches nothing below a
// directory pattern whose top is named with a dot, an underscore or testdata, and walks one under the lines of the last
// module of the go.work that holds it.
func TestEveryModuleOfAWorkspaceIsListedWhole(test *testing.T) {
	test.Parallel()
	for _, each := range []struct {
		name    string
		uses    []string
		ignores map[string]string

		// inProcess is whether the lister answers, which it leaves to go list where a module has an ignore line.
		inProcess bool
	}{
		{"named with an underscore", []string{"./_tools", "./plain"}, nil, true},
		{"named with a dot", []string{"./.tools", "./plain"}, nil, true},
		{"named with two dots", []string{"./..tools", "./plain"}, nil, true},
		{"testdata itself", []string{"./testdata", "./plain"}, nil, true},
		{"below testdata", []string{"./testdata/inner", "./plain"}, nil, true},
		{"ignored by a module used after it", []string{"./outer/inner", "./outer"},
			map[string]string{"./outer": "\nignore ./inner\n"}, false},
		{"ignored by a module used before it", []string{"./outer", "./outer/inner"},
			map[string]string{"./outer": "\nignore ./inner\n"}, false},
		{"a folder below it ignored by a module used after it", []string{"./outer/inner", "./outer"},
			map[string]string{"./outer": "\nignore ./inner/below\n"}, false},
	} {
		test.Run(each.name, func(test *testing.T) {
			test.Parallel()
			directory := test.TempDir()
			writeListingFiles(test, directory, usedFiles(each.uses, each.ignores))
			workspace, workspaceError := project.ReadWorkspace(directory)
			if workspaceError != nil {
				test.Fatal(workspaceError)
			}
			var want []string
			for index := range each.uses {
				name := fmt.Sprintf("example.com/used%d", index)
				want = append(want, name, name+"/below")
			}
			goEnvironment := goEnvironmentOf(test, directory, nil)
			if each.inProcess {
				requireGoListsAnswer(test, directory, nil, workspace.Patterns())
			}
			listed, listError := listWithGoList(goEnvironment.guard, directory, goEnvironment.fullEnvironment,
				workspace.Patterns(), nil)
			if listError != nil {
				test.Fatal(listError)
			}
			if roots := sortedKeys(listed.roots); !slices.Equal(roots, want) {
				test.Errorf("%q list the roots %q, want %q", workspace.Patterns(), roots, want)
			}
		})
	}
}

// A module's own `ignore` lines hold where a module used after it holds it too, whose lines go would read in place of
// them for its directory's pattern (#b4a5h7b).
func TestAModulesOwnIgnoreLinesHoldBelowAnother(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	writeListingFiles(test, directory, usedFiles([]string{"./outer/inner", "./outer"},
		map[string]string{"./outer/inner": "\nignore ./below\n"}))
	workspace, workspaceError := project.ReadWorkspace(directory)
	if workspaceError != nil {
		test.Fatal(workspaceError)
	}
	goEnvironment := goEnvironmentOf(test, directory, nil)
	listed, listError := listWithGoList(goEnvironment.guard, directory, goEnvironment.fullEnvironment,
		workspace.Patterns(), nil)
	if listError != nil {
		test.Fatal(listError)
	}
	want := []string{"example.com/used0", "example.com/used1", "example.com/used1/below"}
	if roots := sortedKeys(listed.roots); !slices.Equal(roots, want) {
		test.Errorf("%q list the roots %q, want %q", workspace.Patterns(), roots, want)
	}
}

// A pattern the lister cannot match by module, a wildcard within a directory's name, a directory in no main module, or
// one that matches nothing, is doubted, so go list answers it: an empty listing would check nothing and say nothing.
func TestAPatternTheListerCannotMatchIsDoubted(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	writeListingFiles(test, directory, map[string]string{
		"go.mod":   "module example.com/patterned\n\ngo 1.27\n",
		"a.go":     "package a\n",
		"sub/b.go": "package b\n",
		// Folders go's walk leaves out, each of a package it would list were it read as any other.
		"_left/c.go":    "package c\n",
		"testdata/d.go": "package d\n",
	})
	goEnvironment := goEnvironmentOf(test, directory, []string{"GOWORK=off"})
	cases := []struct {
		pattern string
		reason  string
	}{
		{"./sub...", "in a way the lister does not match"},
		{"../...", "is in no main module"},
		{"./missing/...", "walking "},
		{"./_left/...", "matched no packages"},
		{"./testdata/...", "matched no packages"},
		{"/...", "in a way the lister does not match"},
		{".sub/...", "matched no packages"},
		{"example.com/patterned/missing/...", "matched no packages"},
	}
	for _, each := range cases {
		listed, doubt := listInProcess(goEnvironment, []string{each.pattern}, nil, nil, nil, nil)
		if doubt == "" {
			test.Errorf("the lister answered %s with %d packages", each.pattern, len(listed.packages))
			continue
		}
		if !strings.Contains(doubt, each.reason) {
			test.Errorf("the lister doubted %s for %q, not for %q", each.pattern, doubt, each.reason)
		}
	}
	// Through list, the wildcard is go list's to answer, and it names the package below it.
	listed, listError := list(goEnvironment, []string{"./sub..."}, nil, nil, nil, nil, nil)
	if listError != nil {
		test.Fatal(listError)
	}
	if listed.inProcess || listed.byPath["example.com/patterned/sub"] == nil {
		test.Errorf("list of ./sub... answered in process %v with %v, want go list's answer naming "+
			"example.com/patterned/sub", listed.inProcess, sortedKeys(listed.roots))
	}
}

// A doubt hands the listing to go list, which says what is wrong as the package's own error, and the listing says why
// go list was asked.
func TestADoubtIsGoListsToAnswer(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	writeListingFiles(test, directory, map[string]string{
		"go.mod": "module example.com/doubted\n\ngo 1.27\n",
		"a.go":   "package a\n\nimport _ \"example.com/missing\"\n",
	})
	goEnvironment := goEnvironmentOf(test, directory, []string{"GOWORK=off"})
	listed, listError := list(goEnvironment, []string{"./..."}, nil, nil, nil, nil, nil)
	if listError != nil {
		test.Fatal(listError)
	}
	if listed.inProcess || listed.goListReason == "" {
		test.Fatalf("listed in process %t, with go list's reason %q", listed.inProcess, listed.goListReason)
	}
	if missing := listed.byPath["example.com/missing"]; missing == nil || missing.Error == nil {
		test.Errorf("go list listed the missing import as %+v", missing)
	}
}
