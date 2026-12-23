package package_closure

import (
	"maps"
	"slices"
	"testing"
	"testing/fstest"
)

// closureTree is a workspace of two modules: engine, started from, whose tests import helper and tested, which embeds
// from a test file alone; middle, which engine imports, and whose own tests import outside; side, in the workspace's
// other module, which only a Windows file of middle's imports; and packages under directories go reads none in.
var closureTree = map[string]string{
	"go.work":              "go 1.27\n\nuse (\n\t.\n\t./modules/side\n\t./libraries/unchecked\n)\n",
	"go.mod":               "module example.com/tree\n\ngo 1.27\n",
	"modules/side/go.mod":  "module example.com/side\n\ngo 1.27\n",
	"modules/side/side.go": "package side\n",
	"engine/engine.go":     "package engine\n\nimport (\n\t\"fmt\"\n\n\t\"example.com/tree/middle\"\n)\n",
	"engine/engine_test.go": "package engine\n\nimport (\n\t\"example.com/tree/helper\"\n" +
		"\t\"example.com/tree/tested\"\n)\n",
	"engine/deeper/deeper.go":   "package deeper\n\nimport \"example.com/tree/gone\"\n",
	"engine/testdata/data.go":   "package data\n\nimport \"example.com/tree/outside\"\n",
	"engine/_kept/kept.go":      "package kept\n\nimport \"example.com/tree/outside\"\n",
	"middle/middle.go":          "package middle\n",
	"middle/middle_windows.go":  "package middle\n\nimport \"example.com/side\"\n",
	"middle/middle_test.go":     "package middle\n\nimport \"example.com/tree/outside\"\n",
	"middle/middle_amd64.s":     "TEXT\n",
	"tested/tested.go":          "package tested\n",
	"tested/tested_test.go":     "package tested\n\nimport _ \"embed\"\n\n//go:embed wants\nvar wants string\n",
	"tested/wants/one.txt":      "one\n",
	"middle/README.md":          "# middle\n",
	"helper/helper.go":          "package helper\n\nimport _ \"embed\"\n\n//go:embed words\nvar words string\n",
	"helper/words/deep/one.txt": "one\n",
	"outside/outside.go":        "package outside\n",
}

// mapped is files as a file system.
func mapped(files map[string]string) fstest.MapFS {
	tree := fstest.MapFS{}
	for name, contents := range files {
		tree[name] = &fstest.MapFile{Data: []byte(contents)}
	}
	return tree
}

// The closure is the packages the patterns name, what their tests import, and what each of those imports however deep
// and whatever its build tags, across the workspace's modules, a dependency's own tests' imports left out as go leaves
// them; and it holds each one's Go files and build files, a test among them, and all below one whose files or tests
// embed.
func TestAClosureHoldsWhatGoReadsOfItsPackages(test *testing.T) {
	test.Parallel()
	closure, readError := Read(mapped(closureTree), []string{"./engine/..."})
	if readError != nil {
		test.Fatal(readError)
	}
	want := []string{"engine", "engine/deeper", "gone", "helper", "middle", "modules/side", "tested"}
	if directories := slices.Sorted(maps.Keys(closure.directories)); !slices.Equal(directories, want) {
		test.Errorf("the closure's packages are %q, want %q", directories, want)
	}
	for entryPath, held := range map[string]bool{
		"engine/engine.go": true, "engine/engine_test.go": true, "engine/arrives_windows.go": true,
		"middle/middle_test.go": true, "middle/middle_amd64.s": true, "middle/arrives.syso": true,
		"modules/side/side.go": true, "helper/words/deep/one.txt": true, "helper/words/arrives.txt": true,
		"tested/wants/one.txt": true, "gone/arrives.go": true, "engine/deeper/deeper.go": true,
		"Middle/Arrives.GO": true, "middle/arrives.S": true,
		"middle/README.md": false, "outside/outside.go": false, "engine/testdata/data.go": false,
		"engine/arrives/arrives.go": false, "top.go": false, "go.mod": false,
	} {
		if closure.Holds(entryPath) != held {
			test.Errorf("%s: held %t, want %t", entryPath, !held, held)
		}
	}
}

// Each tree is read afresh: a package that arrives below a pattern's `/...` is held, and so is one a held file comes to
// import. A pattern without one names its own directory alone.
func TestAClosureFollowsTheTreeItIsReadFrom(test *testing.T) {
	test.Parallel()
	moved := maps.Clone(closureTree)
	moved["engine/arrives/arrives.go"] = "package arrives\n"
	moved["middle/middle.go"] = "package middle\n\nimport _ \"example.com/tree/outside\"\n"
	closure, readError := Read(mapped(moved), []string{"./engine/..."})
	if readError != nil {
		test.Fatal(readError)
	}
	for _, entryPath := range []string{"engine/arrives/arrives.go", "outside/outside.go"} {
		if !closure.Holds(entryPath) {
			test.Errorf("%s isn't held", entryPath)
		}
	}
	alone, aloneError := Read(mapped(moved), []string{"./engine"})
	if aloneError != nil {
		test.Fatal(aloneError)
	}
	if !alone.Holds("engine/engine.go") || alone.Holds("engine/arrives/arrives.go") {
		test.Error("the pattern ./engine doesn't name the engine directory's package alone")
	}
}

// A pattern that names no package is refused, whether its directory is gone or holds no Go file, and so is a go.work
// that doesn't read, since a closure read of either would hold too little.
func TestAClosureThatCannotBeReadIsRefused(test *testing.T) {
	test.Parallel()
	for _, pattern := range []string{"./missing/...", "./helper/words/...", "../elsewhere/..."} {
		if _, readError := Read(mapped(closureTree), []string{"./engine/...", pattern}); readError == nil {
			test.Errorf("the pattern %q was read", pattern)
		}
	}
	broken := maps.Clone(closureTree)
	broken["go.work"] = "use ("
	if _, readError := Read(mapped(broken), []string{"./engine/..."}); readError == nil {
		test.Error("a go.work that doesn't parse was read")
	}
}
