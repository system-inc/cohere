package go_language

import (
	"go/token"
	"go/types"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
	"honnef.co/go/tools/analysis/facts/deprecated"

	"github.com/system-inc/cohere/internal/go_language/build_reads"
	"github.com/system-inc/cohere/internal/go_language/check"
	"github.com/system-inc/cohere/internal/go_language/fact_reach"
)

// deprecatedKind is one way a declaration of reader's, on one line, uses api's Old, which declaration declares.
type deprecatedKind struct {
	name        string
	declaration string
	target      string
	// neverStands is whether Target is a variable or a constant, which stands in no build, rather than a function.
	neverStands bool
}

// deprecatedKinds are Old as each kind a paragraph can carry on to beside a function, which
// TestADeprecationCarriedPastAnEmptyGroupTakesItsUserOut holds, each used in a function's body, in its signature
// alone, and in a variable's or a constant's value or its type. No target writes an any, which would take its body
// out for a presence row and hide whether the deprecation does.
var deprecatedKinds = []deprecatedKind{
	{name: "constant in a body", declaration: "const Old = 1", target: "func Target() int { return api.Old }"},
	{name: "variable in a body", declaration: "var Old = 1", target: "func Target() int { return api.Old }"},
	{name: "type in a body", declaration: "type Old struct{ Field int }",
		target: "func Target() int { return api.Old{Field: 1}.Field }"},
	{name: "type of a parameter", declaration: "type Old struct{ Field int }",
		target: "func Target(api.Old) int { return 1 }"},
	{name: "type of a result", declaration: "type Old struct{ Field int }",
		target: "func Target() (made api.Old) { return made }"},
	{name: "constant in a signature", declaration: "const Old = 1",
		target: "func Target(sized [api.Old]int) int { return len(sized) }"},
	{name: "function in a signature", declaration: "func Old() int { return 1 }",
		target: "func Target(sized [unsafe.Sizeof(api.Old())]int) int { return len(sized) }"},
	{name: "constant in an initializer", declaration: "const Old = 1", target: "var Target = api.Old",
		neverStands: true},
	{name: "type of a variable", declaration: "type Old int", target: "var Target api.Old = 1", neverStands: true},
	// The record holds the type of each value among its initializer's uses, so only a constant is the type's alone.
	{name: "constant in the type of a variable", declaration: "const Old = 1",
		target: "var Target [api.Old]int = [1]int{}", neverStands: true},
	{name: "constant in a constant", declaration: "const Old = 1", target: "const Target = api.Old", neverStands: true},
	{name: "type of a constant", declaration: "type Old int", target: "const Target api.Old = 1", neverStands: true},
	{name: "alias of a constant", declaration: "type Old = int", target: "const Target api.Old = 1", neverStands: true},
}

// deprecatedKindFiles are a module whose reader uses api's Old by kind, where the paragraph that deprecates Old sits
// above an empty group in the file of api's only the host compiles, or only windows. Gone is deprecated in every
// build, so every run has a finding.
func deprecatedKindFiles(kind deprecatedKind, onHost bool) map[string]string {
	paragraph := "package api\n\n// Deprecated: use New.\nvar ()\n"
	files := map[string]string{
		"go.mod":              "module example.com/deprecatedkinds\n\ngo 1.24\n",
		"api/part_other.go":   "//go:build !windows\n\npackage api\n",
		"api/part_windows.go": paragraph,
		"api/shared.go": "// Package api declares Old.\npackage api\n\n" + kind.declaration +
			"\n\n// Deprecated: use New.\nconst Gone = 1\n",
		"reader/reader.go": "// Package reader uses api.Old.\npackage reader\n\n" +
			"import \"example.com/deprecatedkinds/api\"\n\n// Always is a deprecated use in every build.\n" +
			"var Always = api.Gone\n\n" + kind.target + "\n",
	}
	if strings.Contains(kind.target, "unsafe.") {
		files["reader/reader.go"] = strings.Replace(files["reader/reader.go"], "import ",
			"import \"unsafe\"\nimport ", 1)
	}
	if onHost {
		files["api/part_other.go"] = "//go:build !windows\n\n" + paragraph
		files["api/part_windows.go"] = "package api\n"
	}
	return files
}

