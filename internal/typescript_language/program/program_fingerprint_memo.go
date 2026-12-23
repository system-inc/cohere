package program

import (
	"crypto/sha256"
	"sync"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// programFingerprintMemo is one walk's program fingerprints, one for each rule and its options, shared by every
// worker. A fingerprint depends on the rule and its options, never on the worker or the selection asking, and
// computing one per selection on each worker was 330 computations on an ahra edit run instead of 6, about
// 1.85 GB and most of its 24M mallocs (#f96cnry's profile).
type programFingerprintMemo struct {
	mutex   sync.Mutex
	entries map[programFingerprintKey]*programFingerprintEntry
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
	key := programFingerprintKey{rule: subject.Name, options: optionsKey, registry: optionsRegistry}
	memo.mutex.Lock()
	entry, found := memo.entries[key]
	if !found {
		entry = &programFingerprintEntry{}
		memo.entries[key] = entry
	}
	memo.mutex.Unlock()

	entry.once.Do(func() {
		defer func() {
			if recover() != nil {
				entry.usable = false
			}
		}()
		entry.fingerprint = ruleFingerprint(graph, subject)
		entry.usable = true
	})
	return entry.fingerprint, entry.usable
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
