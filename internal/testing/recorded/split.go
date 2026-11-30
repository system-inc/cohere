package recorded

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
)

// PartLimit is the most bytes Split writes into one part, under the 50 KB every recorded file keeps to.
const PartLimit = 50_000

// lineLimit is the most compact bytes a container is written in on one line of a part before it is opened onto
// a line per member, so a part reads in review a record to a line, as the house's answers files do.
const lineLimit = 1000

// splitPartName is a part's file name under a split document's directory, its number in the one group.
var splitPartName = regexp.MustCompile(`^part_([1-9][0-9]*)\.json$`)

// splitPart is one part as Split writes it and Join reads it: its numbering, the path of the container it
// continues from the part before, and its slice of the document. Continues is absent from the first part and
// present on every later one, where an empty path is the document itself.
type splitPart struct {
	Part      int                `json:"part"`
	Parts     int                `json:"parts"`
	Continues *[]json.RawMessage `json:"continues,omitempty"`
	Value     json.RawMessage    `json:"value"`
}

// partRun is the pieces one part holds, from start up to end, and the path it continues from the part
// before, as the JSON array it writes.
type partRun struct {
	start     int
	end       int
	continues []byte
}

// Split cuts document, one JSON value, into parts of at most limit bytes that Join reads back as the same
// value. Each part holds a run of the document's members in order, under the objects and arrays that hold
// them, and names the container it continues from the part before, so a member is never cut in two unless it
// is itself too long for one line. The cut depends only on the document and limit, so the same document
// always splits into the same bytes.
//
// It stands beside the per-type parts the format goldens and the answers files use, where each part is an
// Answers or Inputs of its own and a record never outgrows a part. A generated oracle is one document of
// its own shape, and one record of it can be larger than a part (one design system's whole class order is
// megabytes), so the cut has to go inside records, and Join has to know which container each part goes on.
func Split(document []byte, limit int) ([][]byte, error) {
	var compact bytes.Buffer
	if compactError := json.Compact(&compact, document); compactError != nil {
		return nil, compactError
	}
	root, rest, parseError := parseNode(compact.Bytes())
	if parseError != nil {
		return nil, parseError
	}
	if len(rest) != 0 {
		return nil, errors.New("the document holds more than one JSON value")
	}
	root.open()
	pieces := []piece{{node: root}}
	if root.opened {
		pieces = root.pieces(nil, nil)
	}
	var runs []partRun
	for start := 0; start < len(pieces); {
		var continues []byte
		if start > 0 {
			continues = stepsJson(sharedSteps(pieces[start-1], pieces[start]))
		}
		// The estimate counts a comma after every member and a line for every container a member opens, and
		// the numbering at its widest, so it is never under the bytes the part is written in.
		size := 96 + len(continues) + pieceCost(pieces[start]) + openingCost(pieces[start], nil)
		end := start + 1
		for end < len(pieces) {
			next := size + pieceCost(pieces[end]) + openingCost(pieces[end], &pieces[end-1])
			if next > limit {
				break
			}
			size = next
			end++
		}
		runs = append(runs, partRun{start: start, end: end, continues: continues})
		start = end
	}
	parts := make([][]byte, len(runs))
	for index, run := range runs {
		var buffer bytes.Buffer
		fmt.Fprintf(&buffer, "{\n \"part\": %d,\n \"parts\": %d,\n", index+1, len(runs))
		if index > 0 {
			fmt.Fprintf(&buffer, " \"continues\": %s,\n", run.continues)
		}
		buffer.WriteString(" \"value\": ")
		prunedTree(root, pieces[run.start:run.end]).writeOpened(&buffer, 1)
		buffer.WriteString("\n}\n")
		if buffer.Len() > limit {
			return nil, fmt.Errorf(
				"the member at %s is too long for a part of %d bytes",
				stepsJson(pieces[run.start].steps),
				limit,
			)
		}
		parts[index] = buffer.Bytes()
	}
	return parts, nil
}

// pieceCost is the most bytes the member's own line takes: its indent, a space a level below the part's
// value, its key and the colon and space after it, its text, and a comma and newline.
func pieceCost(member piece) int {
	return len(member.steps) + 1 + stepLength(member.steps) + 2 + len(member.node.text) + 2
}

// openingCost is the most bytes the containers member opens take, the ones the previous member in its part
// does not already hold open: for each, a line opening it, indented, with its key, and a line closing it with
// a comma.
func openingCost(member piece, previous *piece) int {
	shared := 0
	if previous != nil {
		shared = sharedPrefix(containerSteps(previous.steps), containerSteps(member.steps))
	}
	cost := 0
	for depth := shared; depth < len(member.steps)-1; depth++ {
		cost += (depth + 2 + len(member.steps[depth]) + 4) + (depth + 2 + 3)
	}
	return cost
}

// containerSteps is the path to the container a member's path steps into last.
func containerSteps(steps [][]byte) [][]byte {
	return steps[:max(len(steps)-1, 0)]
}

// stepLength is the length of the last step, the most a member's key can add to its line.
func stepLength(steps [][]byte) int {
	if len(steps) == 0 {
		return 0
	}
	return len(steps[len(steps)-1])
}

