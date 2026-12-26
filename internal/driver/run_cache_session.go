package driver

import (
	"fmt"
	"slices"
	"time"

	"github.com/system-inc/cohere/internal/gitignore"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

type runCacheSession struct {
	// invocation is the run this belongs to.
	invocation *cohereInvocation

	// directory is where this root's cache table lives, tableInvocation the name this run's record goes under
	// in it, and table what was read from it when the run began: this invocation's run and the sections a
	// walk reuses, which the base program's slot reads from.
	directory       string
	tableInvocation string
	table           *program.CacheTable

	key      string
	recorder *program.InputRecorder

	// anchor is the project root, which the table names paths relative to and the recording names its
	// output's root by, so every spelling of the root is one cache (#547dhjz). See program.PathAnchor.
	anchor program.PathAnchor

	// keyParts is key's parts, recorded with the run so a later one under another key can say which moved.
	keyParts program.RunCacheKeyParts

	// missed is why this run was not replayed whole, said in --verbose and --json, so a run that could have
	// replayed and did not explains itself (#547dhjz). The slot says the same of its findings.
	missed string

	// start is when the run began reading its inputs. An input changed at or after it keeps the run from
	// being recorded.
	start program.RunStart

	// clockUnstamped is why its clock is the process's clock rather than a filesystem stamp, empty when it is a
	// stamp. Such a run is never recorded: the process's clock lags a Linux stamp, so a file added just after it
	// could carry a time from before it (#6cmmpm1).
	clockUnstamped string

	// declared is set once the build succeeds and the inputs are known. A session that never declares
	// is never recorded.
	declared   bool
	extraFiles []string

	// extraDirectories is every directory a format walk listed, so a file added, removed or renamed in one
	// moves an input. See declareFormatWalk.
	extraDirectories []string

	// extraProbed is every directory a child only asked about, recorded for its existence alone
	// (RunCacheInput.ExistenceOnly).
	extraProbed []string

	// extraAbsent is every file a format walk looked for and did not find, an ignore file a directory
	// does not have, so one appearing moves an input. See declareFormatWalk.
	extraAbsent []string

	// trackedIgnored is each git index among the inputs that the run read only for what it decides of a walk, the
	// format walk's or a child's census. record keys each on gitignore.TrackedIgnoredDigest rather than on its
	// bytes, which git rewrites on a `git status` and on every `git add`, so a run over a tree nothing changed in
	// replays (#m1daxxk). An index the reader cannot read whole keeps its bytes as its key.
	trackedIgnored []trackedIgnoredIndex

	// projectRoots is the root, as given and resolved, of a run whose child declares its inputs, a Go run's; nil
	// for a TypeScript run, whose recorder observes its reads.
	projectRoots []string

	// recordedWithin is where a directory holding a file the run read is recorded: the project roots and every
	// directory the child listed, which lie in the roots it walked. A file outside them, as the git index in a
	// worktree's git directory or a file of the toolchain, is decided by its own signature alone (see
	// program.RecordRunCacheWithin). Nil records every holding directory, as a TypeScript run does; empty records
	// none, as a Swift run does, whose child lists every directory whose listing it read (see
	// declareSwiftRunCacheInputs).
	recordedWithin []string

	// declined is the reason this run must not be recorded, empty while it may be.
	declined string

	// caches is the base program's slot in the table: its findings, shapes and types. Nil until the graph is
	// configured, and then nothing of the three is recorded.
	caches *programCaches

	// summary is the run's summary, encoded, which a replay renders its footer from. See recordRunSummary.
	summary []byte

	stdout, stderr teeStream
}

// declareIgnoreFiles adds ignoreFiles, those a walk read or looked for, to the run's inputs, each there or not as the
// walk found it and never as the disk has it by now: one read and deleted since would be on record as absent beside
// answers that used it. One that was there and is gone, or has come since, refuses the record instead
// (program.RecordRunCacheWithin). One nobody can say that of keeps the run from being recorded at all.
func (session *runCacheSession) declareIgnoreFiles(ignoreFiles []gitignore.LookedFor) {
	for _, ignoreFile := range ignoreFiles {
		switch {
		case ignoreFile.NeverAsked:
			session.decline("git's rules were read without " + ignoreFile.Path)
		case ignoreFile.WasThere:
			session.extraFiles = append(session.extraFiles, ignoreFile.Path)
		default:
			session.extraAbsent = append(session.extraAbsent, ignoreFile.Path)
		}
	}
}

// decline keeps the run from being recorded, for reason. The first reason stands.
func (session *runCacheSession) decline(reason string) {
	if session.declined == "" {
		session.declined = reason
	}
}

// printedAnchor is the root the run's output is recorded under, as the person read it (runStreams.printedAnchor).
func (session *runCacheSession) printedAnchor() program.PathAnchor {
	return session.invocation.streams.printedAnchor(session.anchor)
}

// record captures this run, or returns nil when it cannot.
func (session *runCacheSession) record(exitCode int) *program.RunCache {
	// A replay renders its footer from the summary, so a run that recorded none would replay a verdict with
	// no footer. Refused here, once, rather than resting on every verdict path remembering writeRunEnd.
	if session.summary == nil {
		session.note("a run that recorded no summary is not recorded: its replay would print a verdict with no footer")
		return nil
	}
	if session.clockUnstamped != "" {
		session.note("the run cache did not record this run: its clock is no filesystem stamp, so a file added " +
			"just after it began could look older than it (#6cmmpm1): " + firstLine(session.clockUnstamped))
		return nil
	}
	present, absent, probed := session.recorder.Inputs()
	files := slices.Concat(present, session.extraFiles, session.extraProbed)
	probed = append(probed, session.extraProbed...)
	absent = append(absent, session.extraAbsent...)
	// Taken before the record, which refuses a run whose index changed after its start, so each digest is of the
	// bytes the run read and the record holds.
	trackedIgnored := session.trackedIgnoredKeys()
	cache, recordRunCacheError := program.RecordRunCacheWithin(
		session.recordedWithin,
		session.key,
		files,
		session.extraDirectories,
		absent,
		probed,
		recordedOutput(session.stdout.buffer.Bytes(), session.printedAnchor()),
		exitCode,
		session.start,
		trackedIgnored,
	)
	if recordRunCacheError == nil {
		recordRunCacheError = cache.GrownSinceListed(
			session.invocation.discoveredListings,
			session.recorder,
			session.invocation.runCacheCheckStats,
		)
	}
	if recordRunCacheError != nil {
		// Not recording is always safe. Said on stderr because a cache that silently never records is
		// a saving that quietly never appears.
		session.note(fmt.Sprintf("the run cache did not record this run: %v", firstLine(recordRunCacheError.Error())))
		return nil
	}
	cache.Errors = recordedOutput(session.stderr.buffer.Bytes(), session.printedAnchor())
	cache.KeyParts = session.keyParts
	cache.RecordedUnixNanoseconds = time.Now().UnixNano()
	cache.Summary = recordedOutput(session.summary, session.printedAnchor())
	return cache
}

// trackedIgnoredIndex is one git index the run read for a walk: the index, its repository's root, and the directory
// walked, relative to that root and slash separated, "" for the root.
type trackedIgnoredIndex struct {
	index string
	root  string
	scope string
}

// trackedIgnoredKeys is the key each of the run's trackedIgnored indexes is recorded under, by its path. An index
// gitignore.New no longer reads from the same file, or whose digest cannot be taken (an index the reader cannot read
// whole, an ignore file it cannot), takes none, and is keyed on its bytes as before the digest.
func (session *runCacheSession) trackedIgnoredKeys() map[string]program.TrackedIgnoredKey {
	keys := map[string]program.TrackedIgnoredKey{}
	for _, named := range session.trackedIgnored {
		if _, keyed := keys[named.index]; keyed {
			continue
		}
		matcher, newError := gitignore.New(named.root)
		if newError != nil || !matcher.ReadsIndex(named.index) {
			continue
		}
		digest, digestError := matcher.TrackedIgnoredDigest(named.scope)
		if digestError != nil {
			continue
		}
		keys[named.index] = program.TrackedIgnoredKey{Root: named.root, Scope: named.scope, Digest: digest}
	}
	return keys
}

// write puts this run's record, findings, shapes and types into the table, each into its own file, once.
//
// Only this run's files are written: its own invocation's run, and the sections it produced. Another
// invocation's run is another file, so a bare run and `--no-fix` started together never erase each other's
// record, and nothing has to be read back first to keep it. Two runs writing the same section is a race the
// later one wins, which costs a miss; nothing here can make a stale entry match, since every entry carries
// its own proof.
//
// The findings are saved even when the run itself was declined. Their entries are keyed on each file's
// bytes, so a file the fix phase rewrote left an entry for bytes that no longer exist, which can never
// match.
func (session *runCacheSession) write(recorded *program.RunCache) {
	table := program.NewCacheTable()
	var sections program.CacheTableSections
	if recorded != nil {
		table.Runs[session.tableInvocation] = recorded
		sections.Runs = []string{session.tableInvocation}
	}
	if session.caches != nil {
		table.Findings, table.Types = session.caches.recorded()
		sections.Findings, sections.Types = table.Findings != nil, table.Types != nil
		table.Parts = session.caches.findings.RecordedParts()
		sections.Parts = table.Parts != nil
		if session.caches.shapes != nil {
			table.Shapes = session.caches.shapes
			sections.Shapes = true
		}
	}
	if writeCacheTableError := program.WriteCacheTable(
		session.directory,
		table,
		cacheTableIdentity(session.invocation),
		sections,
		session.anchor,
	); writeCacheTableError != nil {
		session.note(fmt.Sprintf("the cache table could not be written: %v", firstLine(writeCacheTableError.Error())))
	}
}

// note says something about recording this run. Before the caller has its verdict it goes to stderr, as
// it always did; after, the caller has moved on and its terminal may hold someone else's prompt, so it is
// kept beside the table for the next run to say instead (printPreviousNotes).
func (session *runCacheSession) note(text string) {
	cacheNote(session.invocation, session.directory, text)
}
