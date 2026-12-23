//go:build unix

package main

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
)

// goPackagesTree is a workspace whose engine a reader's go child starts from: it imports middle, which imports side, in
// the workspace's other module, and its tests import helper, which embeds; nothing of it reaches outside.
var goPackagesTree = map[string]string{
	"go.work":                 "go 1.27\n\nuse (\n\t.\n\t./modules/side\n)\n",
	"go.mod":                  "module example.com/tree\n\ngo 1.27\n",
	"modules/side/go.mod":     "module example.com/side\n\ngo 1.27\n",
	"modules/side/side.go":    "package side\n",
	"engine/engine.go":        "package engine\n\nimport _ \"example.com/tree/middle\"\n",
	"engine/engine_test.go":   "package engine\n\nimport _ \"example.com/tree/helper\"\n",
	"middle/middle.go":        "package middle\n\nimport _ \"example.com/side\"\n",
	"middle/middle_test.go":   "package middle\n",
	"middle/middle_amd64.s":   "TEXT\n",
	"helper/helper.go":        "package helper\n\nimport _ \"embed\"\n\n//go:embed words.txt\nvar words string\n",
	"helper/words.txt":        "words\n",
	"outside/outside.go":      "package outside\n",
	"outside/outside_test.go": "package outside\n",
	"fixtures/one/one.go":     "package one\n",
	"README.md":               "# tree\n",
}

// goPackagesReader starts a go child from engine, and its test judges the fixtures it loads.
var goPackagesReader = whole_tree_readers.Reader{Directory: "engine", Keyed: true, StartsGo: "a fixture",
	Judges: []string{"fixtures/**"}, GoChildPackages: []string{"./engine/..."},
	NamesJudged: []string{"**/marker.conf"}, NamesJudgedReason: "a fixture", Reason: "a fixture"}

// goPackagesKey is reader's key over files, read as a job reads it: what its go child reads from every package of the
// tree, narrowed to the packages it starts from.
func goPackagesKey(test *testing.T, reader whole_tree_readers.Reader, files map[string]string) string {
	test.Helper()
	root, listing := committedTree(test, files)
	graph, graphError := readImportGraph(listing, root)
	if graphError != nil {
		test.Fatal(graphError)
	}
	childReads, readsError := goChildReadsOf(reader, root, listing, goChildReads(graph))
	if readsError != nil {
		test.Fatal(readsError)
	}
	key, _, keyError := wholeTreeKey(root, listing, reader, func(string) string { return "" }, "b", "r",
		&wholeTreeGo{root: "/go", toolchain: "t", settingValues: map[string]string{}, variables: map[string]string{}},
		nil, nil, nil, childReads, "26B131")
	if keyError != nil {
		test.Fatal(keyError)
	}
	return key
}

// A reader that names the packages its go child starts from runs again when a file go reads of those moves, or of any
// package of ours they import, in another module too, a package's tests, build files and what it embeds among them;
// when a package arrives where the child starts; when a held file comes to import a package, and then with each edit to
// that one; when any module file moves or arrives; and with what it judges. An edit to a package none of them imports,
// one arriving elsewhere or a document leaves its key, which each moves for a reader that names none.
func TestAReaderIsKeyedByThePackagesItsGoChildStartsFrom(test *testing.T) {
	test.Parallel()
	naming := goPackagesKey(test, goPackagesReader, goPackagesTree)
	namingNone := goPackagesReader
	namingNone.GoChildPackages, namingNone.NamesJudged = nil, nil
	unnarrowed := goPackagesKey(test, namingNone, goPackagesTree)
	for _, row := range []struct {
		name  string
		file  string
		text  string
		moves bool
	}{
		{name: "a package it starts from", file: "engine/engine.go", text: "\nvar edited int\n", moves: true},
		{name: "a test of one", file: "engine/engine_test.go", text: "\nvar edited int\n", moves: true},
		{name: "one it imports", file: "middle/middle.go", text: "\nvar edited int\n", moves: true},
		{name: "a test of one it imports", file: "middle/middle_test.go", text: "\nvar edited int\n", moves: true},
		{name: "an assembly file", file: "middle/middle_amd64.s", text: "TEXT\n", moves: true},
		{name: "one of another module", file: "modules/side/side.go", text: "\nvar edited int\n", moves: true},
		{name: "one its tests import", file: "helper/helper.go", text: "\nvar edited int\n", moves: true},
		{name: "a file one embeds", file: "helper/words.txt", text: "more\n", moves: true},
		{name: "a file arriving in one", file: "middle/fresh.go", text: "package middle\n", moves: true},
		{name: "a package arriving where it starts", file: "engine/fresh/fresh.go", text: "package fresh\n",
			moves: true},
		{name: "a module file", file: "modules/side/go.mod", text: "\nrequire example.com/other v1.0.0\n",
			moves: true},
		{name: "a module file arriving anywhere", file: "outside/go.mod", text: "module example.com/outside\n",
			moves: true},
		{name: "a fixture it judges", file: "fixtures/one/one.go", text: "\nvar edited int\n", moves: true},
		{name: "a fixture arriving", file: "fixtures/two/two.go", text: "package two\n", moves: true},
		{name: "a name it judges arriving anywhere", file: "outside/marker.conf", text: "on\n", moves: true},
		{name: "a module file in another case", file: "middle/Go.mod", text: "module example.com/middle\n",
			moves: true},
		{name: "a workspace in another case", file: "engine/GO.WORK", text: "go 1.27\n", moves: true},
		{name: "a package's file in another case", file: "Middle/fresh.go", text: "package middle\n", moves: true},
		{name: "a fixture in another case", file: "Fixtures/one/fresh.go", text: "package one\n", moves: true},
		{name: "a package nothing of it imports", file: "outside/outside.go", text: "\nvar edited int\n"},
		{name: "a test of one", file: "outside/outside_test.go", text: "\nvar edited int\n"},
		{name: "a file arriving in one", file: "outside/fresh.go", text: "package outside\n"},
		{name: "a package arriving elsewhere", file: "elsewhere/elsewhere.go", text: "package elsewhere\n"},
		{name: "a document arriving in one it starts from", file: "engine/NOTES.md", text: "# engine\n"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			edited := maps.Clone(goPackagesTree)
			edited[row.file] += row.text
			if moved := goPackagesKey(test, goPackagesReader, edited) != naming; moved != row.moves {
				test.Errorf("moved the key: %t, want %t", moved, row.moves)
			}
			if goPackagesKey(test, namingNone, edited) == unnarrowed {
				test.Error("left the key of a reader that names no package, so the edit shows nothing")
			}
		})
	}
	test.Run("a package a held file comes to import", func(test *testing.T) {
		test.Parallel()
		importing := maps.Clone(goPackagesTree)
		importing["middle/middle.go"] += "\nimport _ \"example.com/tree/outside\"\n"
		before := goPackagesKey(test, goPackagesReader, importing)
		if before == naming {
			test.Error("an import added to a held file left the key")
		}
		importing["outside/outside.go"] += "\nvar edited int\n"
		if goPackagesKey(test, goPackagesReader, importing) == before {
			test.Error("an edit to the package it came to import left the key")
		}
	})
}

