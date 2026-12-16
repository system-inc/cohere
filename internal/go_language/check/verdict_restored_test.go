package check

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/build_reads"
	"github.com/system-inc/cohere/internal/go_language/export_data"
)

// The restored fixture's paths: hidden declares an unexported type with a Close method, and an unexported close, that
// nothing exported reaches, so its export data leaves the type out, and its user asks which method of its closure fixes
// its own Close, which that type's answers for a rule that reads unexported types' methods, and none answers for one
// that reads only exported ones.
const (
	restoredHiddenPath = "example.com/restored/hidden"
	restoredUserPath   = "example.com/restored/user"
)

// restoredSources are hidden and its user, by path.
var restoredSources = map[string]string{
	restoredHiddenPath: "package hidden\n\ntype closer struct{}\n\nfunc (closer) Close() error { return nil }\n\n" +
		"func (closer) close() {}\n\nfunc Count() int { return 1 }\n",
	restoredUserPath: "package user\n\nimport \"example.com/restored/hidden\"\n\n" +
		"type Mine struct{}\n\nfunc (Mine) Close() error { return nil }\n\nfunc (Mine) close() {}\n\n" +
		"func Use() int { return hidden.Count() }\n",
}

// restoredWorld is the fixture on the host, hidden and its user checked from source, the user's type reads recorded
// and a Method lookup of Close added, answered by hidden's closer or by none, and hidden as a build restores it from
// the host, read from the export data the host's check of it writes, which the build restored from hostHidden.
type restoredWorld struct {
	restoring    Restoring
	hostHidden   *types.Package
	exportHidden *types.Package
}

// checkedRestoredWorld checks the fixture on the host and reads hidden back from its export data, the Method lookup of
// Close answered by closer's Close when answered, and by none otherwise.
func checkedRestoredWorld(test *testing.T, answered bool) restoredWorld {
	test.Helper()

	fileSet := token.NewFileSet()
	parse := func(path string) *ast.File {
		parsed, parseError := parser.ParseFile(fileSet, path+".go", restoredSources[path], parser.SkipObjectResolution)
		if parseError != nil {
			test.Fatal(parseError)
		}
		return parsed
	}
	hostHidden, hiddenError := (&types.Config{}).Check(restoredHiddenPath, fileSet,
		[]*ast.File{parse(restoredHiddenPath)}, nil)
	if hiddenError != nil {
		test.Fatal(hiddenError)
	}
	typeInformation := &types.Info{
		Uses:       map[*ast.Ident]types.Object{},
		Defs:       map[*ast.Ident]types.Object{},
		Selections: map[*ast.SelectorExpr]*types.Selection{},
		Implicits:  map[ast.Node]types.Object{},
		Instances:  map[*ast.Ident]types.Instance{},
	}
	configuration := types.Config{Importer: importerFunction(func(path string) (*types.Package, error) {
		if path == restoredHiddenPath {
			return hostHidden, nil
		}
		return nil, fmt.Errorf("no package %s", path)
	})}
	hostUser, userError := configuration.Check(
		restoredUserPath,
		fileSet,
		[]*ast.File{parse(restoredUserPath)},
		typeInformation,
	)
	if userError != nil {
		test.Fatal(userError)
	}
	exportData, writeError := export_data.Write(fileSet, hostHidden)
	if writeError != nil {
		test.Fatal(writeError)
	}
	// Hidden imports nothing, so it reads against no other package.
	exportHidden, readError := export_data.Read(token.NewFileSet(), map[string]*types.Package{}, exportData,
		restoredHiddenPath)
	if readError != nil {
		test.Fatal(readError)
	}
	if exportHidden.Scope().Lookup("closer") != nil {
		test.Fatal("hidden's export data holds closer, which nothing exported reaches, so the fixture tells nothing")
	}
	reads := &build_reads.Reads{}
	// Without the syntax every read is judged by its closure: the lookup is what this fixture is about.
	reads.RecordTypes(hostUser, typeInformation, nil)
	lookup := askedBy(build_reads.Lookup{Query: build_reads.QueryMethod, Name: "Close",
		Subject: methodOf(hostUser, "Mine", "Close")})
	if answered {
		lookup.Found, lookup.Answer = true, methodOf(hostHidden, "closer", "Close")
	}
	reads.AddLookup(lookup)
	return restoredWorld{
		restoring:    Restoring{Path: restoredUserPath, Imports: []string{restoredHiddenPath}, Reads: reads},
		hostHidden:   hostHidden,
		exportHidden: exportHidden,
	}
}

