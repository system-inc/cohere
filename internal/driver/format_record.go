package driver

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/format/format_files"
	"github.com/system-inc/cohere/internal/gitignore"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// The format record: which bytes cohere has already seen formatted, so a run formats what changed
// since cohere last looked rather than what git says changed since the last commit.
//
// The scope used to be git's answer: working tree, staged and untracked, asked of every submodule in
// turn. That was a dozen subprocesses on a project with nested submodules and the largest single cost outside the
// phases, and it answered a neighbouring question. A file committed unformatted was never in it, so it was never
// formatted and never reported, and a file edited and committed between two runs was never formatted
// either. The record answers the question the format phase actually has: are these bytes already known
// to be formatted?
//
// # What an entry proves
//
// An entry is the hash of a text the formatter returned unchanged, which is what formatTransform hands
// back: it formats until a pass changes nothing. So a file whose bytes hash to an entry is a fixed point
// of the formatter under the options it was recorded with, and formatting it again would change
// nothing. That holds whether or not the text was ever written. A `--no-fix` run over an unformatted
// file records the formatted text, the disk still holds the old bytes, the hashes differ, and the file
// stays in scope and keeps being reported. Nothing about the write has to be trusted.
//
// # What makes the record say nothing
//
// The record is a section of the project's cache table (see run_cache.go), keyed by the formatter's
// identity: a hash of the printers and everything they import, the pass loop, and the toolchain,
// stamped at build time. A cohere whose formatter changed starts with an empty record and formats every
// file once; one that changed only a lint rule keeps it. Each entry carries the options its file formats with, so a
// config edit sends exactly the files it reaches back through the formatter. Any doubt, an unreadable record, a version
// it does not know, is an empty record: the cost is one run that formats everything, never a file skipped on a
// guess.
//
// # Reading it cheaply
//
// An entry also holds what a stat said of its file when its bytes were last read and matched, so an unchanged
// file is a stat rather than a read. A file with a stat of its own is read, and its bytes decide: a copy of the
// project keeps every size and modification time and no change time or inode, so its first run reads each file once
// and signs it anew (see program.FormatEntry).

type formatRecord struct {
	// invocation is the run this belongs to.
	invocation *cohereInvocation

	// root is the project root, whose cache table holds the record.
	root string

	// key is the formatter's identity (see formatRecordKey), empty when it could not be determined, in
	// which case nothing is read or written and every file is in scope. A section under another key
	// says nothing about this formatter.
	key string

	// absent says why no earlier check is on record, and is empty when one was read.
	absent string

	mutex   sync.Mutex
	entries map[string]program.FormatEntry

	// changed says the record holds something the table doesn't: an entry added, replaced or given a signature
	// since it was read, or nothing on record under this key when it was. save writes only then.
	changed bool
}

// loadFormatRecord reads the record from the root's cache table. It never fails: a record that cannot
// be read is an empty one, and absent says why.
func loadFormatRecord(invocation *cohereInvocation, root string) *formatRecord {
	record := &formatRecord{invocation: invocation, root: root, entries: map[string]program.FormatEntry{}}
	key, keyedOnBinary, formatRecordKeyError := formatRecordKey(invocation, root)
	if formatRecordKeyError != nil {
		record.absent = fmt.Sprintf(
			"cohere could not identify its own binary (%v)",
			firstLine(formatRecordKeyError.Error()),
		)
		return record
	}
	record.key = key

	// A table this cohere would discard, unreadable or written by another build, reads as no section.
	section := readFormatSection(invocation, root)
	switch {
	case section == nil:
		record.absent = "no earlier check is on record"
	case section.Key != key && keyedOnBinary:
		// A build nobody stamped keys its record on the binary file itself (see formatRecordKey), so a copy of the
		// same build, or the same file rebuilt or touched, reads as another formatter. Said so, since a build that
		// misses on every run would otherwise read as a formatter that changes every run (#9h6g0s3).
		record.absent = "this build carries no formatter identity, so its record is keyed on the binary file, " +
			"and the last check was another file's"
	case section.Key != key:
		record.absent = "the formatter changed since the last check, so its record says nothing about this one"
	case section.Entries != nil:
		record.entries = section.Entries
	}
	record.changed = record.absent != ""
	return record
}

