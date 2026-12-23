package generated_project

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/locale"

	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// generated is the project of size files from seed, failing test when there is none.
func generated(test *testing.T, size int, seed uint64) Project {
	test.Helper()
	return generatedWith(test, size, seed, Extras{})
}

// generatedWith is generated with extras.
func generatedWith(test *testing.T, size int, seed uint64, extras Extras) Project {
	test.Helper()
	project, generateError := Generate(size, seed, extras)
	if generateError != nil {
		test.Fatal(generateError)
	}
	return project
}

// texts is files by path, with each of edits made over them.
func texts(files []File, edits ...Edit) map[string]string {
	byPath := map[string]string{}
	for _, file := range files {
		byPath[file.Path] = file.Text
	}
	for _, edit := range edits {
		for _, file := range edit.Files {
			byPath[file.Path] = file.Text
		}
	}
	return byPath
}

// importedPath is a file a module imports by the project's alias.
var importedPath = regexp.MustCompile(`from '@project/([^']+)'`)

// reaching is every file of byPath that reaches the one at target through its imports, target among them.
func reaching(byPath map[string]string, target string) map[string]bool {
	importers := map[string][]string{}
	for name, text := range byPath {
		for _, match := range importedPath.FindAllStringSubmatch(text, -1) {
			importers[match[1]] = append(importers[match[1]], name)
		}
	}
	reached, queue := map[string]bool{target: true}, []string{target}
	for len(queue) > 0 {
		imported := strings.TrimSuffix(queue[0], path.Ext(queue[0]))
		queue = queue[1:]
		for _, importer := range importers[imported] {
			if !reached[importer] {
				reached[importer] = true
				queue = append(queue, importer)
			}
		}
	}
	return reached
}

// The same size and seed give the same bytes, and another seed gives others.
func TestASizeAndASeedMakeOneProject(test *testing.T) {
	test.Parallel()
	first, again, other := generated(test, 300, 7), generated(test, 300, 7), generated(test, 300, 8)
	if !slices.Equal(first.Files, again.Files) {
		test.Error("two projects of 300 files from seed 7 differ")
	}
	if slices.Equal(first.Files, other.Files) {
		test.Error("seeds 7 and 8 made the same project")
	}
}

// The recursive types are added to one module in twenty and change no other file, so what is measured with them is
// compared with what was measured without.
func TestTheRecursiveTypesAreAllThatTheyChange(test *testing.T) {
	test.Parallel()
	plain := texts(generated(test, 400, 1).Files)
	recursive := texts(generatedWith(test, 400, 1, Extras{Recursive: true}).Files)
	changed := 0
	for name, text := range recursive {
		if plain[name] == text {
			continue
		}
		changed++
		if !strings.HasPrefix(text, plain[name]) || !strings.Contains(text, "TreeInterface") {
			test.Errorf("%s changed by more than the recursive types added at its end", name)
		}
	}
	if len(recursive) != len(plain) || changed != 20 {
		test.Errorf("%d of %d files changed, where 20 of %d should", changed, len(recursive), len(plain))
	}
}

// The installed packages declare as many classes as they were asked for, and the program loads every one of their files
// by a class it imports of each package. With callable copies alone, no other copy is in the project.
func TestThePackagesDeclareTheClassesAskedFor(test *testing.T) {
	test.Parallel()
	byPath := texts(generatedWith(test, 200, 1, Extras{PackageClasses: 1234, OnlyCallableCopies: true}).Files)
	classes, copied := 0, 0
	for name, text := range byPath {
		if strings.HasPrefix(name, "node_modules/example-methods-") {
			classes += strings.Count(text, "export declare class ")
			if strings.Contains(name, "/workers-") {
				folder := path.Dir(name)
				exported := "export * from './" + strings.TrimSuffix(path.Base(name), ".d.ts") + "';"
				if !strings.Contains(byPath[folder+"/index.d.ts"], exported) ||
					!strings.Contains(byPath[usedWorkersPath], "from '"+path.Base(folder)+"';") {
					test.Errorf("%s is loaded by no file of the project's", name)
				}
			}
			continue
		}
		copied += strings.Count(text, "return { ...handle };")
		if strings.Contains(text, "{ ...sample") || strings.Contains(text, "{ ...shape") ||
			strings.Contains(text, "{...properties}") {
			test.Errorf("%s holds another copy than a callable one", name)
		}
	}
	if classes != 1234 || copied == 0 {
		test.Errorf("the packages declare %d classes, want 1234, and %d files copy a callable value", classes, copied)
	}
}

// A project has as many TypeScript files of its own as it was asked for, and one too small to hold every kind is
// refused.
func TestAProjectHasTheSizeAskedFor(test *testing.T) {
	test.Parallel()
	for _, size := range []int{SmallestSize, 101, 2000} {
		count := 0
		for name := range texts(generated(test, size, 1).Files) {
			if strings.HasPrefix(name, "source/") {
				count++
			}
		}
		if count != size {
			test.Errorf("a project of %d files has %d", size, count)
		}
	}
	if _, generateError := Generate(SmallestSize-1, 1, Extras{}); generateError == nil {
		test.Errorf("a project of %d files was made", SmallestSize-1)
	}
}

