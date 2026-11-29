package main

import (
	"maps"
	"path/filepath"
	"strings"
	"testing"
)

// forecastFixtureGraph is a module at github.com/system-inc/cohere, so the shard table's internal/go_language is one
// of its packages: internal/go_language imports internal/engine; beta imports alpha, and gamma's tests alone do; delta
// embeds a file and epsilon imports it; and nine spokes import hub, one more than besideRerunBound beside it.
func forecastFixtureGraph() (importGraph, []string) {
	graph := importGraph{modules: map[string]string{"github.com/system-inc/cohere": "."},
		packages: map[string]bool{}, embeds: map[string]bool{"delta": true},
		imports: map[string][]string{"internal/go_language": {"internal/engine"}, "beta": {"alpha"},
			"epsilon": {"delta"}},
		testImports: map[string][]string{"gamma": {"alpha"}}}
	directories := []string{"internal/go_language", "internal/engine", "alpha", "beta", "gamma", "delta", "epsilon",
		"hub"}
	for spoke := range 9 {
		directory := "spoke" + string(rune('1'+spoke))
		directories = append(directories, directory)
		graph.imports[directory] = []string{"hub"}
	}
	packages := []string{}
	for _, directory := range directories {
		graph.packages[directory] = true
		packages = append(packages, "github.com/system-inc/cohere/"+directory)
	}
	return graph, packages
}

// The integrate job runs its test parts beside each other only when its forecast, read before the tests, says a
// handful rerun and none of them a package of the shard table, and one after another otherwise, saying why
// (#ca09g8n). Each row changes one path of the tree the last job tested: a test file reruns its package alone; a Go
// file reruns its package, each importer and each test importing it; a file of an embedding package counts as
// embedded; a file in no package is counted and said; a go.mod under testdata is a test's input, not the module's.
// A module file, a submodule's pin, a shard table package and a rerun set past the bound each run them in series.
func TestTheForecastRunsTheTestPartsBesideOnlyWhenAHandfulRerun(test *testing.T) {
	test.Parallel()
	graph, packages := forecastFixtureGraph()
	races := []string{"./alpha", "./gamma" + raceRunSeparator + "TestGamma"}
	last := map[string]string{"go.mod": "100644 blob 1111", "TypeScript": "160000 commit 2222",
		"alpha": "040000 tree 3333", "delta/data.txt": "100644 blob 4444"}
	for directory := range graph.packages {
		last[directory+"/"+filepath.Base(directory)+".go"] = "100644 blob 5555"
		last[directory+"/"+filepath.Base(directory)+"_test.go"] = "100644 blob 6666"
	}
	for _, row := range []struct {
		name    string
		changed string
		header  string
		beside  bool
		says    string
	}{
		{"nothing changed", "", "", true, "0 of 17 test packages and 0 of 2 -race runs are forecast to rerun, from " +
			"0 paths changed"},
		{"a test file", "alpha/alpha_test.go", "100644 blob 7777", true, "1 of 17 test packages and 1 of 2 -race " +
			"runs are forecast to rerun"},
		{"a Go file its importers and a test import", "alpha/alpha.go", "100644 blob 7777", true, "3 of 17 test " +
			"packages and 2 of 2 -race runs are forecast to rerun"},
		{"a file of an embedding package", "delta/data.txt", "100644 blob 7777", true, "2 of 17 test packages and " +
			"0 of 2 -race runs are forecast to rerun"},
		{"a file in no package", ".github/workflows/release.yml", "100644 blob 7777", true, "0 of 17 test packages " +
			"and 0 of 2 -race runs are forecast to rerun, from 1 paths changed since the tree the last job tested, " +
			"1 of them in no package"},
		{"a test's own go.mod", "alpha/testdata/module/go.mod", "100644 blob 7777", true, "1 of 17 test packages " +
			"and 1 of 2 -race runs"},
		{"the module's go.mod", "go.mod", "100644 blob 7777", false, "go.mod changed since the tree the last job " +
			"tested"},
		{"a submodule's pin", "TypeScript", "160000 commit 7777", false, "the submodule TypeScript moved its pin"},
		{"a package the shard table spreads", "internal/engine/engine.go", "100644 blob 7777", false,
			"github.com/system-inc/cohere/internal/go_language is forecast to rerun, a package of the shard table"},
		{"more than the bound", "hub/hub.go", "100644 blob 7777", false, "10 of 17 test packages and 0 of 2 -race " +
			"runs are forecast to rerun, from 1 paths changed since the tree the last job tested, 0 of them in no " +
			"package, past the bound of 8"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			now := maps.Clone(last)
			if row.changed != "" {
				now[row.changed] = row.header
			}
			forecast := forecastReruns(last, now, graph, packages, races)
			if forecast.beside != row.beside || !strings.Contains(forecast.why, row.says) {
				test.Errorf("the forecast runs the parts %s because %q, want beside %t saying %q", forecast.said(),
					forecast.why, row.beside, row.says)
			}
			if want := map[bool]string{true: "besideAsked=on", false: "besideAsked=off"}[row.beside]; forecast.
				setting() != want {
				test.Errorf("the script's line reads %q, want %q", forecast.setting(), want)
			}
		})
	}
}