// sharedPrefix is how many leading steps two paths have in common.
func sharedPrefix(left [][]byte, right [][]byte) int {
	shared := 0
	for shared < len(left) && shared < len(right) && bytes.Equal(left[shared], right[shared]) {
		shared++
	}
	return shared
}

// sharedSteps is the path to the deepest container holding both members: the one a part starting at next
// continues from the part ending at previous.
func sharedSteps(previous piece, next piece) [][]byte {
	return containerSteps(next.steps)[:sharedPrefix(containerSteps(previous.steps), containerSteps(next.steps))]
}

// stepsJson is a path written as the JSON array a part's continues holds.
func stepsJson(steps [][]byte) []byte {
	return append(append([]byte{'['}, bytes.Join(steps, []byte{','})...), ']')
}

// prunedTree is the document cut down to pieces: each container above them that they need, and the pieces
// themselves.
func prunedTree(root *node, pieces []piece) *node {
	if !root.opened {
		return root
	}
	pruned := &node{kind: root.kind, opened: true}
	for _, member := range pieces {
		container := pruned
		for depth, ancestor := range member.ancestors {
			step := member.steps[depth]
			last := len(container.children) - 1
			if last >= 0 && bytes.Equal(container.steps[last], step) {
				container = container.children[last]
				continue
			}
			copied := &node{kind: ancestor.kind, opened: true}
			container.appendMember(step, copied)
			container = copied
		}
		container.appendMember(member.steps[len(member.steps)-1], member.node)
	}
	return pruned
}

// Join is the one JSON value Split cut into the parts under directory, as compact JSON, byte for byte what
// json.Compact writes of the document Split was given. The parts are part_<n>.json, found and numbered by
// Parts, so a part missing, a stray part or a compressed one fails as it fails every split set; on top of that,
// each part must continue the container the part before it ended in.
func Join(directory string) ([]byte, error) {
	paths, partsError := Parts(directory, "part_")
	if partsError != nil {
		return nil, partsError
	}
	var root *node
	for index, path := range paths {
		part, readJsonError := ReadJson[splitPart](path)
		if readJsonError != nil {
			return nil, readJsonError
		}
		var compact bytes.Buffer
		if compactError := json.Compact(&compact, part.Value); compactError != nil {
			return nil, fmt.Errorf("%s: %w", path, compactError)
		}
		value, rest, parseError := parseNode(compact.Bytes())
		if parseError != nil {
			return nil, fmt.Errorf("%s: %w", path, parseError)
		}
		if len(rest) != 0 {
			return nil, fmt.Errorf("%s holds more than one value", path)
		}
		if index == 0 {
			if part.Continues != nil {
				return nil, fmt.Errorf("%s is the first part, and says it continues another", path)
			}
			root = value
			continue
		}
		if part.Continues == nil {
			return nil, fmt.Errorf("%s does not say where it continues %s", path, paths[index-1])
		}
		if mergeError := root.merge(value, *part.Continues, nil); mergeError != nil {
			return nil, fmt.Errorf("%s does not continue %s: %w", path, paths[index-1], mergeError)
		}
	}
	var buffer bytes.Buffer
	root.writeCompact(&buffer)
	return buffer.Bytes(), nil
}

// WriteParts writes parts, as Split cut them, into directory as part_1.json and on, and removes each part a
// longer split left there past them, so the directory holds what Join reads and nothing older.
func WriteParts(directory string, parts [][]byte) error {
	if makeError := os.MkdirAll(directory, 0o755); makeError != nil {
		return makeError
	}
	for index, part := range parts {
		path := filepath.Join(directory, fmt.Sprintf("part_%d.json", index+1))
		if writeError := os.WriteFile(path, part, 0o644); writeError != nil {
			return writeError
		}
	}
	past, pastError := partsPast(directory, len(parts))
	if pastError != nil {
		return pastError
	}
	for _, path := range past {
		if removeError := os.Remove(path); removeError != nil {
			return removeError
		}
	}
	return nil
}

// CheckParts says whether directory holds parts exactly, as WriteParts would write them: every part's bytes,
// and no part past them. The first part that differs is named.
func CheckParts(directory string, parts [][]byte) error {
	for index, part := range parts {
		path := filepath.Join(directory, fmt.Sprintf("part_%d.json", index+1))
		committed, readError := os.ReadFile(path)
		if readError != nil {
			return readError
		}
		if !bytes.Equal(committed, part) {
			return fmt.Errorf("%s is not what the document splits into now", path)
		}
	}
	past, pastError := partsPast(directory, len(parts))
	if pastError != nil {
		return pastError
	}
	if len(past) > 0 {
		return fmt.Errorf("%s is past the %d parts the document splits into now", past[0], len(parts))
	}
	return nil
}

// partsPast is the path of every part in directory numbered past count.
func partsPast(directory string, count int) ([]string, error) {
	entries, readDirectoryError := os.ReadDir(directory)
	if readDirectoryError != nil {
		return nil, readDirectoryError
	}
	var past []string
	for _, entry := range entries {
		match := splitPartName.FindStringSubmatch(entry.Name())
		if match == nil {
			continue
		}
		// Ignored: the pattern admits only digits, so the number always parses.
		if number, _ := strconv.Atoi(match[1]); number > count {
			past = append(past, filepath.Join(directory, entry.Name()))
		}
	}
	return past, nil
}