// A deprecation carried past an empty group reaches a constant, a variable or a type as it reaches a function
// (#wzrvyyh), and SA1019 reads it wherever a declaration names the object, a function's signature among the places.
// So whatever kind Old is and wherever Target names it, windows's own findings are the same with the standing
// bodies' switch on as with it off, whether the paragraph is the host's or windows's: a function leaves the standing
// set for "deprecation", and a variable or a constant, which never stands, leaves the body differential's
// comparison, which fails nothing.
func TestADeprecationOfAnyKindTakesItsUserOut(test *testing.T) {
	test.Parallel()
	for _, kind := range deprecatedKinds {
		for _, onHost := range []bool{true, false} {
			side := "windows's"
			if onHost {
				side = "the host's"
			}
			test.Run(kind.name+", "+side, func(test *testing.T) {
				test.Parallel()
				root := test.TempDir()
				writeFixtureFiles(test, root, deprecatedKindFiles(kind, onHost))
				settled := settleFactTree(test, root, "example.com/deprecatedkinds/reader")
				if reason := settled.bodies["Target"].reason; reason != "" {
					test.Fatalf("the reach reached Target for %q, want it unreached, so that only the facts can take "+
						"it out", reason)
				}
				if !kind.neverStands {
					settled.requireRemovedBy(test, "Target", "Old", "deprecation")
				}
				usesOld := func(findings []check.Finding) bool {
					return slices.ContainsFunc(findings, func(finding check.Finding) bool {
						return finding.Rule == "cohere-go/SA1019" && strings.Contains(finding.Message, "api.Old ")
					})
				}
				if usesOld(settled.host.result.Findings) != onHost || usesOld(settled.run.result.Findings) == onHost {
					test.Errorf("Target's use of Old is a deprecated use on the host %t and on windows %t, want one "+
						"alone, %s", usesOld(settled.host.result.Findings), usesOld(settled.run.result.Findings), side)
				}
				if settled.run.bodyDifferential == nil {
					test.Fatal("windows's build ran no body differential")
				}
				if failures := settled.run.bodyDifferential.failures; len(failures) > 0 {
					test.Errorf("windows's body differential failed\n%s\nwant no failure", strings.Join(failures, "\n"))
				}

				requireDeprecationsAlikeSwitched(test, deprecatedKindFiles(kind, onHost))
			})
		}
	}
}

// A declaration that is deprecated itself may use what is deprecated (deprecated_use's enclosingDeclaration), so its
// findings turn on its own deprecation, which an empty group's paragraph can carry to it in one build alone, whatever
// it declares: an init function and a function or a variable named `_`, which no identity names, as well as the rest.
// Everything each uses is deprecated alike in both builds. So windows's own findings are the same with the standing
// bodies' switch on as with it off: a function leaves the standing set for "deprecation", and a variable or a constant,
// which never stands, leaves the body differential's comparison.
func TestADeclarationsOwnDeprecationTakesItOut(test *testing.T) {
	test.Parallel()
	for _, each := range []struct {
		name string
		// target is reader's first declaration, which the paragraph reaches, and body its name in the census where it
		// is a function.
		target string
		body   string
	}{
		{"function", "func Target() int { return api.Gone }", "Target"},
		{"init function", "func init() { Kept = api.Gone }", "init"},
		{"blank function", "func _() int { return api.Gone }", "_"},
		{"blank function's signature", "func _(sized [api.Gone]int) int { return len(sized) }", "_"},
		{"variable", "var Target = api.Gone", ""},
		{"blank variable", "var _ = api.Gone", ""},
		{"blank variable beside another", "var _, Target = 1, api.Gone", ""},
		{"constant", "const Target = api.Gone", ""},
		{"blank constant", "const _ = api.Gone", ""},
	} {
		for _, onHost := range []bool{true, false} {
			side := "windows's"
			if onHost {
				side = "the host's"
			}
			test.Run(each.name+", "+side, func(test *testing.T) {
				test.Parallel()
				paragraph := "package reader\n\n// Deprecated: use New.\nvar ()\n"
				files := map[string]string{
					"go.mod": "module example.com/owndeprecation\n\ngo 1.24\n",
					"api/api.go": "// Package api declares Gone.\npackage api\n\n" +
						"// Deprecated: use New.\nconst Gone = 1\n",
					"reader/part_other.go":   "//go:build !windows\n\npackage reader\n",
					"reader/part_windows.go": paragraph,
					"reader/reader.go": "// Package reader uses api.Gone.\npackage reader\n\n" +
						"import \"example.com/owndeprecation/api\"\n\n" + each.target + "\n\n" +
						"// Kept is written by none but an init function.\nvar Kept int\n\n" +
						"// A second init function, whose deprecation is its own.\nfunc init() { Kept++ }\n\n" +
						"// Always is a deprecated use in every build.\nfunc Always() int { return api.Gone }\n",
				}
				if onHost {
					files["reader/part_other.go"] = "//go:build !windows\n\n" + paragraph
					files["reader/part_windows.go"] = "package reader\n"
				}
				root := test.TempDir()
				writeFixtureFiles(test, root, files)
				settled := settleFactTree(test, root, "example.com/owndeprecation/reader")
				uses := func(findings []check.Finding) int {
					found := 0
					for _, finding := range findings {
						if finding.Rule == "cohere-go/SA1019" {
							found++
						}
					}
					return found
				}
				wantHost, wantWindows := 2, 1
				if onHost {
					wantHost, wantWindows = 1, 2
				}
				if host, windows := uses(settled.host.result.Findings),
					uses(settled.run.result.Findings); host != wantHost || windows != wantWindows {
					test.Errorf("the host finds %d deprecated uses and windows %d, want %d and %d", host, windows,
						wantHost, wantWindows)
				}
				requireNoDifferentialFailure(test, settled)
				var left []fact_reach.Reason
				for _, removal := range settled.settlement.Removed {
					left = append(left, removal.Reason)
				}
				if want := []fact_reach.Reason{"deprecation"}; each.body != "" && !slices.Equal(left, want) ||
					each.body == "" && len(left) > 0 {
					test.Errorf("bodies left for %q, want %s's alone to leave, for its deprecation", left, each.name)
				}
				requireDeprecationsAlikeSwitched(test, files)
			})
		}
	}
}

