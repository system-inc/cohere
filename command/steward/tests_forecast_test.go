package main

import (
	"encoding/json"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/steward-go/source/gotest"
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
			forecast := forecastReruns(last, now, graph, packages, races, nil)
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

// The forecast names what it says reruns, in the order the job listed them, so the job hands it first (#1j7qd09,
// lever 2), past the bound and for a shard table package too; a change it can't follow names nothing. first puts those
// before the rest, each in its own order.
func TestTheForecastNamesWhatRerunsSoItGoesFirst(test *testing.T) {
	test.Parallel()
	graph, packages := forecastFixtureGraph()
	races := []string{"./alpha", "./gamma" + raceRunSeparator + "TestGamma"}
	last := map[string]string{"go.mod": "100644 blob 1111", "alpha/alpha.go": "100644 blob 5555",
		"hub/hub.go": "100644 blob 5555", "internal/engine/engine.go": "100644 blob 5555"}
	named := func(directories ...string) []string {
		paths := []string{}
		for _, directory := range directories {
			paths = append(paths, "github.com/system-inc/cohere/"+directory)
		}
		return paths
	}
	spokes := []string{}
	for spoke := range 9 {
		spokes = append(spokes, "spoke"+string(rune('1'+spoke)))
	}
	for _, row := range []struct {
		name       string
		changed    string
		reruns     []string
		raceReruns []string
	}{
		{"a Go file its importers and a test import", "alpha/alpha.go", named("alpha", "beta", "gamma"), races},
		{"past the bound", "hub/hub.go", named(append([]string{"hub"}, spokes...)...), []string{}},
		{"a package the shard table spreads", "internal/engine/engine.go",
			named("internal/go_language", "internal/engine"), []string{}},
		{"the module's go.mod", "go.mod", nil, nil},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			now := maps.Clone(last)
			now[row.changed] = "100644 blob 7777"
			forecast := forecastReruns(last, now, graph, packages, races, nil)
			if strings.Join(forecast.reruns, " ") != strings.Join(row.reruns, " ") ||
				strings.Join(forecast.raceReruns, " ") != strings.Join(row.raceReruns, " ") {
				test.Errorf("the forecast names %q and %q, want %q and %q", forecast.reruns, forecast.raceReruns,
					row.reruns, row.raceReruns)
			}
			ordered := first(packages, forecast.reruns)
			if len(ordered) != len(packages) ||
				strings.Join(ordered[:len(row.reruns)], " ") != strings.Join(row.reruns, " ") {
				test.Errorf("first(packages) is %q, want %q first and every package once", ordered, row.reruns)
			}
		})
	}
	if ordered := first([]string{"a", "b", "c", "d"}, []string{"d", "b"}); strings.Join(ordered, " ") != "b d a c" {
		test.Errorf("first is %q, want the reruns in the listed order, then the rest in theirs", ordered)
	}
}

// A directory's listing, the names and kinds directly in it, changes where a path is added, removed or turned another
// kind, and above it only while the directory below is itself new or gone: notes/README.md, where notes is new,
// changes notes and the root; internal/b/x.txt, where internal/b is there, changes internal/b alone, since internal
// and the root already list the names under them; a removal mirrors each; and an edit changes no listing.
func TestAListingChangesOnlyWhereANameIsNewOrGone(test *testing.T) {
	test.Parallel()
	there := map[string]string{"internal": "040000 tree 1111", "internal/b": "040000 tree 2222",
		"internal/b/y.txt": "100644 blob 3333", "README.md": "100644 blob 4444"}
	withNotes := maps.Clone(there)
	withNotes["notes"], withNotes["notes/README.md"] = "040000 tree 5555", "100644 blob 6666"
	withFile := maps.Clone(there)
	withFile["internal/b/x.txt"] = "100644 blob 7777"
	edited := maps.Clone(there)
	edited["README.md"] = "100755 blob 8888"
	for _, row := range []struct {
		name string
		last map[string]string
		now  map[string]string
		want []string
	}{
		{"a file in a new directory", there, withNotes, []string{".", "notes"}},
		{"a file in a directory that's there", there, withFile, []string{"internal/b"}},
		{"a new directory's file removed", withNotes, there, []string{".", "notes"}},
		{"a file removed from a directory that stays", withFile, there, []string{"internal/b"}},
		{"a file edited, its mode too", there, edited, []string{}},
	} {
		said := slices.Sorted(maps.Keys(listingsChanged(row.last, row.now, changedSince(row.last, row.now))))
		if !slices.Equal(said, row.want) {
			test.Errorf("%s: the listings changed are %q, want %q", row.name, said, row.want)
		}
	}
}

