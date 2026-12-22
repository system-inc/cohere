package main

import (
	"bufio"
	"bytes"
	"encoding/json"
)

// wholeTreeEnds is how each due reader's keyed run ended, by import path: its package's own last end in the whole-tree
// job's go tests (plain) and in the whole-tree-race job's (race), `pass`, `fail` or `skip`; and red, whether a test or
// a package of the run failed, in either half, with nothing the box refused. Its zero value says no run was red.
type wholeTreeEnds struct {
	red         bool
	plain, race map[string]string
}

// of is the end of each's run, its plain one or its -race one, empty when its package never ended there.
func (ends wholeTreeEnds) of(each dueWholeTreeReader) string {
	if each.race {
		return ends.race[each.importPath]
	}
	return ends.plain[each.importPath]
}

// stopped says whether a red elsewhere kept each's run from its end: before it started, partway, or with its output
// never printed. go test says a package's end however its tests went, one that ran none among them, so in a red run a
// keyed package with no end is one the run stopped. That is read here rather than from the script's stop lines
// (boxStoppedMarker), which never name the job that held the red, though a reader after it in that job's one go test
// is stopped with it, and which say nothing of the -race half once the plain half is red, since the script then ends
// before it. The library's road says no such line at all.
func (ends wholeTreeEnds) stopped(each dueWholeTreeReader) bool {
	return ends.red && ends.of(each) == ""
}

// wholeTreeEndsOf is wholeTreeEnds of parts, the tests' go tests in order on either road (testParts,
// libraryTestParts), in the run verdict judges. A run the box refused isn't red here: it says itself which job ended
// before it said how, and that job wasn't stopped. Parts read only in part are refused where the logs are read
// (logsOfRunParts), so the parts read suffice here.
func wholeTreeEndsOf(parts []testPart, verdict boxVerdict) wholeTreeEnds {
	ends := wholeTreeEnds{plain: map[string]string{}, race: map[string]string{},
		red: verdict.refused == "" && (verdict.failed() || (verdict.race != nil && verdict.race.failed()))}
	for _, part := range parts {
		var ended map[string]string
		switch part.step {
		case wholeTreeJobStep:
			ended = ends.plain
		case wholeTreeRaceJobStep:
			ended = ends.race
		default:
			continue
		}
		scanner := bufio.NewScanner(bytes.NewReader(part.Stream))
		scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
		for scanner.Scan() {
			var event testEvent
			if json.Unmarshal(scanner.Bytes(), &event) != nil || event.Package == "" || event.Test != "" {
				continue
			}
			if event.Action == "pass" || event.Action == "fail" || event.Action == "skip" {
				ended[event.Package] = event.Action
			}
		}
	}
	return ends
}
