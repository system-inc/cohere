package main

import (
	"cmp"
	"context"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"time"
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
}

// processTree is what the sampler kept of the processes under root, the process it started at began: a row for each
// distinct process, at most bound, with dropped the sightings of processes past it, how many reads it took and
// interval apart, and why it stopped reading the table, empty when it never failed to. readCommand reads a process's
// command line, empty when it can't.
type processTree struct {
	root        int
	began       time.Time
	interval    time.Duration
	bound       int
	rows        map[processKey]*processRow
	dropped     int
	samples     int
	unread      string
	readCommand func(pid int) string
}

// runSampled starts command and reads the process table every interval until a read shows it exited, or stopping
// ends, then waits for it and returns what it kept of the processes under it, at most bound rows, with command's end.
// A table that can't be read stops the sampling, saying why in the tree, and the wait goes on without it.
func runSampled(stopping context.Context, command *exec.Cmd, interval time.Duration, bound int) (*processTree,
	error) {
	tree := &processTree{began: time.Now(), interval: interval, bound: bound, rows: map[processKey]*processRow{},
		readCommand: processCommand}
	if startError := command.Start(); startError != nil {
		return tree, startError
	}
	tree.root = command.Process.Pid
	for sampling := true; sampling; {
		sightings, readError := readProcessTable()
		if readError != nil {
			tree.unread = readError.Error()
			break
		}
		tree.samples++
		if !tree.take(sightings, time.Since(tree.began)) {
			break
		}
		select {
		case <-stopping.Done():
			sampling = false
		case <-time.After(interval):
		}
	}
	return tree, command.Wait()
}

// take keeps a row for every sighting under the tree's root, at, an offset into the run, and returns whether the root
// still runs. A process is under the root when its parent chain in this read reaches the root or a process already
// kept, so a process whose parent ended, given to pid 1, is still followed, and so are the processes it starts.
func (tree *processTree) take(sightings []processSighting, at time.Duration) bool {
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
		row.lastSeen = at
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
		command: command, firstSeen: at, lastSeen: at}
}

// commandOf is pid's command line as the tree reads it, at most processCommandShown bytes, empty when it can't be
// read.
func (tree *processTree) commandOf(pid int) string {
	command := tree.readCommand(pid)
	if len(command) > processCommandShown {
		return command[:processCommandShown] + "..."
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

// table is what a refusal writes of the tree: a heading, then a line for each process by when it was first seen, its
// pid, its parent, its start and when it was seen, each an offset into the run, and its command line, the last shown
// of them when there are more.
func (tree *processTree) table(shown int) string {
	rows := tree.sorted()
	leftOut := max(0, len(rows)-shown)
	omitted := ""
	if leftOut > 0 {
		omitted = fmt.Sprintf(", the first %d left out", leftOut)
	}
	lines := []string{fmt.Sprintf("steward: the processes under swift test (pid %d), reading the process table %d "+
		"times %s apart: %s%s%s; each its pid, the parent it had when first seen, its start and when it was seen, as "+
		"offsets into the step, and its command line:", tree.root, tree.samples, tree.interval,
		processesSaid(len(rows)), omitted, tree.beyond())}
	for _, row := range rows[leftOut:] {
		lines = append(lines, fmt.Sprintf("  pid %d, parent %d, started %+.3fs, seen %+.3fs to %+.3fs: %s", row.pid,
			row.parent, row.started.Sub(tree.began).Seconds(), row.firstSeen.Seconds(), row.lastSeen.Seconds(),
			strings.ReplaceAll(row.command, "\n", " ")))
	}
	return strings.Join(lines, "\n")
}
