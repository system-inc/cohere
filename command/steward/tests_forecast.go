package main

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	treestamp "github.com/system-inc/steward-go/source/tree"

	"github.com/system-inc/cohere/internal/testing/package_closure"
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
// left (gotest.RerunRecord's Tree), and follows them through the copied tree's imports, read from git as the
// measurement reads them (treeListing), never by running go: a Go file a build reads changes its package and every
// package importing it; a test file, or a file a test reads, changes its own package's tests; and any file of a package
// that embeds something is counted as embedded. A path in no package reaches only a test that reads it by path, which
// no import says, so it is counted and said rather than followed. A module or workspace file, or a submodule's pin,
// moves what every package is built from, and runs the parts in series.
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
// after another, and why, in words for the account, and the test packages and -race runs forecast to rerun, which the
// job hands its go tests first (first, #1j7qd09), each nil when the forecast couldn't tell which rerun.
type testsForecast struct {
	beside bool
	why    string
	// reruns are the plain test packages forecast to rerun, by import path, and raceReruns the -race tokens, each in
	// the order the job listed them.
	reruns     []string
	raceReruns []string
}

// first is listed with what the forecast says reruns first, each in its own order, then the rest in theirs (#1j7qd09,
// lever 2): go test starts a run's packages in the order it is handed them, as many at once as it runs, and prints
// each package's output in that order too, so a red in a package the change reached starts and is said in the run's
// first wave rather than behind every package that replays. Every package is still handed once, to the part it runs
// in, so what runs and what the run's account reads is the same in any order.
func first(listed []string, reruns []string) []string {
	ordered := make([]string, 0, len(listed))
	for _, entry := range listed {
		if slices.Contains(reruns, entry) {
			ordered = append(ordered, entry)
		}
	}
	for _, entry := range listed {
		if !slices.Contains(reruns, entry) {
			ordered = append(ordered, entry)
		}
	}
	return ordered
}

// setting is the forecast as macBoxScript's line says it (macBoxBesideLine), which sharedBoxGate runs the parts by.
func (forecast testsForecast) setting() string {
	if forecast.beside {
		return "besideAsked=on"
	}
	return "besideAsked=off"
}

// said is how the account names the forecast's way. How many then run at a time is the stage's to say (partsWaySaid).
func (forecast testsForecast) said() string {
	if forecast.beside {
		return "beside"
	}
	return "not all at once"
}

// forecastReruns forecasts the test parts from last, the tree the last job tested, and now, the copied tree, each
// path's `<mode> <type> <object>` as copiedTreeObjects reads it, through graph, the copied tree's imports, and opened,
// the directories each test package's test opened as the last record holds them (gotest.RerunRecord's
// OpenedDirectories): which of packages, the listed import paths, and of races, the race tokens, rerun rather than
// replay. They run beside each other when no module or workspace file and no submodule's pin changed, no package of the
// shard table reruns, and the reruns, plain and -race together, are at most besideRerunBound; otherwise one after
// another, saying which held them.
func forecastReruns(last map[string]string, now map[string]string, graph importGraph, packages []string,
	races []string, opened map[string][]string,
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
	// listed is each test package's directory whose test opened a directory the change moves the key of, which reruns
	// it whatever its imports say; unfollowed counts the packages with no recorded reads, whose listings nothing says.
	listed, followed, unfollowed := map[string]bool{}, 0, 0
	moved := openedKeysMoved(last, now, changed)
	for _, importPath := range packages {
		directory, ours := package_closure.OurDirectory(graph.modules, importPath)
		read, recorded := opened[importPath]
		switch {
		case !ours:
			continue
		case !recorded:
			unfollowed++
			continue
		}
		followed++
		if slices.ContainsFunc(read, func(openedDirectory string) bool { return moved[openedDirectory] }) {
			listed[directory] = true
		}
	}
	plain, forListings := []string{}, 0
	for _, importPath := range packages {
		// A package the graph can't place is counted as a rerun, since nothing says it replays.
		directory, ours := package_closure.OurDirectory(graph.modules, importPath)
		if !ours || reruns[directory] || listed[directory] {
			plain = append(plain, importPath)
		}
		if ours && listed[directory] {
			forListings++
		}
	}
	raced := []string{}
	for _, race := range races {
		directory, _, _ := strings.Cut(race, raceRunSeparator)
		if cleaned := path.Clean(strings.TrimPrefix(directory, "./")); reruns[cleaned] || listed[cleaned] {
			raced = append(raced, race)
		}
	}
	listings := fmt.Sprintf("; %d of the %d test packages whose opened directories the record holds are forecast "+
		"for one the change moved", forListings, followed)
	if unfollowed > 0 {
		listings += fmt.Sprintf(", and %d have none recorded, so no listing of theirs is followed", unfollowed)
	}
	for line := range strings.SplitSeq(boxShardTable, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 || !slices.Contains(packages, fields[0]) {
			continue
		}
		directory, ours := package_closure.OurDirectory(graph.modules, fields[0])
		if !ours || reruns[directory] || listed[directory] {
			return testsForecast{why: fields[0] + " is forecast to rerun, a package of the shard table, whose " +
				"shards are sized to the whole box" + listings, reruns: plain, raceReruns: raced}
		}
	}
	counted := fmt.Sprintf("%d of %d test packages and %d of %d -race runs are forecast to rerun, from %d paths "+
		"changed since the tree the last job tested, %d of them in no package", len(plain), len(packages),
		len(raced), len(races), len(changed), unowned)
	if len(plain)+len(raced) > besideRerunBound {
		return testsForecast{why: fmt.Sprintf("%s, past the bound of %d for running the parts beside each other%s",
			counted, besideRerunBound, listings), reruns: plain, raceReruns: raced}
	}
	named := slices.Concat(plain, raced)
	if len(named) > 0 {
		shown := named[:min(len(named), besideForecastShown)]
		counted += ": " + strings.Join(shown, ", ")
		if rest := len(named) - len(shown); rest > 0 {
			counted += fmt.Sprintf(" and %d more", rest)
		}
	}
	return testsForecast{beside: true, why: fmt.Sprintf("%s, within the bound of %d%s", counted, besideRerunBound,
		listings), reruns: plain, raceReruns: raced}
}

