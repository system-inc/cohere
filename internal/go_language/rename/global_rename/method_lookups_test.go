package global_rename

import (
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/go_root"

	"golang.org/x/tools/go/packages"
)

// lookupFixture is a workspace whose handler, behind a door, has the exported method RunHTTP, beside code in a package
// of its own and more, and the proposal to rename the method.
func lookupFixture(code string, more map[string]string) (map[string]string, target) {
	files := map[string]string{
		"internal/a/a.go": "package a\n\ntype handler struct{}\n\nfunc (handler) RunHTTP() {}\n\n" +
			"func Give() any { return handler{} }\n",
		"internal/b/b.go": "package b\n\n" + code,
	}
	maps.Copy(files, more)
	return files, target{
		PackageSuffix: "internal/a", Name: "RunHTTP", Kind: KindMethod, Owner: "handler", NewName: "RunHttp",
	}
}

// dependencyOf is lookupFixture's more for a module fixture/dependency the workspace requires, holding source, which
// another of its files declares holder and its Method for.
func dependencyOf(source string) map[string]string {
	return map[string]string{
		"go.mod": "module fixture\n\ngo 1.27\n\nrequire example.com/dependency v0.0.0\n\n" +
			"replace example.com/dependency => ./dependency\n",
		"dependency/go.mod": "module example.com/dependency\n\ngo 1.27\n",
		"dependency/holder.go": "package dependency\n\ntype holder struct{ Methods []string }\n\n" +
			"func (holder) Method(int) string { return \"\" }\n",
		"dependency/dependency.go": "package dependency\n\n" + source,
	}
}