// A method lookup holds in a build that restored a package of the closure from the host, though the export data its
// types were read from lacks the unexported type whose method answered it: the restored package's answer is the host's
// own, since checked from source it declares what the host's does. The same package checked from source in the build,
// as its export data stands for here, is asked for the answer there, and the type it lacks fails the lookup.
func TestAMethodLookupAsksAPackageRestoredFromTheHostOfTheHost(test *testing.T) {
	test.Parallel()

	world := checkedRestoredWorld(test, true)
	closure := map[string]*types.Package{restoredHiddenPath: world.exportHidden}
	for _, step := range []struct {
		name     string
		restored map[*types.Package]*types.Package
		want     string
	}{
		{"restored from the host", map[*types.Package]*types.Package{world.exportHidden: world.hostHidden}, ""},
		{"checked from source", nil,
			"L lookup Method Close: its answer " + restoredHiddenPath + ".Close is not in the build: the build's " +
				restoredHiddenPath + " has no closer.M0"},
	} {
		test.Run(step.name, func(test *testing.T) {
			test.Parallel()

			holds, why := TypesHold(world.restoring, closure, step.restored, measuredReadsBuild(), measuredReadsBuild())
			if holds != (step.want == "") || why != step.want {
				test.Errorf("want %t, %q, got %t, %q", step.want == "", step.want, holds, why)
			}
		})
	}
}

// A package the build restored from the host's run, which the host's side stands for, is never indexed by the build:
// its candidates are the host's own, and the build's index of it would be read by nobody (#yse6t59). The build still
// walks the closure the lookup asks of.
func TestTheBuildNeverIndexesARestoredPackageTheHostStandsFor(test *testing.T) {
	test.Parallel()

	world := checkedRestoredWorld(test, true)
	closure := map[string]*types.Package{restoredHiddenPath: world.exportHidden}
	restored := map[*types.Package]*types.Package{world.exportHidden: world.hostHidden}
	build := measuredReadsBuild()
	walked, indexed := map[*types.Package]int{}, map[*types.Package]int{}
	build.walking = func(root *types.Package) { walked[root]++ }
	build.indexing = func(declaring *types.Package) { indexed[declaring]++ }
	if holds, why := TypesHold(world.restoring, closure, restored, measuredReadsBuild(), build); !holds {
		test.Fatalf("the lookup does not hold: %s", why)
	}
	if walked[world.exportHidden] != 1 {
		test.Errorf("the build walked %s %d times, want once", restoredHiddenPath, walked[world.exportHidden])
	}
	if indexed[world.exportHidden] != 0 {
		test.Errorf("the build indexed %s %d times, want never", restoredHiddenPath, indexed[world.exportHidden])
	}
}

// The seam fixture's paths: closers declares an interface whose Close is the answer to its user's Method lookup of
// Close, which a concrete subject keeps only while the build still has that interface among its candidates.
const (
	seamClosersPath = "example.com/seam/closers"
	seamUserPath    = "example.com/seam/user"
)

// seamSources are closers and its user, by path.
var seamSources = map[string]string{
	seamClosersPath: "package closers\n\ntype Closer interface{ Close() error }\n",
	seamUserPath: "package user\n\nimport \"example.com/seam/closers\"\n\n" +
		"type Mine struct{}\n\nfunc (Mine) Close() error { return nil }\n\nvar _ closers.Closer = Mine{}\n",
}

