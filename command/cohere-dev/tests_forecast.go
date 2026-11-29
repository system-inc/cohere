package main

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
)

// Whether the integrate job's test parts run beside each other (#ca09g8n). The Tests step runs the module's go test,
// each sharded package's shards and the -race runs, which a box runs one after another unless asked
// (boxBesideVariable): beside each other on Shackler they were CPU-bound with 51 and 59 packages rerunning, bought no
// time and turned timing tests red (#df7s7ej, Nov 28). Most integrations now replay nearly everything, which is light:
// J-qy8mqym ran 2 of 453 packages and none of its 20 under -race, and its parts still took 32, 17 and 19 s one after
// another. So before the tests run the job forecasts which test packages will rerun, from what it already holds, and
// runs the parts beside each other only when the forecast is a handful, none of them a package the shard table spreads
// over the whole box. Anything it can't read, or any doubt, runs them in series, as before. The choice moves only
// time: the script prints every part's output and reads every part's end the same either way, so no verdict, coverage
// proof or shard's accounting reads otherwise.
//
// The forecast reads the paths that changed since the tree the last job tested on this cache, from the record that job
// left (rerunRecord's Tree), and follows them through the laid tree's imports, read from git as the measurement reads
// them (treeListing), never by running go: a Go file a build reads changes its package and every package importing
// it; a test file, or a file a test reads, changes its own package's tests; and any file of a package that embeds
// something is counted as embedded. A path in no package reaches only a test that reads it by path, which no import
// says, so it is counted and said rather than followed. A module or workspace file, or a submodule's pin, moves what
// every package is built from, and runs the parts in series.
//
// A Build step that compiles the test binaries before the tests and says "<c> compiled, <u> up to date" (#170) would
// replace the import half of the forecast with its own count, the binaries whose build changed exactly, leaving this
// forecast the paths a test reads.

// besideRerunBound is the most test packages, the plain run's and the -race run's together, forecast to rerun for
// which the parts still run beside each other: a handful against Shackler's 16 cores, on which go test runs as many
// binaries at once, so the reruns hold at most half of her while everything else replays. The 51 and 59 that made her
// CPU-bound are far past it.
const besideRerunBound = 8

// besideForecastShown is how many forecast packages the account names before it counts the rest.
const besideForecastShown = 4

// testsForecast is the integrate job's choice for its test parts, read before they run: beside each other or one
// after another, and why, in words for the account.
type testsForecast struct {
	beside bool
	why    string
}

// setting is the forecast as macBoxScript's line says it (macBoxBesideLine), which sharedBoxGate runs the parts by.
func (forecast testsForecast) setting() string {
	if forecast.beside {
		return "besideAsked=on"
	}
	return "besideAsked=off"
}

// said is how the account names the forecast's way.
func (forecast testsForecast) said() string {
	if forecast.beside {
		return "beside"
	}
	return "in series"
}

// forecastReruns forecasts the test parts from last, the tree the last job tested, and now, the laid tree, each path's
// `<mode> <type> <object>` as laidTreeObjects reads it, through graph, the laid tree's imports: which of packages, the
// listed import paths, and of races, the race tokens, rerun rather than replay. They run beside each other when no
// module or workspace file and no submodule's pin changed, no package of the shard table reruns, and the reruns,
// plain and -race together, are at most besideRerunBound; otherwise one after another, saying which held them.
func forecastReruns(last map[string]string, now map[string]string, graph importGraph, packages []string,
	races []string,
) testsForecast {
	changed := changedSince(last, now)
	moduleDirectories := map[string]bool{".": true}
	for _, directory := range graph.modules {
		moduleDirectories[directory] = true
	}
	for _, changedPath := range changed {
		if headerType(last[changedPath]) == "commit" || headerType(now[changedPath]) == "commit" {
			return testsForecast{why: "the submodule " + changedPath + " moved its pin since the tree the last job " +
				"tested, which moves what its packages are built from"}
		}
		if slices.Contains(buildModuleFiles, path.Base(changedPath)) && moduleDirectories[path.Dir(changedPath)] {
			return testsForecast{why: changedPath + " changed since the tree the last job tested, which moves what " +
				"every package of its module is built from"}
		}
	}
	reruns, unowned := graph.reruns(changed)
	for line := range strings.SplitSeq(boxShardTable, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 || !slices.Contains(packages, fields[0]) {
			continue
		}
		if directory, ours := ourDirectory(graph.modules, fields[0]); !ours || reruns[directory] {
			return testsForecast{why: fields[0] + " is forecast to rerun, a package of the shard table, whose " +
				"shards are sized to the whole box"}
		}
	}
	plain := []string{}
	for _, importPath := range packages {
		// A package the graph can't place is counted as a rerun, since nothing says it replays.
		if directory, ours := ourDirectory(graph.modules, importPath); !ours || reruns[directory] {
			plain = append(plain, importPath)
		}
	}
	raced := []string{}
	for _, race := range races {
		directory, _, _ := strings.Cut(race, raceRunSeparator)
		if reruns[path.Clean(strings.TrimPrefix(directory, "./"))] {
			raced = append(raced, race)
		}
	}
	counted := fmt.Sprintf("%d of %d test packages and %d of %d -race runs are forecast to rerun, from %d paths "+
		"changed since the tree the last job tested, %d of them in no package", len(plain), len(packages),
		len(raced), len(races), len(changed), unowned)
	if len(plain)+len(raced) > besideRerunBound {
		return testsForecast{why: fmt.Sprintf("%s, past the bound of %d for running the parts beside each other",
			counted, besideRerunBound)}
	}
	named := slices.Concat(plain, raced)
	if len(named) > 0 {
		shown := named[:min(len(named), besideForecastShown)]
		counted += ": " + strings.Join(shown, ", ")
		if rest := len(named) - len(shown); rest > 0 {
			counted += fmt.Sprintf(" and %d more", rest)
		}
	}
	return testsForecast{beside: true, why: fmt.Sprintf("%s, within the bound of %d", counted, besideRerunBound)}
}

// changedSince is every path whose entry differs between last and now, or that only one of them holds, in order: a
// file, or a submodule's pin. A directory's own object moves with any path under it, so a directory alone is no change.
func changedSince(last map[string]string, now map[string]string) []string {
	paths := slices.Collect(maps.Keys(last))
	for entryPath := range now {
		if _, held := last[entryPath]; !held {
			paths = append(paths, entryPath)
		}
	}
	slices.Sort(paths)
	changed := []string{}
	for _, entryPath := range paths {
		if last[entryPath] == now[entryPath] {
			continue
		}
		if kind := headerType(last[entryPath]); kind == "blob" || kind == "commit" {
			changed = append(changed, entryPath)
			continue
		}
		if kind := headerType(now[entryPath]); kind == "blob" || kind == "commit" {
			changed = append(changed, entryPath)
		}
	}
	return changed
}

// headerType is the type of a laid tree's entry, `blob`, `tree` or `commit`, empty for a path the tree doesn't hold.
func headerType(header string) string {
	fields := strings.Fields(header)
	if len(fields) != 3 {
		return ""
	}
	return fields[1]
}
