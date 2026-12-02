package go_types

import (
	"testing"
)

// sharedInstanceFiles are a module whose dep declares G[int] as F's result and H[T] as G's Clone result, so
// H[int] is born only when an importer first asks G[int] for its methods, and two importers ask for it: a
// reads Clone's result as a call's, which go/types reads unlocked to see whether it is complete, and b
// ranges over it, which expands it under its own lock (#v42qbm3). They do the same of mid's W, a G[string] mid's
// own checker makes, which no walk of dep sees, so another package's instance must never stop mid's walk.
var sharedInstanceFiles = map[string]string{
	"go.mod": "module example.com/shared\n\ngo 1.21\n",
	"dep/dep.go": "package dep\n\ntype G[T any] []T\n\ntype H[T any] []T\n\n" +
		"func F() (g G[int]) { return }\n\nfunc (G[T]) Clone() (c H[T]) { return }\n",
	"mid/mid.go": "package mid\n\nimport \"example.com/shared/dep\"\n\nvar W dep.G[string]\n",
	"a/a.go": "package a\n\nimport (\n\t\"example.com/shared/dep\"\n\t\"example.com/shared/mid\"\n)\n\n" +
		"func Use() {\n\tx := dep.F().Clone()\n\ty := mid.W.Clone()\n\t_, _ = x, y\n}\n",
	"b/b.go": "package b\n\nimport (\n\t\"example.com/shared/dep\"\n\t\"example.com/shared/mid\"\n)\n\n" +
		"func Use() {\n\tfor range dep.F().Clone() {\n\t}\n\tfor range mid.W.Clone() {\n\t}\n}\n",
}

// Two packages checked beside each other share no type go/types expands lazily: a checked package's every
// instance and method its declarations reach is expanded before an importer is handed it, so one checker
// never expands what another reads unlocked. Under -race this fails within its rounds when a load hands a
// package on unexpanded; without -race it proves only that the fixture loads clean.
func TestTwoImportersCheckedAtOnceShareNoTypeLeftToExpand(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	writeFiles(test, directory, sharedInstanceFiles)
	for range 20 {
		loaded, loadError := Load(Configuration{Directory: directory}, "./a", "./b")
		if loadError != nil {
			test.Fatal(loadError)
		}
		if problems := loaded.ErrorsAnywhere(); len(problems) > 0 {
			test.Fatalf("the fixture did not load clean: %v", problems)
		}
	}
}

// sharedExportFiles are a module whose two packages call strings.SplitSeq, read from export data with a product,
// whose result iter.Seq[string] the importer makes as an instance it never expands: a reads it as a call's result,
// unlocked, and b ranges over it, which expands it.
var sharedExportFiles = map[string]string{
	"go.mod": "module example.com/exported\n\ngo 1.24\n",
	"a/a.go": "package a\n\nimport (\n\t\"slices\"\n\t\"strings\"\n)\n\n" +
		"func Use(text string) []string { return slices.Collect(strings.SplitSeq(text, \",\")) }\n",
	"b/b.go": "package b\n\nimport \"strings\"\n\n" +
		"func Use(text string) {\n\tfor part := range strings.SplitSeq(text, \",\") {\n\t\t_ = part\n\t}\n}\n",
}

// Two packages checked at once share no instance of a package read from export data left to expand: the export
// importer expands every type a package's declarations reach before a checker is handed it. Under -race this fails
// when a load hands an export package on unexpanded, as guard's loads raced on Dec 2.
func TestTwoImportersCheckedAtOnceShareNoExportedInstanceLeftToExpand(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	writeFiles(test, directory, sharedExportFiles)
	exports, findError := Product{Name: "shared-export", Directory: directory, Patterns: []string{"./..."}}.Find()
	if findError != nil {
		test.Fatal(findError)
	}
	for range 20 {
		loaded, loadError := Load(Configuration{Directory: directory, Exports: exports}, "./a", "./b")
		if loadError != nil {
			test.Fatal(loadError)
		}
		if problems := loaded.ErrorsAnywhere(); len(problems) > 0 {
			test.Fatalf("the fixture did not load clean: %v", problems)
		}
	}
}