// formatRecordOff is a record that holds nothing and keeps nothing, for a run that reads and writes no
// cache: every file is in scope, absent says why, and save writes nothing because there is no key.
func formatRecordOff(invocation *cohereInvocation, reason string) *formatRecord {
	return &formatRecord{invocation: invocation, absent: reason, entries: map[string]program.FormatEntry{}}
}

// formatRecordKey is what the record's section must have been written under to be read, and whether it is the binary
// file's own key. The cache table no longer guards this section against a cohere commit (it keeps the section across
// one for this key to decide), so the key carries the whole claim, and it must change whenever the formatter can:
//
//   - a build the launcher stamped with its formatter's identity (see dispatch.FormatterIdentity) keys on that, so a
//     cohere commit that leaves the formatter alone leaves the record valid;
//   - a release keys on its version and the commits and toolchain it was built from, which fix its formatter, when
//     it was built from a clean tree as cohere itself: a modified tree or a host that embeds cohere and stamps its own
//     version can hold another formatter under the same fields;
//   - any other build, such as a `go build` or a test binary, cannot say what its formatter is, so its key is the
//     binary file itself, which no other build shares.
//
// None of them holds where the project sits, so a copy of the project taken with its cache, as a commit gate's extract
// is, reads the record its original wrote (#cqzwpnc): formatting is a function of a file's bytes and the options each
// entry holds, and entries are named from the root. A binary installed under the project is named by its path from
// the root, with its size and modification time (program.RelocatableRunCacheKeyParts).
func formatRecordKey(invocation *cohereInvocation, root string) (string, bool, error) {
	if identity := invocation.provenance.FormatterIdentity; identity != "" {
		return "formatter " + identity, false, nil
	}
	if released := invocation.provenance; !released.IsDevelopment() && released.SelfCommit != "" &&
		!released.SourceTreeModified && released.Module == "" {
		return strings.Join([]string{"release", released.Version, released.SelfCommit, released.CompilerCommit,
			released.GoToolchain, released.Platform}, "\x00"), false, nil
	}
	parts, keyError := program.RelocatableRunCacheKeyParts(invocation.executable, invocation.runningExecutable,
		program.NewPathAnchor(root), "format-record")
	if keyError != nil {
		return "", true, keyError
	}
	return parts.Key(), true, nil
}

// unformatted returns the files whose current bytes are not on record as formatted under the options
// they format with now, sorted.
func (record *formatRecord) unformatted(files []string, optionsFor func(fileName string) (string, error)) []string {
	confirmed := make([]bool, len(files))
	if record.key != "" {
		next := make(chan int, 256)
		var workers sync.WaitGroup
		for range min(runtime.NumCPU(), 8) {
			workers.Add(1)
			go func() {
				defer workers.Done()
				for index := range next {
					confirmed[index] = record.formatted(files[index], optionsFor)
				}
			}()
		}
		for index := range files {
			next <- index
		}
		close(next)
		workers.Wait()
	}

	unformatted := []string{}
	for index, fileName := range files {
		if !confirmed[index] {
			unformatted = append(unformatted, fileName)
		}
	}
	sort.Strings(unformatted)
	return unformatted
}

// formatted reports whether a file's bytes are on record as formatted under its current options.
func (record *formatRecord) formatted(fileName string, optionsFor func(fileName string) (string, error)) bool {
	record.mutex.Lock()
	entry, present := record.entries[fileName]
	record.mutex.Unlock()
	if !present {
		return false
	}
	options, optionsForError := optionsFor(fileName)
	if optionsForError != nil || options != entry.Options {
		return false
	}

	information, statError := os.Stat(fileName)
	if statError != nil || !information.Mode().IsRegular() {
		return false
	}
	if entry.IsSignedAs(fileName, information) {
		return true
	}

	information, contents, readError := statAndRead(fileName)
	if readError != nil || formatRecordSum(contents) != entry.Sum {
		return false
	}

	// A file changed within the last second is not given a signature, so a second write inside the
	// same tick of a coarse clock cannot hide behind it. It is read again next run instead.
	entry = entry.Signed(fileName, information)
	if time.Since(entry.LastMoved()) > time.Second {
		record.mutex.Lock()
		record.entries[fileName] = entry
		record.changed = true
		record.mutex.Unlock()
	}
	return true
}

