package recorded_reads

import (
	"errors"
	"go/types"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"

	"github.com/system-inc/cohere/internal/go_language/rule"
)

// The prefixes of the platform package's types its importer names, and of their twins it never does.
const (
	namedPrefix   = "Named"
	unnamedPrefix = "Unnamed"
)

// pastRecorderTree is a module whose reader names some of platform's types and none of their twins.
var pastRecorderTree = map[string]string{
	"go.mod": "module example.com/past\n\ngo 1.27\n",
	"reader/reader.go": "package reader\n\nimport \"example.com/past/platform\"\n\n" +
		"var Structure platform.NamedStructure\n\nvar Alias platform.NamedAlias\n\n" +
		"var Generic platform.NamedGeneric[int]\n",
	"platform/named.go":   "package platform\n" + platformTypes(namedPrefix),
	"platform/unnamed.go": "package platform\n" + platformTypes(unnamedPrefix),
}

// platformTypes declares a type of each kind a read can be of, each name prefixed.
func platformTypes(prefix string) string {
	return strings.ReplaceAll("\ntype @Structure struct{ Field int }\n\nfunc (@Structure) Open() {}\n\n"+
		"type @Alias = @Structure\n\ntype @Generic[@Held interface{ ~int }] struct{ Value @Held }\n", "@", prefix)
}

// pastRecorderKinds are the kinds of read pastRecorder makes of the types of one prefix.
var pastRecorderKinds = []string{kindAlias, kindConstraint, kindContent, kindUnderlying, kindLookup, kindMethods,
	kindMethodSet, kindParameters, kindScope}

// pastRecorder is a rule that asks platform's scope for its types and reads each, whether or not the package it runs
// on names it, and every name there, so what it reads of a type that package names is recorded and nothing else is.
var pastRecorder = rule.Rule{
	Name:   "cohere-go/reads-past-the-recorder",
	Origin: rule.OriginOwn,
	Analyzer: &analysis.Analyzer{
		Name: "reads_past_the_recorder",
		Doc:  "reads types of another package its own never names",
		Run: func(pass *analysis.Pass) (any, error) {
			for _, imported := range pass.Pkg.Imports() {
				if imported.Path() != "example.com/past/platform" {
					continue
				}
				imported.Scope().Names()
				if readError := errors.Join(readPlatform(imported, namedPrefix),
					readPlatform(imported, unnamedPrefix)); readError != nil {
					return nil, readError
				}
			}
			return nil, nil
		},
	},
}

// readPlatform reads the types of platform of one prefix in each of pastRecorderKinds.
func readPlatform(platform *types.Package, prefix string) error {
	structure, isStructure := platform.Scope().Lookup(prefix + "Structure").Type().(*types.Named)
	generic, isGeneric := platform.Scope().Lookup(prefix + "Generic").Type().(*types.Named)
	if !isStructure || !isGeneric {
		return errors.New("platform declares no " + prefix + " types")
	}
	types.Unalias(platform.Scope().Lookup(prefix + "Alias").Type())
	fieldOf(structure)
	structure.Method(0)
	types.LookupFieldOrMethod(structure, true, platform, "Open")
	types.NewMethodSet(structure)
	generic.TypeParams().At(0).Constraint()
	return nil
}

// writtenTree is a tree of a module of files, each by its slash-separated path and content, written for test alone.
func writtenTree(test *testing.T, files map[string]string) tree {
	test.Helper()
	root := test.TempDir()
	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if directoryError := os.MkdirAll(filepath.Dir(path), 0o700); directoryError != nil {
			test.Fatal(directoryError)
		}
		if writeError := os.WriteFile(path, []byte(content), 0o600); writeError != nil {
			test.Fatal(writeError)
		}
	}
	return tree{Root: root, Patterns: []string{"./..."},
		Environment: []string{"GO111MODULE=on", "GOPROXY=off", "GOWORK=off"}}
}

// recordedPast is a tree pastRecorder runs over, and the kind of read of one of its unnamed types that what its reader
// names compares all the same, empty for none.
type recordedPast struct {
	files    map[string]string
	compared string
}

// pastRecorderTrees are the trees pastRecorder runs over, by what may make one of platform's unnamed types look held: a
// hidden field of a type reader names, whose own line writes its properties and nothing it declares, and one struct
// declared as two types. In each the reader names no unnamed type, so nothing it reads of one is recorded.
func pastRecorderTrees() map[string]recordedPast {
	changed := func(file string, before string, after string) map[string]string {
		files := maps.Clone(pastRecorderTree)
		files[file] = strings.Replace(files[file], before, after, 1)
		return files
	}
	holding := func(held string) map[string]string {
		files := changed("platform/named.go", "package platform\n",
			"package platform\n\ntype NamedHolder struct{ hidden UnnamedStructure }\n")
		files["reader/reader.go"] += "\nvar Holder " + held + "platform.NamedHolder\n"
		return files
	}
	return map[string]recordedPast{
		"as they are": {files: pastRecorderTree},
		// A field's kind is one of the properties a value's hidden fields are written by.
		"in a hidden field of a value": {files: holding(""), compared: kindUnderlying},
		// Behind a pointer, what the holder declares is compared, and nothing of its hidden fields.
		"in a hidden field behind a pointer": {files: holding("*")},
		// What the struct is made of is compared for both types by the one the reader names.
		"declared as a type its importer names": {files: changed("platform/unnamed.go",
			"Structure struct{ Field int }", "Structure NamedStructure"), compared: kindContent},
	}
}

// A rule that reads a type of another package its own never names is named with each kind of read it made, and what it
// reads of a type its package names is held: so the judgment can fail, by each kind, and doesn't fail everything.
func TestAReadPastTheRecorderIsNamed(test *testing.T) {
	test.Parallel()
	for name, past := range pastRecorderTrees() {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			requirePastRecorder(test, past.compared,
				hear(test, request{PastRecorder: true, Trees: []tree{writtenTree(test, past.files)}}))
		})
	}
}

// requirePastRecorder fails test unless what heard finds unheld is each kind of read pastRecorder makes of the types
// its tree's reader never names, but compared, and nothing else.
func requirePastRecorder(test *testing.T, compared string, heard report) {
	test.Helper()
	requireTypeChecked(test, heard)
	for _, failure := range heard.Failures {
		test.Errorf("not heard whole: %s", failure)
	}
	unheld := map[string]bool{}
	for _, each := range heard.Judged.Unheld {
		if each.By != pastRecorder.Analyzer.Name {
			test.Errorf("%s reads the %s of %s unheld, which no rule of ours should here", each.By, each.Kind, each.Of)
			continue
		}
		if !strings.HasPrefix(each.Reader, "check/recorded_reads/") {
			test.Errorf("the %s of %s is told as read at %s, which isn't where", each.Kind, each.Of, each.Reader)
		}
		if strings.Contains(each.Of+each.Name, namedPrefix) {
			test.Errorf("the %s of %s %s is unheld, though its reader names it", each.Kind, each.Of, each.Name)
		}
		unheld[each.Kind] = true
	}
	want := slices.Sorted(slices.Values(append([]string{kindNames}, pastRecorderKinds...)))
	want = slices.DeleteFunc(want, func(kind string) bool { return kind == compared })
	if found := slices.Sorted(maps.Keys(unheld)); !slices.Equal(found, want) {
		test.Errorf("the kinds of read found unheld are %v, want %v", found, want)
	}
}
