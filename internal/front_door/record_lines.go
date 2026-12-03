package front_door

import (
	"bufio"
	"bytes"
	"errors"
	"io"
)

// forEachLine calls each with every line reader holds, of any length, its line ending taken off as bufio.ScanLines
// takes it (a final `\n`, then a `\r` before it), until each returns an error or the reader ends. It returns each's
// error as eachError and a read that failed as readError, neither wrapped, so a caller tells a record it refused
// from output it couldn't read.
//
// A child's record is one line however long it is: a Swift inputs record names every path the run read, over 64 MB
// on a tree of 541,839 files, and a scanner's limit read that honest record as the child breaking its contract
// (#mgz2zmk). So a line is read whole, held only while each reads it.
func forEachLine(reader io.Reader, each func(line []byte) error) (eachError error, readError error) {
	lines := bufio.NewReaderSize(reader, 64*1024)
	for {
		line, lineError := lines.ReadBytes('\n')
		if len(line) > 0 {
			line = bytes.TrimSuffix(line, []byte("\n"))
			line = bytes.TrimSuffix(line, []byte("\r"))
			if eachError = each(line); eachError != nil {
				return eachError, nil
			}
		}
		if errors.Is(lineError, io.EOF) {
			return nil, nil
		}
		if lineError != nil {
			return nil, lineError
		}
	}
}