// statAndRead is a file's stat and its bytes, both of the one file it opened, whatever a link on the way to it is
// pointed at meanwhile. The stat comes first: a write after it moves the file's times past the ones about to be
// recorded, so the next run reads again, where the other order could sign bytes nobody read.
func statAndRead(fileName string) (os.FileInfo, []byte, error) {
	file, openError := os.Open(fileName)
	if openError != nil {
		return nil, nil, openError
	}
	// Ignored: the file is opened read-only, so closing it loses nothing.
	defer file.Close()
	information, statError := file.Stat()
	if statError != nil {
		return nil, nil, statError
	}
	contents, readError := io.ReadAll(file)
	return information, contents, readError
}

// vouches reports whether text is the bytes the record holds as formatted for a file, under the options
// it formats with now. Unlike formatted, it is asked about text in hand, such as a fixer's output, rather
// than the file on disk.
func (record *formatRecord) vouches(
	fileName string,
	text string,
	optionsFor func(fileName string) (string, error),
) bool {
	record.mutex.Lock()
	entry, present := record.entries[fileName]
	record.mutex.Unlock()
	if !present {
		return false
	}
	options, optionsForError := optionsFor(fileName)
	return optionsForError == nil && options == entry.Options && formatRecordSum([]byte(text)) == entry.Sum
}

// observe wraps a format transform so every text it returns is recorded as formatted, but one ignores holds a
// format-ignore finding for: that file is formatted again next run, so its finding is found again rather than
// vouched away. A nil record or transform is handed back unchanged, and a nil ignores holds no finding.
func (record *formatRecord) observe(
	inner edit.Transform,
	optionsFor func(fileName string) (string, error),
	ignores *formatIgnores,
) edit.Transform {
	if record == nil || inner == nil || record.key == "" {
		return inner
	}
	return func(fileName string, text string, parsed *ast.SourceFile) (string, error) {
		formatted, innerError := inner(fileName, text, parsed)
		if innerError != nil {
			return formatted, innerError
		}
		if ignores.holds(fileName, formatted) {
			return formatted, nil
		}
		if options, optionsError := optionsFor(fileName); optionsError == nil {
			entry := program.FormatEntry{Sum: formatRecordSum([]byte(formatted)), Options: options}
			record.mutex.Lock()
			if previous, present := record.entries[fileName]; !present ||
				previous.Sum != entry.Sum ||
				previous.Options != entry.Options {
				record.entries[fileName] = entry
				record.changed = true
			}
			record.mutex.Unlock()
		}
		return formatted, nil
	}
}

// save writes the record into the root's cache table, leaving the table's other sections as they are, when it says
// something the table doesn't: an entry moved since it was read, universe drops one, or nothing was on record under
// this formatter's key. A run that learned nothing writes nothing, since the write takes the cache's lock ahead of the
// run's answer, and on a large project it is about a megabyte (#krx0yrx).
//
// universe, when not nil, is every file a default-scope run could have formatted, and entries for
// anything outside it are dropped so the record does not keep files that were deleted or are now
// ignored. A run with a narrower scope passes nil and drops nothing.
func (record *formatRecord) save(universe []string) error {
	if record == nil || record.key == "" {
		return nil
	}
	record.mutex.Lock()
	entries := record.entries
	if universe != nil {
		inUniverse := make(map[string]struct{}, len(universe))
		for _, fileName := range universe {
			inUniverse[fileName] = struct{}{}
		}
		kept := make(map[string]program.FormatEntry, len(entries))
		for fileName, entry := range entries {
			if _, present := inUniverse[fileName]; present {
				kept[fileName] = entry
			}
		}
		entries = kept
	}
	isMoved := record.changed || len(entries) != len(record.entries)
	section := &program.FormatSection{Key: record.key, Entries: entries}
	record.mutex.Unlock()
	if !isMoved {
		return nil
	}
	return writeFormatSection(record.invocation, record.root, section)
}

