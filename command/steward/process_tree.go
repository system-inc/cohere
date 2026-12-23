package main

import (
	"cmp"
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/system-inc/cohere/internal/text"
)

// While `swift test` runs, steward reads the process table and keeps every process under swift's pid (#e0nbrqs). On
// Shackler an xcodebuild the Swift tests start was killed by signal 9 0.7 s after it started (J-pxnz33z, J-5w2pkw0),
// and only a process's parent can read how it ended, so what steward can add is who was alive: each process under
// swift, its parent, its start and its command line, and when the samples saw it, so the pid swift's record names
// comes with its parent chain and everything alive around it. The sampler only reads the process table: it signals
// nothing and starts nothing, and a table it can't read is said once and never fails the step.
//
// It runs on swift's own goroutine rather than one of its own: it reads the table every swiftTreeInterval until a read
// shows swift exited, a zombie not yet waited for, and only then waits for it, so nothing it starts outlives the run.
//
// A run that passes its bound hung, and the table alone can't say where (#3spjc4q, J-hbsawg9 hung 45 minutes and the
// table had left out the 634 earliest of its processes). So the table lists every process alive at the end first, and
// before swift is stopped the sampler reads the stacks of each test runner still alive (swiftTestRunners), which names
// the blocked frame. Reading stacks only reads, as the table does.

// swiftTestRunners are the programs whose processes run the Swift tests, the ones a hang's stacks are read of:
// SwiftPM's testing helper, which runs Swift Testing's tests, and xctest, which runs XCTest's.
var swiftTestRunners = []string{"swiftpm-testing-helper", "xctest"}

// stacksSampledMost is how many processes' stacks a run that passed its bound reads, each for stackSampleSeconds, so
// the stop waits seconds, never minutes.
const stacksSampledMost = 4

// stackSampleSeconds is how long each process's stacks are sampled.
const stackSampleSeconds = 3

// stackLinesShown is how many lines of one process's stacks a refusal prints.
const stackLinesShown = 4_000

// stackSampling is what the sampler reads stacks with when its run passes its bound: the programs whose processes it
// reads, by the base name of a command line's first word, and read, which reads one process's stacks or says why not.
type stackSampling struct {
	programs []string
	read     func(pid int) (string, error)
}

// processStacks is one process's stacks as the sampler read them, or why they couldn't be read.
type processStacks struct {
	pid     int
	command string
	stacks  string
	unread  string
}

// swiftTreeInterval is how long the sampler waits between reads of the process table.
const swiftTreeInterval = 250 * time.Millisecond

// swiftTreeKept is how many distinct processes the sampler keeps a row for; a process seen once that many are kept is
// counted and dropped.
const swiftTreeKept = 20_000

// swiftTreeShown is how many rows a refusal prints, the last ones by when they were first seen.
const swiftTreeShown = 2_000

// processCommandShown is how many bytes of a process's command line its row keeps.
const processCommandShown = 400

// processSighting is one process as one read of the process table shows it: its pid, its parent, when it started,
// the kernel's short name for its program, which changes when it execs another, and whether it has exited and waits
// to be reaped.
type processSighting struct {
	pid     int
	parent  int
	started time.Time
	name    string
	ended   bool
}

// processKey names a process apart from a later one given its pid again.
type processKey struct {
	pid     int
	started int64
}

// processRow is one distinct process the sampler saw under the tree's root: its pid, the parent it had when first
// seen, its start, its command line as last read, and when it was first and last seen, as offsets into the run.
type processRow struct {
	pid       int
	parent    int
	started   time.Time
	command   string
	firstSeen time.Duration
	lastSeen  time.Duration
	// ended is whether the last read that showed it showed it exited, waiting to be reaped.
	ended bool
}

// processTree is what the sampler kept of the processes under root, the process it started at began: a row for each
// distinct process, at most bound, with dropped the sightings of processes past it, how many reads it took and
// interval apart, the offset of its last read, and why it stopped reading the table, empty when it never failed to.
// readCommand reads a process's command line, empty when it can't. stacks are the test runners' stacks read when the
// run passed its bound, with stacksSaid why none were read, empty when none were asked for.
type processTree struct {
	root        int
	began       time.Time
	interval    time.Duration
	bound       int
	rows        map[processKey]*processRow
	dropped     int
	samples     int
	lastRead    time.Duration
	unread      string
	readCommand func(pid int) string
	stacks      []processStacks
	stacksSaid  string
}

// sample reads the process table every interval until a read shows the root exited, or stopping ends, when it reads
// the table once more. A table that can't be read stops it, saying why in the tree.
func (tree *processTree) sample(stopping context.Context, interval time.Duration) {
	for {
		sightings, readError := readProcessTable()
		if readError != nil {
			tree.unread = readError.Error()
			return
		}
		tree.samples++
		if !tree.take(sightings, time.Since(tree.began)) || stopping.Err() != nil {
			return
		}
		select {
		case <-stopping.Done():
		case <-time.After(interval):
		}
	}
}

