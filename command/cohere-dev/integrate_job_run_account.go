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
)

// The integrate job's account (#ged8ew1): plain lines, each opening with integrateJobMarker, which Kirk's Square rows
// from the first landings' logs. Each step's wall seconds and the job's total; the kept Go cache's size and entries
// before and after the tests, which say how much was compiled against how much was cached, read that way rather than
// counted compile by compile; how many test packages ran and how many replayed `(cached)`, for the plain run and the
// -race run, and each package that ran by name with its test binary's seconds; every path of the laid trees off their
// stamp, before the tests and after (treeOffTheStamp); the history's count of the candidate's commits from main,
// beside the pull request whose count on GitHub it should equal (sayHistoryCount); every step the replay store
// skipped; the cohere cache the self-check ran on (linkCohereCache); and the volume's free space and the integrate
// path's size before and after. A line that reads the disk says its own seconds beside it, since `du` of a big cache
// is what may cost. The first line and the last are the job's clock (sayClockStart, sayClockEnd), so the wall the
// job's row says splits into what ran before cohere-dev's own timer started, its steps, and what ran after its verdict.

// say prints one account line, integrateJobMarker and what follows, to the job's log as it happens.
func (job *integrateJobRun) say(format string, arguments ...any) {
	fmt.Fprintf(streams.Errors, integrateJobMarker+format+"\n", arguments...)
	streams.Show(streams.Errors)
}

// processStart is one process the integrate job runs under, as processAncestry reads it: its pid, its name and when it
// began.
type processStart struct {
	pid     int
	name    string
	started time.Time
}

// processAncestryDepth is how many processes processAncestry reads at most, the job's own first: cohere-dev, the go
// that ran it, and the runner's own above them. On #145 (J-qy8mqym) the job's row said a wall of 193 seconds against a
// step total of 146.5, and its record's time against the row's put about 19 of the rest before cohere-dev's timer
// started and about 27 after its verdict, none of it said on the log.
const processAncestryDepth = 6

// clockLayout is how the clock lines say a moment: UTC, to the millisecond, as the job's row and Loom's own lines are
// compared with it.
const clockLayout = "2006-01-02T15:04:05.000Z07:00"

// sayClockStart says the moment the job's own timer started, from which `step total` counts, and how long before it
// each process the job runs under began, so the time before the first step reads by process: the runner's own work
// before it started go, go building cohere-dev, and cohere-dev before its timer. It reads the kernel's process table
// and nothing on disk, so it costs no seconds of its own worth saying.
func (job *integrateJobRun) sayClockStart() {
	ancestry, ancestryError := processAncestry()
	job.say("%s", clockStartLine(job.started, ancestry, ancestryError))
}

// clockStartLine is sayClockStart's line: the moment started, then each of ancestry, itself first, as how long before
// started it began, and unread, when the walk stopped at a process it couldn't read, after them.
func clockStartLine(started time.Time, ancestry []processStart, unread error) string {
	line := "clock start " + started.UTC().Format(clockLayout)
	for _, process := range ancestry {
		line += fmt.Sprintf(", %s after %s began (pid %d)", integrateJobSeconds(started.Sub(process.started)),
			process.name, process.pid)
	}
	if unread != nil {
		line += fmt.Sprintf(", the processes above unread: %v", unread)
	}
	return line
}

// sayClockEnd says the moment of the job's last line, how long after its verdict line it came, and how long after the
// clock start, so what the job did after its verdict reads in seconds, and the job's row's end read beside it is what
// ran after cohere-dev ended. A job that refused said no verdict line, and the line says so.
func (job *integrateJobRun) sayClockEnd() {
	job.say("%s", clockEndLine(job.started, job.verdictSaid, time.Now()))
}

