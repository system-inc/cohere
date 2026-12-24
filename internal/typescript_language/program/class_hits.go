package program

import "crypto/sha256"

// classHits is which of a file's classes replay: pure, the two type-aware ones, the design-system rules and the
// derived ones. The others need pure. A derived rule replays alone (derivedKeys): derivedReplays is the ones that
// do, and derived is whether all of them do. isThisRuns is whether an earlier walk of this run gave the answers.
type classHits struct {
	pure, typed, shaped, design, derived bool
	derivedReplays                       []string
	isThisRuns                           bool
}

// withDerived is hits with the derived rules that replay: each one whose key is the entry's for it, and whose types
// are when it reads them (typesHold), and for one that keeps parts, whose answers hold (cacheKeys.answersHold), when
// the entry applied the same derived rules in the same order. The answers are asked last, since asking may read files.
// derived is set when every one of them replays, so a file that has none replays them all.
func (hits classHits) withDerived(entry LintCacheEntry, keys cacheKeys) classHits {
	hits.derived = true
	if !equalStrings(entry.DerivedRules, keys.derived) || len(entry.DerivedFingerprints) != len(keys.derived) ||
		len(keys.derivedFingerprints) != len(keys.derived) {
		hits.derived = len(keys.derived) == 0
		return hits
	}
	for index, name := range keys.derived {
		key := keys.derivedFingerprints[index]
		if key != [sha256.Size]byte{} && entry.DerivedFingerprints[index] == key &&
			keys.derivedTypes[index].typesHold(entry, keys) && keys.answersHold(name, entry) {
			hits.derivedReplays = append(hits.derivedReplays, name)
		} else {
			hits.derived = false
		}
	}
	return hits
}

// derivedRan is the derived rules of derived that do not replay, in derived's order.
func (hits classHits) derivedRan(derived []string) []string {
	if hits.derived {
		return nil
	}
	replays := make(map[string]bool, len(hits.derivedReplays))
	for _, name := range hits.derivedReplays {
		replays[name] = true
	}
	var ran []string
	for _, name := range derived {
		if !replays[name] {
			ran = append(ran, name)
		}
	}
	return ran
}