// The build's filter of which packages a lookup reads is the verdict's, while its index is the build's: a package one
// verdict skips, restored there with the host's side standing for it, a later verdict of the same build that checked
// it from source still indexes and reads. Its Closer, whose Close answered the lookup, must be among the later
// verdict's candidates, or the answer reads as fixing nothing in the build.
func TestALaterVerdictIndexesAPackageAnEarlierOneSkipped(test *testing.T) {
	test.Parallel()

	fileSet := token.NewFileSet()
	check := func(path string, importer types.Importer, typeInformation *types.Info) *types.Package {
		parsed, parseError := parser.ParseFile(fileSet, path+".go", seamSources[path], parser.SkipObjectResolution)
		if parseError != nil {
			test.Fatal(parseError)
		}
		checked, checkError := (&types.Config{Importer: importer}).Check(
			path,
			fileSet,
			[]*ast.File{parsed},
			typeInformation,
		)
		if checkError != nil {
			test.Fatal(checkError)
		}
		return checked
	}
	// The host's closers and the build's, each checked from source, as a build that does not restore it has it.
	hostClosers, buildClosers := check(seamClosersPath, nil, nil), check(seamClosersPath, nil, nil)
	typeInformation := &types.Info{
		Uses:       map[*ast.Ident]types.Object{},
		Defs:       map[*ast.Ident]types.Object{},
		Selections: map[*ast.SelectorExpr]*types.Selection{},
		Implicits:  map[ast.Node]types.Object{},
		Instances:  map[*ast.Ident]types.Instance{},
	}
	hostUser := check(seamUserPath, importerFunction(func(path string) (*types.Package, error) {
		if path == seamClosersPath {
			return hostClosers, nil
		}
		return nil, fmt.Errorf("no package %s", path)
	}), typeInformation)
	reads := &build_reads.Reads{}
	reads.RecordTypes(hostUser, typeInformation, nil)
	reads.AddLookup(askedBy(build_reads.Lookup{Query: build_reads.QueryMethod, Name: "Close",
		Subject: methodOf(hostUser, "Mine", "Close"), Found: true,
		Answer: methodSetMember(hostClosers, "Closer", "Close")}))
	restoring := Restoring{Path: seamUserPath, Imports: []string{seamClosersPath}, Reads: reads}
	closure := map[string]*types.Package{seamClosersPath: buildClosers}
	host, build := measuredReadsBuild(), measuredReadsBuild()
	indexed := map[*types.Package]int{}
	build.indexing = func(declaring *types.Package) { indexed[declaring]++ }
	if holds, why := TypesHold(restoring, closure, map[*types.Package]*types.Package{buildClosers: hostClosers},
		host, build); !holds {
		test.Fatalf("the verdict that restored closers does not hold: %s", why)
	}
	if indexed[buildClosers] != 0 {
		test.Fatalf("the verdict that restored closers indexed it %d times, so the later one tells nothing",
			indexed[buildClosers])
	}
	if holds, why := TypesHold(restoring, closure, nil, host, build); !holds {
		test.Errorf("the later verdict, which checked closers from source, does not hold: %s", why)
	}
}

// Many verdicts, each with many Interface and Method lookups, over packages that share their imports, walk each
// root's closure once per build and index each package's methods at most once per build, however many lookups ask:
// the method index is built once, never per lookup or per verdict. The build indexes only what its lookups read, so
// its side counts the dependency once the build stops restoring it.
func TestTheMethodIndexIsBuiltOncePerBuild(test *testing.T) {
	test.Parallel()

	world := checkedRestoredWorld(test, false)
	host, build := NewReadsBuild(), NewReadsBuild()
	counted := func(counts map[*types.Package]int) func(*types.Package) {
		return func(counted *types.Package) { counts[counted]++ }
	}
	hostWalked, buildWalked := map[*types.Package]int{}, map[*types.Package]int{}
	hostIndexed, buildIndexed := map[*types.Package]int{}, map[*types.Package]int{}
	host.walking, build.walking = counted(hostWalked), counted(buildWalked)
	host.indexing, build.indexing = counted(hostIndexed), counted(buildIndexed)
	subject := world.restoring.Reads.Lookups()[0].Subject
	closure := map[string]*types.Package{restoredHiddenPath: world.exportHidden}
	for _, restored := range []map[*types.Package]*types.Package{{world.exportHidden: world.hostHidden}, nil} {
		for range 3 {
			reads := &build_reads.Reads{}
			for _, lookup := range world.restoring.Reads.Lookups() {
				reads.AddLookup(lookup)
			}
			for _, name := range []string{"Close", "Count", "Missing", "Close"} {
				reads.AddLookup(askedBy(build_reads.Lookup{Query: build_reads.QueryInterface, Name: name,
					Subject: subject}))
			}
			restoring := Restoring{Path: restoredUserPath, Imports: []string{restoredHiddenPath}, Reads: reads}
			reads.RecordTypes(subject.Pkg(), &types.Info{}, nil)
			if holds, why := TypesHold(restoring, closure, restored, host, build); !holds {
				test.Fatalf("the lookups of one source do not hold, restored %t: %s", restored != nil, why)
			}
		}
	}
	for side, counts := range map[string]map[*types.Package]int{
		"host's walks": hostWalked, "build's walks": buildWalked, "host's index": hostIndexed,
		"build's index": buildIndexed,
	} {
		if len(counts) == 0 {
			test.Errorf("the %s counted no package", side)
		}
		for counted, times := range counts {
			if times != 1 {
				test.Errorf("the %s counted %s %d times, want once", side, counted.Path(), times)
			}
		}
	}
}
