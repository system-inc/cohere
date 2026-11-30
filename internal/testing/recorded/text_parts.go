package recorded

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
)

// textPartName is a text part's file name under its directory, its number from 1.
var textPartName = regexp.MustCompile(`^part_([1-9][0-9]*)\.txt$`)

// SplitText cuts contents, a text recorded byte for byte, into parts of at most limit bytes that JoinText reads back
// as the same bytes. Each part ends at a line's end but the last, which holds whatever follows the last cut, so a
// part reads in review as whole lines. The cut depends only on contents and limit, so the same text always splits
// into the same bytes. A line longer than limit cannot go in any part, and is an error.
//
// It stands beside Split, which cuts one JSON value inside its records: a text has no records, only lines, and is
// rejoined by concatenation, never parsed.
func SplitText(contents []byte, limit int) ([][]byte, error) {
	var parts [][]byte
	for start := 0; start < len(contents); {
		end := min(start+limit, len(contents))
		if end < len(contents) {
			lastLineEnd := bytes.LastIndexByte(contents[start:end], '\n')
			if lastLineEnd < 0 {
				return nil, fmt.Errorf("the line at byte %d is longer than a part of %d bytes", start, limit)
			}
			end = start + lastLineEnd + 1
		}
		parts = append(parts, contents[start:end])
		start = end
	}
	return parts, nil
}

// JoinText is the text SplitText cut into the parts under directory in files, part_1.txt and on, joined in number
// order. Every number from 1 to the count must be there and nothing else may be, so a part missing, the last one
// too, a part renumbered or a stray file fails rather than joining to other text.
func JoinText(files fs.FS, directory string) ([]byte, error) {
	entries, readDirectoryError := fs.ReadDir(files, directory)
	if readDirectoryError != nil {
		return nil, readDirectoryError
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("%s holds no part_*.txt", directory)
	}
	numbered := make(map[int]bool, len(entries))
	for _, entry := range entries {
		match := textPartName.FindStringSubmatch(entry.Name())
		if match == nil || entry.IsDir() {
			return nil, fmt.Errorf("%s holds %s, which is no part_<n>.txt", directory, entry.Name())
		}
		// Ignored: the pattern admits only digits, so the number always parses.
		number, _ := strconv.Atoi(match[1])
		numbered[number] = true
	}
	var joined bytes.Buffer
	for number := 1; number <= len(entries); number++ {
		if !numbered[number] {
			return nil, fmt.Errorf("%s holds %d parts, and part_%d.txt is not one", directory, len(entries), number)
		}
		part, readError := fs.ReadFile(files, path.Join(directory, fmt.Sprintf("part_%d.txt", number)))
		if readError != nil {
			return nil, readError
		}
		joined.Write(part)
	}
	return joined.Bytes(), nil
}

// WriteTextParts writes parts, as SplitText cut them, into directory as part_1.txt and on, and removes each part a
// longer split left there past them, so the directory holds what JoinText reads and nothing older.
func WriteTextParts(directory string, parts [][]byte) error {
	if makeError := os.MkdirAll(directory, 0o755); makeError != nil {
		return makeError
	}
	for index, part := range parts {
		partPath := filepath.Join(directory, fmt.Sprintf("part_%d.txt", index+1))
		if writeError := os.WriteFile(partPath, part, 0o644); writeError != nil {
			return writeError
		}
	}
	entries, readDirectoryError := os.ReadDir(directory)
	if readDirectoryError != nil {
		return readDirectoryError
	}
	for _, entry := range entries {
		match := textPartName.FindStringSubmatch(entry.Name())
		if match == nil {
			continue
		}
		// Ignored: the pattern admits only digits, so the number always parses.
		if number, _ := strconv.Atoi(match[1]); number > len(parts) {
			if removeError := os.Remove(filepath.Join(directory, entry.Name())); removeError != nil {
				return removeError
			}
		}
	}
	return nil
}
