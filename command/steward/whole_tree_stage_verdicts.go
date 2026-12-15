package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
)

// verdictStoreName is the folder the job's verdict store is, beside its replay store's records, so a reader's verdicts
// outlive the job as its passes do (#8036dsv).
const verdictStoreName = "cohere-verdicts"

// The variables the wrapper hands a reader that keeps verdicts (whole_tree_readers.Reader.VerdictStore):
// verdictStoreVariable is its own folder of the store, which verdict_store reads verdicts from and never writes, and
// verdictPendingVariable the folder beside its keyed binary it writes them to (wholeTreeVerdictsPendingName), which the
// job moves into the store only once its read proof has passed and its pass is kept (keepWholeTreeVerdicts), so a run
// refused for a read its key can't vouch for keeps no verdict judged on that read.
const (
	verdictStoreVariable   = "COHERE_VERDICT_STORE"
	verdictPendingVariable = "COHERE_VERDICT_PENDING"
)

// verdictsSuffix ends the file verdict_store keeps a reader's passed verdicts in, the one file the job keeps.
const verdictsSuffix = ".verdicts"

// verdictCountSuffix ends a file holding the count line of a reader's judging, which verdict_store writes beside its
// verdicts, named by the test binary's sha256 first, as every file it writes is.
const verdictCountSuffix = ".count"

// verdictStoreKeptFor is how long the sweep keeps a store file of a binary no reader of this job ran: one another job's
// binary, or this reader's before an edit, which the next run under it may still replay from.
const verdictStoreKeptFor = 7 * 24 * time.Hour

// filesCount is the count of files the key's header input ends with, which a reader's store folder is not named by,
// as it is not by the names and contents inputs: its verdicts are each keyed by a file's own content inside it. The
// header input keeps its span rule's version, which moves what a verdict means.
var filesCount = regexp.MustCompile(`, \d+ files$`)

// verdictStoreDirectory is the job's verdict store, a folder of its replay store's directory, empty when the job keeps
// none, so a reader that keeps verdicts judges every file.
func (stage *wholeTreeStage) verdictStoreDirectory() string {
	if stage.replay == "" {
		return ""
	}
	return filepath.Join(stage.replay, verdictStoreName)
}

// readerVerdictStore is reader's own folder of the job's verdict store, named by the digest of every input of its key
// but the tree's paths and files (filesInputs), empty when it keeps none or the job keeps no store. So whatever its key
// holds besides the files, its binary, how it is run, the variables it reads, its go, git and cc, keys its verdicts
// too, by construction: a part the key gains keys the store with no list kept in step, and when any moves the reader
// judges every file afresh rather than replaying what another go or another setting judged.
func (stage *wholeTreeStage) readerVerdictStore(reader whole_tree_readers.Reader, inputs []string) string {
	store := stage.verdictStoreDirectory()
	if reader.VerdictStore == "" || store == "" {
		return ""
	}
	named := sha256.New()
	for _, input := range inputs {
		if strings.HasPrefix(input, "names ") || strings.HasPrefix(input, "contents ") {
			continue
		}
		fmt.Fprintf(named, "%s\x00", filesCount.ReplaceAllString(input, ""))
	}
	return filepath.Join(store, hex.EncodeToString(named.Sum(nil)))
}

// verdictsVouched is why the reads of a reader's verdict store don't cover absolute, empty when they do: anything under
// the pending folder its wrapper made for this run, its own store folder's listing, and in that folder only a file
// named for its binary, so the proof holds the reader to the verdicts its own key and binary judged, never another's
// (#8036dsv). The second result is whether absolute is under either folder at all. Each path is resolved by paths, the
// proof's memo (pathResolutions).
func verdictsVouched(
	paths *pathResolutions,
	absolute string,
	store string,
	pending string,
	binary string,
) (string, bool) {
	if pending != "" && paths.within(absolute, pending) {
		return "", true
	}
	if store == "" || !paths.within(absolute, store) {
		return "", false
	}
	if paths.resolved(absolute) == paths.resolved(store) {
		return "", true
	}
	if paths.resolved(filepath.Dir(absolute)) == paths.resolved(store) && binary != "" &&
		strings.HasPrefix(filepath.Base(absolute), binary+"-") {
		return "", true
	}
	return "in the verdict store, and not a file of its own binary's in its own folder", true
}

// sayVerdictCounts says each count line the run left in its pending folder, on the reader's own line, or that it left
// none, so how much of a run was judged and how much replayed is read where the reader's run is.
func (stage *wholeTreeStage) sayVerdictCounts(each dueWholeTreeReader) {
	if each.verdicts == "" {
		return
	}
	pending := stage.keyedBinaryOf(each.reader, each.race) + wholeTreeVerdictsPendingName
	counts, globError := filepath.Glob(filepath.Join(pending, each.binary+"-*"+verdictCountSuffix))
	if globError != nil || len(counts) == 0 {
		stage.say("whole tree %s%s left no verdict count", each.reader.Directory, raceSaid(each.race))
		return
	}
	slices.Sort(counts)
	for _, count := range counts {
		line, readError := os.ReadFile(count)
		if readError != nil {
			stage.say("whole tree %s%s: its verdict count %s couldn't be read: %v", each.reader.Directory,
				raceSaid(each.race), count, readError)
			continue
		}
		stage.say("whole tree %s%s: %s", each.reader.Directory, raceSaid(each.race), strings.TrimSpace(string(line)))
	}
}

