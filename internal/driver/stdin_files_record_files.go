package driver

import (
	"io"
	"os"
)

// stdinFilesRecordFiles are the three files one record's run is handed in place of the process's standard streams: its
// text to read, and a file each for what it prints and says. They are the record's own, named under the temporary
// directory and removed when it is answered.
type stdinFilesRecordFiles struct {
	input  *os.File
	output *os.File
	errors *os.File
}

func newStdinFilesRecordFiles(directory string, text []byte) (*stdinFilesRecordFiles, error) {
	files := &stdinFilesRecordFiles{}
	var makeError error
	for _, target := range []**os.File{&files.input, &files.output, &files.errors} {
		made, createError := os.CreateTemp(directory, "cohere-stdin-files-*")
		if createError != nil {
			makeError = createError
			break
		}
		*target = made
	}
	if makeError == nil {
		if _, writeError := files.input.Write(text); writeError != nil {
			makeError = writeError
		} else if _, seekError := files.input.Seek(0, io.SeekStart); seekError != nil {
			makeError = seekError
		}
	}
	if makeError != nil {
		files.remove()
		return nil, makeError
	}
	return files, nil
}

// read is what the record's run printed and said, from the start of each file.
func (files *stdinFilesRecordFiles) read() ([]byte, []byte, error) {
	var contents [2][]byte
	for index, source := range []*os.File{files.output, files.errors} {
		if _, seekError := source.Seek(0, io.SeekStart); seekError != nil {
			return nil, nil, seekError
		}
		read, readError := io.ReadAll(source)
		if readError != nil {
			return nil, nil, readError
		}
		contents[index] = read
	}
	return contents[0], contents[1], nil
}

// remove closes and deletes each file that was made, by name, one at a time.
func (files *stdinFilesRecordFiles) remove() {
	for _, made := range []*os.File{files.input, files.output, files.errors} {
		if made != nil {
			// Ignored: closing a file this record is done with has nothing left to lose.
			_ = made.Close()
			// Ignored: a temporary file left in the machine's temporary directory harms nothing, and the record's
			// answer is already made.
			_ = os.Remove(made.Name())
		}
	}
}