// requireDeprecationsAlikeSwitched requires windows's own findings over the module of files to be the same with the
// standing bodies' switch on as with it off.
func requireDeprecationsAlikeSwitched(test *testing.T, files map[string]string) {
	test.Helper()
	var own [2][]string
	for index, switched := range []bool{false, true} {
		root := test.TempDir()
		writeFixtureFiles(test, root, files)
		pipeline, _ := runOverConfigured(test, root, exitFindings, func(pipeline *pipeline) {
			pipeline.bodyReachCensus = filepath.Join(test.TempDir(), "reach.txt")
			pipeline.standingBodies = switched
		}, "--no-cache", "--no-fix", "--build-dependence")
		if len(pipeline.buildRuns) != 2 {
			test.Fatalf("want the host's build and windows's, got %d runs", len(pipeline.buildRuns))
		}
		own[index] = rawFindings(pipeline.buildRuns[1], root)
	}
	if !slices.Equal(own[0], own[1]) {
		test.Errorf("windows's own findings with the standing bodies' switch on are\n%s\nwant those with it off\n%s",
			strings.Join(own[1], "\n"), strings.Join(own[0], "\n"))
	}
}

// A deprecation that reads the same in both builds takes nothing out: Target names a deprecated object of every kind,
// a generic type's field and an interface's method among them, and objects that aren't deprecated, in its signature
// and its body, and stands, each compared equal. The second leg compares them as Target stands, and fails nothing. No
// field here is of a type an instance could make a print function, whose user leaves for a wrapper fact.
func TestADeprecationAlikeInBothBuildsLeavesItsUserStanding(test *testing.T) {
	test.Parallel()
	const gone = "// Deprecated: use New.\n"
	root := test.TempDir()
	writeFixtureFiles(test, root, map[string]string{
		"go.mod":              "module example.com/alike\n\ngo 1.24\n",
		"api/part_other.go":   "//go:build !windows\n\npackage api\n\nconst platform = 1\n",
		"api/part_windows.go": "package api\n\nconst platform = 2\n",
		"api/shared.go": "// Package api declares deprecated objects of every kind.\npackage api\n\n" +
			gone + "const Constant = 1\n\n" + gone + "var Variable = 1\n\n" +
			gone + "type Kind struct{ Kept int }\n\n" +
			"// Box holds a value.\ntype Box[T any] struct {\n\t" + gone + "\tValue []T\n\n\tKept []T\n}\n\n" +
			gone + "func (box Box[T]) Take() T { return box.Kept[0] }\n\n" +
			"// Doer does.\ntype Doer interface {\n\t" + gone + "\tDo() int\n\n\tDone() int\n}\n\n" +
			"// Current isn't deprecated.\ntype Current int\n",
		"reader/reader.go": "// Package reader uses what api declares.\npackage reader\n\n" +
			"import \"example.com/alike/api\"\n\n" +
			"func Target(kind api.Kind, box api.Box[int], doer api.Doer, sized [api.Constant]int) api.Current {\n" +
			"\ttotal := api.Constant + api.Variable + kind.Kept + len(box.Value) + len(box.Kept) + len(sized)\n" +
			"\treturn api.Current(total + box.Take() + doer.Do() + doer.Done())\n}\n",
	})
	settled := settleFactTree(test, root, "example.com/alike/reader")
	if reason := settled.bodies["Target"].reason; reason != "" {
		test.Fatalf("the reach reached Target for %q, want it unreached, so that only the facts can take it out",
			reason)
	}
	if removal, removed := settled.removal(test, "Target"); removed {
		test.Errorf("Target left the standing set by %q for %q, want it standing", removal.Object, removal.Reason)
	}
	requireNoDifferentialFailure(test, settled)
	if compared := settled.run.bodyDifferential.standingCompared[deprecated.Analyzer.Name]; compared < 11 {
		test.Errorf("the second leg compared %d deprecations, want each of the eleven objects of api's Target names",
			compared)
	}
}

