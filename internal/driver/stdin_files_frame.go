package driver

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// stdinFilesMagic opens both directions of a `--stdin-files` stream: the name of the protocol and its version, so a
// peer that is not speaking it, or speaks another version, is refused by name rather than read as records.
const stdinFilesMagic = "CHSTDIN\x01"

// stdinFilesFieldLimit is the longest field a frame may declare, 1 GiB. A length past it is refused before anything is
// allocated, so a corrupt or hostile length never takes the machine's memory.
const stdinFilesFieldLimit = 1 << 30

// stdinFilesRecord is one request: the save `cohere --fix [--format] --stdin-filepath <Path>` would answer, run from
// WorkingDirectory with Text on its standard input.
type stdinFilesRecord struct {
	WorkingDirectory string
	Path             string
	Text             []byte
}

// stdinFilesAnswer is one response, for the record at the same place in the stream: what the single run would have
// exited with, printed on stdout and printed on stderr.
type stdinFilesAnswer struct {
	Status uint32
	Path   string
	Text   []byte
	Errors []byte
}

// errorStdinFilesTruncated is a stream that ends inside a record.
var errorStdinFilesTruncated = errors.New("the input ended inside a record")

// readStdinFilesMagic reads the opening of a request stream and refuses anything but this protocol's.
func readStdinFilesMagic(reader io.Reader) error {
	opening := make([]byte, len(stdinFilesMagic))
	if _, readError := io.ReadFull(reader, opening); readError != nil {
		return fmt.Errorf("--stdin-files input does not begin with its %d byte header: %w",
			len(stdinFilesMagic), readError)
	}
	if string(opening) != stdinFilesMagic {
		return fmt.Errorf("--stdin-files input begins with %q, and its header is %q, so this is another protocol or "+
			"another version of this one", opening, stdinFilesMagic)
	}
	return nil
}

// readStdinFilesField reads one length-prefixed field. clean is true only when the stream ended before the first byte
// of the length, which at a record boundary is the end of the input.
func readStdinFilesField(reader io.Reader) (field []byte, clean bool, readError error) {
	var length [8]byte
	if count, lengthError := io.ReadFull(reader, length[:]); lengthError != nil {
		if count == 0 && errors.Is(lengthError, io.EOF) {
			return nil, true, io.EOF
		}
		return nil, false, fmt.Errorf("%w, in a length", errorStdinFilesTruncated)
	}
	declared := binary.BigEndian.Uint64(length[:])
	if declared > stdinFilesFieldLimit {
		return nil, false, fmt.Errorf("a field declares %d bytes, over the limit of %d", declared, stdinFilesFieldLimit)
	}
	field = make([]byte, declared)
	if _, fieldError := io.ReadFull(reader, field); fieldError != nil {
		return nil, false, fmt.Errorf("%w, in a field of %d bytes", errorStdinFilesTruncated, declared)
	}
	return field, false, nil
}

// readStdinFilesRecord reads the next request. It returns io.EOF when the input ended at a record boundary, and any
// other error for a stream that is truncated or declares a field past the limit.
func readStdinFilesRecord(reader io.Reader) (stdinFilesRecord, error) {
	directory, clean, directoryError := readStdinFilesField(reader)
	if clean {
		return stdinFilesRecord{}, io.EOF
	}
	if directoryError != nil {
		return stdinFilesRecord{}, directoryError
	}
	path, _, pathError := readStdinFilesField(reader)
	if pathError != nil {
		return stdinFilesRecord{}, midRecord(pathError)
	}
	text, _, textError := readStdinFilesField(reader)
	if textError != nil {
		return stdinFilesRecord{}, midRecord(textError)
	}
	return stdinFilesRecord{WorkingDirectory: string(directory), Path: string(path), Text: text}, nil
}

// midRecord is the error for a field that ends the stream after a record's first: a clean end there is a truncation.
func midRecord(readError error) error {
	if errors.Is(readError, io.EOF) {
		return fmt.Errorf("%w, between a record's fields", errorStdinFilesTruncated)
	}
	return readError
}

// appendStdinFilesField is frame with one field after it: the field's length, then its bytes.
func appendStdinFilesField(frame []byte, field []byte) []byte {
	return append(binary.BigEndian.AppendUint64(frame, uint64(len(field))), field...)
}

// writeStdinFilesAnswer writes one response and flushes it, so a caller reading as it writes sees each answer as
// soon as every one before it is out.
func writeStdinFilesAnswer(writer *bufio.Writer, answer stdinFilesAnswer) error {
	status := binary.BigEndian.AppendUint32(nil, answer.Status)
	withPath := appendStdinFilesField(status, []byte(answer.Path))
	withText := appendStdinFilesField(withPath, answer.Text)
	frame := appendStdinFilesField(withText, answer.Errors)
	if _, writeError := writer.Write(frame); writeError != nil {
		return writeError
	}
	return writer.Flush()
}
