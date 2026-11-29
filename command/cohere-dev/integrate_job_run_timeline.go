package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"strings"
	"time"
)

// The plain run's seconds, split (#ca09g8n). J-qy8mqym's plain go test took 32 s to replay 451 of 453 packages, and
// its step says only the whole. go stamps every event of `go test -json` with its time, so when the plain run's first
// package result came says how long go took before it could replay anything, loading the packages and keying every
// action, and when its last came says how long the replay checks and the runs took after that. The account says both,
// from the moment the job started the tests' script, so the next job's log names which half is left to cut.

// timedEvent is the part of a `go test -json` event the timeline reads: a package's result and when go wrote it.
type timedEvent struct {
	Action  string
	Package string
	Test    string
	Time    time.Time
}

// plainTimeline reads output, the tests' script's, for its plain run's package results: every pass or fail of a
// package before boxRaceMarker, but a package of the shard table's, whose shards are runs of their own. It returns how
// many there were and when the first and the last came after began, the moment the script started.
func plainTimeline(output []byte, began time.Time) (int, time.Duration, time.Duration) {
	plain, _, _ := bytes.Cut(output, []byte("\n"+boxRaceMarker+"\n"))
	sharded := map[string]bool{}
	for line := range strings.SplitSeq(boxShardTable, "\n") {
		if fields := strings.Fields(line); len(fields) > 0 {
			sharded[fields[0]] = true
		}
	}
	count := 0
	var first time.Time
	var last time.Time
	scanner := bufio.NewScanner(bytes.NewReader(plain))
	scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for scanner.Scan() {
		var event timedEvent
		if json.Unmarshal(scanner.Bytes(), &event) != nil || event.Test != "" || sharded[event.Package] ||
			(event.Action != "pass" && event.Action != "fail") || event.Time.IsZero() {
			continue
		}
		count++
		if first.IsZero() || event.Time.Before(first) {
			first = event.Time
		}
		if event.Time.After(last) {
			last = event.Time
		}
	}
	if count == 0 {
		return 0, 0, 0
	}
	return count, first.Sub(began), last.Sub(began)
}

// sayPlainTimeline says plainTimeline of output, the script having started at began, or that the plain run gave no
// package result to time.
func (job *integrateJobRun) sayPlainTimeline(output []byte, began time.Time) {
	count, first, last := plainTimeline(output, began)
	if count == 0 {
		job.say("timeline tests no package result to time")
		return
	}
	job.say("timeline tests %d package results, the first %s and the last %s after the script began, the box's "+
		"toolchain and modules steps among the first", count, integrateJobSeconds(first), integrateJobSeconds(last))
}