// clockEndLine is sayClockEnd's line, ended the moment it is said, verdictSaid when the verdict line was, zero when
// none was, and started the clock start.
func clockEndLine(started time.Time, verdictSaid time.Time, ended time.Time) string {
	after := "no verdict line"
	if !verdictSaid.IsZero() {
		after = integrateJobSeconds(ended.Sub(verdictSaid)) + " after the verdict line"
	}
	return fmt.Sprintf("clock end %s, %s and %s after the clock start", ended.UTC().Format(clockLayout), after,
		integrateJobSeconds(ended.Sub(started)))
}

// integratePaths are what the integrate job's account measures the size of: its scratch, every tree, mirror and corpus
// laid under it, and its kept cache, when one is set.
func (job *integrateJobRun) integratePaths() []string {
	paths := []string{filepath.Dir(job.scratch)}
	if job.cache != "" {
		paths = append(paths, job.cache)
	}
	return paths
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

// cacheReading is the kept Go cache's size and entries at one moment, and what reading them cost.
type cacheReading struct {
	kilobytes int64
	entries   int
	spent     time.Duration
	unread    error
}

// readCache reads the Go cache the tests run on as it is now: the kept one, `gocache` under the integrate job's kept
// directory, or with none kept the runner's declared layer, `GOCACHE` (runnerDeclaredCache). An empty cache, the
// cache not yet made, reads as nothing in it.
func (job *integrateJobRun) readCache() cacheReading {
	// The shared folder is walked by the runner's trim at the job's start, which says its size (sayCache), and never
	// again here: up to 512 GiB walked twice a job would cost more than it says.
	if job.cache == "" && runnerSharedCache() != "" {
		return cacheReading{}
	}
	started := time.Now()
	cache := filepath.Join(job.cache, "gocache")
	if job.cache == "" && runnerDeclaredCache() {
		cache = strings.TrimSpace(os.Getenv("GOCACHE"))
	}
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
// neither a kept cache nor the runner's, the script's empty per-job cache is made and removed inside its run, so the
// line says so, and never on the runner's: J-k20kexn's fill ran on the runner's cache and said the empty one.
func (job *integrateJobRun) sayCache(before cacheReading, after cacheReading) {
	if shared := runnerSharedCache(); job.cache == "" && shared != "" {
		job.say(
			"build cache the runner's shared Go cache, %s, read and written in place by every integrate job",
			shared,
		)
		job.say("build cache at start %s", sharedCacheSize())
		return
	}
	if job.cache == "" && !runnerDeclaredCache() {
		job.say("build cache an empty per-job cache, made and removed inside the run, so every package compiled " +
			"and nothing is measured of it")
		return
	}
	if job.cache == "" {
		job.say("build cache the runner's declared Go cache, its layer %s and its program %s",
			strings.TrimSpace(os.Getenv("GOCACHE")), strings.TrimSpace(os.Getenv("GOCACHEPROG")))
	} else {
		job.say("build cache the integrate job's kept Go cache, %s", filepath.Join(job.cache, "gocache"))
	}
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
// -race run each, from output, the box script's `go test -json` stream with boxRaceMarker between the two.
func (job *integrateJobRun) sayPackages(output []byte) {
	plain, race, raced := bytes.Cut(output, []byte("\n"+boxRaceMarker+"\n"))
	for _, run := range []struct {
		name   string
		stream []byte
		was    bool
	}{{"tests", plain, true}, {"-race", race, raced}} {
		if !run.was {
			job.say("packages %s none run", run.name)
			continue
		}
		ended, cached, ran := packagesCached(run.stream)
		job.say("packages %s %d ran, %d replayed (cached)", run.name, ended-cached, cached)
		for _, ranLine := range ran {
			job.say("ran %s %s", run.name, ranLine)
		}
	}
}

// treeLinesSaid is how many of a laid tree's paths off its stamp the account names at one moment, so a test that
// writes a large scratch tree into the module can't fill the job's log; the rest are counted.
const treeLinesSaid = 60

// sayTree says, when, `before tests` or `after tests`, every path of trees off its stamp (treeOffTheStamp): how many,
// with the seconds the walk took, then each, up to treeLinesSaid, the count of the rest after them. It returns them
// all, and a walk it couldn't make as one path off, since a tree that can't be read can't be said to be still. Read
// beside the packages that ran, a path that is there after the tests and not before is one a test's key holds and the
// next job's lookup doesn't, and a path off the stamp before the tests is one something in the job wrote first.
func (job *integrateJobRun) sayTree(when string, trees []string) []string {
	started := time.Now()
	off := []string{}
	for _, tree := range trees {
		treeOff, offError := treeOffTheStamp(tree)
		if offError != nil {
			job.say("laid tree %s unread: %v", when, offError)
			return []string{"unread: " + offError.Error()}
		}
		for _, line := range treeOff {
			kind, path, _ := strings.Cut(line, " ")
			// Each tree is the laid tree or a submodule beneath it, so its paths are named from the laid tree's root.
			within := filepath.ToSlash(
				strings.TrimPrefix(strings.TrimPrefix(tree, job.tree), string(filepath.Separator)),
			)
			if within != "" {
				path = map[bool]string{true: within, false: within + "/" + path}[path == "."]
			}
			off = append(off, kind+" "+path)
		}
	}
	job.say("laid tree %s %d off the stamp (a walk, %s)", when, len(off), integrateJobSeconds(time.Since(started)))
	for index, line := range off {
		if index == treeLinesSaid {
			job.say("laid tree %s and %d more", when, len(off)-treeLinesSaid)
			break
		}
		job.say("laid tree %s %s", when, line)
	}
	if len(off) > 0 {
		job.sayTreeDifference(when, trees)
	}
	return off
}

// treeDifferenceLinesSaid is how many lines of the laid trees' difference from their `HEAD` the account prints at one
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
			job.say("laid tree %s difference unread: %v", when, differenceError)
			return
		}
		if difference != "" {
			lines = append(lines, strings.Split(difference, "\n")...)
		}
	}
	if len(lines) == 0 {
		job.say("laid tree %s difference none: no tracked file's bytes differ from its HEAD", when)
		return
	}
	for index, line := range lines {
		if index == treeDifferenceLinesSaid {
			job.say("laid tree %s difference and %d more lines", when, len(lines)-treeDifferenceLinesSaid)
			break
		}
		job.say("laid tree %s difference %s", when, line)
	}
}