// readStacks reads the stacks of each process alive at the tree's last read whose program is one of stacking's, the
// first stacksSampledMost of them by when they were first seen, or says why it read none.
func (tree *processTree) readStacks(stacking stackSampling) {
	for _, row := range tree.aliveAtTheEnd() {
		if !slices.Contains(stacking.programs, programOf(row.command)) {
			continue
		}
		if len(tree.stacks) == stacksSampledMost {
			tree.stacksSaid = fmt.Sprintf("only the first %d were read", stacksSampledMost)
			return
		}
		stacks, readError := stacking.read(row.pid)
		read := processStacks{pid: row.pid, command: row.command, stacks: stacks}
		if readError != nil {
			read.unread = readError.Error()
		}
		tree.stacks = append(tree.stacks, read)
	}
	if len(tree.stacks) == 0 {
		tree.stacksSaid = fmt.Sprintf("no %s was alive at the end, so no stacks were read",
			strings.Join(stacking.programs, " or "))
	}
}

// programOf is the base name of command's first word, the program a command line runs.
func programOf(command string) string {
	first, _, _ := strings.Cut(command, " ")
	return filepath.Base(first)
}

// take keeps a row for every sighting under the tree's root, at, an offset into the run, and returns whether the root
// still runs. A process is under the root when its parent chain in this read reaches the root or a process already
// kept, so a process whose parent ended, given to pid 1, is still followed, and so are the processes it starts.
func (tree *processTree) take(sightings []processSighting, at time.Duration) bool {
	tree.lastRead = at
	byPid := map[int]processSighting{}
	for _, sighting := range sightings {
		byPid[sighting.pid] = sighting
	}
	for _, sighting := range sightings {
		if tree.holds(sighting, byPid) {
			tree.see(sighting, at)
		}
	}
	root, rootSeen := byPid[tree.root]
	return rootSeen && !root.ended
}

// holds is whether sighting is under the tree's root in the read byPid holds: its chain of parents reaches the root
// or a process already kept. The walk is bounded by the read's size, so a chain that loops, as a read taken while
// pids are reused might show, ends.
func (tree *processTree) holds(sighting processSighting, byPid map[int]processSighting) bool {
	current := sighting
	for range len(byPid) + 1 {
		if current.pid == tree.root {
			return true
		}
		if _, kept := tree.rows[processKey{pid: current.pid, started: current.started.UnixNano()}]; kept {
			return true
		}
		parent, read := byPid[current.parent]
		if !read || current.parent == current.pid {
			return false
		}
		current = parent
	}
	return false
}

// see keeps sighting at, a row of its own the first time and its last sighting after, reading its command line at
// every sighting: a process seen between its fork and its exec shows its parent's command line, and its name can't
// tell when it execs, since a shell running a shell script is `sh` before and after. A command line that can't be
// read, as an exited process's can't, leaves the last one read, or the name when none was. Past the tree's bound a new
// process is counted, not kept.
func (tree *processTree) see(sighting processSighting, at time.Duration) {
	key := processKey{pid: sighting.pid, started: sighting.started.UnixNano()}
	command := tree.commandOf(sighting.pid)
	if row, kept := tree.rows[key]; kept {
		row.lastSeen, row.ended = at, sighting.ended
		if command != "" {
			row.command = command
		}
		return
	}
	if len(tree.rows) >= tree.bound {
		tree.dropped++
		return
	}
	if command == "" {
		command = sighting.name
	}
	tree.rows[key] = &processRow{pid: sighting.pid, parent: sighting.parent, started: sighting.started,
		command: command, firstSeen: at, lastSeen: at, ended: sighting.ended}
}

// commandOf is pid's command line as the tree reads it, at most processCommandShown bytes, empty when it can't be
// read.
func (tree *processTree) commandOf(pid int) string {
	command := tree.readCommand(pid)
	if len(command) > processCommandShown {
		return text.Shorten(command, processCommandShown) + "..."
	}
	return command
}

// sorted is the tree's rows by when they were first seen, then by start and pid.
func (tree *processTree) sorted() []*processRow {
	rows := make([]*processRow, 0, len(tree.rows))
	for _, row := range tree.rows {
		rows = append(rows, row)
	}
	slices.SortFunc(rows, func(first *processRow, second *processRow) int {
		if order := cmp.Compare(first.firstSeen, second.firstSeen); order != 0 {
			return order
		}
		if order := first.started.Compare(second.started); order != 0 {
			return order
		}
		return cmp.Compare(first.pid, second.pid)
	})
	return rows
}

