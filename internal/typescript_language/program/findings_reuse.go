package program

import (
	"crypto/sha256"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/microsoft/TypeScript/tsc/shim/ast"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/suppression"
)

// FindingsReuse is one run's use of the findings cache: what the last run recorded, and what this
// one records for the next. A run whose fixes made its program again has one for each program, the later reading what
// the walks before it found (After).
//
// The walk consults it per file. A file whose bytes, key and applied cacheable rules all match an
// entry is walked with only its uncacheable rules, and the cacheable rules' findings and coverage
// are taken from the entry. Every other file is walked in full and, if eligible, recorded.
//
// Coverage is replayed along with findings, by ruling: coverage recorded over inputs proven
// unchanged is still true of the tree, the argument the run cache settled. A replay is never
// silent about itself either: Replayed counts the files served from cache, and the lint line says
// how many, so a walked verdict and a remembered one can always be told apart.
type FindingsReuse struct {
	key      [sha256.Size]byte
	previous *LintCache

	// anchor is the project root the design system's paths are anchored at. See PathAnchor.
	anchor PathAnchor

	// designFingerprint is the previous run's design system when every path it read still holds, so its
	// design-system rules' findings may replay; zero when it does not, or there was none.
	designFingerprint [sha256.Size]byte

	// previousGrounds is the ground of each entry of previous this run made, by path, and saved the earlier run's
	// entries, for a file whose entry in previous can't serve. reached is the path of each entry a walk of this run
	// made or replayed, which this run records though no later walk asks for the file. All nil but for After's.
	previousGrounds map[string]typesGround
	saved           *LintCache
	reached         map[string]bool

	mutex sync.Mutex
	next  map[string]LintCacheEntry
	// grounds is the ground of each entry of next that this run made, by path.
	grounds  map[string]typesGround
	replayed atomic.Int64

	// missed counts the files looked up and not replayed, over every walk of the run.
	missed *missedLookups

	// designReads and designLoaded are what this run's design system read, gathered from each walk. See
	// NoteDesignSystem.
	designReads  []rule.FileRead
	designLoaded bool

	// readiness is whether this run measures Adamic readiness. See MeasureReadiness.
	readiness bool

	// loadParts reads what rules kept of each file last time, nil for a caller that keeps none, and parts is what this
	// run's walks of partsGraph have of them. walkedGraphs is how many graphs were walked: a graph rebuilt after a fix
	// has other keys, and the entries of the one before were decided under its own. See keptPartsFor.
	loadParts    func() *KeptPartsSection
	parts        *walkKeptParts
	walkedGraphs int

	// isRefused is whether this run keeps nothing. See refuse.
	isRefused bool
}

// refuse has this run leave nothing for the next, neither findings nor parts, since a checker it judged files on gave
// up on a question (Graph.GaveUp). The run says so where it was first asked, but the next one may not judge that file,
// and what the made-up answer hid from another would replay there as clean, or stand in a part as a type that is `any`.
// What was judged before the checker gave up can't be told from what was judged after, in any order of files, so all of
// it goes, and a fix hands none of it to the walks after (After). What the last run left stays as it is, each entry
// under keys of its own.
//
// Walks run one after another, and what they leave is read once they are done, so nothing guards it.
func (reuse *FindingsReuse) refuse() {
	reuse.isRefused = true
}

// IsRefused is whether this run leaves nothing for the next (refuse). Asked once every walk is over.
func (reuse *FindingsReuse) IsRefused() bool {
	return reuse.isRefused
}

// KeepParts has rules that keep parts (rule.Rule.AnswerKept) keep them through this run, with load reading what the
// last one kept. It is called at most once, and only on a run that needs a part. Called before any worker runs.
func (reuse *FindingsReuse) KeepParts(load func() *KeptPartsSection) {
	reuse.loadParts = sync.OnceValue(load)
}

// keptPartsFor is graph's kept parts, made for its first walk and shared by the rest. Nil when nothing is kept. Walks
// run one after another, so nothing guards it.
func (reuse *FindingsReuse) keptPartsFor(graph *Graph) *walkKeptParts {
	if reuse.loadParts == nil {
		return nil
	}
	if reuse.parts == nil || reuse.parts.graph != graph {
		reuse.parts = newWalkKeptParts(reuse, graph)
		reuse.walkedGraphs++
	}
	return reuse.parts
}

