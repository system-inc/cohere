package tsconfig_paths

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/microsoft/TypeScript/tsc/shim/vfs"
)

// changingFile is a disk whose one file holds each of texts in turn, a read of it at a time.
type changingFile struct {
	vfs.FS
	texts []string
}

func (file *changingFile) ReadFile(tspath.RootedFilePath) (string, bool) {
	text := file.texts[0]
	file.texts = file.texts[1:]
	return text, true
}

// A file the parse reads twice with one text is known by it, and one whose text changed between is marked as moved, so
// a mapping gives it no digest and the memo doesn't keep the mapping.
func TestAFileThatChangesUnderTheParseIsMarked(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		texts []string
		moved bool
	}{
		"the same text":  {[]string{"{}", "{}"}, false},
		"another text":   {[]string{"{}", "{ }"}, true},
		"and back again": {[]string{"{}", "{ }", "{}"}, true},
	} {
		read := &unlistedFileSystem{FS: &changingFile{texts: row.texts}, texts: map[string]string{},
			moved: map[string]bool{}}
		for range len(row.texts) {
			read.ReadFile("/project/tsconfig.json")
		}
		if read.moved["/project/tsconfig.json"] != row.moved || read.texts["/project/tsconfig.json"] != "{}" &&
			!row.moved {
			test.Errorf("%s: moved is %v, want %v", name, read.moved["/project/tsconfig.json"], row.moved)
		}
	}
}
