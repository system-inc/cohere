package recorded

import (
	"bytes"
	"fmt"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
)

// textPartsLimit is a part size a few lines long, so the text below splits into several parts.
const textPartsLimit = 64

// splitText is a text of short lines of different lengths, with no line end after its last line, as a recorded
// file may lack one.
func splitText() []byte {
	var text bytes.Buffer
	for line := range 40 {
		fmt.Fprintf(&text, "line %d %s\n", line, strings.Repeat("x", line%7))
	}
	text.WriteString("the last line, with no line end")
	return text.Bytes()
}

// partsFiles are parts as files under directory in an fs.FS, part_1.txt and on.
func partsFiles(directory string, parts [][]byte) fstest.MapFS {
	files := fstest.MapFS{}
	for index, part := range parts {
		files[fmt.Sprintf("%s/part_%d.txt", directory, index+1)] = &fstest.MapFile{Data: part}
	}
	return files
}

// A text splits into parts each at most the limit and ending at a line's end but the last, and the parts join back
// to the same bytes; the same text always splits alike.
func TestSplitTextJoinsBackToTheSameBytes(test *testing.T) {
	test.Parallel()
	text := splitText()
	parts, splitError := SplitText(text, textPartsLimit)
	if splitError != nil {
		test.Fatal(splitError)
	}
	if len(parts) < 3 {
		test.Fatalf("the text split into %d parts, want several", len(parts))
	}
	for index, part := range parts {
		if len(part) > textPartsLimit {
			test.Errorf("part %d is %d bytes, past the limit of %d", index+1, len(part), textPartsLimit)
		}
		if index < len(parts)-1 && !bytes.HasSuffix(part, []byte("\n")) {
			test.Errorf("part %d ends inside a line: %q", index+1, part)
		}
	}
	joined, joinError := JoinText(partsFiles("text.parts", parts), "text.parts")
	if joinError != nil {
		test.Fatal(joinError)
	}
	if !bytes.Equal(joined, text) {
		test.Fatalf("the parts joined to %q, want the text back", joined)
	}
	again, splitAgainError := SplitText(text, textPartsLimit)
	if splitAgainError != nil || len(again) != len(parts) {
		test.Fatalf("splitting again gave %d parts and %v, want the same %d", len(again), splitAgainError, len(parts))
	}
}

// A line longer than a part cannot be split, and says where it starts.
func TestSplitTextRefusesALineLongerThanAPart(test *testing.T) {
	test.Parallel()
	_, splitError := SplitText([]byte("short\n"+strings.Repeat("y", textPartsLimit+1)+"\n"), textPartsLimit)
	if splitError == nil || !strings.Contains(splitError.Error(), "the line at byte 6") {
		test.Fatalf("got %v, want the long line refused, named by its start", splitError)
	}
}

// Parts that are not exactly part_1.txt to part_<n>.txt fail to join: one missing, the last one too, one numbered
// past the count, and a stray file beside them.
func TestJoinTextRefusesPartsThatAreNotWhole(test *testing.T) {
	test.Parallel()
	parts, splitError := SplitText(splitText(), textPartsLimit)
	if splitError != nil {
		test.Fatal(splitError)
	}
	last := len(parts)
	for _, planted := range []struct {
		name   string
		edit   func(files fstest.MapFS)
		saying string
	}{
		{name: "a part missing", edit: func(files fstest.MapFS) { delete(files, "text.parts/part_2.txt") },
			saying: "and part_2.txt is not one"},
		{name: "the last part missing, the rest renumbered past it", edit: func(files fstest.MapFS) {
			files[fmt.Sprintf("text.parts/part_%d.txt", last+1)] = files[fmt.Sprintf("text.parts/part_%d.txt", last)]
			delete(files, fmt.Sprintf("text.parts/part_%d.txt", last))
		}, saying: fmt.Sprintf("and part_%d.txt is not one", last)},
		{name: "a stray file", edit: func(files fstest.MapFS) {
			files["text.parts/notes.md"] = &fstest.MapFile{Data: []byte("stray\n")}
		}, saying: "holds notes.md, which is no part_<n>.txt"},
		{name: "no parts at all", edit: func(files fstest.MapFS) {
			for name := range files {
				delete(files, name)
			}
			files["text.parts"] = &fstest.MapFile{Mode: fs.ModeDir | 0o755}
		}, saying: "holds no part_*.txt"},
	} {
		test.Run(planted.name, func(test *testing.T) {
			test.Parallel()
			files := partsFiles("text.parts", parts)
			planted.edit(files)
			_, joinError := JoinText(files, "text.parts")
			if joinError == nil || !strings.Contains(joinError.Error(), planted.saying) {
				test.Fatalf("got %v, want an error saying %q", joinError, planted.saying)
			}
		})
	}
}
