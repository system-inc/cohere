package program

import (
	"crypto/sha256"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
)

// The types phase's cache: each project file's semantic diagnostics, replayed while the file's shape
// fingerprint is unchanged, so an edit re-checks only the edited file and the files its shape change
// reaches (#zqsdzbq, from test's benchmark e932bc1a: a one-file comment edit on a large project re-checked all 3,862
// files, 2.05s, nearly all of an edit run).
//
// # Why the shape fingerprint is the right key
//
// A file's semantic diagnostics are a function of its own text and of the types it can see: its import
// closure and everything global. ShapeFingerprints hashes exactly that: the file's own bytes, every
// file in its closure by its shape (all its syntax but plain comments and spacing),
// where its imports resolved, how each file is a module, the order the program loaded them in, and the global
// component, bytes and all (installed declarations, scripts, anything that augments the global scope). The
// compiler's own incremental builder keys an importer on the declaration output alone, which leaves out what a
// type carries from inside a body or behind a private member (#qbqfw0w).
//
// # What is never replayed
//
// A file whose diagnostics carry related information or a chain located in another file: a comment there can
// move the position without moving the shape. A diagnostic whose text the compiler repopulates from
// program state. And everything, whenever the run that recorded the section saw a global diagnostic: those
// are produced as a side effect of checking files, so a run that skipped the files could not reproduce
// them. Syntactic and bind diagnostics are not cached at all; they are cheap and every run computes them.
//
// # What the fingerprint cannot see
//
// The compiler options. Turning on strict moves no file's text, shape or resolutions, and every file it
// newly fails would replay as clean (#hfv0ae3, proven against 3bef97f). So the section carries a key over
// what the caller knows the options come from, and a section under another key replays nothing.
//
// Nor does it see where the project sits, and the key holds no root either, so a copy of the project taken with its
// cache replays (#8c76y6j). A diagnostic's words can name a path, its file's or another's, and those replay as written,
// so a file with a diagnostic whose text or arguments name the root, in any spelling, is not recorded.

// Version 2 added the key; a version 1 section, which has none, is never replayed.
const typesSectionVersion = 2

// TypesSection is the types phase's section of the cache table.
type TypesSection struct {
	Version int

	// Key is what the diagnostics depend on beyond the files the fingerprints cover: the tsconfig and
	// everything it extends. See NewTypeDiagnosticsReuse.
	Key [sha256.Size]byte

	// GlobalsClean is whether the run that recorded it saw no global diagnostics. Only then can a run that
	// skips files report what a run that checked them all would.
	GlobalsClean bool

	// Entries is each project file's semantic diagnostics, by file name, under the shape fingerprint they
	// were computed against. A file with none has an entry with none.
	Entries map[string]TypesEntry

	// FixesChecked is the FixesKey of fixes a run checked and found to leave no error, newest first.
	FixesChecked [][sha256.Size]byte
}

// TypesEntry is one file's semantic diagnostics and the fingerprint they hold under.
type TypesEntry struct {
	Fingerprint [sha256.Size]byte
	Diagnostics []StoredDiagnostic

	// IsWorkedOut is whether a checker worked out the types of a file the compiler skips, and gave up on none
	// (unheardFiles). Such a file has no errors whether or not anybody looked, and a run that only type-checks doesn't,
	// so the next run that lints has to know. It is false for a file the compiler checks, whose entry says enough.
	IsWorkedOut bool
}

// TypeDiagnosticsReuse is one run's use of the section: what was stored, and what this run records.
type TypeDiagnosticsReuse struct {
	stored *TypesSection
	key    [sha256.Size]byte

	mutex    sync.Mutex
	recorded *TypesSection
	replayed int
	// fixesChecked is the FixesKey of each set of fixes this run found to leave no error (KeepFixesChecked).
	fixesChecked [][sha256.Size]byte

	// replayedFiles is the files whose semantic diagnostics this run took from the section, by file name, so
	// a run scoped to some of the program can say how many of those it replayed (ReplayedAmong).
	replayedFiles map[string]struct{}

	// isDiscarded is whether what was stored turned out wrong, shared with every Trial (discard).
	isDiscarded *atomic.Bool
}

// NewTypeDiagnosticsReuse wraps what the table held, which may be nil, for a run whose compiler options
// hash to key. Only a section recorded under the same key is replayed, and what this run records carries it.
func NewTypeDiagnosticsReuse(stored *TypesSection, key [sha256.Size]byte) *TypeDiagnosticsReuse {
	return &TypeDiagnosticsReuse{stored: stored, key: key, isDiscarded: &atomic.Bool{}}
}

// Trial is a use of the same section by a check whose program this run may not keep, so what it records and replays is
// its own until Keep takes it.
func (reuse *TypeDiagnosticsReuse) Trial() *TypeDiagnosticsReuse {
	return &TypeDiagnosticsReuse{stored: reuse.stored, key: reuse.key, isDiscarded: reuse.isDiscarded}
}

// discard throws away what was stored, and what this run recorded from it: a file it said has no error has one. The
// run leaves an empty section in its place, under no key, so the next checks every file.
func (reuse *TypeDiagnosticsReuse) discard() {
	reuse.isDiscarded.Store(true)
}

