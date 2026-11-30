package recorded

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// splitLimit is a part size small enough that the document below splits inside its records, two levels
// down, and large enough for any one line of it.
const splitLimit = 4000

// splitDocument is a document shaped as a generator writes one: scalars, a long array of records, a record
// whose own array is longer than a part, an object past a line, and strings and keys holding escapes, which
// must come back as written.
func splitDocument(test *testing.T) []byte {
	test.Helper()
	type record struct {
		Name    string   `json:"name"`
		Order   []int    `json:"order"`
		Members []string `json:"members,omitempty"`
	}
	records := make([]record, 120)
	for index := range records {
		records[index] = record{Name: fmt.Sprintf("case-%d", index), Order: []int{index, index * 7, -index}}
	}
	for member := range 400 {
		records[60].Members = append(records[60].Members, fmt.Sprintf("member %d of a long record", member))
	}
	keys := map[string]string{}
	for index := range 80 {
		keys[fmt.Sprintf("--color-%d", index)] = fmt.Sprintf("oklch(%d%% 0.1 20)", index)
	}
	document, marshalError := json.MarshalIndent(map[string]any{
		"version": "4.3.3",
		"counts":  map[string]int{"cases": len(records)},
		"cases":   records,
		"keys":    keys,
		"empty":   []int{},
	}, "", "  ")
	if marshalError != nil {
		test.Fatal(marshalError)
	}
	// Escapes encoding/json would not write itself, an escaped letter in a key and an escaped slash and
	// accent in a value, to see that the text of each comes back as written.
	escaped := strings.NewReplacer("!", `\`).Replace(`"ver!u0073ion !"quoted!"": "a!/b !u00e9 <",` + "\n  ")
	return bytes.Replace(document, []byte(`"version"`), []byte(escaped+`"version"`), 1)
}

// writtenSplit is document split under splitLimit and written into a fresh directory.
func writtenSplit(test *testing.T, document []byte) (string, [][]byte) {
	test.Helper()
	parts := splitParts(test, document)
	directory := filepath.Join(test.TempDir(), "fixture")
	if writeError := WriteParts(directory, parts); writeError != nil {
		test.Fatal(writeError)
	}
	return directory, parts
}

func TestJoinGivesBackWhatSplitCut(test *testing.T) {
	test.Parallel()
	document := splitDocument(test)
	directory, parts := writtenSplit(test, document)
	if len(parts) < 3 {
		test.Fatalf("the document split into %d parts, too few to cut inside a record", len(parts))
	}
	deepest := 0
	for index, part := range parts {
		if len(part) > splitLimit {
			test.Errorf("part %d is %d bytes, over %d", index+1, len(part), splitLimit)
		}
		var read splitPart
		if unmarshalError := json.Unmarshal(part, &read); unmarshalError != nil {
			test.Fatalf("part %d: %v", index+1, unmarshalError)
		}
		if read.Continues != nil {
			deepest = max(deepest, len(*read.Continues))
		}
	}
	// ["cases",60,"members"]: a part starts inside the long record's own array.
	if deepest < 3 {
		test.Errorf("no part continues deeper than %d steps, so no part starts inside a record", deepest)
	}
	joined, joinError := Join(directory)
	if joinError != nil {
		test.Fatal(joinError)
	}
	var want bytes.Buffer
	if compactError := json.Compact(&want, document); compactError != nil {
		test.Fatal(compactError)
	}
	if !bytes.Equal(joined, want.Bytes()) {
		test.Errorf("joined is not the document compacted:\n%s\nwant\n%s", joined, want.Bytes())
	}
	if checkError := CheckParts(directory, splitParts(test, document)); checkError != nil {
		test.Errorf("the same document split again differs: %v", checkError)
	}
}

// A document within one line is one part, its value written whole.
func TestASmallDocumentIsOnePart(test *testing.T) {
	test.Parallel()
	directory, parts := writtenSplit(test, []byte(`{"a": [1, 2], "b": "c"}`))
	if len(parts) != 1 || !strings.Contains(string(parts[0]), `"value": {"a":[1,2],"b":"c"}`) {
		test.Fatalf("got %q", parts)
	}
	joined, joinError := Join(directory)
	if joinError != nil || string(joined) != `{"a":[1,2],"b":"c"}` {
		test.Errorf("got %s, %v", joined, joinError)
	}
}

func TestSplitRefusesAMemberLongerThanAPart(test *testing.T) {
	test.Parallel()
	document := fmt.Sprintf(`{"short": 1, "long": [%q, 2]}`, strings.Repeat("x", splitLimit))
	if _, splitError := Split([]byte(document), splitLimit); splitError == nil ||
		!strings.Contains(splitError.Error(), `["long",0] is too long`) {
		test.Errorf("want the long string named, got %v", splitError)
	}
}

// TestJoinRefusesPartsThatDoNotAddUp: a part lost, a part past the count and a compressed part fail as Parts
// fails them, and a part that does not continue where the one before ended fails by the file's name.
func TestJoinRefusesPartsThatDoNotAddUp(test *testing.T) {
	test.Parallel()
	document := splitDocument(test)
	count := len(splitParts(test, document))
	for name, testCase := range map[string]struct {
		plant func(directory string, parts [][]byte)
		want  string
	}{
		"a part missing": {
			func(directory string, parts [][]byte) {
				if removeError := os.Remove(filepath.Join(directory, "part_2.json")); removeError != nil {
					test.Fatal(removeError)
				}
			},
			fmt.Sprintf("holds %d part_*.json files, and ", count-1),
		},
		"the last part missing": {
			func(directory string, parts [][]byte) {
				last := filepath.Join(directory, fmt.Sprintf("part_%d.json", len(parts)))
				if removeError := os.Remove(last); removeError != nil {
					test.Fatal(removeError)
				}
			},
			fmt.Sprintf("part_1.json says it is part 1 of %d, and it is part 1 of the %d on disk", count, count-1),
		},
		"a part past the count": {
			func(directory string, parts [][]byte) {
				stray := filepath.Join(directory, fmt.Sprintf("part_%d.json", len(parts)+1))
				if writeError := os.WriteFile(stray, parts[0], 0o644); writeError != nil {
					test.Fatal(writeError)
				}
			},
			fmt.Sprintf("part_1.json says it is part 1 of %d, and it is part 1 of the %d on disk", count, count+1),
		},
		"a compressed file": {
			func(directory string, parts [][]byte) {
				path := filepath.Join(directory, "part_1.json.gz")
				if writeError := os.WriteFile(path, gzipped(test, "{}"), 0o644); writeError != nil {
					test.Fatal(writeError)
				}
			},
			"part_1.json.gz is compressed",
		},
		"a part continuing elsewhere": {
			func(directory string, parts [][]byte) {
				path := filepath.Join(directory, "part_2.json")
				edited := bytes.Replace(parts[1], []byte(`"continues": ["cases"`), []byte(`"continues": ["keys"`), 1)
				if bytes.Equal(edited, parts[1]) {
					test.Fatal("part_2.json does not continue cases, so the plant changes nothing")
				}
				if writeError := os.WriteFile(path, edited, 0o644); writeError != nil {
					test.Fatal(writeError)
				}
			},
			"part_2.json does not continue",
		},
		"the first part continuing": {
			func(directory string, parts [][]byte) {
				path := filepath.Join(directory, "part_1.json")
				edited := bytes.Replace(parts[0], []byte(`"value"`), []byte(`"continues": [], "value"`), 1)
				if writeError := os.WriteFile(path, edited, 0o644); writeError != nil {
					test.Fatal(writeError)
				}
			},
			"part_1.json is the first part, and says it continues another",
		},
	} {
		directory, parts := writtenSplit(test, document)
		// The control: the parts as written join, so what fails below is the plant.
		if _, joinError := Join(directory); joinError != nil {
			test.Fatalf("%s: the parts before the plant were refused: %v", name, joinError)
		}
		testCase.plant(directory, parts)
		if _, joinError := Join(directory); joinError == nil || !strings.Contains(joinError.Error(), testCase.want) {
			test.Errorf("%s: want an error naming %q, got %v", name, testCase.want, joinError)
		}
	}
}

// splitParts is document split under splitLimit.
func splitParts(test *testing.T, document []byte) [][]byte {
	test.Helper()
	parts, splitError := Split(document, splitLimit)
	if splitError != nil {
		test.Fatal(splitError)
	}
	return parts
}

// CheckParts names the part that changed and a part past the split; WriteParts leaves no part of a longer
// split behind.
func TestCheckPartsNamesWhatDiffersAndWritePartsLeavesNothingOlder(test *testing.T) {
	test.Parallel()
	document := splitDocument(test)
	directory, parts := writtenSplit(test, document)
	edited := filepath.Join(directory, "part_2.json")
	if writeError := os.WriteFile(edited, append(append([]byte{}, parts[1]...), ' '), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	if checkError := CheckParts(directory, parts); checkError == nil ||
		!strings.Contains(checkError.Error(), "part_2.json is not what the document splits into now") {
		test.Errorf("an edited part read as %v", checkError)
	}
	shorter, splitError := Split([]byte(`{"a": 1}`), splitLimit)
	if splitError != nil {
		test.Fatal(splitError)
	}
	if checkError := CheckParts(directory, shorter); checkError == nil ||
		!strings.Contains(checkError.Error(), "is not what the document splits into now") {
		test.Errorf("a shorter split read as %v", checkError)
	}
	if writeError := WriteParts(directory, shorter); writeError != nil {
		test.Fatal(writeError)
	}
	if checkError := CheckParts(directory, shorter); checkError != nil {
		test.Errorf("the shorter split, written, reads as %v", checkError)
	}
	if _, statError := os.Stat(filepath.Join(directory, "part_2.json")); !os.IsNotExist(statError) {
		test.Errorf("part_2.json of the longer split is still there: %v", statError)
	}
	stray := filepath.Join(directory, "part_2.json")
	if writeError := os.WriteFile(stray, parts[1], 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	if checkError := CheckParts(directory, shorter); checkError == nil ||
		!strings.Contains(checkError.Error(), "part_2.json is past the 1 parts") {
		test.Errorf("a part past the split read as %v", checkError)
	}
}