// keepWholeTreeVerdicts moves the verdicts each's run left in its pending folder into its own store folder, called
// only where its pass is kept, once its proof and the whole job have passed. A file that can't be moved is said and
// left, which only means the next run judges its files afresh.
func (stage *wholeTreeStage) keepWholeTreeVerdicts(each dueWholeTreeReader) {
	if each.verdicts == "" {
		return
	}
	pending := stage.keyedBinaryOf(each.reader, each.race) + wholeTreeVerdictsPendingName
	entries, readError := os.ReadDir(pending)
	if readError != nil {
		stage.say("whole tree %s%s: its pending verdicts couldn't be read to keep: %v", each.reader.Directory,
			raceSaid(each.race), readError)
		return
	}
	if makeError := os.MkdirAll(each.verdicts, 0o755); makeError != nil {
		stage.say("whole tree %s%s: its verdict store couldn't be made: %v", each.reader.Directory,
			raceSaid(each.race), makeError)
		return
	}
	for _, entry := range entries {
		// verdict_store names every file it writes by its binary first, so anything else is no verdict of this run's,
		// and only its verdicts are kept: its count is said from pending, and a temporary a failed write left is none.
		if !entry.Type().IsRegular() || !strings.HasPrefix(entry.Name(), each.binary+"-") ||
			!strings.HasSuffix(entry.Name(), verdictsSuffix) {
			continue
		}
		if moveError := moveFile(filepath.Join(pending, entry.Name()), filepath.Join(each.verdicts,
			entry.Name())); moveError != nil {
			stage.say("whole tree %s%s: its verdicts %s couldn't be kept: %v", each.reader.Directory,
				raceSaid(each.race), entry.Name(), moveError)
		}
	}
}

// moveFile puts from at to, by rename where both are on one volume, and otherwise by a copy beside to renamed over it,
// so a reader of to never sees half a file; from is removed once to holds it. The copy is staged under a name of its
// own for each call, never one name two jobs sharing the store could both write and tear (#8036dsv), opening with to's
// name, and so with its binary's digest, which the sweep removes by age if a job dies before the rename.
func moveFile(from string, to string) error {
	if renameError := os.Rename(from, to); renameError == nil {
		return nil
	}
	contents, readError := os.ReadFile(from)
	if readError != nil {
		return readError
	}
	staged, createError := os.CreateTemp(filepath.Dir(to), filepath.Base(to)+".*.moving")
	if createError != nil {
		return createError
	}
	_, writeError := staged.Write(contents)
	if failure := errors.Join(writeError, staged.Close()); failure != nil {
		return errors.Join(failure, os.Remove(staged.Name()))
	}
	if renameError := os.Rename(staged.Name(), to); renameError != nil {
		return errors.Join(renameError, os.Remove(staged.Name()))
	}
	return os.Remove(from)
}

// sweepVerdictStore removes, by name, each file of the job's verdict store that names a binary no reader of this job
// ran and that nothing has written for verdictStoreKeptFor, and then each reader's folder it left empty, so the store
// holds the verdicts of the binaries in use. A reader never sweeps: it reads only its own binary's files, and the job
// alone knows which binaries are in use. A file it can't remove is said and left.
func (stage *wholeTreeStage) sweepVerdictStore(running []string, now time.Time) {
	store := stage.verdictStoreDirectory()
	if store == "" {
		return
	}
	folders, readError := os.ReadDir(store)
	if readError != nil {
		if !errors.Is(readError, fs.ErrNotExist) {
			stage.say("the verdict store %s couldn't be read to sweep: %v", store, readError)
		}
		return
	}
	for _, folder := range folders {
		if !folder.IsDir() {
			continue
		}
		directory := filepath.Join(store, folder.Name())
		entries, entriesError := os.ReadDir(directory)
		if entriesError != nil {
			stage.say("the verdict store's %s couldn't be read to sweep: %v", folder.Name(), entriesError)
			continue
		}
		left := len(entries)
		for _, entry := range entries {
			binary, _, named := strings.Cut(entry.Name(), "-")
			if !named || !entry.Type().IsRegular() || slices.Contains(running, binary) {
				continue
			}
			information, informationError := entry.Info()
			if informationError != nil || now.Sub(information.ModTime()) < verdictStoreKeptFor {
				continue
			}
			if removeError := os.Remove(filepath.Join(directory, entry.Name())); removeError != nil {
				stage.say("the verdict store's %s couldn't be swept: %v", entry.Name(), removeError)
				continue
			}
			left--
		}
		if left == 0 {
			if removeError := os.Remove(directory); removeError != nil {
				stage.say("the verdict store's empty %s couldn't be removed: %v", folder.Name(), removeError)
			}
		}
	}
}
