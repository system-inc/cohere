package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/system-inc/cohere/internal/command_line/streams"
	treestamp "github.com/system-inc/steward-go/source/tree"
)

// The integrate job's account (#ged8ew1): plain lines, each opening with integrateJobAccount, which Kirk's Square rows
// from the first landings' logs. What each step said of itself as it passed; the runner's declared Go cache's size and
// entries before and after the tests, which say how much was compiled against how much was cached, read that way rather
// than counted compile by compile; how many test packages ran and how many replayed `(cached)`, for the plain run and
// the -race run, and each package that ran by name with its test binary's seconds, a sharded one's summed over the
// shards that ran it (packagesCached); every path of the copied trees off their stamp, before the tests and after
// (treestamp.OffTheStamp); the history's count of the candidate's commits from main, beside the pull request whose
// count on GitHub it should equal (sayHistoryCount); every step the replay store skipped; the cohere cache the
// self-check ran on (linkCohereCache); and the volume's free space and the integrate path's size before and after. A
// line that reads the disk says its own seconds beside it, since `du` of a big cache is what may cost. Each step's name
// as it starts is said too, so a person reading the log sees where each step's lines begin. Each step's end, seconds
// and outcome, and why a step was skipped, are the library's report's (StepEnded), framed on the job's log, so the
// account says none of them.

// integrateJobAccount opens each line of the integrate job's account. It is a word of the job's own, never
// integrateJobMarker, so no reader of the job's log takes an account line for one of the lines Loom's finisher reads,
// and a person reading the log still tells the job's account from what its tools print, which shares the stream.
const integrateJobAccount = "integrate: "

// say prints one account line, integrateJobAccount and what follows, to the job's account stream as it happens: its
// errorStream, its log, unless the run was handed an account of its own.
func (job *integrateJobRun) say(format string, arguments ...any) {
	job.sayOpening(integrateJobAccount, format, arguments...)
}

// sayMarker prints one line Loom's finisher reads, integrateJobMarker and what follows, where say prints the account,
// so it lands among the account's lines in the order it was said.
func (job *integrateJobRun) sayMarker(format string, arguments ...any) {
	job.sayOpening(integrateJobMarker, format, arguments...)
}

// sayOpening prints one line, opening and what follows, to the job's account stream, and shows it.
func (job *integrateJobRun) sayOpening(opening string, format string, arguments ...any) {
	account := job.account
	if account == nil {
		account = job.errorStream
	}
	fmt.Fprintf(account, opening+format+"\n", arguments...)
	streams.Show(account)
}

// integratePaths are what the integrate job's account measures the size of: its scratch, every tree, mirror, corpus and
// the tests' temporary directory under it.
func (job *integrateJobRun) integratePaths() []string {
	return []string{job.scratch}
}

// sayDisk says the volume's free space under the integrate path and the integrate path's size, when, `before` or
// `after`, each with the seconds it took to read.
func (job *integrateJobRun) sayDisk(when string) {
	paths := job.integratePaths()
	started := time.Now()
	free, freeError := freeKilobytes(paths[0])
	if freeError != nil {
		job.say("disk %s free unread: %v", when, freeError)
	} else {
		job.say("disk %s free %d KiB (df -k, %s)", when, free, integrateJobSeconds(time.Since(started)))
	}
	started = time.Now()
	total := int64(0)
	for _, path := range paths {
		size, sizeError := sizeKilobytes(path)
		if sizeError != nil {
			job.say("disk %s integrate path unread at %s: %v", when, path, sizeError)
			return
		}
		total += size
	}
	job.say("disk %s integrate path %d KiB, %s (du -sk, %s)", when, total, strings.Join(paths, " and "),
		integrateJobSeconds(time.Since(started)))
}

// cacheReading is the Go cache's size and entries at one moment, and what reading them cost.
type cacheReading struct {
	kilobytes int64
	entries   int
	spent     time.Duration
	unread    error
}

// readCache reads the Go cache the tests run on as it is now, when it is the runner's declared layer, `GOCACHE`
// (runnerDeclaredCache), and reads nothing of any other. An empty cache, the cache not yet made, reads as nothing in
// it.
func (job *integrateJobRun) readCache() cacheReading {
	// The shared folder is walked by the runner's trim at the job's start, which says its size (sayCache), and never
	// again here: up to 512 GiB walked twice a job would cost more than it says. The empty per-job cache is made and
	// removed inside the script's run, so nothing of it is here to read.
	if !runnerDeclaredCache() {
		return cacheReading{}
	}
	started := time.Now()
	cache := strings.TrimSpace(os.Getenv("GOCACHE"))
	entries := 0
	walkError := filepath.WalkDir(cache, func(_ string, entry fs.DirEntry, pathError error) error {
		if pathError != nil {
			return pathError
		}
		if entry.Type().IsRegular() {
			entries++
		}
		return nil
	})
	if walkError != nil && !errors.Is(walkError, fs.ErrNotExist) {
		return cacheReading{unread: walkError, spent: time.Since(started)}
	}
	if walkError != nil {
		return cacheReading{spent: time.Since(started)}
	}
	size, sizeError := sizeKilobytes(cache)
	return cacheReading{kilobytes: size, entries: entries, spent: time.Since(started), unread: sizeError}
}