// Keep takes what trial, a Trial of this use, recorded and replayed as this run's own, in place of anything it had.
func (reuse *TypeDiagnosticsReuse) Keep(trial *TypeDiagnosticsReuse) {
	trial.mutex.Lock()
	recorded, replayed, replayedFiles := trial.recorded, trial.replayed, trial.replayedFiles
	trial.mutex.Unlock()
	reuse.mutex.Lock()
	defer reuse.mutex.Unlock()
	reuse.recorded, reuse.replayed, reuse.replayedFiles = recorded, replayed, replayedFiles
}

// Unchanged reports whether what this run recorded is what the table already holds: every file replayed
// under the same key, the global verdict the same, and no more files worked out. Writing it back would rewrite the
// table for nothing.
func (reuse *TypeDiagnosticsReuse) Unchanged() bool {
	reuse.mutex.Lock()
	defer reuse.mutex.Unlock()
	if len(reuse.fixesChecked) > 0 || reuse.isDiscarded.Load() {
		return false
	}
	if reuse.recorded == nil || reuse.stored == nil {
		return reuse.recorded == nil
	}
	files := len(reuse.recorded.Entries)
	if reuse.stored.Key != reuse.recorded.Key || reuse.stored.GlobalsClean != reuse.recorded.GlobalsClean ||
		reuse.replayed != files || len(reuse.stored.Entries) != files {
		return false
	}
	for name, entry := range reuse.recorded.Entries {
		if entry.IsWorkedOut != reuse.stored.Entries[name].IsWorkedOut {
			return false
		}
	}
	return true
}

// Replayed is how many files' semantic diagnostics this run took from the section.
func (reuse *TypeDiagnosticsReuse) Replayed() int {
	reuse.mutex.Lock()
	defer reuse.mutex.Unlock()
	return reuse.replayed
}

// ReplayedAmong is how many of files had their semantic diagnostics taken from the section. The check
// covers the whole program whatever the run's scope, so Replayed counts files a scoped run never reports
// on, and a line saying "3955 of 1 files" read as nonsense (#rxqptqp).
func (reuse *TypeDiagnosticsReuse) ReplayedAmong(files []*ast.SourceFile) int {
	reuse.mutex.Lock()
	defer reuse.mutex.Unlock()
	count := 0
	for _, sourceFile := range files {
		if _, replayed := reuse.replayedFiles[sourceFile.FileName().AsString()]; replayed {
			count++
		}
	}
	return count
}

// Recorded is the section this run leaves for the next as it stands, nil when it recorded nothing. Asked once the check
// is over, and FinishGlobals told.
func (reuse *TypeDiagnosticsReuse) Recorded() *TypesSection {
	reuse.mutex.Lock()
	defer reuse.mutex.Unlock()
	if reuse.isDiscarded.Load() {
		return &TypesSection{Version: typesSectionVersion}
	}
	return reuse.withFixesChecked()
}

// FinishGlobals says whether this run saw any global diagnostic. Until it is told none, what it recorded
// may only be read as a full check: a run that saw one records nothing to replay.
func (reuse *TypeDiagnosticsReuse) FinishGlobals(clean bool) {
	reuse.mutex.Lock()
	defer reuse.mutex.Unlock()
	if reuse.recorded != nil {
		reuse.recorded.GlobalsClean = clean
	}
}

// FixesChecked is whether an earlier run, under the same compiler options, checked the fixes of key and found that they
// leave no error.
func (reuse *TypeDiagnosticsReuse) FixesChecked(key [sha256.Size]byte) bool {
	return slices.Contains(reuse.storedFixesChecked(), key)
}

// KeepFixesChecked keeps for later runs that this one checked the fixes of key and found that they leave no error. One
// the section holds already is no news, so a run that checks the same again has nothing to write.
func (reuse *TypeDiagnosticsReuse) KeepFixesChecked(key [sha256.Size]byte) {
	if reuse.FixesChecked(key) {
		return
	}
	reuse.mutex.Lock()
	defer reuse.mutex.Unlock()
	reuse.fixesChecked = append(reuse.fixesChecked, key)
}

// storedFixesChecked is the section's, none when it was recorded under other compiler options.
func (reuse *TypeDiagnosticsReuse) storedFixesChecked() [][sha256.Size]byte {
	if reuse.stored == nil || reuse.stored.Version != typesSectionVersion || reuse.stored.Key != reuse.key {
		return nil
	}
	return reuse.stored.FixesChecked
}

// withFixesChecked is the section this run recorded with the fixes it checked, ahead of those the last one knew. A run
// that checked some and recorded no diagnostics, one that was asked for no type check, leaves the stored section's
// beside them. The caller holds the mutex.
func (reuse *TypeDiagnosticsReuse) withFixesChecked() *TypesSection {
	stored := reuse.storedFixesChecked()
	source := reuse.recorded
	if source == nil && len(reuse.fixesChecked) > 0 && reuse.stored != nil && reuse.stored.Key == reuse.key {
		source = reuse.stored
	}
	if source == nil {
		return nil
	}
	joined := *source
	joined.FixesChecked = nil
	for _, key := range slices.Concat(reuse.fixesChecked, stored) {
		if len(joined.FixesChecked) < fixesCheckedKept && !slices.Contains(joined.FixesChecked, key) {
			joined.FixesChecked = append(joined.FixesChecked, key)
		}
	}
	return &joined
}