// saveFormatRecord saves record. Not writing it costs the next run a format of files already formatted, never a skip,
// so it is a note rather than a failure.
func saveFormatRecord(invocation *cohereInvocation, record *formatRecord, universe []string) {
	if saveError := record.save(universe); saveError != nil {
		sayOfThisRun(invocation, "the format record could not be written: "+firstLine(saveError.Error()))
	}
}

func formatRecordSum(contents []byte) string {
	sum := sha256.Sum256(contents)
	return hex.EncodeToString(sum[:])
}

func enumerateFormatUniverse(
	invocation *cohereInvocation,
	formatter fileFormatter,
	root string,
) (formatUniverse, error) {
	rootEnumeration, enumerateFormatTreeError := enumerateFormatTree(invocation, formatter, root)
	if enumerateFormatTreeError != nil {
		return formatUniverse{}, enumerateFormatTreeError
	}
	return formatUniverse{root: rootEnumeration, files: append([]string(nil), rootEnumeration.Files...)}, nil
}

// formatWalkAhead is the format walk begun before the graph build, for the fix phase to take.
type formatWalkAhead struct {
	formatter        fileFormatter
	root             string
	done             chan struct{}
	enumeration      format_files.Enumeration
	enumerationError error
}

// startFormatWalkAhead begins formatter's walk of root on its own goroutine and returns at once. The fix phase
// takes the result through enumerateFormatTree. It is the same call the fix phase would make, on the same
// formatter and root, only earlier, so the enumeration is the one it would have made: the tree is not written
// between the two, since nothing writes before the fix phase does.
//
// listing, when not nil, is directory listings discovery already read, and a child that can walk from them
// does (#g3046x5): the walk then finishes in tens of milliseconds instead of about 370ms on a cold run of a large
// project, and the early format pass that waits on it starts that much sooner. The listings are a moment older than a
// walk of the disk would be, which the run cache's clock already covers, since it starts before discovery
// lists anything (see startRunCacheClock).
//
// Mutates: invocation the walk begun here is the run's, taken by enumerateFormatTree
func startFormatWalkAhead(
	invocation *cohereInvocation,
	formatter fileFormatter,
	root string,
	listing gitignore.Listing,
) {
	ahead := &formatWalkAhead{formatter: formatter, root: root, done: make(chan struct{})}
	go func() {
		defer close(ahead.done)
		if listed, ok := formatter.(listedEnumerator); ok && listing != nil {
			ahead.enumeration, ahead.enumerationError = listed.EnumerateListed(root, listing)
		} else {
			ahead.enumeration, ahead.enumerationError = formatter.Enumerate(root)
		}
		ahead.enumeration = withoutYieldedDirectories(invocation, ahead.enumeration)
	}()
	invocation.aheadFormatWalk = ahead
}

// listedEnumerator is a child whose walk can read listings already read (native.Resolving).
type listedEnumerator interface {
	EnumerateListed(root string, listing gitignore.Listing) (format_files.Enumeration, error)
}

// enumerateFormatTree is formatter.Enumerate(root), taken from the walk begun ahead when that walk was of the same
// formatter and root. A walk begun ahead is taken once; any other call walks the tree itself.
//
// Mutates: invocation the walk begun ahead is the run's, and taken here once
func enumerateFormatTree(
	invocation *cohereInvocation,
	formatter fileFormatter,
	root string,
) (format_files.Enumeration, error) {
	if ahead := invocation.aheadFormatWalk; ahead != nil && ahead.formatter == formatter && ahead.root == root {
		invocation.aheadFormatWalk = nil
		<-ahead.done
		return ahead.enumeration, ahead.enumerationError
	}
	// Less what the projects below this one format, when it is one project of several. See ownership.go.
	enumeration, enumerateError := formatter.Enumerate(root)
	return withoutYieldedDirectories(invocation, enumeration), enumerateError
}