// A method a value of which goes through a door keeps its name only where something can look one up by it: a use of
// reflect's Method, MethodByName or Methods, called or handed on, in the workspace or in what it imports, or a standard
// package that does. Where nothing can, it is renamed, whatever else is named Method there.
func TestAMethodIsRefusedOnlyWhereSomethingCanLookItUp(test *testing.T) {
	test.Parallel()
	importing := "import \"example.com/dependency\"\n\nvar Used = dependency.Use\n"
	for name, row := range map[string]struct {
		code string
		more map[string]string
		// reason is what the refusal names, or "" where the method is renamed.
		reason string
	}{
		"nothing looks one up": {code: "import \"reflect\"\n\n" +
			"func Use(given any) string { return reflect.TypeOf(given).Name() }\n"},
		"a computed name": {
			code:   "import \"reflect\"\n\nfunc Use(given any, name string) { reflect.ValueOf(given).MethodByName(name) }\n",
			reason: "reflect, at internal/b/b.go:5,",
		},
		"a constant that holds this name, however it is spelled": {
			code: "import \"reflect\"\n\nconst name = \"Run\" + \"HTTP\"\n\n" +
				"func Use(given any) { reflect.ValueOf(given).MethodByName(name) }\n",
			reason: "reflect, at internal/b/b.go:7, looks RunHTTP up",
		},
		"a constant that holds another": {
			code: "import \"reflect\"\n\nconst name = \"Other\"\n\n" +
				"func Use(given any) { reflect.ValueOf(given).MethodByName(name) }\n",
		},
		"a result written through an alias": {
			code: "import \"reflect\"\n\ntype found = reflect.Value\n\n" +
				"type finder interface{ MethodByName(string) found }\n\n" +
				"func Use(from finder, name string) { from.MethodByName(name) }\n",
			reason: "reflect, at internal/b/b.go:9,",
		},
		"a result that is a type parameter": {
			code: "type finder[Found any] interface{ MethodByName(string) Found }\n\n" +
				"func Use[Found any](from finder[Found], name string) { from.MethodByName(name) }\n",
			reason: "reflect, at internal/b/b.go:5,",
		},
		"an iterator of its own over reflect's": {
			code: "import (\n\t\"iter\"\n\t\"reflect\"\n)\n\n" +
				"type walker interface{ Methods() iter.Seq[reflect.Method] }\n\n" +
				"func Use(from walker) { for range from.Methods() {} }\n",
			reason: "reflect, at internal/b/b.go:10,",
		},
		"a Method of its own that gives a word": {
			code: "type route struct{ words []string }\n\nfunc (given *route) Method() (string, *route) " +
				"{ return given.words[0], given }\n\nvar Use, _ = (&route{}).Method()\n",
		},
		"a lookup held and called later": {
			code:   "import \"reflect\"\n\nfunc Use(given any) any { return reflect.ValueOf(given).MethodByName }\n",
			reason: "reflect, at internal/b/b.go:5,",
		},
		"a method's expression": {
			code:   "import \"reflect\"\n\nvar Use = reflect.Value.MethodByName\n",
			reason: "reflect, at internal/b/b.go:5,",
		},
		"a walk by index": {
			code:   "import \"reflect\"\n\nfunc Use(given any) string { return reflect.TypeOf(given).Method(0).Name }\n",
			reason: "reflect, at internal/b/b.go:5,",
		},
		"a walk by iterator": {
			code: "import \"reflect\"\n\n" +
				"func Use(given any) { for method := range reflect.TypeOf(given).Methods() { _ = method.Name } }\n",
			reason: "reflect, at internal/b/b.go:5,",
		},
		"an interface of its own that reflect's type is": {
			code: "import \"reflect\"\n\ntype finder interface{ MethodByName(string) (reflect.Method, bool) }\n\n" +
				"func Use(from finder, name string) { from.MethodByName(name) }\n",
			reason: "reflect, at internal/b/b.go:7,",
		},
		"an interface of its own that reflect's value is": {
			code: "import \"reflect\"\n\ntype finder interface{ MethodByName(string) reflect.Value }\n\n" +
				"func Use(from finder, name string) { from.MethodByName(name) }\n",
			reason: "reflect, at internal/b/b.go:7,",
		},
		"a standard package that imports one": {
			code:   "import \"html/template\"\n\nvar Use = template.New\n",
			reason: "text/template, which this workspace uses,",
		},
		"net/rpc": {
			code: "import \"net/rpc\"\n\nvar Use = rpc.Register\n", reason: "net/rpc, which this workspace uses,",
		},
		"a dependency": {
			code: importing, more: dependencyOf("import \"reflect\"\n\n" +
				"func Use(given any) { find := reflect.ValueOf(given).MethodByName; _ = find }\n"),
			reason: "reflect, at example.com/dependency/dependency.go:5,",
		},
		"a dependency that asserts to an interface it spells": {
			code: importing, more: dependencyOf("func Use(given any) {\n" +
				"\tif found, is := given.(interface{ RunHTTP() }); is {\n\t\tfound.RunHTTP()\n\t}\n}\n"),
			reason: "an interface at example.com/dependency/dependency.go:4 names RunHTTP",
		},
		"a dependency that asserts to one a function declares": {
			code: importing, more: dependencyOf("func Use(given any) {\n\ttype runner interface{ RunHTTP() }\n" +
				"\t_, _ = given.(runner)\n}\n"),
			reason: "an interface at example.com/dependency/dependency.go:4 names RunHTTP",
		},
		"a dependency that asserts to the new name": {
			code: importing, more: dependencyOf("func Use(given any) { _, _ = given.(interface{ RunHttp() }) }\n"),
			reason: "an interface at example.com/dependency/dependency.go:3 names RunHttp, which this one would become",
		},
		"a constant that holds the new name": {
			code: "import \"reflect\"\n\n" +
				"func Use(given any) { reflect.ValueOf(given).MethodByName(\"RunHttp\") }\n",
			reason: "reflect, at internal/b/b.go:5, looks RunHttp up, which this one would become",
		},
		"a dependency that asserts to another method": {
			code: importing, more: dependencyOf("// Use knows of RunHTTP and asks for Run.\n" +
				"func Use(given any) { _, _ = given.(interface{ Run() }) }\n"),
		},
		"a dependency with a Method of its own": {
			code: importing, more: dependencyOf("import \"reflect\"\n\n" +
				"func Use(given any) (string, []string) {\n\t_ = reflect.TypeOf(given)\n" +
				"\treturn holder{}.Method(0), holder{}.Methods\n}\n"),
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files, wanted := lookupFixture(row.code, row.more)
			loaded := newFixture(test, files).load(test)
			result := Plan(loaded, propose(test, loaded, wanted), Options{})
			if row.reason == "" {
				requireAccepted(test, result, 1)
				return
			}
			requireRefused(test, result, "RunHTTP", "encoding guard")
			reason := result.Rejections[0].Reason
			const door = ", a type with this one becomes an interface at internal/a/a.go:7"
			if !strings.HasPrefix(reason, row.reason) || !strings.Contains(reason, door) {
				test.Errorf("refused as %q, want %q and %q", reason, row.reason, door)
			}
		})
	}
}