// packagesCached reads a `go test -json` stream and returns how many packages ended, a pass or a fail, how many of
// them replayed from the cache, their package output line ending in `(cached)`, and each that ran rather than replayed,
// by import path in order, its test binary's seconds after it and `failed` when it failed.
func packagesCached(stream []byte) (int, int, []string) {
	ended, cached := map[string]bool{}, map[string]bool{}
	elapsed, failed := map[string]float64{}, map[string]bool{}
	scanner := bufio.NewScanner(bytes.NewReader(stream))
	scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for scanner.Scan() {
		var event testEvent
		if json.Unmarshal(scanner.Bytes(), &event) != nil || event.Package == "" || event.Test != "" {
			continue
		}
		switch event.Action {
		case "pass", "fail":
			ended[event.Package] = true
			elapsed[event.Package] = event.Elapsed
			failed[event.Package] = event.Action == "fail"
		case "output":
			if strings.HasSuffix(strings.TrimSpace(event.Output), "(cached)") {
				cached[event.Package] = true
			}
		}
	}
	count := 0
	for name := range cached {
		if ended[name] {
			count++
		}
	}
	ran := []string{}
	for _, name := range slices.Sorted(maps.Keys(ended)) {
		if cached[name] {
			continue
		}
		line := fmt.Sprintf("%s %.1fs", name, elapsed[name])
		if failed[name] {
			line += " failed"
		}
		ran = append(ran, line)
	}
	return len(ended), count, ran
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
