package load

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"testing"

	"golang.org/x/tools/go/packages"

	"github.com/system-inc/cohere/internal/go_language/export_data"
)

// sharedInstanceDependency is dep, whose G[int] is F's result and whose G[T].Clone returns H[T], so H[int] is born
// only when an importer first asks G[int] for its methods (#bd31yd3).
const sharedInstanceDependency = "package dep\n\ntype G[T any] []T\n\ntype H[T any] []T\n\n" +
	"func F() (g G[int]) { return }\n\nfunc (G[T]) Clone() (c H[T]) { return }\n"

// sharedInstanceFiles are a module whose a and b import dep and mid and are checked beside each other: a reads Clone's
// result as a call's, which go/types reads unlocked to see whether it is complete, and b ranges over it, which
// expands it under its own lock. They do so of dep's G[int] and of mid's W, a G[string] mid's own checker makes,
// which no walk of dep sees, so another package's instance must never stop mid's walk.
var sharedInstanceFiles = map[string]string{
	"go.mod":     "module example.com/shared\n\ngo 1.21\n",
	"dep/dep.go": sharedInstanceDependency,
	"mid/mid.go": "package mid\n\nimport \"example.com/shared/dep\"\n\nvar W dep.G[string]\n",
	"a/a.go": "package a\n\nimport (\n\t\"example.com/shared/dep\"\n\t\"example.com/shared/mid\"\n)\n\n" +
		"func Use() {\n\tx := dep.F().Clone()\n\ty := mid.W.Clone()\n\t_, _ = x, y\n}\n",
	"b/b.go": "package b\n\nimport (\n\t\"example.com/shared/dep\"\n\t\"example.com/shared/mid\"\n)\n\n" +
		"func Use() {\n\tfor range dep.F().Clone() {\n\t}\n\tfor range mid.W.Clone() {\n\t}\n}\n",
}

// genericMethodFiles are a module whose dep's G has a method To with a type parameter of its own, whose result is a G
// of it, so each instance's To leads to another G, which the load must expand as far as an importer reads and no
// further.
var genericMethodFiles = map[string]string{
	"go.mod": "module example.com/shared\n\ngo 1.27\n",
	"dep/dep.go": "package dep\n\ntype G[T any] []T\n\nfunc F() (g G[int]) { return }\n\n" +
		"func (G[T]) To[U any]() (c G[U]) { return }\n\nfunc (G[T]) Clone() (c G[T]) { return }\n",
	"a/a.go": "package a\n\nimport \"example.com/shared/dep\"\n\n" +
		"func Use() {\n\tx := dep.F().To[string]().Clone()\n\t_ = x\n}\n",
	"b/b.go": "package b\n\nimport \"example.com/shared/dep\"\n\n" +
		"func Use() {\n\tfor range dep.F().To[string]().Clone() {\n\t}\n}\n",
}

// swappedInstanceFiles are a module whose dep's G[K, V].Swap returns a G[V, K], so G[string, int] is born only when an
// importer first asks G[int, string] for its methods, and is an instance of the same generic, which never grows: what
// a guard against types that grow must not take for one (#2xn3qbq). beside is more of dep's source.
func swappedInstanceFiles(beside string) map[string]string {
	return map[string]string{
		"go.mod": "module example.com/shared\n\ngo 1.21\n",
		"dep/dep.go": "package dep\n\ntype G[K, V any] []K\n\nfunc F() (g G[int, string]) { return }\n\n" +
			"func (G[K, V]) Swap() (c G[V, K]) { return }\n" + beside,
		"a/a.go": "package a\n\nimport \"example.com/shared/dep\"\n\nfunc Use() {\n\tx := dep.F().Swap()\n\t_ = x\n}\n",
		"b/b.go": "package b\n\nimport \"example.com/shared/dep\"\n\n" +
			"func Use() {\n\tfor range dep.F().Swap() {\n\t}\n}\n",
	}
}