// What a door holds of a method is not only its receiver. Where a lookup is there, a method no value of whose type goes
// through a door is renamed all the same, and one an interface's own type gives is refused, by whatever interface it
// was written in, exported or not. Where none is, a type's text still spells the methods of an interface with no name.
func TestAMethodIsRefusedWhereATypeBehindADoorHoldsIt(test *testing.T) {
	test.Parallel()
	const lookup = "import \"reflect\"\n\n" +
		"func Use(given any, name string) { reflect.ValueOf(given).MethodByName(name) }\n\n"
	for name, row := range map[string]struct {
		code     string
		method   string
		accepted int
	}{
		"held by nobody": {
			code: lookup + "type handler struct{}\n\nfunc (handler) RunHTTP() {}\n", method: "RunHTTP", accepted: 1,
		},
		"promoted to one behind a door": {code: lookup + "type handler struct{}\n\nfunc (handler) RunHTTP() {}\n\n" +
			"type outer struct{ handler }\n\nvar Held any = outer{}\n", method: "RunHTTP"},
		"an interface's, whose method is behind one": {code: lookup + "type runner interface{ RunHTTP() }\n\n" +
			"type handler struct{}\n\nfunc (handler) RunHTTP() {}\n\nvar Held runner = handler{}\n", method: "RunHTTP"},
		"an interface's own, nobody gives": {
			code: lookup + "type runner interface{ RunHTTP() }\n\nvar Held any = []runner{}\n", method: "RunHTTP",
		},
		"one an interface behind a door embeds": {code: lookup + "type runner interface{ RunHTTP() }\n\n" +
			"type both interface{ runner }\n\nvar Held any = []both{}\n", method: "RunHTTP"},
		"one an interface behind a door is defined by": {code: lookup + "type runner interface{ RunHTTP() }\n\n" +
			"type other runner\n\nvar Held any = []other{}\n", method: "RunHTTP"},
		"an interface's own, unexported": {
			code: lookup + "type runner interface{ runHTTP() }\n\nvar Held any = []runner{}\n", method: "runHTTP",
		},
		"a struct's, unexported": {code: lookup + "type handler struct{}\n\nfunc (handler) runHTTP() {}\n\n" +
			"var Held any = handler{}\n", method: "runHTTP", accepted: 1},
		"a named interface's, and nothing looks one up": {
			code: "type runner interface{ RunHTTP() }\n\nvar Held any = []runner{}\n", method: "RunHTTP", accepted: 1,
		},
		"an unnamed interface's, and nothing looks one up": {
			code: "var Held any = []interface{ RunHTTP() }{}\n", method: "RunHTTP",
		},
		"an unnamed interface's, unexported": {
			code: "var Held any = []interface{ runHTTP() }{}\n", method: "runHTTP",
		},
		"one an unnamed interface embeds": {
			code:   "type runner interface{ RunHTTP() }\n\nvar Held any = []interface{ runner; Other() }{}\n",
			method: "RunHTTP",
		},
		"an unnamed interface's behind no door": {
			code:   lookup + "func run(from interface{ RunHTTP() }) { from.RunHTTP() }\n",
			method: "RunHTTP", accepted: 1,
		},
	} {
		loaded := newFixture(test, map[string]string{"internal/a/a.go": "package a\n\n" + row.code}).load(test)
		var proposals []Proposal
		for _, analyzed := range loaded.Analyzed {
			for identifier, object := range analyzed.TypesInfo.Defs {
				if identifier.Name == row.method {
					newName := strings.Replace(row.method, "HTTP", "Http", 1)
					proposals = append(proposals, Proposal{Package: analyzed, Object: object, NewName: newName})
				}
			}
		}
		if result := Plan(loaded, proposals, Options{}); len(proposals) == 0 || len(result.Accepted) != row.accepted {
			test.Errorf("%s: %d proposed, renamed %+v, refused %+v", name, len(proposals), result.Accepted,
				result.Rejections)
		}
	}
}

