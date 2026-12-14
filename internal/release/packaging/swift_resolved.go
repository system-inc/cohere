package release

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// SwiftResolvedVariable names an installed resolved set of cohere-swift's packages: a directory whose `scratch` is
// SwiftPM's scratch path after `swift package resolve`, every pin of Package.resolved checked out under its
// `checkouts`. Set, every SwiftPM build cohere does builds from it with no network (SwiftResolvedArguments). Unset,
// SwiftPM resolves as it always has, from the pins' remotes.
//
// It is for a machine with no network, the integrate job's on Shackler (#je1r32a): SwiftPM fetches cohere-swift's
// five packages from github.com and starts a sandbox of its own for the manifests, and a job's sandbox allows neither.
// Machines installs each set read-only under /opt/loom-tools/swiftpm-cohere, named by the sha256 of the
// Package.resolved it was resolved from, and the integrate job names the one its tree's Package.resolved hashes to.
const SwiftResolvedVariable = "COHERE_SWIFT_RESOLVED"

// swiftResolvedFlags are what every SwiftPM call adds when a set is named, the same on every call on a scratch path so
// a build and its `--show-bin-path` agree: no sandbox of SwiftPM's own, which can't start inside another, and no
// update from the pins' remotes, so a scratch holding every checkout resolves nothing over the network.
var swiftResolvedFlags = []string{"--disable-sandbox", "--skip-update"}

// SwiftResolvedArguments readies scratchDirectory, a SwiftPM scratch path, for a build from the set
// SwiftResolvedVariable names, and returns the flags every SwiftPM call on it adds: none when no set is named.
//
// The set's scratch is copied in when scratchDirectory's `checkouts` lacks any package the set's holds, since SwiftPM
// writes into its scratch and the set is read-only. One that holds them all is left alone: its checkouts are an earlier
// build's, which SwiftPM keeps. The folder alone vouches for nothing: a cache trimmed file by file, oldest first, kept
// a scratch's `checkouts` without swift-format's checkout in it, and SwiftPM went for the network (J-kkjp3js). So a
// scratch missing any package has every entry the set's scratch holds removed and gets the set's scratch again, whole,
// as a first build would (swiftResolvedMissing). The copy is `cp -cR`, which clones on Apple's file system, so the
// set's 280 MB copies in moments. A sandbox that refuses clonefile, as an integrate job's on Shackler does ("clonefile
// failed: Operation not permitted", J-pjh3d4h), gets a plain `cp -R` into a scratch emptied of the clone's partial
// copy, the same files at the cost of their bytes (swiftResolvedCopy). Either way the copy is made writable by its
// owner, since the set is read-only and SwiftPM writes into its scratch. A copy that fails both ways is refused in its
// own words, never built around, since SwiftPM would then reach for the network it doesn't have.
func SwiftResolvedArguments(scratchDirectory string) ([]string, error) {
	set := strings.TrimSpace(os.Getenv(SwiftResolvedVariable))
	if set == "" {
		return nil, nil
	}
	if !filepath.IsAbs(set) {
		return nil, fmt.Errorf("%s=%q is no directory's whole path", SwiftResolvedVariable, set)
	}
	scratch := filepath.Join(set, "scratch")
	_, statError := os.Stat(filepath.Join(scratchDirectory, "checkouts"))
	if statError != nil && !errors.Is(statError, fs.ErrNotExist) {
		return nil, fmt.Errorf("reading whether SwiftPM's scratch %s holds its checkouts: %w", scratchDirectory,
			statError)
	}
	if statError == nil {
		missing, missingError := swiftResolvedMissing(scratch, scratchDirectory)
		if missingError != nil {
			return nil, missingError
		}
		if len(missing) == 0 {
			return slices.Clone(swiftResolvedFlags), nil
		}
		entries, readError := os.ReadDir(scratch)
		if readError != nil {
			return nil, fmt.Errorf("reading the installed resolved set's scratch %s: %w", scratch, readError)
		}
		for _, entry := range entries {
			if removeError := os.RemoveAll(filepath.Join(scratchDirectory, entry.Name())); removeError != nil {
				return nil, fmt.Errorf("SwiftPM's scratch %s holds no %s, and its %s could not be removed to copy "+
					"the installed set again: %w", scratchDirectory, strings.Join(missing, ", "), entry.Name(),
					removeError)
			}
		}
	}
	if makeError := os.MkdirAll(scratchDirectory, 0o755); makeError != nil {
		return nil, fmt.Errorf("making SwiftPM's scratch %s: %w", scratchDirectory, makeError)
	}
	if copyError := swiftResolvedCopy(scratch, scratchDirectory); copyError != nil {
		return nil, copyError
	}
	return slices.Clone(swiftResolvedFlags), nil
}