// askedLast says which files have questions on record, which the walk may ask before it replays them, so it leaves them
// for the end (Graph.askedLast). Nil when none has.
func (reuse *FindingsReuse) askedLast() func(sourceFile *ast.SourceFile) bool {
	if reuse.loadParts == nil || reuse.previous == nil {
		return nil
	}
	asked := map[string]bool{}
	for _, entry := range reuse.previous.Entries {
		for _, answer := range entry.Answers {
			if answer.Digest != askedNothing {
				asked[entry.Path] = true
			}
		}
	}
	if len(asked) == 0 {
		return nil
	}
	return func(sourceFile *ast.SourceFile) bool { return asked[sourceFile.FileName().AsString()] }
}

// previousParts is what the last run kept for the rule called name under key, empty when there is none.
func (reuse *FindingsReuse) previousParts(name string, key [sha256.Size]byte) KeptRuleParts {
	if section := reuse.loadParts(); section != nil {
		for _, kept := range section.Rules {
			if kept.Rule == name && kept.Key == key {
				return kept
			}
		}
	}
	return KeptRuleParts{}
}

// RecordedParts is what this run leaves of rules' parts for the next, nil when nothing on disk need change. Called once
// the walks are done.
//
// A rule that didn't run this time has what it kept carried over, each part under its own key still, and so has one
// value of a rule's options when another's parts changed.
func (reuse *FindingsReuse) RecordedParts() *KeptPartsSection {
	if reuse == nil || reuse.parts == nil || reuse.isRefused {
		return nil
	}
	recorded := &KeptPartsSection{}
	isChanged := false
	for _, name := range slices.Sorted(maps.Keys(reuse.parts.rules)) {
		for _, kept := range reuse.parts.rules[name] {
			isChanged = isChanged || kept.recorded().isChanged
		}
	}
	if !isChanged {
		return nil
	}
	// What the last run kept is in hand here: a walk with a change ends by reading it (walkKeptParts.settle).
	for _, name := range slices.Sorted(maps.Keys(reuse.parts.rules)) {
		for _, kept := range reuse.parts.rules[name] {
			record := kept.recorded()
			if !record.isChanged {
				record.parts = kept.previous()
			}
			if record.parts.Rule != "" {
				recorded.Rules = append(recorded.Rules, record.parts)
			}
		}
	}
	if previous := reuse.loadParts(); previous != nil {
		recorded.Packs = previous.Packs
		for _, kept := range previous.Rules {
			if len(reuse.parts.rules[kept.Rule]) == 0 {
				recorded.Rules = append(recorded.Rules, kept)
			}
		}
	}
	return recorded
}

// partsKeys is LintCache.PartsKeys for this run: the rules whose every entry was decided with every part in hand. None
// when more than one graph was walked.
func (reuse *FindingsReuse) partsKeys() map[string][][sha256.Size]byte {
	if reuse.parts == nil || reuse.walkedGraphs > 1 {
		return nil
	}
	var keys map[string][][sha256.Size]byte
	for name, values := range reuse.parts.rules {
		for _, kept := range values {
			if kept.recorded().isWhole {
				if keys == nil {
					keys = map[string][][sha256.Size]byte{}
				}
				keys[name] = append(keys[name], kept.every)
			}
		}
	}
	return keys
}

// untoldDesignSystem is the DesignFingerprint of an entry whose design-system findings were made under a design system
// that can't be told. It is no design system's fingerprint, so they never replay. An entry in hand with a zero one is
// something else, one whose design-system rules ran this run and that Recorded still has to settle.
var untoldDesignSystem = sha256.Sum256([]byte("a design system that can't be told"))

// MeasureReadiness says this run measures Adamic readiness, so an entry recorded by a run that did not is a
// miss: its file was never measured, and replaying it would read as measured and clean. Called before any
// worker runs.
func (reuse *FindingsReuse) MeasureReadiness() {
	if reuse != nil {
		reuse.readiness = true
	}
}

// NewFindingsReuse prepares a run's reuse. A previous cache under a different key is dropped at
// once rather than consulted per file: nothing in it can be valid. anchor is the project root, which the
// design system's paths are named relative to; the zero anchor names them as they are.
//
// The previous cache's lookup index is built here, before any worker runs. Lookup would otherwise
// build it on first use, and sixteen workers missing at once would race to build it.
func NewFindingsReuse(key [sha256.Size]byte, previous *LintCache, anchor PathAnchor) *FindingsReuse {
	usable := previous
	if usable != nil && usable.Key != key {
		usable = nil
	}
	reuse := &FindingsReuse{
		key:      key,
		previous: usable,
		anchor:   anchor,
		next:     map[string]LintCacheEntry{},
		grounds:  map[string]typesGround{},
		missed:   &missedLookups{},
	}
	if usable != nil {
		usable.ensureIndex()
		// Checked once, here, by re-hashing what the design system read last time: a few stats and small reads,
		// against building the design system to find out.
		if usable.DesignSystem.stillHolds(anchor) {
			reuse.designFingerprint = usable.DesignSystem.Fingerprint
		}
	}
	return reuse
}

