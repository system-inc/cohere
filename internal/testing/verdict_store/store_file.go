package verdict_store

import (
	"cmp"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// formatHeader is a store file's first line, naming the format and its version. A file opening with anything else is
// read as malformed, so a later version's file is judged afresh rather than misread.
const formatHeader = "cohere verdict store 1"

// storeFileSuffix ends every store file's name.
const storeFileSuffix = ".verdicts"

// countFileSuffix ends the name of the file beside a store file that holds a judging's count line, which the integrate
// job reads to say the count, since a passing test's log never reaches it.
const countFileSuffix = ".count"

// storeKey is reader and context, each prefixed with its length in bytes, so no two splits of the same text are one
// key: ("ab", ["c"]), ("a", ["bc"]) and ("a", ["b", "c"]) each read differently.
func storeKey(reader string, context []string) []byte {
	key := []byte{}
	for _, part := range append([]string{reader}, context...) {
		key = binary.AppendUvarint(key, uint64(len(part)))
		key = append(key, part...)
	}
	return key
}

// storeFileStem is the name, less its suffix, of every file the binary of binaryDigest writes for reader under
// context: `<binary digest>-<digest of the store key>`. Each name opening with the binary's digest lets the job hold a
// reader to its own binary's files.
func storeFileStem(binaryDigest string, reader string, context []string) string {
	sum := sha256.Sum256(storeKey(reader, context))
	return binaryDigest + "-" + hex.EncodeToString(sum[:])
}

// storeFileName is the one file the binary of binaryDigest keeps reader's verdicts under context in, its stem then
// `.verdicts`. A reader opens only this exact name, so another binary's file is never read and never removed.
func storeFileName(binaryDigest string, reader string, context []string) string {
	return storeFileStem(binaryDigest, reader, context) + storeFileSuffix
}

// countFileName is the file beside storeFileName holding the count line of the binary's last judging of reader
// under context, its stem then `.count`.
func countFileName(binaryDigest string, reader string, context []string) string {
	return storeFileStem(binaryDigest, reader, context) + countFileSuffix
}

// readStoreFile is the digest each path passed at, as the store file at path keeps them. A file not there is an empty
// store. Anything else it can't read, or doesn't read as formatHeader's format to the last byte, is an error: a line
// out of order or repeated, a digest that isn't one, an empty path, a missing header or final newline.
func readStoreFile(path string) (map[string]string, error) {
	contents, readError := os.ReadFile(path)
	if errors.Is(readError, fs.ErrNotExist) {
		return map[string]string{}, nil
	}
	if readError != nil {
		return nil, fmt.Errorf("reading %s: %w", path, readError)
	}
	text, endsInNewline := strings.CutSuffix(string(contents), "\n")
	if !endsInNewline {
		return nil, fmt.Errorf("%s is malformed: it doesn't end in a newline", path)
	}
	lines := strings.Split(text, "\n")
	if lines[0] != formatHeader {
		return nil, fmt.Errorf("%s is malformed: its first line is %q, not %q", path, lines[0], formatHeader)
	}
	passed := map[string]string{}
	previous := ""
	for number, line := range lines[1:] {
		digest, passedPath, hasSpace := strings.Cut(line, " ")
		if !hasSpace || !isDigest(digest) || passedPath == "" {
			return nil, fmt.Errorf("%s is malformed: line %d, %q, is no `<digest> <path>`", path, number+2, line)
		}
		// Strictly after the previous path, so the lines are sorted and no path is kept twice.
		if number > 0 && passedPath <= previous {
			return nil, fmt.Errorf("%s is malformed: line %d's path %q isn't after %q", path, number+2, passedPath,
				previous)
		}
		passed[passedPath], previous = digest, passedPath
	}
	return passed, nil
}

// writeStoreFile makes the file named name in directory hold exactly passed, one `<digest> <path>` line each, sorted
// by path, under formatHeader, by writeByRename.
func writeStoreFile(directory string, name string, passed []Covered) error {
	sorted := slices.SortedFunc(slices.Values(passed), func(left Covered, right Covered) int {
		return cmp.Compare(left.Path, right.Path)
	})
	var contents strings.Builder
	contents.WriteString(formatHeader + "\n")
	for _, file := range sorted {
		contents.WriteString(file.Digest + " " + file.Path + "\n")
	}
	return writeByRename(directory, name, contents.String())
}

// writeByRename makes the file named name in directory hold contents. It writes a temporary file in directory, named
// name then a random part, so it too opens with the binary's digest, and renames it over name, so a reader never opens
// half a file. directory must already be there.
func writeByRename(directory string, name string, contents string) error {
	temporary, createError := os.CreateTemp(directory, name+".*.temporary")
	if createError != nil {
		return createError
	}
	_, writeError := temporary.WriteString(contents)
	closeError := temporary.Close()
	if failure := cmp.Or(writeError, closeError); failure != nil {
		// Ignored: the write already failed, and a temporary name left behind is never read as a store file.
		_ = os.Remove(temporary.Name())
		return failure
	}
	if renameError := os.Rename(temporary.Name(), filepath.Join(directory, name)); renameError != nil {
		// Ignored: as above, the rename's failure is the one reported.
		_ = os.Remove(temporary.Name())
		return renameError
	}
	return nil
}
