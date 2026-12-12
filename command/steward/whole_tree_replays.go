package main

import (
	"bufio"
	"bytes"
	"encoding/json"
)

// wholeTreeJobStep and wholeTreeRaceJobStep are the steps the gate script prints the due readers' go tests under
// (shared_box_gate.go): the whole-tree job's plain run and the whole-tree-race job's -race runs.
const (
	wholeTreeJobStep     = "whole-tree"
	wholeTreeRaceJobStep = "whole-tree-race"
)

// wholeTreeReplays is each due reader whose go test said `(cached)`, by import path: plain for the whole-tree job's
// run, race for the whole-tree-race job's.
type wholeTreeReplays struct {
	plain map[string]bool
	race  map[string]bool
}

// of says whether each's run, its plain one or its -race one, replayed from go's cache.
func (replays wholeTreeReplays) of(each dueWholeTreeReader) bool {
	if each.race {
		return replays.race[each.importPath]
	}
	return replays.plain[each.importPath]
}

// wholeTreeGoReplays is wholeTreeReplays of output, the tests' script's: each package whose package-level output line,
// in a part the whole-tree or whole-tree-race step printed (testParts), says `(cached)` (replayedLine).
func wholeTreeGoReplays(output []byte) wholeTreeReplays {
	// Ignored: output read only in part is refused where the logs are read (logsOfParts), so the parts before it
	// suffice here.
	parts, _ := testParts(output)
	return wholeTreeGoReplaysOf(parts)
}

// wholeTreeGoReplaysOf is wholeTreeGoReplays of parts, the tests' go tests in order on either road (testParts,
// libraryTestParts).
func wholeTreeGoReplaysOf(parts []testPart) wholeTreeReplays {
	replays := wholeTreeReplays{plain: map[string]bool{}, race: map[string]bool{}}
	for _, part := range parts {
		var replayed map[string]bool
		switch part.step {
		case wholeTreeJobStep:
			replayed = replays.plain
		case wholeTreeRaceJobStep:
			replayed = replays.race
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
			if event.Action == "output" && replayedLine(event.Output) {
				replayed[event.Package] = true
			}
		}
	}
	return replays
}
