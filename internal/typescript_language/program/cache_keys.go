package program

import "crypto/sha256"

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

	// ground is what the run has done to the file's types so far, which this run's own findings of it must share.
	ground typesGround
}