// A dependency that can't be read, or whose use of one of the names can't be resolved, may look a method up.
func TestADependencyThatCannotBeReadMayLookAMethodUp(test *testing.T) {
	test.Parallel()
	fixture := newFixture(test, map[string]string{
		"unresolved.go": "package dependency\n\nimport \"example.com/missing\"\n\nvar Used = missing.Given.Method(0)\n",
		"broken.go":     "package dependency\n\nfunc Method( {\n",
		"quiet.go":      "package dependency\n\nimport \"example.com/missing\"\n\nvar Used = missing.Given\n",
	})
	for name, want := range map[string]string{
		"unresolved.go": "Method has no type at example.com/dependency/unresolved.go:5",
		"broken.go":     "expected",
		"absent.go":     "no such file",
		"quiet.go":      "",
	} {
		lookups := &methodLookups{fileSet: token.NewFileSet(), declared: map[string]*types.Package{}}
		reason := lookups.inDependency(&packages.Package{
			PkgPath: "example.com/dependency", GoFiles: []string{filepath.Join(fixture.root, name)},
		})
		if want == "" && reason != "" || want != "" && !strings.Contains(reason, want) {
			test.Errorf("%s: %q, want %q", name, reason, want)
		}
	}
}

// A package whose interfaces can't be read may name any method, the standard library's as much as a module's.
func TestInterfacesThatCannotBeReadMayNameAnyMethod(test *testing.T) {
	test.Parallel()
	fixture := newFixture(test, map[string]string{
		"broken.go": "package errors\n\ntype runner interface{ RunHTTP( }\n",
	})
	for name, want := range map[string]string{"broken.go": "expected", "absent.go": "no such file"} {
		for path, module := range map[string]*packages.Module{
			"errors": nil, "example.com/dependency": {Path: "example.com/dependency"},
		} {
			lookups := &methodLookups{
				renaming: &renaming{candidates: map[Key]*candidate{
					{}: {Rename: Rename{Kind: KindMethod, OldName: "RunHTTP"}},
				}},
				dependencies: map[string]*packages.Package{
					path: {PkgPath: path, Module: module, GoFiles: []string{filepath.Join(fixture.root, name)}},
				},
				fileSet: token.NewFileSet(), declared: map[string]*types.Package{}, named: map[string]string{},
			}
			lookups.find()
			unread := path + ", which cohere could not read"
			if !strings.HasPrefix(lookups.any, unread) || !strings.Contains(lookups.any, want) {
				test.Errorf("%s in %s: %q, want %q", name, path, lookups.any, want)
			}
		}
	}
}

// The standard library asserts to interfaces it only spells where it uses them, as errors does to one with an Unwrap,
// so a method of that name keeps it where a value goes through a door, and one of a type nobody hands on doesn't.
func TestAMethodTheStandardLibraryAssertsToKeepsItsName(test *testing.T) {
	test.Parallel()
	loaded := newFixture(test, map[string]string{
		"internal/a/a.go": "package a\n\nimport \"errors\"\n\ntype joined struct{}\n\n" +
			"func (joined) Unwrap() []error { return nil }\n\nfunc (joined) Error() string { return \"\" }\n\n" +
			"type apart struct{}\n\nfunc (apart) Unwrap() []error { return nil }\n\n" +
			"func Is(target error) bool { return errors.Is(joined{}, target) }\n",
	}).load(test)
	result := Plan(loaded, propose(test, loaded,
		target{PackageSuffix: "internal/a", Name: "Unwrap", Kind: KindMethod, Owner: "joined", NewName: "Open"},
		target{PackageSuffix: "internal/a", Name: "Unwrap", Kind: KindMethod, Owner: "apart", NewName: "Open"},
	), Options{})
	requireAccepted(test, result, 1)
	if renamed := result.Accepted[0].Position; renamed.Line != 13 {
		test.Errorf("renamed the Unwrap at %s, want the one at line 13, of the type nobody hands on", renamed)
	}
	if len(result.Rejections) != 1 || !strings.HasPrefix(result.Rejections[0].Reason, "an interface at errors/") {
		test.Errorf("refused %+v, want the one errors names", result.Rejections)
	}
}