// openedKeysMoved is each directory whose key moves, for a test that opened it, between last and now, from changed,
// the paths changedSince found. go test keys a directory a test opened by its own stat and the stat of each entry
// directly in it (hashOpen), and the copied tree times a directory by the names and kinds it holds and a file by its
// blob (treestamp.Stamp), so the key moves when its listing changed (listingsChanged), when a file directly in it
// changed, an edit among them, and when a subdirectory directly in it had its listing changed.
func openedKeysMoved(last map[string]string, now map[string]string, changed []string) map[string]bool {
	listings := listingsChanged(last, now, changed)
	moved := maps.Clone(listings)
	for _, changedPath := range changed {
		moved[path.Dir(changedPath)] = true
	}
	for directory := range listings {
		if directory != "." {
			moved[path.Dir(directory)] = true
		}
	}
	return moved
}

// listingsChanged is each directory whose listing, the names and kinds of the entries directly in it, differs between
// last and now, from changed, the paths changedSince found, the root as `.`. A path added, removed or turned another
// kind changes its parent's listing, and each ancestor's above it only while the directory below that ancestor is
// itself added, removed or another kind: adding notes/README.md where notes is new changes notes and the root, and
// adding internal/b/x.txt where internal/b is there changes internal/b alone, since internal and the root already
// list the names under them. A file edited and still a file changes no listing.
func listingsChanged(last map[string]string, now map[string]string, changed []string) map[string]bool {
	// kind is what the stamp reads of entryPath's entry, header, in its directory's listing: its name and the kind its
	// mode makes on disk (treestamp.StampInput of the entry alone), so two of one path differ by their kind alone.
	kind := func(entryPath string, header string) string {
		if header == "" {
			return ""
		}
		mode, _, _ := strings.Cut(header, " ")
		return treestamp.StampInput([]treestamp.Entry{{Mode: mode, Path: entryPath}})
	}
	listings := map[string]bool{}
	for _, changedPath := range changed {
		child := changedPath
		for child != "." && kind(child, last[child]) != kind(child, now[child]) {
			listings[path.Dir(child)] = true
			child = path.Dir(child)
		}
	}
	return listings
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

// headerType is the type of a copied tree's entry, `blob`, `tree` or `commit`, empty for a path the tree doesn't hold.
func headerType(header string) string {
	fields := strings.Fields(header)
	if len(fields) != 3 {
		return ""
	}
	return fields[1]
}
