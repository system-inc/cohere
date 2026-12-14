//go:build unix

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// runRecordKeys are the keys of a run record's line, sorted, as a reader of the record finds them.
var runRecordKeys = []string{"borrowPolicy", "exitCode", "gate", "started", "tokens", "verb", "waitedMilliseconds",
	"wallMilliseconds", "what"}

// readRunRecord reads every line of the record at path, failing the test on a line that isn't a whole record with
// exactly runRecordKeys.
func readRunRecord(test *testing.T, path string) []runRecord {
	test.Helper()
	records := []runRecord{}
	for _, line := range strings.Split(strings.TrimSuffix(string(readMaybeMissing(test, path)), "\n"), "\n") {
		if line == "" {
			continue
		}
		keys := map[string]json.RawMessage{}
		if unmarshalError := json.Unmarshal([]byte(line), &keys); unmarshalError != nil {
			test.Fatalf("a line of the record isn't JSON (%v): %.200s", unmarshalError, line)
		}
		if named := slices.Sorted(func(yield func(string) bool) {
			for key := range keys {
				if !yield(key) {
					return
				}
			}
		}); !slices.Equal(named, runRecordKeys) {
			test.Errorf("a line of the record has the keys %q, want %q", named, runRecordKeys)
		}
		var record runRecord
		decoder := json.NewDecoder(strings.NewReader(line))
		decoder.DisallowUnknownFields()
		if decodeError := decoder.Decode(&record); decodeError != nil {
			test.Fatalf("a line of the record doesn't read as a run (%v): %.200s", decodeError, line)
		}
		records = append(records, record)
	}
	return records
}

// Every run that takes a token writes one line to the pool's record as it gives the token back: its verb, its work, its
// wait, the tokens it held at its widest, the hour's borrow policy, its wall and its exit code (#ga69426). A gate's
// line says it was a gate, a run that borrowed counts its borrowed tokens, and a run inside its parent's share, which
// took no token, writes none.
func TestARunThatTakesATokenIsRecordedInOneLine(test *testing.T) {
	test.Parallel()
	wrapper := cohereDevBinary(test)
	home := privatePool(test)
	record := filepath.Join(userCacheDirectoryIn(home), "cohere", "test-slots", runRecordFile)
	environment := append(outsideThePool(os.Environ()), homeVariable+"="+home, tokensVariable+"=4")
	steward := func(setting string, arguments ...string) int {
		test.Helper()
		command := exec.Command(wrapper, arguments...)
		command.Env = append(slices.Clone(environment), commitGateBorrowsAllVariable+"="+setting)
		output, runError := command.CombinedOutput()
		var exitError *exec.ExitError
		if runError != nil && !errors.As(runError, &exitError) {
			test.Fatalf("steward %q didn't run: %v\n%s", arguments, runError, output)
		}
		return command.ProcessState.ExitCode()
	}
	before := time.Now()
	if code := steward("", "exec", "--", "sh", "-c", "exit 3"); code != 3 {
		test.Errorf("the run exited %d, want its command's 3", code)
	}
	if code := steward(commitGateBorrowsAllOn, "exec", commitGateFlag, "--", "true"); code != 0 {
		test.Errorf("the gate exited %d, want 0", code)
	}
	// The inner steward runs inside the outer's share, so only the outer is a line.
	if code := steward("", "exec", "--", wrapper, "exec", "--", "true"); code != 0 {
		test.Errorf("the nested run exited %d, want 0", code)
	}
	after := time.Now()
	records := readRunRecord(test, record)
	if len(records) != 3 {
		test.Fatalf("three runs took a token and the record has %d lines, want 3: %+v", len(records), records)
	}
	for index, want := range []runRecord{
		{Verb: "exec", What: "sh -c exit 3", Gate: false, Tokens: 3, BorrowPolicy: borrowPolicyToday, ExitCode: 3},
		{Verb: "exec", What: "true", Gate: true, Tokens: 4, BorrowPolicy: borrowPolicyAll, ExitCode: 0},
		{Verb: "exec", What: wrapper + " exec -- true", Gate: false, Tokens: 3, BorrowPolicy: borrowPolicyToday},
	} {
		got := records[index]
		if got.Verb != want.Verb || got.What != want.What || got.Gate != want.Gate || got.Tokens != want.Tokens ||
			got.BorrowPolicy != want.BorrowPolicy || got.ExitCode != want.ExitCode {
			test.Errorf("line %d of the record is %+v, want %+v", index+1, got, want)
		}
		if got.Started.Before(before.Add(-time.Second)) || got.Started.After(after) || got.WaitedMilliseconds < 0 ||
			got.WallMilliseconds < got.WaitedMilliseconds ||
			got.WallMilliseconds > after.Sub(before).Milliseconds()+1000 {
			test.Errorf("line %d of the record started %s, waited %dms and took %dms, outside the test's %s to %s",
				index+1, got.Started, got.WaitedMilliseconds, got.WallMilliseconds, before, after)
		}
	}
}