// sayCache says whose build cache the tests ran on, then its size before and after the tests and the entries it
// gained, which say how much was compiled against how much replayed from it, read from the entry count rather than
// counted compile by compile. On the runner's declared cache (#e94a6r4) the size is its layer's, the one part the job
// writes: a get the shared folder serves writes nothing there, so the packages' replays are on the packages line. With
// none of the runner's, the script's empty per-job cache is made and removed inside its run, so the line says so, and
// never on the runner's: J-k20kexn's fill ran on the runner's cache and said the empty one.
func (job *integrateJobRun) sayCache(before cacheReading, after cacheReading) {
	if shared := runnerSharedCache(); shared != "" {
		job.say(
			"build cache the runner's shared Go cache, %s, read and written in place by every integrate job",
			shared,
		)
		if runnerVerdictCache() {
			job.say("build cache program the runner's verdict-cache program, %s",
				strings.TrimSpace(os.Getenv("GOCACHEPROG")))
		}
		job.say("build cache at start %s", sharedCacheSize())
		return
	}
	if !runnerDeclaredCache() {
		job.say("build cache an empty per-job cache, made and removed inside the run, so every package compiled " +
			"and nothing is measured of it")
		return
	}
	job.say("build cache the runner's declared Go cache, its layer %s and its program %s",
		strings.TrimSpace(os.Getenv("GOCACHE")), strings.TrimSpace(os.Getenv("GOCACHEPROG")))
	for _, reading := range []cacheReading{before, after} {
		if reading.unread != nil {
			job.say("build cache unread: %v", reading.unread)
			return
		}
	}
	job.say("build cache before %d KiB, %d entries (du -sk and a count, %s)", before.kilobytes, before.entries,
		integrateJobSeconds(before.spent))
	job.say("build cache after %d KiB, %d entries (du -sk and a count, %s)", after.kilobytes, after.entries,
		integrateJobSeconds(after.spent))
	job.say("build cache gained %d entries: compiled against cached is read from the entry count, so a run that "+
		"gained none compiled nothing new, never an exact count of compiles", after.entries-before.entries)
}

// sayPackages says how many test packages ran and how many replayed `(cached)`, for the run's plain tests and its
// -race run each, from output, the box script's `go test -json` stream with boxRaceMarker between the two, each run
// read part by part (packagesCounted), so a sharded package counts as ran when any of its shards ran. It returns the
// packages that ran here over both runs, which the verdicts line says beside Loom's snapshot (sayVerdicts), and read,
// false when either run's stream was read only in part.
func (job *integrateJobRun) sayPackages(output []byte) (ran int, read bool) {
	return job.sayPackagesOf(scriptTestsRun(output))
}

// sayPackagesOf is sayPackages of tests, a run read on either road (scriptTestsRun, libraryTestsRun), its plain half
// and its -race half each read part by part.
func (job *integrateJobRun) sayPackagesOf(tests testsRun) (ran int, read bool) {
	read = true
	for _, run := range []struct {
		name   string
		parts  []testPart
		unread error
		was    bool
	}{{"tests", tests.plain, tests.plainUnread, true}, {"-race", tests.race, tests.raceUnread, tests.raced}} {
		if !run.was {
			job.say("packages %s none run", run.name)
			continue
		}
		counts := packagesCounted(run.parts, run.unread)
		if counts.unread != nil {
			job.say("packages %s unread: %v", run.name, counts.unread)
			read = false
			continue
		}
		job.say("packages %s %d ran, %d replayed (cached)", run.name, counts.ended-counts.replayed, counts.replayed)
		ran += counts.ended - counts.replayed
		for _, ranLine := range counts.ran {
			job.say("ran %s %s", run.name, ranLine)
		}
	}
	return ran, read
}

// treeLinesSaid is how many of a copied tree's paths off its stamp the account names at one moment, so a test that
// writes a large scratch tree into the module can't fill the job's log; the rest are counted.
const treeLinesSaid = 60

