package tsconfig_paths

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/microsoft/TypeScript/tsc/shim/vfs"
)

// missing stands for a read that finds no file.
const missing = "missing"

// changingFile is a disk whose one file holds each of texts in turn, a read of it at a time.
type changingFile struct {
	vfs.FS
	texts []string
}

func (file *changingFile) ReadFile(tspath.RootedFilePath) (string, bool) {
	text := file.texts[0]
	file.texts = file.texts[1:]
	return text, text != missing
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
		"gone":           {[]string{"{}", missing}, true},
		"there at last":  {[]string{missing, "{}"}, true},
		"never there":    {[]string{missing, missing}, false},
	} {
		read := &unlistedFileSystem{FS: &changingFile{texts: row.texts}, texts: map[string]string{},
			absent: map[string]bool{}, moved: map[string]bool{}}
		for range len(row.texts) {
			read.ReadFile("/project/tsconfig.json")
		}
		if read.moved["/project/tsconfig.json"] != row.moved {
			test.Errorf("%s: moved is %v, want %v", name, read.moved["/project/tsconfig.json"], row.moved)
		}
	}
}

// A file is absent only when the parse asked for it by that path and found nothing. One read under another spelling is
// there, so it is known by neither a digest nor its absence, and no key is taken from it.
func TestAFileIsAbsentOnlyWhereTheParseLooked(test *testing.T) {
	test.Parallel()
	read := &unlistedFileSystem{FS: &changingFile{texts: []string{"{}", missing}}, texts: map[string]string{},
		absent: map[string]bool{}, moved: map[string]bool{}}
	read.ReadFile("/project/linked/base.json")
	read.ReadFile("/project/generated.json")
	digests, absent := read.answersFor([]string{"/project/linked/base.json", "/project/generated.json",
		"/project/real/base.json"})
	if _, isKnown := digests["/project/linked/base.json"]; !isKnown || len(digests) != 1 {
		test.Errorf("the digests are %v, want the one file read", digests)
	}
	if !absent["/project/generated.json"] || len(absent) != 1 {
		test.Errorf("absent are %v, want the one file asked for and not there", absent)
	}
}
