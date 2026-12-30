package program

import (
	"bufio"
	"io"
	"os"
	"slices"
)

// readContent is a file a run read from disk, as the content pack's Save keeps it: under the entry whose bytes in the
// data file are the file's own, when isHeld, and otherwise by writing them.
type readContent struct {
	addedContent
	held   contentPackEntry
	isHeld bool
}

// markHeld marks each file of read whose bytes are those its entry has in the data file, byte for byte, with that entry
// under the stat the file was read with. A data file that can't be read through holds nothing past where it stopped.
//
// It reads the data file from front to back rather than through the pack's mapping. One just cloned with its project is
// in nobody's memory, and the mapping would wait for the disk a page at a time.
//
// Mutates: read has its held files marked
func markHeld(dataFile string, entries map[string]contentPackEntry, read map[string]readContent) {
	var paths []string
	for path, added := range read {
		if entry, isFound := entries[path]; isFound && entry.length == int64(len(added.contents)) {
			paths = append(paths, path)
		}
	}
	if len(paths) == 0 {
		return
	}
	slices.SortFunc(paths, func(first, second string) int {
		return int(entries[first].offset - entries[second].offset)
	})
	file, openError := os.Open(dataFile)
	if openError != nil {
		return
	}
	// Ignored: read from, never written.
	defer file.Close()
	reader, position := bufio.NewReaderSize(file, 1<<20), int64(0)
	for _, path := range paths {
		added, entry := read[path], entries[path]
		if entry.offset < position {
			// Only an index damaged past its own checksum has one entry inside another.
			continue
		}
		// What lies between two files is read past when it's short, and a run that read one file of thousands goes
		// straight to it.
		if gap := entry.offset - position; gap <= int64(reader.Size()) {
			if _, discardError := reader.Discard(int(gap)); discardError != nil {
				return
			}
		} else if _, seekError := file.Seek(entry.offset, io.SeekStart); seekError != nil {
			return
		} else {
			reader.Reset(file)
		}
		isSame, readError := nextIs(reader, added.contents)
		if readError != nil {
			// The reader is no longer where position would say, and nothing whole lies further on.
			return
		}
		position = entry.offset + entry.length
		if isSame {
			entry.identity = added.identity
			added.held, added.isHeld = entry, true
			read[path] = added
		}
	}
}

// nextIs reads as many bytes as contents has and is whether they are contents. It fails where the file holds fewer.
func nextIs(reader *bufio.Reader, contents string) (bool, error) {
	isSame := true
	for left := contents; len(left) > 0; {
		chunk, peekError := reader.Peek(min(len(left), reader.Size()))
		if peekError != nil {
			return false, peekError
		}
		isSame = isSame && string(chunk) == left[:len(chunk)]
		left = left[len(chunk):]
		// Ignored: discards what was just peeked, which can't fail.
		_, _ = reader.Discard(len(chunk))
	}
	return isSame, nil
}