// After is the findings cache for the walks of the program a fix made, which read what this run's walks have found so
// far as they would what an earlier run saved: under each entry's own keys, and a file they have none for under the
// earlier run's. key is worked out from that program once the fixes are written. A fix can move it, by dropping the
// last import of a page Next serves from a `tests` folder or by formatting the tsconfig, and then nothing under this
// one's key holds, and only what saved has under the new one serves. So it is too after a walk whose answers can't be
// trusted (refuse), and the run still keeps nothing. No walk may be under way.
func (reuse *FindingsReuse) After(key [sha256.Size]byte, saved *LintCache) *FindingsReuse {
	var after *FindingsReuse
	if key == reuse.key && !reuse.isRefused {
		after = NewFindingsReuse(key, reuse.gathered(func(string) bool { return true }), reuse.anchor)
		after.previous.PartsKeys = nil
		after.previousGrounds, after.reached = maps.Clone(reuse.previousGrounds), maps.Clone(reuse.reached)
		after.saved = reuse.saved
		if after.previousGrounds == nil {
			after.previousGrounds, after.reached = map[string]typesGround{}, map[string]bool{}
			after.saved = reuse.previous
		}
		for path := range reuse.next {
			after.previousGrounds[path], after.reached[path] = reuse.grounds[path], true
		}
		for index, entry := range after.previous.Entries {
			if after.previousGrounds[entry.Path] != groundOfAnEarlierRun {
				// The questions these answer were kept by a walk of this run, and those read are the last run's.
				after.previous.Entries[index].Answers = nil
			}
		}
	} else {
		after = NewFindingsReuse(key, saved, reuse.anchor)
	}
	after.loadParts, after.walkedGraphs = reuse.loadParts, reuse.walkedGraphs
	after.readiness, after.missed, after.isRefused = reuse.readiness, reuse.missed, reuse.isRefused
	return after
}

// DeclareDesignSystem notes on recorder every path the previous run's design system read, when this run may replay
// findings made under it. The run loads no stylesheet for a finding it replays, so without this it would be recorded
// as resting on none of them, and an edit to one would replay the whole run (#0rat3hy).
func (reuse *FindingsReuse) DeclareDesignSystem(recorder *InputRecorder) {
	if reuse == nil || reuse.designFingerprint == [sha256.Size]byte{} {
		return
	}
	for _, read := range reuse.previous.DesignSystem.Reads {
		recorder.note(reuse.anchor.Spelled(read.Path), read.Present, true)
	}
}

// NoteDesignSystem records what this run's design system read, from rule.DesignSystemReads after a walk. A run
// that walks more than once adds every walk's reads, and loaded is whether any walk loaded it at all.
func (reuse *FindingsReuse) NoteDesignSystem(reads []rule.FileRead, loaded bool) {
	if reuse == nil || !loaded {
		return
	}
	reuse.mutex.Lock()
	defer reuse.mutex.Unlock()
	reuse.designLoaded = true
	reuse.designReads = append(reuse.designReads, reads...)
}

// Misses says why the files this run looked up and did not replay were not replayed, in words, empty when
// every one was or none was looked up. A run whose whole findings section was missing or under another key
// says so itself (the command does), since then no file was looked up in anything.
func (reuse *FindingsReuse) Misses() string {
	if reuse == nil {
		return ""
	}
	var reasons []string
	if count := reuse.missed.missing.Load(); count > 0 {
		reasons = append(reasons, fmt.Sprintf("%d with no entry", count))
	}
	if count := reuse.missed.changed.Load(); count > 0 {
		reasons = append(reasons, fmt.Sprintf("%d whose bytes, rules or settings changed", count))
	}
	if count := reuse.missed.unmeasured.Load(); count > 0 {
		reasons = append(reasons, fmt.Sprintf("%d taken without measuring readiness", count))
	}
	if len(reasons) == 0 {
		return ""
	}
	return "files not replayed: " + strings.Join(reasons, ", ")
}

// Replayed is how many files this run served from cache.
func (reuse *FindingsReuse) Replayed() int {
	if reuse == nil {
		return 0
	}
	return int(reuse.replayed.Load())
}

