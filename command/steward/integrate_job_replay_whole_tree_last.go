package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
)

// Why a keyed whole tree reader runs (#xqz5c5p): its key moved, and the line that says it runs names which part of
// the key moved since its last pass, read against the inputs that pass was kept under. Every job until now said only
// "no pass at key", so a reader that ran on every job (eight of them, 3 to 9 minutes beside the tests, from J-8tc8773
// on) never said whether its binary, the tree's names or what it judges was the cause.

// wholeTreeLastStep is the replay store's step a reader's last kept pass is named under: one file a reader and run,
// holding the key of its newest pass, which the store's own record at that key holds the inputs of.
const wholeTreeLastStep = "whole-tree-last"

// wholeTreeKeyParts are the parts a whole tree key's inputs are made of (wholeTreeKey), each by the words its input
// line begins with, longest first where one begins another. A line that begins with none is named by its first word,
// and TestEveryInputOfAWholeTreeKeyIsAPartItNames holds every line wholeTreeKey writes to one of these.
var wholeTreeKeyParts = []string{
	"reader",
	"binary",
	"run",
	"names",
	"root shape",
	"host os",
	"proof version",
	"contents",
	"go headers version",
	"verdict store",
	"go toolchain",
	"go settings",
	"go variables",
	"git version",
	"git digest",
	"git script",
	"cc name",
	"cc digest",
	"cc script",
	"cc linker",
	"cc dsymutil",
	"cc strip",
	"cc sdk version",
	"cc sdk build",
	"repository object format",
	"repository exclude",
}

// wholeTreeKeyEnvironment is an environment input's line, which is named by its variable: each variable a reader
// declares is a part of its own.
var wholeTreeKeyEnvironment = regexp.MustCompile(`^environment ([^=]*)=`)

// wholeTreeKeyPart is the part input is a line of: the variable's, for an environment input, else the part its line
// begins with, else its first word.
func wholeTreeKeyPart(input string) string {
	if match := wholeTreeKeyEnvironment.FindStringSubmatch(input); match != nil {
		return "environment " + match[1]
	}
	for _, part := range wholeTreeKeyParts {
		if input == part || strings.HasPrefix(input, part+" ") {
			return part
		}
	}
	return replayInputPart(input)
}

// keyInputsMoved is each part, as partOf names an input's, whose inputs differ between previous and current, a pass's
// key's and this one's, in the order current holds them and then any only previous held. A file count moved with
// contents or the Go headers is said beside it, as `contents (812 files, was 813)`.
func keyInputsMoved(previous []string, current []string, partOf func(input string) string) []string {
	linesOf := func(inputs []string) map[string][]string {
		parts := map[string][]string{}
		for _, input := range inputs {
			part := partOf(input)
			parts[part] = append(parts[part], input)
		}
		return parts
	}
	was, now := linesOf(previous), linesOf(current)
	order := []string{}
	for _, inputs := range [][]string{current, previous} {
		for _, input := range inputs {
			if part := partOf(input); !slices.Contains(order, part) {
				order = append(order, part)
			}
		}
	}
	moved := []string{}
	for _, part := range order {
		if slices.Equal(was[part], now[part]) {
			continue
		}
		said := part
		before, after := wholeTreeFileCount(was[part]), wholeTreeFileCount(now[part])
		if before != after && before != "" && after != "" {
			said += " (" + after + ", was " + strings.TrimSuffix(before, " files") + ")"
		}
		moved = append(moved, said)
	}
	return moved
}

// wholeTreeFileCountPattern is the count a contents or Go headers input ends with.
var wholeTreeFileCountPattern = regexp.MustCompile(`, ([0-9]+ files)$`)

// wholeTreeFileCount is the count of files the one input of lines ends with, empty for any other.
func wholeTreeFileCount(lines []string) string {
	if len(lines) != 1 {
		return ""
	}
	if match := wholeTreeFileCountPattern.FindStringSubmatch(lines[0]); match != nil {
		return match[1]
	}
	return ""
}

// wholeTreeLastName is the name a reader's run's last pass is kept under: its directory, its separators made dashes
// so the name is one file, and for a -race run its token's sha256, since a reader's -race runs are one a token.
func wholeTreeLastName(each dueWholeTreeReader) string {
	name := strings.ReplaceAll(each.reader.Directory, "/", "-")
	if !each.race {
		return name
	}
	token := sha256.Sum256([]byte(each.token))
	return name + "-race-" + hex.EncodeToString(token[:])[:16]
}