// aliveAtTheEnd is the rows the tree's last read showed and not exited, by when they were first seen.
func (tree *processTree) aliveAtTheEnd() []*processRow {
	return slices.DeleteFunc(tree.sorted(), func(row *processRow) bool {
		return row.lastSeen != tree.lastRead || row.ended
	})
}

// processesSaid is count distinct processes, as a line says it.
func processesSaid(count int) string {
	if count == 1 {
		return "1 distinct process"
	}
	return fmt.Sprintf("%d distinct processes", count)
}

// beyond says what the tree couldn't keep or read, each clause led by "; ", empty when it kept and read everything.
func (tree *processTree) beyond() string {
	said := ""
	if tree.dropped > 0 {
		said += fmt.Sprintf("; %d sightings of processes past its bound of %d rows were dropped", tree.dropped,
			tree.bound)
	}
	if tree.unread != "" {
		said += "; the process table stopped being read: " + tree.unread
	}
	return said
}

// summary is the line a pass says of the tree: how many distinct processes the sampler saw under swift.
func (tree *processTree) summary() string {
	return fmt.Sprintf("swift-tests saw %s under swift test, reading the process table %d times %s apart%s",
		processesSaid(len(tree.rows)), tree.samples, tree.interval, tree.beyond())
}

// table is what a refusal writes of the tree: a heading, then a line for each process still alive at the tree's last
// read, every one of them, then for the rest, the last shown of them by when they were first seen when there are more:
// each its pid, its parent, its start and when it was seen, each an offset into the run, and its command line. A
// process alive at the end is never among those left out, since a long-lived process holding a lock is what a hang's
// reader looks for (#3spjc4q). Then the stacks of the test runners alive at the end, when the run passed its bound.
func (tree *processTree) table(shown int) string {
	rows := tree.sorted()
	alive := tree.aliveAtTheEnd()
	rest := slices.DeleteFunc(slices.Clone(rows), func(row *processRow) bool { return slices.Contains(alive, row) })
	leftOut := max(0, len(rest)-shown)
	omitted := ""
	if leftOut > 0 {
		omitted = fmt.Sprintf(", the first %d of those that ended left out", leftOut)
	}
	lines := []string{fmt.Sprintf("steward: the processes under swift test (pid %d), reading the process table %d "+
		"times %s apart: %s, %d alive at the end and listed first%s%s; each its pid, the parent it had when first "+
		"seen, its start and when it was seen, as offsets into the step, and its command line:", tree.root,
		tree.samples, tree.interval, processesSaid(len(rows)), len(alive), omitted, tree.beyond())}
	lines = append(lines, fmt.Sprintf("  alive at the end, at %+.3fs:", tree.lastRead.Seconds()))
	for _, row := range alive {
		lines = append(lines, tree.rowLine(row))
	}
	lines = append(lines, "  ended before it:")
	for _, row := range rest[leftOut:] {
		lines = append(lines, tree.rowLine(row))
	}
	lines = append(lines, tree.stacksLines()...)
	return strings.Join(lines, "\n")
}

// rowLine is one process's line of the table.
func (tree *processTree) rowLine(row *processRow) string {
	return fmt.Sprintf("  pid %d, parent %d, started %+.3fs, seen %+.3fs to %+.3fs: %s", row.pid, row.parent,
		row.started.Sub(tree.began).Seconds(), row.firstSeen.Seconds(), row.lastSeen.Seconds(),
		strings.ReplaceAll(row.command, "\n", " "))
}

// stacksLines is what the table says of the stacks read when the run passed its bound: each process's stacks, at most
// stackLinesShown lines of them, or why they couldn't be read, and why no more were read. Nothing when none were
// asked for.
func (tree *processTree) stacksLines() []string {
	lines := []string{}
	for _, read := range tree.stacks {
		if read.unread != "" {
			lines = append(lines, fmt.Sprintf("steward: the stacks of pid %d couldn't be read: %s", read.pid,
				read.unread))
			continue
		}
		stacks := strings.Split(strings.TrimRight(read.stacks, "\n"), "\n")
		cut := ""
		if len(stacks) > stackLinesShown {
			cut = fmt.Sprintf(", its first %d of %d lines", stackLinesShown, len(stacks))
			stacks = stacks[:stackLinesShown]
		}
		lines = append(lines, fmt.Sprintf("steward: the stacks of pid %d, sampled for %d s as swift test passed its "+
			"bound%s: %s", read.pid, stackSampleSeconds, cut, strings.ReplaceAll(read.command, "\n", " ")))
		lines = append(lines, stacks...)
	}
	if tree.stacksSaid != "" {
		lines = append(lines, "steward: of the stacks: "+tree.stacksSaid)
	}
	return lines
}