// Recorded is what this run leaves for the next: every file it served or walked eligibly, under
// this run's key. Files this run did not reach are dropped, so the cache never outgrows the tree. One an earlier walk
// of this run reached is kept as that walk left it when no later one asked for it, as in a run a type error stops
// before it lints. Nil when the run keeps nothing (refuse), and then what is on disk stays.
//
// The design system is settled here, once the walks are done. Entries whose design-system rules ran this run
// carry a zero fingerprint until now; they take this run's, and so does an entry replayed under the previous one, which
// this run's holds whole (settleDesignSystem). When a stylesheet moved while the run was going, the replayed entries'
// design-system findings are dropped from replay, since which design system they saw can no longer be told
// (untoldDesignSystem).
func (reuse *FindingsReuse) Recorded() *LintCache {
	if reuse.isRefused {
		return nil
	}
	return reuse.gathered(func(path string) bool { return reuse.reached[path] })
}

// gathered is every entry this run's walks made or served since the last program, and each of the entries before them,
// for a file they have none of, whose path holds accepts. Recorded says how each one's design system is settled.
func (reuse *FindingsReuse) gathered(holds func(path string) bool) *LintCache {
	reuse.mutex.Lock()
	defer reuse.mutex.Unlock()
	design, keepReplayed := reuse.settleDesignSystem()
	entries := make([]LintCacheEntry, 0, len(reuse.next))
	for _, entry := range reuse.next {
		entries = append(entries, entry)
	}
	if reuse.previous != nil {
		for _, entry := range reuse.previous.Entries {
			if _, isFound := reuse.next[entry.Path]; !isFound && holds(entry.Path) {
				entries = append(entries, entry)
			}
		}
	}
	cache := &LintCache{
		Version:      lintCacheVersion,
		Key:          reuse.key,
		Entries:      make([]LintCacheEntry, 0, len(entries)),
		DesignSystem: design,
	}
	if len(entries) == len(reuse.next) {
		// An older entry's answers weren't given under this program's keys.
		cache.PartsKeys = reuse.partsKeys()
	}
	for _, entry := range entries {
		switch {
		case entry.DesignFingerprint == [sha256.Size]byte{} && design != nil:
			entry.DesignFingerprint = design.Fingerprint
		case !keepReplayed:
			entry.DesignFingerprint = untoldDesignSystem
		case entry.DesignFingerprint == reuse.designFingerprint && design != nil:
			entry.DesignFingerprint = design.Fingerprint
		}
		cache.Entries = append(cache.Entries, entry)
	}
	sort.Slice(
		cache.Entries,
		func(first, second int) bool { return cache.Entries[first].Path < cache.Entries[second].Path },
	)
	return cache
}

// settleDesignSystem decides the design system this run's entries were produced under, and whether entries that
// replayed design-system findings under the previous one may keep them.
//
// A run that loaded the design system keys its reads, unless a path moved under it, and then nothing it
// produced is replayable. A run that replays most files judges few, and may read one stylesheet of the two a project
// has, so its reads are joined with the previous key's when that still held: keyed on its own reads alone, the
// replayed entries would be dropped, and every second run would judge every file by the design-system rules again
// (#p6en9km). The two disagree on a path only when it moved while the run was going.
//
// A run that never loaded it produced design-system findings that read no stylesheet, true under any; it carries the
// previous key when that still held, so the entries that replayed under it stay valid, and otherwise records the empty
// key.
func (reuse *FindingsReuse) settleDesignSystem() (key *DesignSystemKey, keepReplayed bool) {
	zero := [sha256.Size]byte{}
	if reuse.designLoaded {
		key, held := designSystemKeyFromReads(reuse.designReads, reuse.anchor)
		if !held {
			return nil, false
		}
		if reuse.designFingerprint == zero {
			return key, true
		}
		if joined, agrees := key.joinedWith(reuse.previous.DesignSystem); agrees {
			return joined, true
		}
		return key, false
	}
	if reuse.designFingerprint != zero {
		return reuse.previous.DesignSystem, true
	}
	return emptyDesignSystemKey(), true
}

// ShapeClasses splits CacheClasses' type-aware rules by what they can see of imported files: those that
// declare rule.TypeReachShapes, keyed on the shape fingerprint, and the rest, keyed on the type
// fingerprint.
func ShapeClasses(typeAware []rule.Entry) (shaped []rule.Entry, typed []rule.Entry) {
	for _, subject := range typeAware {
		if subject.TypeReach == rule.TypeReachShapes {
			shaped = append(shaped, subject)
		} else {
			typed = append(typed, subject)
		}
	}
	return shaped, typed
}

