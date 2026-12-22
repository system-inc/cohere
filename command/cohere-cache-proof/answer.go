package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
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
	summaries []map[string]any
	// errorLines are the lines the run wrote on stderr.
	errorLines []string
	account    account
}

// account is what a run's summaries say it reused, added up over the projects of a run of several.
type account struct {
	// FilesInScope is every file the run answered for.
	FilesInScope int `json:"filesInScope"`
	// FilesReplayed is how many files' findings came from a cache.
	FilesReplayed int `json:"filesReplayed"`
	// TypesReused is whether a project's type check was answered in part from its cache.
	TypesReused bool `json:"typesReused"`
	// ReplayedWhole is whether every project was answered from the run cache, no phase running.
	ReplayedWhole bool `json:"replayedWhole"`
	// LintReached is whether every project's lint phase was reached. A type error stops a run before lint, so a tree
	// with one proves only the type check's cache.
	LintReached bool `json:"lintReached"`
}

// digestWritten adds to each of lines that names a file the run rewrote what the file now holds, so two runs that
// rewrote the same file otherwise differ. It is read as the run ends, before the tree is put back. cohere names such a
// file from its project, so project is the folder of the one whose summary ends these lines.
//
// Mutates: lines each naming a rewritten file gains the digest of its contents
func digestWritten(lines []string, project string) error {
	for index, line := range lines {
		var record struct{ Kind, Path string }
		if unmarshalError := json.Unmarshal([]byte(line), &record); unmarshalError != nil {
			return unmarshalError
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
			return fmt.Errorf("reading what the run wrote: %w", readError)
		}
		lines[index] = fmt.Sprintf("%s now holding sha256 %x", line, sha256.Sum256(contents))
	}
	return nil
}

// accountFields are the summary's fields that say how a run went and not what it decided, each with why a cached run
// and a cold one may differ in it. Every other field is compared, one a later release adds included, so a new field
// is held to the bar until someone names it here.
var accountFields = map[string]string{
	"seconds":                     "a time",
	"graphSeconds":                "a time",
	"formattingSeconds":           "a time",
	"cache":                       "what the run reused, which a cold run never does",
	"checked":                     "the files examined fresh, the rest being replayed; filesInScope, their sum, is compared",
	"cached":                      "the files replayed, none in a cold run; filesInScope, the sum, is compared",
	"nodes":                       "the syntax nodes walked, in the files checked fresh alone",
	"wouldChangeConsidered":       "the files the fix phase examined, less those on the format record",
	"nestedWouldChangeConsidered": "the nested repositories' files examined, less those on their record",
	"packageCache":                "what cohere-go's package cache did",
	"buildsAtOnce":                "how many Go builds ran side by side, decided from free memory",
	"buildsWidthLiveBytes":        "a heap's size",
	"buildsWidthFromHostLive":     "how buildsAtOnce was decided",
	"goVersionsDiffer":            "how a Go run listed its packages, absent from a replay, which lists none",
	"headersUnshared":             "how a Go run read its files' headers, absent from a replay",
}

// buildAccountFields are the fields of each build a Go run checked that say how it went, each with why, as
// accountFields are the summary's. What a build compiled, added, dropped or left unlinted is compared.
var buildAccountFields = map[string]string{
	"entriesKept":               "what the host kept for the other builds",
	"restoredFromHost":          "packages restored and not checked",
	"untouched":                 "packages restored unjudged",
	"visited":                   "packages judged for a restore",
	"declinedAtLoad":            "restores declined",
	"declinedAtCheck":           "restores declined",
	"declinedBy":                "restores declined",
	"reloadRounds":              "loads made again after a decline",
	"reloadRoundsBy":            "loads made again after a decline",
	"writtenThrough":            "entries written to a cache",
	"systemCacheRestored":       "packages from the machine's cache",
	"systemCacheWritten":        "entries written to the machine's cache",
	"sharedBodyHits":            "cache reads shared",
	"packs":                     "what the caches' packs did",
	"inheritedFiles":            "findings taken from the host's run and not found again",
	"inheritedFindings":         "findings taken from the host's run and not found again",
	"loadMilliseconds":          "a time",
	"shareGateWaitMilliseconds": "a time",
	"lintMilliseconds":          "a time",
	"decideMilliseconds":        "a time",
	"keepMilliseconds":          "a time",
	"waitMilliseconds":          "a time",
	"lintWaitMilliseconds":      "a time",
	"lintWaited":                "a time",
	"checkedFromSource":         "packages checked and not restored",
	"checkedFromSourceRounds":   "packages checked and not restored",
	"checkedFromSourceAtGate":   "packages checked and not restored",
	"packagesLoaded":            "packages the load read, which a restore makes fewer",
}