// The second leg alone: once the facts' reach compares a deprecation, no fixture leaves a user of one that differs
// standing, so the leg is asked of a host's side and a build's capture made by hand. A type's deprecation that differs
// fails its standing user, by the user's body or by its signature, and none that has left.
func TestTheSecondLegFailsAStandingUserOfADeprecationThatDiffers(test *testing.T) {
	test.Parallel()
	api := types.NewPackage("example.com/api", "api")
	old := types.NewTypeName(token.NoPos, api, "Old", nil)
	types.NewNamed(old, types.Typ[types.Int], nil)
	api.Scope().Insert(old)
	renderer := build_reads.NewIdentityRenderer(token.NewFileSet(), nil)
	identity := renderer.Object(old)
	key, isKnown := factReachObject(identity)
	if !isKnown {
		test.Fatalf("want Old's identity known, got %s", identity)
	}
	place := fact_reach.Place{File: "reader.go", Offset: 10}
	using := map[fact_reach.Object][]fact_reach.Place{key: {place}}
	const words = "Deprecated: use New."
	lost := []string{`example.com/api.Old () fact_deprecated: host "Deprecated: use New.", build ""`}
	for _, each := range []struct {
		name       string
		users      map[fact_reach.Object][]fact_reach.Place
		signatures map[fact_reach.Object][]fact_reach.Place
		built      map[types.Object]string
		stands     bool
		failures   []string
	}{
		{"equal", using, using, map[types.Object]string{old: words}, true, nil},
		{"lost in a body", using, nil, nil, true, lost},
		{"lost in a signature", nil, using, nil, true, lost},
		{"no standing user", using, using, nil, false, nil},
	} {
		test.Run(each.name, func(test *testing.T) {
			test.Parallel()
			hosted := &factReachPackage{users: each.users, signatureUsers: each.signatures,
				deprecations: []fact_reach.PushedObject{{Object: key, Identity: identity,
					Pushed: map[string]string{deprecated.Analyzer.Name: words}}}}
			captured := &check.FactReachPackage{Pushed: map[string]map[types.Object]string{
				deprecated.Analyzer.Name: each.built,
			}}
			differential := &buildBodyDifferential{standingCompared: map[string]int{}, standingFailed: map[string]int{}}
			var failures []string
			differential.compareStandingPushed(hosted, map[fact_reach.Place]bool{place: each.stands}, captured,
				&packages.Package{PkgPath: "example.com/reader"}, renderer,
				func(_ fact_reach.Place, name string, kind string, host string, built string) {
					failures = append(failures, name+" "+kind+": host "+host+", build "+built)
				})
			if !slices.Equal(failures, each.failures) {
				test.Errorf("the second leg failed %q, want %q", failures, each.failures)
			}
		})
	}
}

