package dispatch

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/system-inc/cohere/internal/last_used"
)

// SwiftEngineSharedVariable names a folder of cohere-swift binaries, each under the name SwiftBinaryPath gives it
// beside `<name>.sha256`, its sha256 in lowercase hex on one line. A binary missing from the cache is taken from there
// instead of built, once its bytes match its sum (takeSharedSwiftEngine).
//
// It is for a job whose cache is emptied every run, Loom's integrate job on Shackler, which built cohere-swift from
// nothing each time, about 3.5 minutes (#e94a6r4). A cache Loom declares with a layer is read-only here, and Loom fills
// it from SwiftEngineLayerVariable's layers. A cache the job's kind owns (Loom's Owned) has no layer: the folder is the
// kind's own, read and written in place, so a build is left in it (fillSwiftEngineFolder). Unset, nothing is looked
// for.
//
// The name is Loom's, not cohere's: its runner binds every cache a job kind declares as `LOOM_CACHE_<NAME>_SHARED`
// and `LOOM_CACHE_<NAME>_LAYER`, and this cache is named `swift`. Spelled here once, so a rename is one line.
const SwiftEngineSharedVariable = "LOOM_CACHE_SWIFT_SHARED"

// SwiftEngineLayerVariable names the job's own writable folder, where every cohere-swift built here is left in the
// shape SwiftEngineSharedVariable reads (fillSwiftEngineFolder). Loom promotes a fill job's layer into the shared
// folder. Unset, a build is left in the shared folder, when one is named, and otherwise in the cache alone. Loom's
// name, as SwiftEngineSharedVariable's is.
const SwiftEngineLayerVariable = "LOOM_CACHE_SWIFT_LAYER"

// swiftEngineSumSuffix ends the name of the file holding a shared binary's sum.
const swiftEngineSumSuffix = ".sha256"

// swiftEngineFolder is the folder variable names, or empty when it names none. A relative path is refused: it would
// be read against whatever directory cohere runs in, a different folder for every project.
func swiftEngineFolder(variable string) (string, error) {
	folder := strings.TrimSpace(os.Getenv(variable))
	if folder != "" && !filepath.IsAbs(folder) {
		return "", fmt.Errorf("%s=%q is no folder's whole path, so cohere-swift was not resolved", variable, folder)
	}
	return folder, nil
}

// takeSharedSwiftEngine copies the shared folder's cohere-swift named as binaryPath is to destination, and reports
// whether it did.
//
// The binary is used only when the sha256 of the copy at destination is the one its sum file holds. The copy is what
// gets run, so it is what is hashed: a shared file that changed between a check and the copy would otherwise run
// bytes nothing vouched for. A sum that differs, or one missing or not a sha256, is a miss, said in one line on
// progress, any copy is removed, and the caller builds as it would have. A binary the folder doesn't hold is a miss
// said nowhere, the ordinary case. Copied with copyExecutable, as a build's product is placed, so what follows is
// the same either way.
//
// A binary taken is marked used, and its sum with it (markSwiftEngineUsed), since the runner that keeps the folder
// removes the files with the oldest times first when it needs room, and either one lost costs the next job the build.
// A refused one isn't marked: nothing used it.
func takeSharedSwiftEngine(progress *Progress, binaryPath string, destination string) (bool, error) {
	shared, swiftEngineFolderError := swiftEngineFolder(SwiftEngineSharedVariable)
	if swiftEngineFolderError != nil || shared == "" {
		return false, swiftEngineFolderError
	}
	entry := filepath.Join(shared, filepath.Base(binaryPath))
	if fileInformation, statError := os.Stat(entry); statError != nil || !fileInformation.Mode().IsRegular() {
		return false, nil
	}

	sumPath := entry + swiftEngineSumSuffix
	contents, readError := os.ReadFile(sumPath)
	if readError != nil {
		progress.Fail("cohere: the shared cohere-swift %s was not used, its sum %s could not be read (%v); building it",
			entry, sumPath, readError)
		return false, nil
	}
	recorded := strings.TrimSpace(string(contents))

	if createDirectoryError := os.MkdirAll(filepath.Dir(destination), 0o755); createDirectoryError != nil {
		return false, fmt.Errorf("creating the binary cache directory: %w", createDirectoryError)
	}
	if copyExecutableError := copyExecutable(entry, destination); copyExecutableError != nil {
		return false, fmt.Errorf("taking the shared cohere-swift %s into the cache: %w", entry, copyExecutableError)
	}
	actual, fileSumError := fileSum(destination)
	if fileSumError != nil || actual != recorded {
		// Not ignored: the build that follows installs through copyExecutable, which keeps a file already at its
		// destination, so a copy left here would be run in place of the build.
		if removeError := os.Remove(destination); removeError != nil {
			return false, fmt.Errorf("removing %s, a copy of the shared cohere-swift %s its sum does not vouch for: %w",
				destination, entry, removeError)
		}
		if fileSumError != nil {
			progress.Fail("cohere: the shared cohere-swift %s was not used, its copy at %s could not be read (%v); "+
				"building it", entry, destination, fileSumError)
			return false, nil
		}
		progress.Fail("cohere: the shared cohere-swift %s was not used, its copy's sha256 is %s and %s holds %q; "+
			"building it", entry, actual, sumPath, recorded)
		return false, nil
	}
	markSwiftEngineUsed(binaryPath)
	return true, nil
}