// lookup reports whether a file's pure rules can be replayed, and whether each keyed class can be too. All
// need the first, and each also needs its own rule list and its own fingerprint unchanged: an importer of an
// edited file has unchanged bytes and a changed type fingerprint, so its pure rules replay and its
// content-keyed rules run again, while its shape-keyed rules replay unless the edit changed a shape. The
// design-system rules replay while the design system still holds (NewFindingsReuse) and is the one the entry
// names, and what they see of the file's types holds (derivedTypesOfClass); a file none of them applies to has
// nothing to replay or run.
//
// An entry whose withheld findings do not fit the file's directives as they read now, a directive index out of
// range, one that cannot silence the rule it is said to have silenced, or a rule the entry did not run, is not
// replayed: it is a miss, never repaired. sourceFile's bytes are the entry's, which a pure hit has already proven.
// Where the entry this run made is of other bytes, or was made on other ground than the file has now
// (typesGround), the one an earlier run saved is looked up instead.
func (reuse *FindingsReuse) lookup(
	path string,
	keys cacheKeys,
	sourceFile *ast.SourceFile,
	spelling suppression.Spelling,
) (entry LintCacheEntry, hits classHits) {
	ground := reuse.previousGrounds[path]
	entry, pureHit := reuse.previous.Lookup(path, keys.contentHash, reuse.key, keys.pure)
	if !pureHit || !ground.serves(keys.ground) {
		ground = groundOfAnEarlierRun
		entry, pureHit = reuse.saved.Lookup(path, keys.contentHash, reuse.key, keys.pure)
	}
	// The settings that govern the file are its own repository's (LintCacheEntry.Settings), checked here as the
	// bytes are, so an edit to another repository's settings replays this file and one to its own does not.
	if pureHit && (entry.Settings != keys.settings || !withheldFits(entry, sourceFile, spelling)) {
		pureHit = false
	}
	switch {
	case !pureHit && (reuse.previous.holds(path) || reuse.saved.holds(path)):
		reuse.missed.changed.Add(1)
	case !pureHit:
		reuse.missed.missing.Add(1)
	case reuse.readiness && entry.Adamic == nil:
		reuse.missed.unmeasured.Add(1)
	}
	if !pureHit || reuse.readiness && entry.Adamic == nil {
		return LintCacheEntry{}, classHits{}
	}
	reuse.replayed.Add(1)
	hits = classHits{
		pure:   true,
		typed:  equalStrings(entry.TypedRules, keys.typed) && entry.TypeFingerprint == keys.typeFingerprint,
		shaped: equalStrings(entry.ShapedRules, keys.shaped) && entry.ShapeFingerprint == keys.shapeFingerprint,
		design: equalStrings(entry.DesignRules, keys.design) && (len(keys.design) == 0 ||
			reuse.designFingerprint != [sha256.Size]byte{} && entry.DesignFingerprint == reuse.designFingerprint &&
				keys.designTypes.typesHold(entry, keys)),
		isThisRuns: ground != groundOfAnEarlierRun,
	}.withDerived(entry, keys)
	// Kept as it is in case the file's rules run again and leave nothing to record (refreshClasses), but for the
	// answers that don't hold: under PartsKeys an entry's answers are all this run's, and these aren't. Its own answers
	// are asked, never what the file was answered this run, which its old findings weren't made under.
	kept := entry
	kept.Answers = slices.DeleteFunc(slices.Clone(entry.Answers), func(answer LintCacheAnswer) bool {
		return !slices.Contains(hits.derivedReplays, answer.Rule)
	})
	reuse.keep(kept, ground)
	return entry, hits
}

// withheldFits reports whether every finding an entry says a directive withheld names a rule the entry ran and a
// directive in the file that could silence it, read with the file's spelling (RuleSpelling) as the walk reads it.
func withheldFits(entry LintCacheEntry, sourceFile *ast.SourceFile, spelling suppression.Spelling) bool {
	if len(entry.Withheld) == 0 {
		return true
	}
	ran := make(map[string]bool, len(entry.Rules)+len(entry.TypedRules)+len(entry.ShapedRules)+len(entry.DesignRules)+
		len(entry.DerivedRules))
	for _, names := range [][]string{
		entry.Rules,
		entry.TypedRules,
		entry.ShapedRules,
		entry.DesignRules,
		entry.DerivedRules,
	} {
		for _, name := range names {
			ran[name] = true
		}
	}
	index := suppression.Build(sourceFile)
	index.SetSpelling(spelling)
	directives := index.Directives()
	for _, withheld := range entry.Withheld {
		if !ran[withheld.RuleName] || withheld.Directive < 0 || int(withheld.Directive) >= len(directives) ||
			withheld.Position < 0 || int(withheld.Position) > len(sourceFile.Text()) ||
			!directives[withheld.Directive].Names(withheld.RuleName) {
			return false
		}
	}
	return true
}