// sayTree says, when, `before the tests` or `after the tests`, every path of trees off its stamp
// (treestamp.OffTheStamp): that the copy is unchanged, or how many, with the seconds the walk took, then each, up to
// treeLinesSaid, the count of the rest after them, and the trees' difference from their `HEAD` (sayTreeDifference). It
// returns them all, and a walk it couldn't make as one path off, since a tree that can't be read can't be said to be
// still. Read beside the packages that ran, a path that is there after the tests and not before is one a test's key
// holds and the next job's lookup doesn't, and a path off the stamp before the tests is one something in the job wrote
// first.
func (job *integrateJobRun) sayTree(when string, trees []string) []string {
	started := time.Now()
	off := []string{}
	for _, tree := range trees {
		treeOff, offError := treestamp.OffTheStamp(tree, gitOutput)
		if offError != nil {
			job.say("copy %s unread: %v", when, offError)
			return []string{"unread: " + offError.Error()}
		}
		for _, line := range treeOff {
			kind, path, _ := strings.Cut(line, " ")
			// Each tree is the copied tree or a submodule in it, so its paths are named from the copied tree's root.
			within := filepath.ToSlash(
				strings.TrimPrefix(strings.TrimPrefix(tree, job.tree), string(filepath.Separator)),
			)
			if within != "" {
				path = map[bool]string{true: within, false: within + "/" + path}[path == "."]
			}
			off = append(off, kind+" "+path)
		}
	}
	walked := integrateJobSeconds(time.Since(started))
	if len(off) == 0 {
		job.say("copy unchanged %s (a walk, %s)", when, walked)
		return off
	}
	job.say("copy %s: %d off the stamp (a walk, %s)", when, len(off), walked)
	for index, line := range off {
		if index == treeLinesSaid {
			job.say("copy %s and %d more", when, len(off)-treeLinesSaid)
			break
		}
		job.say("copy %s %s", when, line)
	}
	job.sayTreeDifference(when, trees)
	return off
}

// treeDifferenceLinesSaid is how many lines of the copied trees' difference from their `HEAD` the account prints at one
// moment, the rest counted, so a test that rewrites a large tracked file can't fill the job's log.
const treeDifferenceLinesSaid = 80

// sayTreeDifference says how the tracked files of trees differ from their `HEAD` in bytes, `git diff` a line at a
// time, or that none does, so a tracked file the walk found moved is read as rewritten with new bytes or only touched:
// go.work.sum moved during J-dqg0kkx's tests on Shackler and never on the Mac, whose go is another release, and its
// time alone didn't say what was written (#d49qcjg). The diff takes no optional lock, so reading it writes nothing.
func (job *integrateJobRun) sayTreeDifference(when string, trees []string) {
	lines := []string{}
	for _, tree := range trees {
		difference, differenceError := gitOutput(tree, "--no-optional-locks", "diff", "--no-ext-diff", "--no-color",
			"HEAD", "--")
		if differenceError != nil {
			job.say("copy %s difference unread: %v", when, differenceError)
			return
		}
		if difference != "" {
			lines = append(lines, strings.Split(difference, "\n")...)
		}
	}
	if len(lines) == 0 {
		job.say("copy %s difference none: no tracked file's bytes differ from its HEAD", when)
		return
	}
	for index, line := range lines {
		if index == treeDifferenceLinesSaid {
			job.say("copy %s difference and %d more lines", when, len(lines)-treeDifferenceLinesSaid)
			break
		}
		job.say("copy %s difference %s", when, line)
	}
}

// packageCounts is what packagesCached read of the test packages: how many ended, a pass or a fail, how many of them
// replayed from the cache and how many failed, and each that ran rather than replayed, by import path in order, its
// test binary's seconds after it and `failed` when it failed. unread is why a stream was read only in part, a line
// past the reader's buffer, nil when every one was read whole: counts read in part are no count of the run.
type packageCounts struct {
	ended, replayed, failed int
	ran                     []string
	unread                  error
}

// replayedLine says whether output, a package's own line of a go test stream, says it replayed: `(cached)` as a field
// of its own, wherever it stands, since go test writes a coverage note or `[no tests to run]` after it on some.
func replayedLine(output string) bool {
	return slices.Contains(strings.Fields(output), "(cached)")
}

