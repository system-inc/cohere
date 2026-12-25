package program

import (
	"crypto/sha256"
	"sync"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// programFingerprintMemo is one graph's program fingerprints, one for each rule and its options, shared by every
// worker. A fingerprint depends on the rule and its options, never on the worker or the selection asking, and
// computing one per selection on each worker was 330 computations on an edit run of a large project instead of 6, about
// 1.85 GB and most of its 24M mallocs (#f96cnry's profile).
//
// A nested repository's settings decode options through a registry of their own, so the same rule arrives under as many
// keys as there are settings files, though its options almost always come out equal: a project with four computed 173
// fingerprints for 47 rules (#6ytze9x). Keys whose options decoded to equal values share one entry. A relative option
// that means two folders decodes to two values, so each keeps its own.
type programFingerprintMemo struct {
	mutex   sync.Mutex
	entries map[programFingerprintKey]*programFingerprintEntry

	// entriesByRule is each rule's entries, one for each value its options decoded to.
	entriesByRule map[string][]*programFingerprintEntry

	// isSideBySide has a selection begin all of its fingerprints before it waits for any (begin), which every run but a
	// single-threaded one does.
	isSideBySide bool
}

// newProgramFingerprintMemo is a graph's memo with nothing computed.
func newProgramFingerprintMemo(isSideBySide bool) *programFingerprintMemo {
	return &programFingerprintMemo{
		entries:       map[programFingerprintKey]*programFingerprintEntry{},
		entriesByRule: map[string][]*programFingerprintEntry{},
		isSideBySide:  isSideBySide,
	}
}

// begin starts computing subject's program fingerprint on a goroutine of its own, unless one was asked for already. A
// selection begins all of its fingerprints before it waits for any: every worker asks for them in one order, so left
// to fingerprint the workers all waited on one at a time, about 0.9 of the 1.3 seconds a replayed walk of Loom took.
func (memo *programFingerprintMemo) begin(
	graph *Graph,
	subject rule.Bound,
	optionsKey string,
	optionsRegistry string,
) {
	if entry, isNew := memo.entryFor(subject, optionsKey, optionsRegistry); isNew {
		graph.fingerprintsBegun.Go(func() { entry.compute(graph) })
	}
}

// fingerprint is subject's program fingerprint under the options it is bound to, computed once for the walk
// through a Program viewed under the rule's own reads. optionsKey names the options; see
// ruleSelection.optionsKeys. The second return is false when the fingerprint panicked, every time it is asked.
func (memo *programFingerprintMemo) fingerprint(
	graph *Graph,
	subject rule.Bound,
	optionsKey string,
	optionsRegistry string,
) ([sha256.Size]byte, bool) {
	entry, _ := memo.entryFor(subject, optionsKey, optionsRegistry)
	entry.compute(graph)
	return entry.fingerprint, entry.usable
}

// crashes is every fingerprint of the walk that panicked, in no order, one for each value of a rule's options. It is
// asked once the walk's workers are done, and waits for a fingerprint that was begun and never asked for.
func (memo *programFingerprintMemo) crashes(graph *Graph) []FingerprintCrash {
	memo.mutex.Lock()
	defer memo.mutex.Unlock()
	var crashes []FingerprintCrash
	for _, entries := range memo.entriesByRule {
		for _, entry := range entries {
			entry.compute(graph)
			if entry.crash != nil {
				crashes = append(crashes, *entry.crash)
			}
		}
	}
	return crashes
}

// entryFor is the entry for subject under its options, and whether it was made for this asker. The key is asked first
// and the options are compared only for a new one, so options that can't be compared (rule.Bound.HasOptionsOf) are
// still computed once for each key.
func (memo *programFingerprintMemo) entryFor(
	subject rule.Bound,
	optionsKey string,
	optionsRegistry string,
) (entry *programFingerprintEntry, isNew bool) {
	key := programFingerprintKey{rule: subject.Name, options: optionsKey, registry: optionsRegistry}
	memo.mutex.Lock()
	defer memo.mutex.Unlock()
	if entry, isFound := memo.entries[key]; isFound {
		return entry, false
	}
	for _, entry := range memo.entriesByRule[subject.Name] {
		if entry.subject.HasOptionsOf(subject) {
			memo.entries[key] = entry
			return entry, false
		}
	}
	entry = &programFingerprintEntry{subject: subject}
	memo.entries[key] = entry
	memo.entriesByRule[subject.Name] = append(memo.entriesByRule[subject.Name], entry)
	return entry, true
}

// ruleFingerprint is subject's program fingerprint, zero when it declares none, with the project root's resolved path
// folded in when it reads where its files sit (rule.ReadsFileLocation): the findings key holds no root, so such a
// rule's findings replay only at the path they were recorded.
func ruleFingerprint(graph *Graph, subject rule.Bound) [sha256.Size]byte {
	var fingerprint [sha256.Size]byte
	if subject.ProgramFingerprint != nil {
		shapeOf := func(fileName string) string { return graph.Shapes[fileName].Syntax }
		fingerprint = subject.ProgramFingerprint(rule.ViewProgramToFingerprint(graph.Program, shapeOf, subject.Traits))
	}
	if subject.ProgramReads&rule.ReadsFileLocation == 0 {
		return fingerprint
	}
	hash := sha256.New()
	hash.Write(fingerprint[:])
	hash.Write([]byte("location\x00" + graph.Anchor.Resolved()))
	copy(fingerprint[:], hash.Sum(nil))
	return fingerprint
}
