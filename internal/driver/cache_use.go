package driver

import (
	"strings"

	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// cacheUse is what the run took from the cache.
type cacheUse struct {
	// Replayed is a run answered whole from the run cache, which ran no phase.
	Replayed bool `json:"replayed"`
	// FilesReplayed is the files whose findings came from the cache: in a run that computed the rest, those it
	// did not, and in a whole replay, every file in scope.
	FilesReplayed int `json:"filesReplayed"`
	// ProjectWideRules counts, over the files FilesReplayed counts, the rules that read files beyond the one they judge
	// and what it imports, a rule once for each file: how many replayed there and how many ran again (#rdw1zfm). Left
	// out of a run that looked no file up, a whole replay or a `--no-cache` run among them, and of a Go or Swift run.
	ProjectWideRules program.RuleReplays `json:"projectWideRules,omitzero"`
	// TypesReplayed is the TypeScript files whose type errors came from the cache rather than a check, a file once for
	// each program that checks it: the project's own, which checks them all, and each runtime's that holds it. A type
	// error stops a run before lint, so there it is the only count that says a cache was used. Absent when none did,
	// and in a whole replay, which ran no type check.
	TypesReplayed int `json:"typesReplayed,omitempty"`
	// Off is `--no-cache`: nothing read, nothing written.
	Off bool `json:"off"`
	// OffReason is why the run takes `--no-cache` whether or not it was given: the binary doing its work could not be
	// found, and every cache is keyed on it (Request.RunningExecutableError). Absent when the run could name it.
	OffReason string `json:"offReason,omitempty"`

	// NotKeptReason is why this run leaves nothing of its files for the next, neither type errors nor findings: the
	// checker gave up on a question, and what it answered every later one by can't be kept (program.Graph.GaveUp). A
	// project it always gives up in is checked whole every time, which only this says. Absent from every other run.
	NotKeptReason string `json:"notKeptReason,omitempty"`

	// MissReason is why a run the cache could have answered whole was not, or the argument that keeps a run off the
	// record (runCacheRefusal), and FindingsMissReason why its files' findings were not replayed: nothing on record, a
	// key whose named part moved, or files with no entry or with changed bytes. Empty when there is nothing to explain
	// (#547dhjz).
	MissReason         string `json:"missReason,omitempty"`
	FindingsMissReason string `json:"findingsMissReason,omitempty"`

	// Held is whether another run held a cache directory of this one's for longer than a run waits (tableWriterWait, or
	// tableAnswerWait for a write before the answer), so this run read there without the lock, or left something
	// unwritten (#yxryg7y).
	Held bool `json:"held,omitempty"`
	// LastRun is what the last run to use this cache had to say of it once its own report was out, a line each: a
	// table it could not write, or did not because another run held it. Empty when it had nothing to say.
	LastRun []string `json:"lastRun,omitempty"`
}

// withRuns is the cache's use with what other runs did to it, as invocation met them.
func (cache cacheUse) withRuns(invocation *cohereInvocation) cacheUse {
	cache.Held = invocation.tableWaits.hasGivenUp()
	cache.LastRun = invocation.lastRunNotes
	return cache
}

// missLine is the --verbose line that says why the cache did not answer, or that another run held it, empty when there
// is nothing to say.
func (cache cacheUse) missLine() string {
	var parts []string
	if cache.NotKeptReason != "" {
		parts = append(parts, "nothing of this run's files is kept: "+cache.NotKeptReason)
	}
	if cache.MissReason != "" {
		parts = append(parts, "not replayed whole: "+cache.MissReason)
	}
	if cache.FindingsMissReason != "" {
		parts = append(parts, "findings: "+cache.FindingsMissReason)
	}
	if cache.Held {
		parts = append(parts, tableHeld)
	}
	if len(parts) == 0 {
		return ""
	}
	return "cache: " + strings.Join(parts, "; ")
}
