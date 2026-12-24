package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// answer is what one run of cohere said, split into what it decided and how it got there. The decision is everything a
// reader acts on, and a cached run's must equal a cold run's of the same tree. How it got there, the seconds and what
// was replayed, differs by design, and is kept to say what the comparison proved.
type answer struct {
	exitCode int
	// lines are the run's `--json` lines in the order printed, each re-encoded with its keys in order, its summaries
	// left out.
	lines []string
	// summaries are the run's summaries in the order printed, one for each project of a run of several, each without
	// the fields accountFields names.
	summaries []jsonObject
	// errorLines are the lines the run wrote on stderr.
	errorLines []string
	account    account
}

// digestWritten adds to each of lines that names a file the run rewrote what the file now holds, so two runs that
// rewrote the same file otherwise differ. It is read as the run ends, before the tree is put back. cohere names such a
// file from its project, so project is the folder of the one whose summary ends these lines.
//
// It returns how many of the files were fixed, those only formatted left out.
//
// Mutates: lines each naming a rewritten file gains the digest of its contents
func digestWritten(lines []string, project string) (int, error) {
	fixed := 0
	for index, line := range lines {
		var record struct{ Kind, Path string }
		if unmarshalError := json.Unmarshal([]byte(line), &record); unmarshalError != nil {
			return 0, unmarshalError
		}
		if record.Kind == "fixed" {
			fixed++
		}
		if record.Kind != "fixed" && record.Kind != "formatted" {
			continue
		}
		place := record.Path
		if !filepath.IsAbs(place) {
			place = filepath.Join(project, place)
		}
		contents, readError := os.ReadFile(place)
		if readError != nil {
			return 0, fmt.Errorf("reading what the run wrote: %w", readError)
		}
		lines[index] = fmt.Sprintf("%s now holding sha256 %x", line, sha256.Sum256(contents))
	}
	return fixed, nil
}

// readAnswer reads one run's exit code and output, made in root. A line that is no JSON object is an error, since
// everything after it would go uncompared.
func readAnswer(root string, exitCode int, output []byte, errorOutput []byte) (answer, error) {
	read := answer{exitCode: exitCode, account: account{ReplayedWhole: true, LintReached: true}}
	// The lines before a project's summary are that project's.
	projectStart := 0
	for line := range bytes.Lines(output) {
		line = bytes.TrimRight(line, "\r\n")
		if len(line) == 0 {
			continue
		}
		var record jsonObject
		if decodeError := json.Unmarshal(line, &record); decodeError != nil {
			return answer{}, fmt.Errorf("reading the line %q: %w", line, decodeError)
		}
		if record.text("kind") == "summary" {
			replayed := read.account.add(record)
			addUp(record)
			for field := range accountFields {
				delete(record, field)
			}
			dropBuildAccount(record)
			dropSwiftAccount(record)
			splitPhases(record, replayed)
			read.summaries = append(read.summaries, record)
			// A run of one project has no label, and its project is root.
			project := filepath.Join(root, record.text("label"))
			fixed, digestError := digestWritten(read.lines[projectStart:], project)
			if digestError != nil {
				return answer{}, digestError
			}
			read.account.FilesFixed += fixed
			projectStart = len(read.lines)
			continue
		}
		encoded, encodeError := json.Marshal(record)
		if encodeError != nil {
			return answer{}, fmt.Errorf("writing the line %q again: %w", line, encodeError)
		}
		read.lines = append(read.lines, string(encoded))
	}
	if len(read.summaries) == 0 {
		said, _, _ := bytes.Cut(errorOutput, []byte("\n"))
		return answer{}, fmt.Errorf("the run ended with exit code %d and no summary line, so it answered nothing: %s",
			exitCode, said)
	}
	read.account.LintReached = read.account.LintReached && read.account.linted > 0
	read.account.ReplayedWhole = read.account.ReplayedWhole && read.account.projects > 0
	for line := range strings.Lines(string(errorOutput)) {
		if strings.HasPrefix(line, "cohere: ") && strings.Contains(line, slowFileNotice) {
			read.account.SlowFiles++
			continue
		}
		read.errorLines = append(read.errorLines, strings.TrimRight(line, "\r\n"))
	}
	return read, nil
}

// differences is each way warm decided otherwise than cold, a line each and none when they agree: the exit code, every
// `--json` line only one of them printed, the lines' order when they printed the same ones, each field of a summary
// that isn't the same, and stderr's lines.
func differences(warm answer, cold answer) []string {
	found := []string{}
	if warm.exitCode != cold.exitCode {
		found = append(found, fmt.Sprintf("exit code: cached %d, cold %d", warm.exitCode, cold.exitCode))
	}
	found = append(found, linesApart(warm.lines, cold.lines, "")...)
	found = append(found, summariesApart(warm.summaries, cold.summaries)...)
	return append(found, linesApart(warm.errorLines, cold.errorLines, "stderr ")...)
}

// summariesApart is each field warm's summaries and cold's hold differently, by the project it is of, or one line for
// their count when a project answered in one run alone.
func summariesApart(warm []jsonObject, cold []jsonObject) []string {
	if len(warm) != len(cold) {
		return []string{fmt.Sprintf("summaries: cached %d, cold %d", len(warm), len(cold))}
	}
	found := []string{}
	for index := range warm {
		fields := map[string]bool{}
		for _, summary := range []jsonObject{warm[index], cold[index]} {
			for field := range summary {
				fields[field] = true
			}
		}
		for _, field := range slices.Sorted(maps.Keys(fields)) {
			cached, isCached := warm[index][field]
			computed, isComputed := cold[index][field]
			if isCached == isComputed && bytes.Equal(cached, computed) || field == phasesRun && !isCached {
				continue
			}
			found = append(found, fmt.Sprintf("summary %q %s: cached %s, cold %s", cold[index].text("label"), field,
				written(warm[index], field), written(cold[index], field)))
		}
	}
	return found
}

// written is summary's field as it was printed, or absent when it holds none.
func written(summary jsonObject, field string) string {
	value, isHeld := summary[field]
	if !isHeld {
		return "absent"
	}
	return string(value)
}

// linesApart is each line only one of warm and cold holds, as often as it holds it more, then one line for their order
// when they hold the same lines in another.
func linesApart(warm []string, cold []string, named string) []string {
	if slices.Equal(warm, cold) {
		return nil
	}
	count := map[string]int{}
	for _, line := range warm {
		count[line]++
	}
	for _, line := range cold {
		count[line]--
	}
	found := []string{}
	for _, line := range warm {
		if count[line] > 0 {
			count[line]--
			found = append(found, named+"cached only: "+line)
		}
	}
	for _, line := range cold {
		if count[line] < 0 {
			count[line]++
			found = append(found, named+"cold only: "+line)
		}
	}
	if len(found) == 0 {
		found = append(found, named+"the same lines in another order")
	}
	return found
}
