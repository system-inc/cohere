package fixture_copy

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// keptModeBits are the bits of a mode a copy keeps: the permissions and the setuid, setgid and sticky bits.
const keptModeBits = fs.ModePerm | fs.ModeSetuid | fs.ModeSetgid | fs.ModeSticky

// writeBits are every class's write permission, which a copy takes away once it is made.
const writeBits fs.FileMode = 0o222

// ownerWrite is the owner's write permission, which removing a copy gives back to each of its folders and files.
const ownerWrite fs.FileMode = 0o200

// copyProtected copies the folder source to destination, which must not exist yet, entry by entry, and leaves every
// folder and file of the copy without its write bits. A source that is no folder, and an entry inside it a copy can't
// keep, fail the copy, named.
func copyProtected(source string, destination string) error {
	information, statError := os.Stat(source)
	if statError != nil {
		return fmt.Errorf("reading the fixture folder %s: %w", source, statError)
	}
	if !information.IsDir() {
		return fmt.Errorf("copying the fixture folder %s: it is %s, not a folder", source,
			kindName(information.Mode()))
	}
	if parentError := os.MkdirAll(filepath.Dir(destination), 0o700); parentError != nil {
		return fmt.Errorf("making the folder for the copy of %s: %w", source, parentError)
	}
	return copyEntry(source, source, destination, information.Mode())
}

// copyEntry copies the entry at source, whose mode is mode as read without following a link, to destination. root is
// the source folder being copied, which a link must point inside.
func copyEntry(root string, source string, destination string, mode fs.FileMode) error {
	switch {
	case mode.IsDir():
		return copyFolder(root, source, destination, mode)
	case mode.IsRegular():
		return copyFile(source, destination, mode)
	case mode&fs.ModeSymlink != 0:
		// The link is made again with the same target, read as written, so it points at the copy of what it pointed
		// at in the source, at the same relative place.
		target, readError := os.Readlink(source)
		if readError != nil {
			return fmt.Errorf("reading the link %s: %w", source, readError)
		}
		if keepError := keepableLink(root, source, target); keepError != nil {
			return keepError
		}
		if linkError := os.Symlink(target, destination); linkError != nil {
			return fmt.Errorf("copying the link %s: %w", source, linkError)
		}
		return nil
	default:
		return fmt.Errorf("copying the fixture %s: it is %s, which a copy can't keep", source, kindName(mode))
	}
}

// copyFolder copies the folder source and every entry in it to destination, then takes the copy's write bits away,
// once nothing more is made in it.
func copyFolder(root string, source string, destination string, mode fs.FileMode) error {
	if makeError := os.Mkdir(destination, 0o700); makeError != nil {
		return fmt.Errorf("copying the folder %s: %w", source, makeError)
	}
	entries, readError := os.ReadDir(source)
	if readError != nil {
		return fmt.Errorf("reading the folder %s: %w", source, readError)
	}
	for _, entry := range entries {
		information, informationError := entry.Info()
		if informationError != nil {
			return fmt.Errorf("reading %s: %w", filepath.Join(source, entry.Name()), informationError)
		}
		copyError := copyEntry(root, filepath.Join(source, entry.Name()), filepath.Join(destination, entry.Name()),
			information.Mode())
		if copyError != nil {
			return copyError
		}
	}
	if protectError := os.Chmod(destination, protected(mode)); protectError != nil {
		return fmt.Errorf("write-protecting the copy of the folder %s: %w", source, protectError)
	}
	return nil
}

// copyFile copies the file source to destination, then gives the copy source's mode without its write bits.
func copyFile(source string, destination string, mode fs.FileMode) (copyError error) {
	reader, openError := os.Open(source)
	if openError != nil {
		return fmt.Errorf("opening the fixture file %s: %w", source, openError)
	}
	defer func() {
		copyError = errors.Join(copyError, reader.Close())
	}()
	writer, createError := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if createError != nil {
		return fmt.Errorf("copying the fixture file %s: %w", source, createError)
	}
	_, writeError := io.Copy(writer, reader)
	if closeError := errors.Join(writeError, writer.Close()); closeError != nil {
		return fmt.Errorf("copying the fixture file %s: %w", source, closeError)
	}
	if protectError := os.Chmod(destination, protected(mode)); protectError != nil {
		return fmt.Errorf("write-protecting the copy of the file %s: %w", source, protectError)
	}
	return nil
}

// keepableLink refuses the link at source, inside the folder root, whose target is target as written, unless a copy
// can keep it: a relative target that lands inside root, read lexically from the link's folder, with no `..` past
// root. Such a link in the copy points at the copied entry beside it. An absolute target would still point where it
// did, back into the repository, past every read a test's proof judges, and a target that leaves root would point
// somewhere else entirely from the copy, so both are refused, named, as any other entry a copy can't keep.
func keepableLink(root string, source string, target string) error {
	if filepath.IsAbs(target) {
		return fmt.Errorf("copying the link %s: its target %s is absolute, which a copy can't keep", source, target)
	}
	below, relativeError := filepath.Rel(root, source)
	if relativeError != nil {
		return fmt.Errorf("copying the link %s: placing it in %s: %w", source, root, relativeError)
	}
	landing := filepath.Join(filepath.Dir(below), target)
	if landing == ".." || strings.HasPrefix(landing, ".."+string(filepath.Separator)) {
		return fmt.Errorf("copying the link %s: its target %s leaves the folder %s, which a copy can't keep", source,
			target, root)
	}
	return nil
}

// protected is the mode a copy of an entry of mode gets: the bits a copy keeps, less every write bit.
func protected(mode fs.FileMode) fs.FileMode {
	return mode & keptModeBits &^ writeBits
}

// giveWriteBack gives the owner's write bit back to every folder and file under root, so that it can be removed. A
// link is left alone, since changing its mode would change its target's.
func giveWriteBack(root string) error {
	return filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkError error) error {
		if walkError != nil {
			return fmt.Errorf("reading the fixture copies under %s: %w", root, walkError)
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		information, informationError := entry.Info()
		if informationError != nil {
			return fmt.Errorf("reading %s: %w", path, informationError)
		}
		mode := information.Mode() & keptModeBits
		if mode&ownerWrite != 0 {
			return nil
		}
		if chmodError := os.Chmod(path, mode|ownerWrite); chmodError != nil {
			return fmt.Errorf("giving the write bit back to %s: %w", path, chmodError)
		}
		return nil
	})
}

// kindName names the kind of entry mode is, as a refusal says it.
func kindName(mode fs.FileMode) string {
	switch {
	case mode.IsDir():
		return "a folder"
	case mode.IsRegular():
		return "a file"
	case mode&fs.ModeSymlink != 0:
		return "a symbolic link"
	case mode&fs.ModeNamedPipe != 0:
		return "a named pipe"
	case mode&fs.ModeSocket != 0:
		return "a socket"
	case mode&fs.ModeCharDevice != 0:
		return "a character device"
	case mode&fs.ModeDevice != 0:
		return "a device"
	default:
		return fmt.Sprintf("an entry of mode %v", mode)
	}
}