// packagesCached reads streams, each one go test's `go test -json` (a part, testParts), and counts their packages. In
// one stream a package replayed when its package output line says `(cached)` (replayedLine). Across them a package
// ended when any stream ended it, replayed only when every stream that ended it replayed, and failed when any failed
// it, and its seconds are the sum over the streams that ran it: a sharded package's shards are one test binary run
// once a shard, so a shard that replayed never hides one that ran, and its line says every second its shards ran
// (#mcmxn9v).
func packagesCached(streams ...[]byte) packageCounts {
	ended, replayed := map[string]bool{}, map[string]bool{}
	seconds, failed := map[string]float64{}, map[string]bool{}
	var unread error
	for _, stream := range streams {
		partEnded, partCached := map[string]bool{}, map[string]bool{}
		partElapsed, partFailed := map[string]float64{}, map[string]bool{}
		scanner := bufio.NewScanner(bytes.NewReader(stream))
		scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
		for scanner.Scan() {
			var event testEvent
			if json.Unmarshal(scanner.Bytes(), &event) != nil || event.Package == "" || event.Test != "" {
				continue
			}
			switch event.Action {
			case "pass", "fail":
				partEnded[event.Package] = true
				partElapsed[event.Package] = event.Elapsed
				partFailed[event.Package] = event.Action == "fail"
			case "output":
				if replayedLine(event.Output) {
					partCached[event.Package] = true
				}
			}
		}
		unread = errors.Join(unread, scanner.Err())
		for name := range partEnded {
			replayed[name] = (!ended[name] || replayed[name]) && partCached[name]
			ended[name] = true
			failed[name] = failed[name] || partFailed[name]
			if !partCached[name] {
				seconds[name] += partElapsed[name]
			}
		}
	}
	counts := packageCounts{ended: len(ended), ran: []string{}, unread: unread}
	for _, name := range slices.Sorted(maps.Keys(ended)) {
		if failed[name] {
			counts.failed++
		}
		if replayed[name] {
			counts.replayed++
			continue
		}
		line := fmt.Sprintf("%s %.1fs", name, seconds[name])
		if failed[name] {
			line += " failed"
		}
		counts.ran = append(counts.ran, line)
	}
	return counts
}

// packagesCounted is packagesCached of every part of parts, one run of the tests, the plain run's or the -race run's,
// on either road (testParts, libraryTestParts), each part read as its own stream, never the run whole: a package whose
// shard 1 replayed and shard 2 ran read as replayed from the whole, which hid shard 2's run from the counts
// (#mcmxn9v). A run read only in part, as partsError says, says why in unread.
func packagesCounted(parts []testPart, partsError error) packageCounts {
	streams := [][]byte{}
	for _, part := range parts {
		streams = append(streams, part.Stream)
	}
	counts := packagesCached(streams...)
	counts.unread = errors.Join(partsError, counts.unread)
	return counts
}

// sizeKilobytes is `du -sk` of path.
func sizeKilobytes(path string) (int64, error) {
	output, duError := exec.Command("du", "-sk", path).Output()
	if duError != nil {
		return 0, fmt.Errorf("du -sk %s: %w", path, duError)
	}
	fields := strings.Fields(string(output))
	if len(fields) == 0 {
		return 0, fmt.Errorf("du -sk %s said nothing", path)
	}
	return strconv.ParseInt(fields[0], 10, 64)
}

// freeKilobytes is the free space, in KiB, `df -k` says of the volume path is on.
func freeKilobytes(path string) (int64, error) {
	output, dfError := exec.Command("df", "-k", path).Output()
	if dfError != nil {
		return 0, fmt.Errorf("df -k %s: %w", path, dfError)
	}
	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	fields := strings.Fields(lines[len(lines)-1])
	if len(fields) < 4 {
		return 0, fmt.Errorf("df -k %s said %q", path, output)
	}
	return strconv.ParseInt(fields[3], 10, 64)
}

// testEnvironment is the environment the tests started with, as the run's boxEnvironmentMarker lines said it, a line a
// variable in the order said, each the name and its value or its value's hash, without the marker.
func testEnvironment(output []byte) []string {
	lines := []string{}
	for _, line := range strings.Split(string(output), "\n") {
		if said, isEnvironment := strings.CutPrefix(line, boxEnvironmentMarker); isEnvironment {
			lines = append(lines, said)
		}
	}
	return lines
}

// sharedCacheSize is what the runner's trim at the job's start said of the shared Go cache folder: its size as the
// walk found it, its size after the trim and the entries the trim removed, or that it wasn't read, when the walk
// stopped at its bound and the runner set none of them, or set one that is no whole count.
func sharedCacheSize() string {
	figures := []int64{}
	for _, variable := range []string{runnerSharedCacheBytesBeforeVariable, runnerSharedCacheBytesVariable,
		runnerSharedCacheRemovedVariable} {
		value := strings.TrimSpace(os.Getenv(variable))
		figure, parseError := strconv.ParseInt(value, 10, 64)
		if value == "" || parseError != nil || figure < 0 {
			return fmt.Sprintf("not read: the runner's trim set %s=%q", variable, value)
		}
		figures = append(figures, figure)
	}
	return fmt.Sprintf("%d bytes found, %d bytes after the runner's trim, %d entries removed (the runner's walk)",
		figures[0], figures[1], figures[2])
}
