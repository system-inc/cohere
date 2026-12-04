//go:build unix

package main

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The import graph is read from git as go builds the tree, without the go command: a package's imports of our own
// modules apart from the ones its tests add, which packages embed, and no package under testdata or a directory
// opening with a dot or an underscore, which go never builds.
func TestTheForecastsImportGraphReadsTheTreeAsGoBuildsIt(test *testing.T) {
	test.Parallel()
	tree := test.TempDir()
	environment := append(append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com", "GIT_COMMITTER_NAME=test",
		"GIT_COMMITTER_EMAIL=test@example.com"), gitWithoutMaintenance...)
	files := map[string]string{
		"go.mod":                            "module example.com/fixture\n\ngo 1.27\n",
		"alpha/alpha.go":                    "package alpha\n",
		"alpha/alpha_test.go":               "package alpha_test\n\nimport _ \"example.com/fixture/beta\"\n",
		"beta/beta.go":                      "package beta\n\nimport _ \"fmt\"\n\nimport _ \"example.com/fixture/alpha\"\n",
		"delta/delta.go":                    "package delta\n\nimport _ \"embed\"\n\n//go:embed data.txt\nvar data string\n",
		"delta/data.txt":                    "data\n",
		"alpha/testdata/fixture/fixture.go": "package fixture\n\nimport _ \"example.com/fixture/beta\"\n",
		"_hidden/hidden.go":                 "package hidden\n",
		".tools/tool.go":                    "package tool\n",
	}
	for name, contents := range files {
		writeFixtureFile(test, filepath.Join(tree, filepath.FromSlash(name)), contents)
	}
	for _, arguments := range [][]string{{"init", "-q", "-b", "main"}, {"add", "."}, {"commit", "-q", "-m", "a tree"}} {
		git := exec.Command("git", arguments...)
		git.Dir, git.Env = tree, environment
		if output, gitError := git.CombinedOutput(); gitError != nil {
			test.Fatalf("git %v: %v\n%s", arguments, gitError, output)
		}
	}
	listing, listError := readTreeListing(tree, "HEAD")
	if listError != nil {
		test.Fatal(listError)
	}
	graph, graphError := readImportGraph(listing, tree)
	if graphError != nil {
		test.Fatal(graphError)
	}
	if packages := slices.Sorted(maps.Keys(graph.packages)); strings.Join(packages, " ") != "alpha beta delta" {
		test.Errorf("the graph's packages are %q, want alpha, beta and delta alone", packages)
	}
	if strings.Join(graph.imports["beta"], " ") != "alpha" || len(graph.imports["alpha"]) != 0 {
		test.Errorf("the graph's imports are %q, want beta's of alpha alone", graph.imports)
	}
	if strings.Join(graph.testImports["alpha"], " ") != "beta" || len(graph.testImports) != 1 {
		test.Errorf("the graph's test imports are %q, want alpha's tests' of beta alone", graph.testImports)
	}
	if embeds := slices.Sorted(maps.Keys(graph.embeds)); strings.Join(embeds, " ") != "delta" {
		test.Errorf("the graph's embedding packages are %q, want delta alone", embeds)
	}
}