// listedRecord is a record as a job keeps it, read back: alpha's test opened the root, beta's internal/b and gamma's
// internal, and delta's opened nothing recorded, since go replayed it ever since the record began holding reads. No
// package lives where the change goes, so no import reaches one, and a rerun is the listing's alone.
const listedRecord = `{"binaries": {}, "tree": {
	"alpha": "040000 tree a1", "alpha/alpha.go": "100644 blob a2", "beta": "040000 tree b1",
	"beta/beta.go": "100644 blob b2", "gamma": "040000 tree c1", "gamma/gamma.go": "100644 blob c2",
	"delta": "040000 tree d1", "delta/delta.go": "100644 blob d2", "README.md": "100644 blob e1",
	"docs": "040000 tree f1", "docs/guide.md": "100644 blob f2", "internal": "040000 tree g1",
	"internal/b": "040000 tree g2", "internal/b/y.txt": "100644 blob g3", "internal/b/z.txt": "100644 blob g4"},
	"openedDirectories": {"example.com/m/alpha": ["."], "example.com/m/beta": ["internal/b"],
	"example.com/m/gamma": ["internal"]}}`

// The forecast follows a change through the directories a test opened, as the last record holds them (#83fbr26): go
// test keys a directory a test opened by its listing and each entry's stat, so a folder added at the root reruns every
// test that opened the root, which no import says. A file added in internal/b reruns beta, which opened it, and gamma,
// which opened internal and so stats internal/b, whose listing moved, but not alpha, since the root lists the same
// names; a removal mirrors it; an edit moves the stat of the file it edits, so the directory directly holding it
// reruns its openers. A record with no reads follows no listing and says how many it couldn't follow.
func TestTheForecastFollowsTheDirectoriesATestOpened(test *testing.T) {
	test.Parallel()
	record := gotest.RerunRecord{}
	if decodeError := json.Unmarshal([]byte(listedRecord), &record); decodeError != nil {
		test.Fatal(decodeError)
	}
	graph := importGraph{modules: map[string]string{"example.com/m": "."}, packages: map[string]bool{},
		embeds: map[string]bool{}, imports: map[string][]string{}, testImports: map[string][]string{}}
	packages := []string{}
	for _, directory := range []string{"alpha", "beta", "gamma", "delta"} {
		graph.packages[directory] = true
		packages = append(packages, "example.com/m/"+directory)
	}
	races := []string{"./alpha", "./beta" + raceRunSeparator + "TestBeta"}
	for _, row := range []struct {
		name       string
		added      map[string]string
		removed    []string
		opened     map[string][]string
		reruns     []string
		raceReruns []string
		says       string
	}{
		{"a new folder at the root", map[string]string{"notes": "040000 tree h1",
			"notes/README.md": "100644 blob h2"}, nil, record.OpenedDirectories, []string{"example.com/m/alpha"},
			[]string{"./alpha"}, "; 1 of the 3 test packages whose opened directories the record holds are " +
				"forecast for one the change moved, and 1 have none recorded, so no listing of theirs is followed"},
		{"a file in a directory that's there", map[string]string{"internal/b/x.txt": "100644 blob h3"}, nil,
			record.OpenedDirectories, []string{"example.com/m/beta", "example.com/m/gamma"},
			[]string{"./beta" + raceRunSeparator + "TestBeta"}, "; 2 of the 3 test packages"},
		{"a folder removed", nil, []string{"docs", "docs/guide.md"}, record.OpenedDirectories,
			[]string{"example.com/m/alpha"}, []string{"./alpha"}, "; 1 of the 3 test packages"},
		{"a file removed from a directory that stays", nil, []string{"internal/b/y.txt"}, record.OpenedDirectories,
			[]string{"example.com/m/beta", "example.com/m/gamma"}, []string{"./beta" + raceRunSeparator + "TestBeta"},
			"; 2 of the 3 test packages"},
		{"a file at the root edited", map[string]string{"README.md": "100644 blob e2"}, nil, record.OpenedDirectories,
			[]string{"example.com/m/alpha"}, []string{"./alpha"}, "; 1 of the 3 test packages"},
		{
			"a file in internal/b edited",
			map[string]string{"internal/b/y.txt": "100644 blob g5"},
			nil,
			record.OpenedDirectories,
			[]string{"example.com/m/beta"},
			[]string{"./beta" + raceRunSeparator + "TestBeta"},
			"; 1 of the 3 test packages",
		},
		{"a record with no reads", map[string]string{"notes": "040000 tree h1", "notes/README.md": "100644 blob h2"},
			nil, nil, []string{}, []string{}, "; 0 of the 0 test packages whose opened directories the record holds " +
				"are forecast for one the change moved, and 4 have none recorded, so no listing of theirs is followed"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			now := maps.Clone(record.Tree)
			maps.Copy(now, row.added)
			for _, removed := range row.removed {
				delete(now, removed)
			}
			forecast := forecastReruns(record.Tree, now, graph, packages, races, row.opened)
			if !slices.Equal(forecast.reruns, row.reruns) || !slices.Equal(forecast.raceReruns, row.raceReruns) {
				test.Errorf("the forecast names %q and %q, want %q and %q", forecast.reruns, forecast.raceReruns,
					row.reruns, row.raceReruns)
			}
			if !strings.Contains(forecast.why, row.says) {
				test.Errorf("the forecast says %q, want it to say %q", forecast.why, row.says)
			}
		})
	}
}