// A package that declares nothing but constants has no body to stand, and is settled all the same, so a constant
// whose deprecated use differs leaves the body differential's comparison there as anywhere.
func TestAPackageOfConstantsAloneIsSettledForTheirDeprecations(test *testing.T) {
	test.Parallel()
	files := deprecatedKindFiles(deprecatedKind{declaration: "const Old = 1", target: "const Target = api.Old"}, true)
	files["always/always.go"] = strings.NewReplacer("package reader", "package always",
		"Package reader", "Package always", "\n\nconst Target = api.Old", "").Replace(files["reader/reader.go"])
	files["reader/reader.go"] = "// Package reader is a constant.\npackage reader\n\n" +
		"import \"example.com/deprecatedkinds/api\"\n\nconst Target = api.Old\n"
	root := test.TempDir()
	writeFixtureFiles(test, root, files)
	settled := settleFactTree(test, root, "example.com/deprecatedkinds/reader")
	if standing := settled.settlement.Standing; len(standing) > 0 {
		test.Errorf("%v stand in a package of constants alone", standing)
	}
	requireNoDifferentialFailure(test, settled)
}

// The second leg over a function no identity names, asked by hand as it is of the rest above: an init function whose
// deprecation differs fails where it stands, and it alone, though another starts before it in the file.
func TestTheSecondLegFailsAStandingUnnamedFunctionWhoseDeprecationDiffers(test *testing.T) {
	test.Parallel()
	const words = "Deprecated: use New."
	fileSet := token.NewFileSet()
	file := fileSet.AddFile("reader.go", -1, 100)
	own := types.NewPackage("example.com/reader", "reader")
	// Two init functions, one starting at 10 and one at 50, each named five bytes on.
	second := types.NewFunc(file.Pos(55), own, "init", types.NewSignatureType(nil, nil, nil, nil, nil, false))
	place := fact_reach.Place{File: "reader.go", Offset: 50}
	first := fact_reach.Place{File: "reader.go", Offset: 10}
	for _, each := range []struct {
		name     string
		hosted   string
		built    map[types.Object]string
		stands   bool
		failures []fact_reach.Place
	}{
		{"equal", words, map[types.Object]string{second: words}, true, nil},
		{"lost", words, nil, true, []fact_reach.Place{place}},
		{"invented", "", map[types.Object]string{second: words}, true, []fact_reach.Place{place}},
		{"not standing", words, nil, false, nil},
	} {
		test.Run(each.name, func(test *testing.T) {
			test.Parallel()
			hosted := &factReachPackage{starts: declarationStarts{"reader.go": {10, 50}},
				unnamed: []fact_reach.UnnamedDeclaration{{Object: unnamedObject(first), Place: first},
					{Object: unnamedObject(place), Place: place, Deprecation: each.hosted}}}
			captured := &check.FactReachPackage{Pushed: map[string]map[types.Object]string{
				deprecated.Analyzer.Name: each.built,
			}}
			differential := &buildBodyDifferential{standingCompared: map[string]int{}}
			var failures []fact_reach.Place
			differential.compareStandingUnnamed(hosted, map[fact_reach.Place]bool{first: true, place: each.stands},
				captured, own, fileSet, func(failed fact_reach.Place, _ string, _ string, _ string, _ string) {
					failures = append(failures, failed)
				})
			if !slices.Equal(failures, each.failures) {
				test.Errorf("the second leg failed at %v, want %v", failures, each.failures)
			}
		})
	}
}

// A host that never ran the deprecated facts analyzer read no deprecation, so its side lists none to compare, by name
// or by place, and nothing waits on one: a build that compared its own with nothing would take bodies out for a fact
// no finding of the host's rests on.
func TestASideWhoseHostReadNoDeprecationComparesNone(test *testing.T) {
	test.Parallel()
	fixture, _ := checkedFactsFixture(test)
	inputs := fixture.inputs()
	if _, isRun := inputs.pushed[deprecated.Analyzer.Name]; isRun {
		test.Fatal("the fixture's host ran the deprecated facts analyzer, want one that did not")
	}
	hosted := newFactReachPackage(inputs)
	if len(hosted.deprecations) > 0 || len(hosted.unnamed) > 0 || len(hosted.signatureUsers) > 0 ||
		len(hosted.initializers.deprecated) > 0 {
		test.Errorf("the side compares %v by name and %v by place, with signature users %v and %v an initializer's, "+
			"want none", hosted.deprecations, hosted.unnamed, hosted.signatureUsers, hosted.initializers.deprecated)
	}
}