// keptEditsMost is how many bytes of edits one file's entry may hold. A rule that renames gives each finding every
// place the name is written, so a file of 800 such findings held 640,000 edits, 33 MB of a cache every run reads. Past
// this the file is judged again on each run, which costs less.
const keptEditsMost = 256 << 10

// keep records entry, whose rules were asked on ground, for the next run, unless its edits take more than
// keptEditsMost, or one of its findings' words names a path under the project root. An entry is keyed on nothing that
// says where the tree sits (#cqzwpnc), and its words replay as written, so such a finding would replay in a copy of the
// tree naming the original's files. A fix can name it where the source does, as one that rewrites a joined path as a
// template.
func (reuse *FindingsReuse) keep(entry LintCacheEntry, ground typesGround) {
	edits := 0
	for _, finding := range entry.Findings {
		if edits += finding.editSize(); edits > keptEditsMost {
			return
		}
		for _, words := range finding.words() {
			if namesRoot(words, reuse.anchor) {
				return
			}
		}
	}
	reuse.mutex.Lock()
	reuse.next[entry.Path], reuse.grounds[entry.Path] = entry, ground
	reuse.mutex.Unlock()
}

// namesRoot reports whether text holds the project root in any spelling the anchor knows: as given or resolved, with
// either separator, and lowercased as the compiler keys paths on a case-insensitive file system. The zero anchor names
// none, and neither does a root of one character, which every path would hold.
func namesRoot(text string, anchor PathAnchor) bool {
	for _, prefix := range anchor.prefixes {
		root := strings.TrimRight(prefix, `/\`)
		if len(root) > 1 && strings.Contains(text, root) {
			return true
		}
	}
	return false
}

// ruleNames lists rules by name, in order.
func ruleNames(rules []rule.Entry) []string {
	names := make([]string, len(rules))
	for index, subject := range rules {
		names[index] = subject.Name
	}
	return names
}

// replayEntry turns a cached entry back into the walk's diagnostics and coverage for one file, and returns the
// replayed rules' notes.
//
// hits says which keyed classes are replayed as well as the pure one. A class that is not runs again on this
// file and counts its own coverage and notes, so replaying them here would count them twice.
//
// Mutates: diagnostics gains the replayed findings, for the walk to report with the rest
// Mutates: reporting counts each replayed finding by its rule, as a walked file's do
// Mutates: offered counts each replayed rule as offered the file, as a walked file's do
// Mutates: listening counts each replayed rule that listened on the file, as a walked file's do
func replayEntry(entry LintCacheEntry, hits classHits, sourceFile *ast.SourceFile, diagnostics *[]rule.Diagnostic,
	reporting map[string]int, offered map[string]int, listening map[string]int) RuleNotes {
	replays := make(
		map[string]bool,
		len(entry.Rules)+len(entry.TypedRules)+len(entry.ShapedRules)+len(entry.DesignRules)+
			len(entry.DerivedRules),
	)
	for _, names := range [][]string{
		entry.Rules,
		classIf(hits.typed, entry.TypedRules),
		classIf(hits.shaped, entry.ShapedRules),
		classIf(hits.design, entry.DesignRules),
		hits.derivedReplays,
	} {
		for _, name := range names {
			replays[name] = true
			offered[name]++
		}
	}
	for _, name := range entry.Listening {
		if replays[name] {
			listening[name]++
		}
	}
	for _, finding := range entry.Findings {
		if !replays[finding.RuleName] {
			continue
		}
		*diagnostics = append(*diagnostics, finding.diagnostic(sourceFile))
		reporting[finding.RuleName]++
	}
	return notesOf(entry.Notes, replays)
}

// replayedAdamic is the part of an entry's readiness record that its replayed classes produced, nil when the
// entry has none. The walk adds what the rules it ran measured.
func replayedAdamic(entry LintCacheEntry, hits classHits) *AdamicRecord {
	return adamicOf(entry.Adamic, ruleSet(
		entry.Rules,
		classIf(hits.typed, entry.TypedRules),
		classIf(hits.shaped, entry.ShapedRules),
		classIf(hits.design, entry.DesignRules),
		hits.derivedReplays,
	))
}

// ruleSet is every name in the lists, as a set.
func ruleSet(lists ...[]string) map[string]bool {
	names := map[string]bool{}
	for _, list := range lists {
		for _, name := range list {
			names[name] = true
		}
	}
	return names
}

// classIf is names when the class is included, and nothing otherwise.
func classIf(included bool, names []string) []string {
	if included {
		return names
	}
	return nil
}

// notesOf is the notes of the named rules, nil when none of them noted anything. The per-key counts are
// shared, not copied: nothing writes to a file's notes once its walk has returned them.
func notesOf(notes RuleNotes, names map[string]bool) RuleNotes {
	var kept RuleNotes
	for ruleName, counts := range notes {
		if !names[ruleName] {
			continue
		}
		if kept == nil {
			kept = RuleNotes{}
		}
		kept[ruleName] = counts
	}
	return kept
}

// mergeNotes is the notes of two disjoint sets of rules together, nil when neither has any.
func mergeNotes(first RuleNotes, second RuleNotes) RuleNotes {
	if len(first) == 0 {
		return second
	}
	if len(second) == 0 {
		return first
	}
	merged := make(RuleNotes, len(first)+len(second))
	for _, notes := range []RuleNotes{first, second} {
		for ruleName, counts := range notes {
			merged[ruleName] = counts
		}
	}
	return merged
}

// recordableEntry builds the entry a fully walked file would leave, or reports that it must not leave
// one.
//
// A file is not recorded when any rule's pattern ran out of time on it (patternTimedOut), whichever rules are
// cached. A file with directives is recorded with the findings they withheld from its cacheable rules, which a
// replay marks applied again (#kdee854): a directive's accounting spans every rule in the file, cached and walked
// alike, and those are what the cached part adds.
//
// fileAdamic is what the walk measured for readiness, nil when it measured nothing; only the cacheable rules'
// part is kept, since the rest run on every walk.
func recordableEntry(
	sourceFile *ast.SourceFile,
	keys cacheKeys,
	fileDiagnostics []rule.Diagnostic,
	fileListening map[string]int,
	fileNotes RuleNotes,
	fileAdamic *AdamicRecord,
	visited int,
	silenced suppressionTally,
) (LintCacheEntry, bool) {
	if patternTimedOut(fileNotes) {
		return LintCacheEntry{}, false
	}
	cacheable := append(
		append(append(append(append([]string{}, keys.pure...), keys.typed...), keys.shaped...), keys.design...),
		keys.derived...,
	)
	isCacheable := make(map[string]bool, len(cacheable))
	for _, name := range cacheable {
		isCacheable[name] = true
	}
	entry := LintCacheEntry{
		Path:                sourceFile.FileName().AsString(),
		ContentHash:         keys.contentHash,
		Settings:            keys.settings,
		Rules:               keys.pure,
		TypedRules:          keys.typed,
		TypeFingerprint:     keys.typeFingerprint,
		ShapedRules:         keys.shaped,
		ShapeFingerprint:    keys.shapeFingerprint,
		DesignRules:         keys.design,
		DerivedRules:        keys.derived,
		DerivedFingerprints: keys.derivedFingerprints,
		Answers:             answersOf(keys.keptParts, sourceFile.FileName().AsString()),
		VisitedNodes:        visited,
		Notes:               notesOf(fileNotes, isCacheable),
		Directives:          silenced.directives,
		Withheld:            withheldBy(silenced.withheld, isCacheable),
		Adamic:              adamicOf(fileAdamic, isCacheable),
	}
	for _, name := range cacheable {
		if fileListening[name] > 0 {
			entry.Listening = append(entry.Listening, name)
		}
	}
	for _, diagnostic := range fileDiagnostics {
		if !isCacheable[diagnostic.RuleName] {
			continue
		}
		entry.Findings = append(entry.Findings, cachedFinding(diagnostic))
	}
	return entry, true
}

// patternTimedOut reports whether any rule noted a pattern running out of time on the file
// (rule.Context.PatternTimedOut), which keeps the file out of the cache (#s4dy4e0). The rule acted on a
// stand-in for the pattern's answer, so its verdict is not the file's: a restricting pattern dropped a finding,
// and an allow pattern allowed what it may not have. And it is one run's accident, a match that ran past its
// bound on a busy box. Recorded, the stand-in and its gap would replay on every run until the file changed.
// Asked of every rule walked, cached or not, so a timeout anywhere sends the whole file to be walked again.
func patternTimedOut(fileNotes RuleNotes) bool {
	for _, counts := range fileNotes {
		for key := range counts {
			if strings.HasPrefix(key, rule.PatternTimedOutNotePrefix) {
				return true
			}
		}
	}
	return false
}

// withheldBy is the withheld findings of the named rules, nil when none.
func withheldBy(withheld []LintCacheWithheld, names map[string]bool) []LintCacheWithheld {
	var kept []LintCacheWithheld
	for _, finding := range withheld {
		if names[finding.RuleName] {
			kept = append(kept, finding)
		}
	}
	return kept
}

// refreshClasses is an entry whose pure part was replayed and one or more of whose keyed classes just ran
// again: the old findings, listening and notes of every class that replayed, and the fresh ones of every class
// that ran, under this run's fingerprints. Refused, like any recording, when a rule's pattern ran out of time on
// the file (patternTimedOut). Refused, the entry the walk was served from stays (lookup), whose keys are those of
// the findings it holds, so the next run replays what still holds of it and runs the rest again.
//
// A design-system class that ran takes a zero fingerprint, settled to this run's design system in Recorded.
//
// The readiness record merges the same way, rule by rule, and is nil when this walk measured nothing: an entry
// half measured is unmeasured.
func refreshClasses(
	old LintCacheEntry,
	keys cacheKeys,
	hits classHits,
	fileDiagnostics []rule.Diagnostic,
	fileListening map[string]int,
	fileNotes RuleNotes,
	fileAdamic *AdamicRecord,
	silenced suppressionTally,
) (LintCacheEntry, bool) {
	if patternTimedOut(fileNotes) {
		return LintCacheEntry{}, false
	}
	ran := map[string]bool{}
	for _, name := range append(
		append(append(append([]string{}, classIf(!hits.typed, keys.typed)...), classIf(!hits.shaped, keys.shaped)...),
			classIf(!hits.design, keys.design)...),
		hits.derivedRan(keys.derived)...,
	) {
		ran[name] = true
	}
	kept := make(
		map[string]bool,
		len(old.Rules)+len(old.TypedRules)+len(old.ShapedRules)+len(old.DesignRules)+len(old.DerivedRules),
	)
	for _, name := range append(
		append(append(append(append([]string{}, old.Rules...), classIf(hits.typed, old.TypedRules)...),
			classIf(hits.shaped, old.ShapedRules)...), classIf(hits.design, old.DesignRules)...),
		hits.derivedReplays...,
	) {
		kept[name] = true
	}
	refreshed := LintCacheEntry{
		Path:                old.Path,
		ContentHash:         old.ContentHash,
		Settings:            old.Settings,
		Rules:               old.Rules,
		TypedRules:          keys.typed,
		TypeFingerprint:     keys.typeFingerprint,
		ShapedRules:         keys.shaped,
		ShapeFingerprint:    keys.shapeFingerprint,
		DesignRules:         keys.design,
		DerivedRules:        keys.derived,
		DerivedFingerprints: keys.derivedFingerprints,
		Answers:             answersOf(keys.keptParts, old.Path),
		VisitedNodes:        old.VisitedNodes,
		Notes:               mergeNotes(notesOf(old.Notes, kept), notesOf(fileNotes, ran)),
		Directives:          old.Directives,
		Withheld:            append(withheldBy(old.Withheld, kept), withheldBy(silenced.withheld, ran)...),
		Adamic:              mergeAdamic(adamicOf(old.Adamic, kept), adamicOf(fileAdamic, ran)),
	}
	if hits.design {
		refreshed.DesignFingerprint = old.DesignFingerprint
	}
	for _, name := range old.Listening {
		if kept[name] {
			refreshed.Listening = append(refreshed.Listening, name)
		}
	}
	for _, names := range [][]string{keys.typed, keys.shaped, keys.design, keys.derived} {
		for _, name := range names {
			if ran[name] && fileListening[name] > 0 {
				refreshed.Listening = append(refreshed.Listening, name)
			}
		}
	}
	for _, finding := range old.Findings {
		if kept[finding.RuleName] {
			refreshed.Findings = append(refreshed.Findings, finding)
		}
	}
	for _, diagnostic := range fileDiagnostics {
		if !ran[diagnostic.RuleName] {
			continue
		}
		refreshed.Findings = append(refreshed.Findings, cachedFinding(diagnostic))
	}
	return refreshed, true
}