// markSwiftEngineUsed marks the cohere-swift at binaryPath used, and the shared folder's of its name with its sum
// (last_used). It is called wherever a binary is served without a build, from the cache as much as from the folder: a
// cache kept between jobs serves its own copy and never asks the folder, whose copy is what a job without that cache
// needs. A folder whose variable names no whole path is passed over, since taking from it is what refuses it.
func markSwiftEngineUsed(binaryPath string) {
	now := time.Now()
	last_used.Mark(binaryPath, now)
	shared, swiftEngineFolderError := swiftEngineFolder(SwiftEngineSharedVariable)
	if swiftEngineFolderError != nil || shared == "" {
		return
	}
	entry := filepath.Join(shared, filepath.Base(binaryPath))
	last_used.Mark(entry, now)
	last_used.Mark(entry+swiftEngineSumSuffix, now)
}

// fillSwiftEngineFolder leaves the cohere-swift just built at binaryPath under its own name beside its sum, in the
// job's layer when SwiftEngineLayerVariable names one, and otherwise in the shared folder SwiftEngineSharedVariable
// names, which a cache the job's kind owns reads and writes in place (#qh6knrt): with no layer it was never written,
// so every integrate job on Shackler built cohere-swift again, about 4 minutes. With neither named, nothing is left.
//
// The binary and the sum each go in by a rename, so a reader never sees half of either, and the sum is written last and
// read from the binary moved in, so it vouches for the bytes beside it. A job stopped between the two leaves a binary
// with no sum, or one beside an older sum that doesn't vouch for it, which a reader refuses and builds. A folder that
// can't be written fails the run: a fill that quietly left nothing would leave every later job to build from nothing,
// with nobody told why.
func fillSwiftEngineFolder(binaryPath string) error {
	folder, swiftEngineFolderError := swiftEngineFolder(SwiftEngineLayerVariable)
	if swiftEngineFolderError != nil {
		return swiftEngineFolderError
	}
	if folder == "" {
		folder, swiftEngineFolderError = swiftEngineFolder(SwiftEngineSharedVariable)
		if swiftEngineFolderError != nil || folder == "" {
			return swiftEngineFolderError
		}
	}
	entry := filepath.Join(folder, filepath.Base(binaryPath))
	if createDirectoryError := os.MkdirAll(folder, 0o755); createDirectoryError != nil {
		return fmt.Errorf("creating the cohere-swift folder %s: %w", folder, createDirectoryError)
	}
	// The binary built replaces whatever the folder holds under its name, by a rename: the shared folder's entry may be
	// one takeSharedSwiftEngine just refused, and copyExecutable keeps a file already at its destination, so the sum
	// written after would vouch for the refused bytes and the next job would run them. It is copied whole into a
	// directory of its own first, so the rename moves in a complete file and two fills never share a partial name.
	incoming, incomingError := os.MkdirTemp(folder, filepath.Base(entry)+".partial-*")
	if incomingError != nil {
		return fmt.Errorf("leaving cohere-swift in %s: %w", folder, incomingError)
	}
	// Ignored: after the rename it holds nothing, and on a failure path the error returned is the one that says what
	// went wrong.
	defer os.RemoveAll(incoming)
	copied := filepath.Join(incoming, filepath.Base(entry))
	if copyExecutableError := copyExecutable(binaryPath, copied); copyExecutableError != nil {
		return fmt.Errorf("leaving cohere-swift in %s as %s: %w", folder, entry, copyExecutableError)
	}
	if renameError := os.Rename(copied, entry); renameError != nil {
		return fmt.Errorf("leaving cohere-swift in %s as %s: %w", folder, entry, renameError)
	}
	sum, fileSumError := fileSum(entry)
	if fileSumError != nil {
		return fmt.Errorf("reading the sha256 of %s: %w", entry, fileSumError)
	}

	temporary, temporaryFileError := os.CreateTemp(folder, filepath.Base(entry)+swiftEngineSumSuffix+".partial-*")
	if temporaryFileError != nil {
		return fmt.Errorf("writing the sum of %s: %w", entry, temporaryFileError)
	}
	// Ignored: after the rename the name is gone and this fails by design, and on a failure path the error returned
	// is the one that says what went wrong.
	defer os.Remove(temporary.Name())
	_, writeError := temporary.WriteString(sum + "\n")
	// Readable by all, as the binary beside it is: CreateTemp makes a file its owner alone can read, and whoever
	// promotes the layer and every job reading the shared folder may not be its owner.
	chmodError := temporary.Chmod(0o644)
	closeError := temporary.Close()
	if writeError = errors.Join(writeError, chmodError, closeError); writeError != nil {
		return fmt.Errorf("writing the sum of %s: %w", entry, writeError)
	}
	if renameError := os.Rename(temporary.Name(), entry+swiftEngineSumSuffix); renameError != nil {
		return fmt.Errorf("writing the sum of %s: %w", entry, renameError)
	}
	return nil
}