// swiftResolvedMissing names the packages checked out in scratch, an installed set's SwiftPM scratch, that
// scratchDirectory's `checkouts` doesn't hold, sorted: one listing and a stat each. A set whose scratch holds no
// `checkouts` names none, and its copy then says what is wrong with it.
func swiftResolvedMissing(scratch string, scratchDirectory string) ([]string, error) {
	installed, readError := os.ReadDir(filepath.Join(scratch, "checkouts"))
	if errors.Is(readError, fs.ErrNotExist) {
		return nil, nil
	}
	if readError != nil {
		return nil, fmt.Errorf("reading the installed resolved set's checkouts in %s: %w", scratch, readError)
	}
	var missing []string
	for _, entry := range installed {
		if strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		_, statError := os.Lstat(filepath.Join(scratchDirectory, "checkouts", entry.Name()))
		if errors.Is(statError, fs.ErrNotExist) {
			missing = append(missing, entry.Name())
			continue
		}
		if statError != nil {
			return nil, fmt.Errorf("reading whether SwiftPM's scratch %s holds %s: %w", scratchDirectory,
				entry.Name(), statError)
		}
	}
	return missing, nil
}

// swiftResolvedCopy copies scratch, an installed set's read-only SwiftPM scratch, into scratchDirectory, which exists
// and holds no entry scratch does: by clones on Apple's file system first, then, when cloning is refused, by a plain
// copy into a scratchDirectory emptied of whatever the clone left, and at the end makes every copied file and directory
// writable by its owner.
func swiftResolvedCopy(scratch string, scratchDirectory string) error {
	// The source's last element `.` copies the scratch's contents into scratchDirectory rather than a directory named
	// scratch inside it, in macOS's cp and coreutils' alike. A trailing slash means the contents to macOS's cp alone:
	// coreutils' cp, a Linux box's, copies the directory itself beneath the target (#9747vyy).
	source := scratch + string(filepath.Separator) + "."
	cloned, cloneError := exec.Command("cp", "-cR", source, scratchDirectory).CombinedOutput()
	if cloneError != nil {
		entries, readError := os.ReadDir(scratchDirectory)
		if readError != nil {
			return fmt.Errorf("reading SwiftPM's scratch %s after its clone failed: %w", scratchDirectory, readError)
		}
		for _, entry := range entries {
			if removeError := os.RemoveAll(filepath.Join(scratchDirectory, entry.Name())); removeError != nil {
				return fmt.Errorf("emptying SwiftPM's scratch %s of a failed clone: %w", scratchDirectory, removeError)
			}
		}
		if copied, copyError := exec.Command("cp", "-R", source, scratchDirectory).CombinedOutput(); copyError != nil {
			return fmt.Errorf(
				"copying the installed resolved set %s into SwiftPM's scratch %s: cp -cR failed (%s), and "+
					"cp -R: %w: %s",
				source,
				scratchDirectory,
				strings.TrimSpace(string(cloned)),
				copyError,
				strings.TrimSpace(string(copied)),
			)
		}
	}
	if output, modeError := exec.Command("chmod", "-R", "u+w", scratchDirectory).CombinedOutput(); modeError != nil {
		return fmt.Errorf("making SwiftPM's scratch %s writable: %w: %s", scratchDirectory, modeError,
			strings.TrimSpace(string(output)))
	}
	return nil
}
