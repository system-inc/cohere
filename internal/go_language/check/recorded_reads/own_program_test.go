package recorded_reads

import (
	"fmt"
	"go/types"
	"testing"
)

// A run builds the functions of every package no rule walks, a dependency a rule asks a fact of, in one program
// (fact_resolver.Resolver), whose canonizer and types.Context hand back the first of two identical types they met. Two
// are identical and spelled apart where one names an alias, as []os.DirEntry and []fs.DirEntry are, so a package may be
// handed a type as another spelled it, by which was built first, and read an alias it never met: io/fs, which os
// imports, was heard reading os.DirEntry. No answer about it turns on that: in a build where the alias stands for
// something else the two types aren't identical, and it is handed its own. So each package is heard over a canonizer
// and a context of its own, and reads the types it met itself, in every order.

// ownProgramPlacings are the lines that have the canonizer answer the package being heard from its own types alone.
var ownProgramPlacings = []placing{
	{file: "intermediate_representation/canonizer.go",
		after: "func (canonizer *canonizer) List(ts []types.Type) *typeList {\n",
		added: "\tcanonizer = canonizer.ofReader()\n"},
	{file: "intermediate_representation/canonizer.go",
		after: "func (canonizer *canonizer) Type(goType types.Type) types.Type {\n",
		added: "\tcanonizer = canonizer.ofReader()\n"},
	{file: "intermediate_representation/canonizer.go", after: "type canonizer struct {\n",
		added: "\tofReaders map[*types.Package]*canonizer\n"},
}

// ownProgramSource is a file the overlay adds to intermediate_representation, for ownProgramPlacings.
const ownProgramSource = `package intermediate_representation

import "go/types"

func (shared *canonizer) ofReader() *canonizer {
	reader := types.Reader()
	if reader == nil {
		return shared
	}
	shared.mutex.Lock()
	defer shared.mutex.Unlock()
	if shared.ofReaders == nil {
		shared.ofReaders = map[*types.Package]*canonizer{}
	}
	if shared.ofReaders[reader] == nil {
		shared.ofReaders[reader] = newCanonizer()
	}
	return shared.ofReaders[reader]
}
`

// contextOf is the context a package is heard over where the program's is shared.
type contextOf struct {
	shared *types.Context
	reader *types.Package
}

// Reader is the package whose reads the running goroutine makes, nil for none.
func (heard *listener) Reader() *types.Package {
	into := heard.armed()
	if into == nil || into.by == byChecker {
		return nil
	}
	return into.own
}

// ContextOf is the context the running goroutine's reads are made over in place of shared, one for each package, until
// forget.
func (heard *listener) ContextOf(shared *types.Context) *types.Context {
	reader := heard.Reader()
	if shared == nil || reader == nil {
		return shared
	}
	heard.contextsLock.Lock()
	defer heard.contextsLock.Unlock()
	of := contextOf{shared: shared, reader: reader}
	if heard.contexts[of] == nil {
		heard.contexts[of] = types.NewContext()
	}
	return heard.contexts[of]
}

// aliasSpelled is a tree whose one walked package, asks, asks whether each dependency's function returns nil. The
// dependency spelled instantiates a generic function with a type that names os.DirEntry, an alias, and each of readers
// instantiates it with the identical type that names what the alias stands for, and names the alias nowhere.
func aliasSpelled(readers int) map[string]string {
	sorted := func(entry string) string {
		return "func Sorted(names []" + entry + ") error {\n" +
			"\tslices.SortFunc(names, func(left, right " + entry + ") int {\n" +
			"\t\treturn len(left.Name()) - len(right.Name())\n\t})\n\treturn nil\n}\n"
	}
	files := map[string]string{
		"go.mod":             "module example.com/tree\n\ngo 1.27\n",
		"spelled/spelled.go": "package spelled\n\nimport (\n\t\"os\"\n\t\"slices\"\n)\n\n" + sorted("os.DirEntry"),
	}
	imports, asked := "\t\"example.com/tree/spelled\"\n", "\tif spelled.Sorted(nil) != nil {\n\t\tcount++\n\t}\n"
	for index := range readers {
		name := fmt.Sprintf("reader%d", index)
		files[name+"/"+name+".go"] = "package " + name + "\n\nimport (\n\t\"io/fs\"\n\t\"slices\"\n\n" +
			"\t_ \"example.com/tree/spelled\"\n)\n\n" + sorted("fs.DirEntry")
		imports += "\t\"example.com/tree/" + name + "\"\n"
		asked += "\tif " + name + ".Sorted(nil) != nil {\n\t\tcount++\n\t}\n"
	}
	files["asks/asks.go"] = "package asks\n\nimport (\n" + imports + ")\n\nfunc Count() (count int) {\n" + asked +
		"\treturn count\n}\n"
	return files
}

// What a package reads doesn't turn on which package's functions a run built first: each of many reads the identical
// type another spelled with an alias, and none is heard reading the alias (ownProgramPlacings). Red without a program
// of its own for each, whenever one reader is built after spelled.
func TestATypeAnotherPackageSpelledIsNoReadOfThisOne(test *testing.T) {
	test.Parallel()
	asked := writtenTree(test, aliasSpelled(16))
	asked.Patterns = []string{"./asks"}
	requireHeld(test, hear(test, request{Trees: []tree{asked}}))
}
