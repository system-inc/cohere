package program

import (
	"crypto/sha256"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// cacheKeys is what a file's cached findings are looked up and recorded under: its bytes, the rules of
// each class that apply to it, and the two fingerprints the type-aware classes are keyed on.
type cacheKeys struct {
	contentHash      [sha256.Size]byte
	settings         [sha256.Size]byte
	pure             []string
	typed            []string
	typeFingerprint  [sha256.Size]byte
	shaped           []string
	shapeFingerprint [sha256.Size]byte
	design           []string

	// designTypes is what design's rules together see of the file's types, so they replay only while typeFingerprint
	// or shapeFingerprint holds too.
	designTypes derivedTypes

	// derived is the rules declaring rule.ProgramFingerprint, and derivedFingerprints each one's key (derivedKeys),
	// zero for one that has no fingerprint this run.
	derived             []string
	derivedFingerprints [][sha256.Size]byte
	// derivedTypes is what each of derived sees of its file's types, so one that reads them replays only while
	// typeFingerprint or shapeFingerprint holds too.
	derivedTypes []derivedTypes

	// keptParts is what each of derived that keeps parts has of them this walk, by name, and ask runs a function of one
	// of them on the file before it is judged (fileDispatcher.askBeforeWalk), reporting whether it panicked. keepsParts
	// is each rule of derived that does, one that keeps nothing this walk included (walkKeptParts.of).
	keptParts  map[string]*keptRuleParts
	keepsParts map[string]bool
	ask        func(ruleName string, answer func(ruleContext rule.Context)) (panicked bool)

	// ground is what the run has done to the file's types so far, which this run's own findings of it must share.
	ground typesGround
}

// answersHold is whether the derived rule called name keeps no parts, or would be answered today what it was when entry
// was recorded.
func (keys cacheKeys) answersHold(name string, entry LintCacheEntry) bool {
	if !keys.keepsParts[name] {
		return true
	}
	kept, isKept := keys.keptParts[name]
	if !isKept {
		return false
	}
	for _, answer := range entry.Answers {
		if answer.Rule == name {
			return kept.holds(entry.Path, answer.Digest, func(ask func(ruleContext rule.Context)) bool {
				return keys.ask(name, ask)
			})
		}
	}
	return false
}