// declaredSubmodules reads the submodule paths a repository's `.gitmodules` declares. A repository with
// no `.gitmodules` declares none; one that cannot be read is an error, because reading it as empty would
// silently drop every submodule from the scope.
//
// Only the `path` key is read. The file is git's config format, and a value can be quoted; anything
// stranger than that names a path no read would find, which costs a submodule its drift check.
func declaredSubmodules(directory string) (map[string]struct{}, error) {
	declared := map[string]struct{}{}
	file, openError := os.Open(filepath.Join(directory, ".gitmodules"))
	if errors.Is(openError, os.ErrNotExist) {
		return declared, nil
	}
	if openError != nil {
		return nil, fmt.Errorf("reading the submodules %s declares: %w", directory, openError)
	}
	// Ignored: only read, so its close loses nothing.
	defer file.Close()
	lines := bufio.NewScanner(file)
	for lines.Scan() {
		key, value, found := strings.Cut(strings.TrimSpace(lines.Text()), "=")
		if !found || strings.TrimSpace(key) != "path" {
			continue
		}
		value = strings.TrimSpace(value)
		if len(value) >= 2 && value[0] == '"' && value[len(value)-1] == '"' {
			value = value[1 : len(value)-1]
		}
		declared[strings.TrimSuffix(value, "/")] = struct{}{}
	}
	if scanError := lines.Err(); scanError != nil {
		return nil, fmt.Errorf("reading the submodules %s declares: %w", directory, scanError)
	}
	return declared, nil
}

// unformattedScope is the default format scope: every file in the universe whose bytes are not on record
// as formatted. It returns the universe's files too, so the record can drop entries outside it.
func unformattedScope(
	invocation *cohereInvocation,
	formatter fileFormatter,
	record *formatRecord,
	root string,
) (formatScope, []string) {
	universe, enumerateFormatUniverseError := enumerateFormatUniverse(invocation, formatter, root)
	if enumerateFormatUniverseError != nil {
		// A failed walk withholds formatting and says why, rather than falling back to a universe that
		// would format the wrong set. Fixing still runs. No universe means nothing is pruned, and nothing
		// says what the walk read, so the run is not replayed.
		declineRunCache(invocation, "the format walk failed")
		return formatScope{
			index:       map[string]struct{}{},
			Description: fmt.Sprintf("nothing (could not enumerate the tree: %v)", enumerateFormatUniverseError),
			failure:     enumerateFormatUniverseError,
		}, nil
	}

	declareFormatWalk(invocation, universe.root)
	noteFormatWalkGaps(invocation, universe.root)
	return unformattedScopeOf(formatter, record, universe), universe.files
}

// unformattedScopeOf is unformattedScope's answer for a universe already walked, with no side effect on the run
// cache, so it can be computed off the main goroutine (startEarlyFormat) and declared there afterwards.
func unformattedScopeOf(formatter fileFormatter, record *formatRecord, universe formatUniverse) formatScope {
	unformatted := record.unformatted(universe.files, formatter.OptionsFingerprint)
	index := make(map[string]struct{}, len(unformatted))
	for _, fileName := range unformatted {
		index[fileName] = struct{}{}
	}

	description := fmt.Sprintf("%d of %d files not on record as formatted at their current bytes",
		len(unformatted), len(universe.files))
	if record.absent != "" {
		description = fmt.Sprintf("all %d files, because %s", len(universe.files), record.absent)
	}
	return formatScope{
		FileNames:   unformatted,
		index:       index,
		Description: description + " · " + universe.describe(),
		recorded: func(fileName string, text string) bool {
			return record.vouches(fileName, text, formatter.OptionsFingerprint)
		},
		adamic:       universe.root.Adamic,
		joinsClaimed: true,
		unrecordedOf: func(files []string) []string {
			return record.unformatted(files, formatter.OptionsFingerprint)
		},
		fixtures: &universe.root,
	}
}

// optionsFingerprintOf is a formatter's options fingerprint, or, with no formatter, a function that
// refuses: there are no options to fingerprint, and nothing is recorded without one.
func optionsFingerprintOf(formatter fileFormatter) func(fileName string) (string, error) {
	if formatter == nil {
		return func(string) (string, error) { return "", errors.New("no formatter was configured") }
	}
	return formatter.OptionsFingerprint
}