// suggestsAFileCodes are the diagnostics of an import that must write its extension. The checker looks on disk for the
// file it may have meant, saying TS2835 with its name when one is there and TS2834 when none is, so a new file changes
// the words over an importer whose key it doesn't move (#b10vhyg). Neither is kept.
var suggestsAFileCodes = map[int32]bool{2834: true, 2835: true}

// typesEntryFor stores a file's semantic diagnostics, or reports false when any of them cannot be replayed
// faithfully: located in another file, repopulated from program state, naming a file found on disk
// (suggestsAFileCodes), or holding words that can differ in a copy of the project (replaysInACopy).
func typesEntryFor(
	sourceFile *ast.SourceFile,
	fingerprint [sha256.Size]byte,
	diagnostics []*ast.Diagnostic,
	anchor PathAnchor,
) (TypesEntry, bool) {
	entry := TypesEntry{Fingerprint: fingerprint, Diagnostics: make([]StoredDiagnostic, 0, len(diagnostics))}
	for _, diagnostic := range diagnostics {
		stored, keepable := storeDiagnostic(diagnostic, sourceFile)
		if !keepable || suggestsAFileCodes[stored.Code] || !replaysInACopy(stored, anchor) {
			return TypesEntry{}, false
		}
		entry.Diagnostics = append(entry.Diagnostics, stored)
	}
	return entry, true
}

// pathRelativeToTheCopyCodes are the diagnostics whose words carry a path relative to where a file resolves: TS2876
// names the file a relative import resolves to, relative to the importer, and through a symbolic link that path can
// differ between a project and a copy of it whose links lead elsewhere, with no anchored spelling of the root in it.
var pathRelativeToTheCopyCodes = map[int32]bool{2876: true}

// replaysInACopy reports whether a stored diagnostic, and every one in its chain and related information, reads the
// same in any copy of the project its file's fingerprint matches: none of its words names the root in a spelling the
// anchor knows (storedNamesRoot), and none is a diagnostic whose path is relative to where the copy's links lead.
func replaysInACopy(stored StoredDiagnostic, anchor PathAnchor) bool {
	if storedNamesRoot(stored, anchor) || pathRelativeToTheCopyCodes[stored.Code] {
		return false
	}
	for _, parts := range [][]StoredDiagnostic{stored.Chain, stored.Related} {
		for _, part := range parts {
			if !replaysInACopy(part, anchor) {
				return false
			}
		}
	}
	return true
}

// storedNamesRoot reports whether a stored diagnostic's words, or any in its chain or related information, name the
// project root in a spelling anchor knows (namesRoot).
func storedNamesRoot(stored StoredDiagnostic, anchor PathAnchor) bool {
	if namesRoot(stored.MessageText, anchor) {
		return true
	}
	for _, argument := range stored.MessageArguments {
		if namesRoot(argument, anchor) {
			return true
		}
	}
	for _, parts := range [][]StoredDiagnostic{stored.Chain, stored.Related} {
		for _, part := range parts {
			if storedNamesRoot(part, anchor) {
				return true
			}
		}
	}
	return false
}

func storeDiagnostic(diagnostic *ast.Diagnostic, sourceFile *ast.SourceFile) (StoredDiagnostic, bool) {
	if diagnostic.RepopulateInfo() != nil || (diagnostic.File() != nil && diagnostic.File() != sourceFile) {
		return StoredDiagnostic{}, false
	}
	stored := StoredDiagnostic{
		Start:              diagnostic.Pos(),
		End:                diagnostic.End(),
		Code:               diagnostic.Code(),
		Category:           int64(diagnostic.Category()),
		MessageKey:         string(diagnostic.MessageKey()),
		MessageArguments:   diagnostic.MessageArgs(),
		Source:             diagnostic.Source(),
		MessageText:        diagnostic.MessageText(),
		ReportsUnnecessary: diagnostic.ReportsUnnecessary(),
		ReportsDeprecated:  diagnostic.ReportsDeprecated(),
		SkippedOnNoEmit:    diagnostic.SkippedOnNoEmit(),
		NoFile:             diagnostic.File() == nil,
	}
	// A diagnostic with neither a key nor external text is an ad hoc message, which nothing here can rebuild.
	if stored.MessageKey == "" && stored.MessageText == "" {
		return StoredDiagnostic{}, false
	}
	for _, part := range diagnostic.MessageChain() {
		chained, keepable := storeDiagnostic(part, sourceFile)
		if !keepable {
			return StoredDiagnostic{}, false
		}
		stored.Chain = append(stored.Chain, chained)
	}
	for _, part := range diagnostic.RelatedInformation() {
		related, keepable := storeDiagnostic(part, sourceFile)
		if !keepable {
			return StoredDiagnostic{}, false
		}
		stored.Related = append(stored.Related, related)
	}
	return stored, true
}
