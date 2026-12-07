package project

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// ResolvedFlagsOverlay is goFlags, the run's `GOFLAGS`, with its overlay handed to go in the root's resolved form
// (#rtdekb1). go, started at root resolved, looks up a virtual file by the path it names itself, so an overlay that
// spells one through a link, as paths are spelled beneath a linked working directory, replaces nothing for it, though
// the census reads it as a member (ReadFlagsOverlay, resolvedForm). When any entry's virtual path differs from its
// resolved form, it writes a copy of the overlay with every path resolved, in temporary, named by the copy's own
// contents so every key that reads `GOFLAGS` holds still across runs of one overlay, and returns goFlags naming it in
// place of the given one. Flags with no overlay, an overlay already in resolved form, and one that cannot be read or
// decoded, which ReadFlagsOverlay refuses in words, come back as given.
//
// temporary is shared on most machines, so a file already at the copy's name is used only when it is a regular file,
// never a link, that this user owns and no other can write (ownedHere), holding exactly the copy's bytes; anything
// else there is replaced, by a file of this process's own, written 0600 and renamed onto the name. A rename onto
// another account's file, which a sticky directory refuses, refuses the run in words, naming the file.
func ResolvedFlagsOverlay(root string, goFlags string, temporary string) (string, error) {
	fields := strings.Fields(goFlags)
	overlayIndex := -1
	for index, flag := range fields {
		if name, value, _ := strings.Cut(strings.TrimLeft(flag, "-"), "="); name == "overlay" && value != "" {
			overlayIndex = index
		}
	}
	if overlayIndex < 0 {
		return goFlags, nil
	}
	_, given, _ := strings.Cut(fields[overlayIndex], "=")
	contents, readError := os.ReadFile(fromRoot(root, given))
	if readError != nil {
		return goFlags, nil
	}
	var decoded struct {
		Replace map[string]string
	}
	if decodeError := json.Unmarshal(contents, &decoded); decodeError != nil {
		return goFlags, nil
	}
	resolved := make(map[string]string, len(decoded.Replace))
	moved := false
	for virtual, replacement := range decoded.Replace {
		resolvedVirtual := resolvedForm(fromRoot(root, virtual))
		if resolvedVirtual != fromRoot(root, virtual) {
			moved = true
		}
		if replacement != "" {
			replacement = resolvedForm(fromRoot(root, replacement))
		}
		if earlier, taken := resolved[resolvedVirtual]; taken && earlier != replacement {
			return "", fmt.Errorf("the overlay %s the go flags name replaces %s under two spellings, with different "+
				"files: give each file one entry", fromRoot(root, given), resolvedVirtual)
		}
		resolved[resolvedVirtual] = replacement
	}
	if !moved {
		return goFlags, nil
	}
	// json.Marshal writes a map's keys sorted, so one overlay always gives one copy.
	copied, encodeError := json.Marshal(map[string]map[string]string{"Replace": resolved})
	if encodeError != nil {
		return "", fmt.Errorf("writing the go flags overlay in resolved form: %w", encodeError)
	}
	sum := sha256.Sum256(copied)
	name := filepath.Join(temporary, "cohere-go-overlay-"+hex.EncodeToString(sum[:])+".json")
	if writeError := writeOverlayCopy(name, copied); writeError != nil {
		return "", writeError
	}
	fields[overlayIndex] = "-overlay=" + name
	return strings.Join(fields, " "), nil
}

// writeOverlayCopy leaves name holding copied as a regular file: as it stands when it is one this user owns and no
// other can write, with exactly those bytes, and otherwise written afresh, 0600, by a file of its own in the same
// directory renamed onto name, which replaces a link there rather than writing through it.
func writeOverlayCopy(name string, copied []byte) error {
	if information, statError := os.Lstat(name); statError == nil && information.Mode().IsRegular() &&
		ownedHere(information) {
		if existing, readError := os.ReadFile(name); readError == nil && bytes.Equal(existing, copied) {
			return nil
		}
	} else if statError != nil && !errors.Is(statError, fs.ErrNotExist) {
		return fmt.Errorf("reading %s, the go flags overlay in resolved form: %w", name, statError)
	}
	// os.CreateTemp makes the file 0600, readable by this account alone.
	written, createError := os.CreateTemp(filepath.Dir(name), "cohere-go-overlay-*.tmp")
	if createError != nil {
		return fmt.Errorf("writing the go flags overlay in resolved form: %w", createError)
	}
	_, writeError := written.Write(copied)
	closeError := written.Close()
	if writeError == nil && closeError == nil {
		renameError := os.Rename(written.Name(), name)
		if renameError == nil {
			return nil
		}
		writeError = renameError
	}
	// The temporary file is this process's own, named by os.CreateTemp, and is removed when it never became the copy.
	removeError := os.Remove(written.Name())
	return errors.Join(fmt.Errorf("writing %s, the go flags overlay in resolved form: %w", name,
		errors.Join(writeError, closeError)), removeError)
}