// The proof of a reader that names the packages its go child starts from refuses each read of a file no package of
// theirs holds, and of a name looked for and not found whose arrival would leave the key, whether its own test made the
// read or opened what its child did; and it vouches for a file and an absence the key holds.
func TestAReadPastThePackagesAGoChildStartsFromIsRefused(test *testing.T) {
	test.Parallel()
	root, listing := committedTree(test, goPackagesTree)
	graph, graphError := readImportGraph(listing, root)
	if graphError != nil {
		test.Fatal(graphError)
	}
	childReads, readsError := goChildReadsOf(goPackagesReader, root, listing, goChildReads(graph))
	if readsError != nil {
		test.Fatal(readsError)
	}
	for read, isVouched := range map[string]bool{
		"middle/middle.go": true, "middle/absent.go": true, "helper/words.txt": true, "outside": true,
		"outside/go.mod": true, "outside/marker.conf": true, "fixtures/one/one.go": true,
		"outside/outside.go": false, "outside/absent.go": false, "README.md": false,
	} {
		refused := wholeTreeReadsOutside(root, listing, goPackagesReader, wholeTreeOutside{childReads: childReads},
			[]string{"stat ../" + read})
		if (len(refused) == 0) != isVouched {
			test.Errorf("a read of %s was refused as %q, want it vouched for: %t", read, refused, isVouched)
		}
	}
}

// A reader whose packages can't be read gets no key: one that names a package the tree doesn't hold would be keyed by
// less than its go child reads.
func TestAReaderNamingAPackageTheTreeLacksIsRefused(test *testing.T) {
	test.Parallel()
	root, listing := committedTree(test, goPackagesTree)
	graph, graphError := readImportGraph(listing, root)
	if graphError != nil {
		test.Fatal(graphError)
	}
	mistyped := goPackagesReader
	mistyped.GoChildPackages = []string{"./engine/...", "./engin/..."}
	if _, readsError := goChildReadsOf(mistyped, root, listing, goChildReads(graph)); readsError == nil ||
		!strings.Contains(readsError.Error(), "./engin/...") {
		test.Errorf("a reader naming a package the tree lacks was refused as %v, want the pattern named", readsError)
	}
}

// A tree that holds a symbolic link gives no key to a reader that names the packages its go child starts from: a held
// path that is a link, or lies behind one, is read at a target whose edits would leave its key. One that names none is
// keyed as before.
func TestATreeWithALinkGivesAReaderNamingItsPackagesNoKey(test *testing.T) {
	test.Parallel()
	root, _ := committedTree(test, goPackagesTree)
	if linkError := os.Symlink("../outside/outside.go", filepath.Join(root, "middle", "linked.go")); linkError != nil {
		test.Fatal(linkError)
	}
	for _, arguments := range [][]string{{"add", "middle/linked.go"}, {"-c", "user.name=test",
		"-c", "user.email=test@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "a link"}} {
		git := exec.Command("git", arguments...)
		git.Dir, git.Env = root, append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null")
		if output, gitError := git.CombinedOutput(); gitError != nil {
			test.Fatalf("git %v: %v\n%s", arguments, gitError, output)
		}
	}
	listing, listError := readTreeListing(root, "HEAD")
	if listError != nil {
		test.Fatal(listError)
	}
	graph, graphError := readImportGraph(listing, root)
	if graphError != nil {
		test.Fatal(graphError)
	}
	if _, readsError := goChildReadsOf(goPackagesReader, root, listing, goChildReads(graph)); readsError == nil ||
		!strings.Contains(readsError.Error(), "middle/linked.go") {
		test.Errorf("the tree was refused as %v, want its link named", readsError)
	}
	namingNone := goPackagesReader
	namingNone.GoChildPackages = nil
	if _, readsError := goChildReadsOf(namingNone, root, listing, goChildReads(graph)); readsError != nil {
		test.Errorf("a reader naming no package was refused: %v", readsError)
	}
}