// keepWholeTreeLast names key as each's last pass, so the next job that misses can say what moved since.
func (store integrateJobReplay) keepWholeTreeLast(each dueWholeTreeReader) error {
	if store.directory == "" {
		return fmt.Errorf("the replay store keeps no last pass of %s", each.reader.Directory)
	}
	return writeReplayRecord(store.recordPath(wholeTreeLastStep, wholeTreeLastName(each)), each.key+"\n")
}

// wholeTreeMissed is what follows `no pass at key ...` on the line saying each runs: the parts its key moved in since
// its last pass, read from that pass's record, or why there is none to read.
func (store integrateJobReplay) wholeTreeMissed(each dueWholeTreeReader) string {
	if store.directory == "" {
		return "; no replay store, so no pass of it to compare"
	}
	return store.movedSinceLastPass(store.recordPath(wholeTreeLastStep, wholeTreeLastName(each)), wholeTreeStep,
		each.inputs, wholeTreeKeyPart)
}

// replayMovedShown is how many moved parts a miss names before it counts the rest.
const replayMovedShown = 12

// movedSinceLastPass is what follows `no pass at key ...` on a line saying a run misses: the parts, as partOf names
// them, inputs moved in since the pass the file last names, read from that pass's record under step, or why there is
// none to read. It is the last pass recorded, never main's parent's, which the store doesn't know.
func (store integrateJobReplay) movedSinceLastPass(
	last string,
	step string,
	inputs []string,
	partOf func(input string) string,
) string {
	lastContents, readError := os.ReadFile(last)
	if readError != nil {
		return "; no pass of it kept to compare"
	}
	key := strings.TrimSpace(string(lastContents))
	if !replayKeyPattern.MatchString(key) {
		return fmt.Sprintf("; its last pass is named by %q, no key", key)
	}
	contents, recordError := os.ReadFile(store.recordPath(step, key))
	if recordError != nil {
		return fmt.Sprintf("; its last pass, key %s, is no longer kept", key[:min(12, len(key))])
	}
	lines := strings.Split(strings.TrimSuffix(string(contents), "\n"), "\n")
	if len(lines) < 2 {
		return fmt.Sprintf("; its last pass, key %s, holds no inputs", key[:min(12, len(key))])
	}
	by := strings.TrimPrefix(lines[1], "recorded by ")
	moved := keyInputsMoved(lines[2:], inputs, partOf)
	if len(moved) == 0 {
		return fmt.Sprintf("; its inputs are its last pass's (key %s, %s), whose key is another", key[:min(12,
			len(key))], by)
	}
	if len(moved) > replayMovedShown {
		moved = append(moved[:replayMovedShown], fmt.Sprintf("and %d more", len(moved)-replayMovedShown))
	}
	return fmt.Sprintf("; moved since its last pass (key %s, %s): %s", key[:min(12, len(key))], by,
		strings.Join(moved, ", "))
}

// passKeptOfBinary is the key of each's run's last kept pass (keepWholeTreeLast) when that pass's key held each's
// binary, and whether it did. A pass of the binary older than the last isn't looked for, so a replay it alone would
// prove is refused, the side a miss errs on.
func (store integrateJobReplay) passKeptOfBinary(each dueWholeTreeReader) (string, bool) {
	if store.directory == "" {
		return "", false
	}
	last, readError := os.ReadFile(store.recordPath(wholeTreeLastStep, wholeTreeLastName(each)))
	if readError != nil {
		return "", false
	}
	key := strings.TrimSpace(string(last))
	if !replayKeyPattern.MatchString(key) {
		return "", false
	}
	contents, recordError := os.ReadFile(store.recordPath(wholeTreeStep, key))
	if recordError != nil {
		return "", false
	}
	// A record is what was said, who recorded it, then the inputs its key read, one a line (record).
	lines := strings.Split(strings.TrimSuffix(string(contents), "\n"), "\n")
	if len(lines) < 3 || !slices.Contains(lines[2:], "binary "+each.binary) {
		return "", false
	}
	return key, true
}