// dependencyRestorer restores dep alone from exportData, as a run restores a package from the findings cache or
// the system cache.
type dependencyRestorer struct {
	exportData []byte
}

// Restore is dep's restore.
func (restorer *dependencyRestorer) Restore(
	_ string,
	_ types.Sizes,
	reachable []*packages.Package,
	_ []*packages.Package,
	_ *FolderPackages,
) map[*packages.Package]*Restored {
	restored := map[*packages.Package]*Restored{}
	for _, each := range reachable {
		if each.PkgPath == "example.com/shared/dep" {
			restored[each] = &Restored{ReadExportData: func() ([]byte, error) { return restorer.exportData, nil }}
		}
	}
	return restored
}

// dependencyExportData is dep checked alone and written as export data.
func dependencyExportData(test *testing.T) []byte {
	test.Helper()
	fileSet := token.NewFileSet()
	parsed, parseError := parser.ParseFile(fileSet, "dep.go", sharedInstanceDependency, 0)
	if parseError != nil {
		test.Fatal(parseError)
	}
	checked, checkError := (&types.Config{}).Check("example.com/shared/dep", fileSet, []*ast.File{parsed}, nil)
	if checkError != nil {
		test.Fatal(checkError)
	}
	written, writeError := export_data.Write(fileSet, checked)
	if writeError != nil {
		test.Fatal(writeError)
	}
	return written
}

// Two packages checked at once share no instance go/types has yet to expand, whether their dependencies were checked
// from source, checked for their types alone as a run checks every package it doesn't lint, or restored from export
// data: each is expanded at its hand-off, before its done closes and its importers start (#bd31yd3). A package
// checked for its types alone records its instances all the same, since the walk starts from them (#36wzn2t). Under
// -race each step fails within its rounds when a package is handed on unexpanded; without -race it proves only that
// the fixture loads as it should. A dependency go/types finds an error in is handed on as whole as any other, an
// instance of the same generic with its arguments swapped among what it holds.
func TestTwoImportersCheckedAtOnceShareNoInstanceLeftToExpand(test *testing.T) {
	test.Parallel()
	for _, step := range []struct {
		name      string
		restorer  func(test *testing.T) Restorer
		typesOnly bool
		files     map[string]string
		rounds    int
		errors    int
	}{
		{"dependency checked from source", func(*testing.T) Restorer { return nil }, false, sharedInstanceFiles, 20, 0},
		{"dependency checked for its types alone", func(*testing.T) Restorer { return nil }, true, sharedInstanceFiles,
			20, 0},
		{"dependency's method with a type parameter of its own", func(*testing.T) Restorer { return nil }, false,
			genericMethodFiles, 20, 0},
		{"dependency restored from export data", func(test *testing.T) Restorer {
			return &dependencyRestorer{exportData: dependencyExportData(test)}
		}, false, sharedInstanceFiles, 20, 0},
		{"dependency's arguments swapped", func(*testing.T) Restorer { return nil }, false, swappedInstanceFiles(""),
			200, 0},
		{"dependency's arguments swapped beside an error", func(*testing.T) Restorer { return nil }, false,
			swappedInstanceFiles("\nvar wrong string = 1\n"), 200, 1},
	} {
		test.Run(step.name, func(test *testing.T) {
			test.Parallel()
			directory := test.TempDir()
			writeListingFiles(test, directory, step.files)
			restorer := step.restorer(test)
			for range step.rounds {
				loaded, loadError := PackagesCached(directory, []string{"./a", "./b"}, []string{"GOWORK=off"}, nil,
					Caching{Restorer: restorer, rootSyntaxOnly: step.typesOnly})
				if loadError != nil {
					test.Fatal(loadError)
				}
				if len(loaded.Diagnostics) != step.errors {
					test.Fatalf("the load found %+v, want %d errors", loaded.Diagnostics, step.errors)
				}
				if restorer != nil && loaded.PackagesFromExportData != 1 {
					test.Fatalf("want dep restored from export data, got %d packages from it",
						loaded.PackagesFromExportData)
				}
			}
		})
	}
}