// readAnswer reads one run's exit code and output, made in root. A line that is no JSON object is an error, since everything after
// it would go uncompared.
func readAnswer(root string, exitCode int, output []byte, errorOutput []byte) (answer, error) {
	read := answer{exitCode: exitCode, account: account{ReplayedWhole: true, LintReached: true}}
	// The lines before a project's summary are that project's.
	projectStart := 0
	for line := range bytes.Lines(output) {
		line = bytes.TrimRight(line, "\r\n")
		if len(line) == 0 {
			continue
		}
		var record map[string]any
		decoder := json.NewDecoder(bytes.NewReader(line))
		decoder.UseNumber()
		if decodeError := decoder.Decode(&record); decodeError != nil {
			return answer{}, fmt.Errorf("reading the line %q: %w", line, decodeError)
		}
		if record["kind"] == "summary" {
			replayed := read.account.add(record)
			for field := range accountFields {
				delete(record, field)
			}
			dropBuildAccount(record)
			dropSwiftAccount(record)
			splitPhases(record, replayed)
			read.summaries = append(read.summaries, record)
			// A run of one project has no label, and its project is root.
			label, _ := record["label"].(string)
			if digestError := digestWritten(read.lines[projectStart:], filepath.Join(root, label)); digestError != nil {
				return answer{}, digestError
			}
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
	for line := range strings.Lines(string(errorOutput)) {
		read.errorLines = append(read.errorLines, strings.TrimRight(line, "\r\n"))
	}
	return read, nil
}

// dropBuildAccount takes out of each build a Go run checked what only says how it went (buildAccountFields).
//
// Mutates: summary its builds are the caller's own decoded records, reduced in place
func dropBuildAccount(summary map[string]any) {
	builds, isList := summary["builds"].([]any)
	if !isList {
		return
	}
	for _, each := range builds {
		build, isObject := each.(map[string]any)
		if !isObject {
			continue
		}
		for field := range buildAccountFields {
			delete(build, field)
		}
	}
}

// dropSwiftAccount takes out of a summary what a Swift run says of the SDK index it was seeded from, which is a cache
// of the machine's and absent from a replayed run. Anything else a Swift run says of itself is compared.
//
// Mutates: summary its Swift field is the caller's own decoded record, reduced in place
func dropSwiftAccount(summary map[string]any) {
	swift, isObject := summary["swift"].(map[string]any)
	if !isObject {
		return
	}
	delete(swift, "sdkIndexSeed")
	if len(swift) == 0 {
		delete(summary, "swift")
	}
}

// phasesRun is the field splitPhases writes the phases that ran to. Only a run answered whole from the run cache holds
// none, since it ran no phase, and is not held to it.
const phasesRun = "phasesRun"

// splitPhases leaves in a summary's phases those that fell short, skipped or not reached, with why, which a reader acts
// on and every run must say alike. The names of those that ran, whether computed or reused, move to phasesRun, but for
// a summary answered whole from the run cache (replayed), which names none.
//
// Mutates: summary its phases are the caller's own decoded record, reduced in place
func splitPhases(summary map[string]any, replayed bool) {
	phases, isList := summary["phases"].([]any)
	if !isList {
		return
	}
	short, ran := []any{}, []any{}
	for _, each := range phases {
		phase, isObject := each.(map[string]any)
		if !isObject {
			short = append(short, each)
			continue
		}
		delete(phase, "seconds")
		if phase["outcome"] == "skipped" || phase["outcome"] == "not reached" {
			short = append(short, phase)
			continue
		}
		ran = append(ran, phase["name"])
	}
	summary["phases"] = short
	if !replayed {
		summary[phasesRun] = ran
	}
}

// add adds what one summary says it reused, and returns whether it was answered whole from the run cache.
func (total *account) add(summary map[string]any) bool {
	total.FilesInScope += countIn(summary, "filesInScope")
	cache, isObject := summary["cache"].(map[string]any)
	if isObject {
		total.FilesReplayed += countIn(cache, "filesReplayed")
	}
	replayed := isObject && cache["replayed"] == true
	total.ReplayedWhole = total.ReplayedWhole && replayed
	phases, isList := summary["phases"].([]any)
	if !isList {
		return replayed
	}
	for _, each := range phases {
		phase, isPhase := each.(map[string]any)
		if !isPhase {
			continue
		}
		switch phase["name"] {
		case "types":
			total.TypesReused = total.TypesReused || phase["outcome"] == "reused"
		case "lint":
			total.LintReached = total.LintReached && phase["outcome"] != "not reached"
		}
	}
	return replayed
}

// countIn is record's whole number under name, and zero when it holds none.
func countIn(record map[string]any, name string) int {
	number, isNumber := record[name].(json.Number)
	if !isNumber {
		return 0
	}
	count, countError := number.Int64()
	if countError != nil {
		return 0
	}
	return int(count)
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
func summariesApart(warm []map[string]any, cold []map[string]any) []string {
	if len(warm) != len(cold) {
		return []string{fmt.Sprintf("summaries: cached %d, cold %d", len(warm), len(cold))}
	}
	found := []string{}
	for index := range warm {
		fields := map[string]bool{}
		for _, summary := range []map[string]any{warm[index], cold[index]} {
			for field := range summary {
				fields[field] = true
			}
		}
		for _, field := range slices.Sorted(maps.Keys(fields)) {
			cached, isCached := warm[index][field]
			computed, isComputed := cold[index][field]
			if isCached == isComputed && reflect.DeepEqual(cached, computed) || field == phasesRun && !isCached {
				continue
			}
			found = append(found, fmt.Sprintf("summary %v %s: cached %s, cold %s", cold[index]["label"], field,
				written(cached, isCached), written(computed, isComputed)))
		}
	}
	return found
}

// written is a field's value as JSON, or absent when the summary holds none.
func written(value any, isHeld bool) string {
	if !isHeld {
		return "absent"
	}
	encoded, encodeError := json.Marshal(value)
	if encodeError != nil {
		// Invariant: the value was decoded from JSON, so it encodes again.
		return fmt.Sprintf("%v", value)
	}
	return string(encoded)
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