// Runs that end at once each write their line whole, one after another, never one inside another: each is one write
// to a file opened append-only (#ga69426). The lines are long, so a line written in pieces would have them interleave,
// and together they stay under the record's bound, so none is rotated away.
func TestRunsEndingAtOnceWriteWholeLines(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	const writers = 16
	const each = 8
	var group sync.WaitGroup
	failures := make(chan error, writers*each)
	for writer := range writers {
		group.Go(func() {
			what := strings.Repeat(string(rune('a'+writer)), 64<<10)
			for range each {
				if appendError := appendRunRecord(directory, runRecord{Verb: "exec", What: what}); appendError != nil {
					failures <- appendError
				}
			}
		})
	}
	group.Wait()
	close(failures)
	for failure := range failures {
		test.Error(failure)
	}
	records := readRunRecord(test, filepath.Join(directory, runRecordFile))
	if len(records) != writers*each {
		test.Errorf("%d runs wrote the record and it has %d lines", writers*each, len(records))
	}
	for index, record := range records {
		if len(record.What) != 64<<10 || strings.Trim(record.What, record.What[:1]) != "" {
			test.Errorf("line %d of the record holds another run's work inside its own", index+1)
		}
	}
}

// Past its bound the record is renamed to its last generation, replacing the one before, and a fresh record begins
// with the next line; under it, lines are appended where they are (#ga69426).
func TestTheRecordRotatesPastItsBound(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	current, rotated := filepath.Join(directory, runRecordFile), filepath.Join(directory, runRecordRotatedFile)
	if writeError := os.WriteFile(rotated, []byte("the generation before\n"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	if writeError := os.WriteFile(current, nil, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	// At the bound, not past it: the line is appended where it is.
	if truncateError := os.Truncate(current, runRecordBound); truncateError != nil {
		test.Fatal(truncateError)
	}
	if appendError := appendRunRecord(directory, runRecord{Verb: "exec", What: "at the bound"}); appendError != nil {
		test.Fatal(appendError)
	}
	information, statError := os.Stat(current)
	if statError != nil {
		test.Fatal(statError)
	}
	full := information.Size()
	if full <= runRecordBound {
		test.Fatalf("a line at the bound left the record %d bytes, want it appended past %d", full, runRecordBound)
	}
	if appendError := appendRunRecord(directory, runRecord{Verb: "exec", What: "past the bound"}); appendError != nil {
		test.Fatal(appendError)
	}
	kept, statError := os.Stat(rotated)
	if statError != nil {
		test.Fatal(statError)
	}
	if kept.Size() != full {
		test.Errorf("the last generation is %d bytes, want the full record's %d", kept.Size(), full)
	}
	if records := readRunRecord(test, current); len(records) != 1 || records[0].What != "past the bound" {
		test.Errorf("the fresh record holds %+v, want only the line written past the bound", records)
	}
}

// Set to hourly, the borrow policy is all in the even hours of the local clock and today's rule in the odd ones; on
// is all at any hour, and anything else today's rule (#ga69426).
func TestTheHourlyPolicyTakesTurnsByTheClock(test *testing.T) {
	test.Parallel()
	at := func(hour int, minute int) time.Time { return time.Date(2026, 12, 13, hour, minute, 0, 0, time.Local) }
	for _, row := range []struct {
		setting string
		now     time.Time
		want    borrowPolicy
	}{
		{commitGateBorrowsAllHourly, at(0, 0), borrowPolicyAll},
		{commitGateBorrowsAllHourly, at(1, 59), borrowPolicyToday},
		{commitGateBorrowsAllHourly, at(14, 30), borrowPolicyAll},
		{commitGateBorrowsAllHourly, at(23, 0), borrowPolicyToday},
		{commitGateBorrowsAllOn, at(23, 0), borrowPolicyAll},
		{"", at(14, 30), borrowPolicyToday},
		{"Hourly", at(14, 30), borrowPolicyToday},
	} {
		if got := readBorrowPolicy(row.setting, row.now); got != row.want {
			test.Errorf("%q at %s reads as %s, want %s", row.setting, row.now.Format("15:04"), got, row.want)
		}
	}
}

// A run whose line can't be written says so on one line and ends as its command did (#ga69426): the record watches
// the runs and never decides one. The record is a directory here, so it can't be opened to append to.
func TestARunWhoseRecordCannotBeWrittenEndsAsItsCommandDid(test *testing.T) {
	test.Parallel()
	wrapper := cohereDevBinary(test)
	home := privatePool(test)
	record := filepath.Join(userCacheDirectoryIn(home), "cohere", "test-slots", runRecordFile)
	if createDirectoryError := os.Mkdir(record, 0o755); createDirectoryError != nil {
		test.Fatal(createDirectoryError)
	}
	for _, want := range []int{0, 4} {
		command := exec.Command(wrapper, "exec", "--", "sh", "-c", "exit "+strconv.Itoa(want))
		command.Env = append(outsideThePool(os.Environ()), homeVariable+"="+home)
		var output bytes.Buffer
		command.Stdout, command.Stderr = &output, &output
		runError := command.Run()
		var exitError *exec.ExitError
		if runError != nil && !errors.As(runError, &exitError) {
			test.Fatalf("steward didn't run: %v\n%s", runError, output.String())
		}
		if code := command.ProcessState.ExitCode(); code != want {
			test.Errorf("a run whose command exited %d, with its record unwritable, exited %d:\n%s", want, code,
				output.String())
		}
		if said := strings.Count(output.String(), "steward: this run is not in the pool's record"); said != 1 {
			test.Errorf("the run said %d times that its record wasn't written, want once:\n%s", said, output.String())
		}
	}
}