// The hub, the middle and the leaf are each reached by their share of the files, whatever the size: an edit to one
// moves that share, which is what a measurement of the edit rests on.
func TestTheHubTheMiddleAndTheLeafKeepTheirShares(test *testing.T) {
	test.Parallel()
	for _, size := range []int{200, 2000, 6000} {
		byPath := texts(generated(test, size, 1).Files)
		for _, place := range []struct {
			path   string
			lowest float64
			most   float64
		}{
			{path: hubPath, lowest: 0.80, most: 0.92},
			{path: middlePath + ".ts", lowest: 0.28, most: 0.38},
			{path: leafPath + ".ts", lowest: 0.02, most: 0.05},
		} {
			share := float64(len(reaching(byPath, place.path))) / float64(size)
			if share < place.lowest || share > place.most {
				test.Errorf("%.3f of %d files reach %s, want %.2f to %.2f", share, size, place.path, place.lowest,
					place.most)
			}
		}
	}
}

// Every kind of class is in the smallest project, with a road, a copy and a rendered component, so no size leaves one
// of them unmeasured.
func TestTheSmallestProjectHoldsEveryKind(test *testing.T) {
	test.Parallel()
	all := ""
	for _, file := range generated(test, SmallestSize, 1).Files {
		all += file.Text
	}
	for name, written := range map[string]string{
		"a class with its own accessor":       "    get weight(): number {",
		"a class that inherits one":           "Gauge extends BaseGauge {",
		"a generic class":                     "Gauge<Value> {",
		"an accessor under a symbol":          "get [Symbol.toStringTag](): string {",
		"a package's class":                   "export declare class CarriedPart {",
		"a class carried to an interface":     "ShapeInterface {\n    return new ",
		"a copy of an interface's value":      "return { ...sample, taken: ",
		"a component that spreads its props":  "return <div {...properties} />;",
		"a component rendered in the project": "title=\"other\" />",
	} {
		if !strings.Contains(all, written) {
			test.Errorf("the smallest project has no %s, written %q", name, written)
		}
	}
}

// An edit that brings a finding brings it to a file that doesn't reach what was edited, so a cache keyed on what a
// file imports would miss it.
func TestAFindingAnEditBringsIsOutOfItsReach(test *testing.T) {
	test.Parallel()
	project := generated(test, SmallestSize, 1)
	brought := 0
	for _, edit := range project.Edits {
		byPath := texts(project.Files, edit)
		for _, finding := range edit.Finds {
			brought++
			if _, written := byPath[finding]; !written {
				test.Errorf("%s brings a finding to %s, which the project doesn't hold", edit.Name, finding)
			}
			for _, file := range edit.Files {
				if reaching(byPath, file.Path)[finding] {
					test.Errorf("%s brings a finding to %s, which reaches %s", edit.Name, finding, file.Path)
				}
			}
		}
	}
	if brought == 0 {
		test.Error("no edit brings a finding")
	}
}

// The project type-checks as it stands, after each edit, and after the last edit of every file at once: a type error
// ends a run before lint, and a measurement of one would say nothing.
func TestEveryStateTypeChecks(test *testing.T) {
	test.Parallel()
	project := generated(test, 120, 1)
	states := map[string]map[string]string{
		"as it stands": texts(project.Files),
		"every edit's": texts(project.Files, project.Edits...),
		"recursive":    texts(generatedWith(test, 120, 1, Extras{Recursive: true}).Files),
		"patterns":     texts(generatedWith(test, 120, 1, Extras{Patterns: true}).Files),
		"packages":     texts(generatedWith(test, 120, 1, Extras{PackageClasses: 130}).Files),
		"callable alone": texts(generatedWith(test, 120, 1,
			Extras{PackageClasses: 130, OnlyCallableCopies: true}).Files),
		"walked": texts(generatedWith(test, SmallestSize, 1, Extras{Walked: true}).Files),
	}
	for _, edit := range project.Edits {
		states[edit.Name] = texts(project.Files, edit)
	}
	for name, byPath := range states {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			for _, found := range typeErrors(test, byPath) {
				test.Error(found)
			}
		})
	}
}

// A project whose hub lost its interface has type errors, so TestEveryStateTypeChecks reads the files it is given.
func TestABrokenProjectHasTypeErrors(test *testing.T) {
	test.Parallel()
	broken := Edit{Files: []File{{Path: hubPath, Text: "export {};\n"}}}
	if len(typeErrors(test, texts(generated(test, SmallestSize, 1).Files, broken))) == 0 {
		test.Error("a project whose hub exports nothing type-checked")
	}
}

// typeErrors is every error the compiler reports over byPath's files, its settings' among them.
func typeErrors(test *testing.T, byPath map[string]string) []string {
	test.Helper()
	placed := map[string]string{}
	for name, text := range byPath {
		placed["/project/"+name] = text
	}
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: "/project/tsconfig.json",
		CurrentDirectory:      "/project",
		FileSystem:            program.NewMemoryFileSystem(placed),
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	parts := graph.AllDiagnosticParts(context.Background())
	var found []string
	for _, diagnostic := range slices.Concat(parts.All(), parts.Global, graph.ConfigurationDiagnostics()) {
		place := "no file"
		if diagnostic.File() != nil {
			place = diagnostic.File().FileName().AsString()
		}
		text := diagnostic.Localize(locale.Locale{})
		found = append(found, fmt.Sprintf("%s: TS%d %s", place, diagnostic.Code(), text))
	}
	return found
}