// A package in no module is the standard library's only where its path could not be a module's, since every dependency
// is in none where modules are off.
func TestOnlyAStandardPackageIsTakenForOne(test *testing.T) {
	test.Parallel()
	for path, want := range map[string]bool{
		"net/rpc": true, "vendor/golang.org/x/net/idna": true, "example.com/dependency": false,
	} {
		if got := isStandard(&packages.Package{PkgPath: path}); got != want {
			test.Errorf("%s in no module: %t, want %t", path, got, want)
		}
	}
	if isStandard(&packages.Package{PkgPath: "local", Module: &packages.Module{Path: "local"}}) {
		test.Error("a package in a module is taken for a standard one")
	}
}

// The standard packages this installation's own source holds a lookup in, by what each name resolves to, are the ones
// the guard names: a release that adds one turns this red.
func TestTheStandardLibrarysMethodLookupsAreTheOnesNamed(test *testing.T) {
	test.Parallel()
	library := standardLibrary(test)
	if len(library) < 200 {
		test.Fatalf("read %d packages of the standard library, which holds more", len(library))
	}
	lookups := &methodLookups{fileSet: token.NewFileSet(), declared: map[string]*types.Package{}}
	var found []string
	for _, path := range slices.Sorted(maps.Keys(library)) {
		// reflect's own methods call one another, and a program with reflect alone looks nothing up.
		if path == "reflect" {
			continue
		}
		if reason := lookups.inDependency(library[path]); reason != "" {
			test.Log(reason)
			found = append(found, path)
		}
	}
	if want := slices.Sorted(maps.Keys(standardMethodLookups)); !slices.Equal(found, want) {
		test.Errorf("the standard library looks a method up in %q, and the guard names %q", found, want)
	}
}

// standardLibrary is each package of this installation's standard library, by path, with the files of every platform
// together, so a lookup only another platform builds is read too. What two platforms both declare is declared twice,
// which the lookups pass over.
func standardLibrary(test *testing.T) map[string]*packages.Package {
	test.Helper()
	source := filepath.Join(go_root.GoRoot(test), "src")
	library := map[string]*packages.Package{}
	imports := map[string]map[string]bool{}
	walkError := filepath.WalkDir(source, func(path string, entry fs.DirEntry, pathError error) error {
		if pathError != nil {
			return pathError
		}
		name := entry.Name()
		if entry.IsDir() {
			// No program can import a command, and go builds nothing under the other two.
			if path == filepath.Join(source, "cmd") || name == "testdata" || strings.HasPrefix(name, "_") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		file, parseError := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly|parser.ParseComments)
		if parseError != nil {
			return parseError
		}
		// A program a package's folder keeps for go run, which no build of the package holds.
		if file.Name.Name == "main" {
			return nil
		}
		relative, relativeError := filepath.Rel(source, filepath.Dir(path))
		if relativeError != nil {
			return relativeError
		}
		packagePath := filepath.ToSlash(relative)
		if library[packagePath] == nil {
			library[packagePath] = &packages.Package{PkgPath: packagePath, Imports: map[string]*packages.Package{}}
			imports[packagePath] = map[string]bool{}
		}
		library[packagePath].GoFiles = append(library[packagePath].GoFiles, path)
		for _, spec := range file.Imports {
			imported, unquoteError := strconv.Unquote(spec.Path.Value)
			if unquoteError != nil {
				return unquoteError
			}
			imports[packagePath][imported] = true
		}
		return nil
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	for packagePath, written := range imports {
		for path := range written {
			imported := library[path]
			if imported == nil {
				imported = library["vendor/"+path]
			}
			if imported != nil {
				library[packagePath].Imports[path] = imported
			}
		}
	}
	return library
}
