package recorded_reads

import (
	"bytes"
	"crypto/sha256"
	"slices"
	"strconv"
	"strings"
)

// verdictReads follows what a verdict reads to where it is compared. A read made while a line is written is told by a
// mark in the line's own text (finish), which goes wherever the text goes: into a longer line, a list, or nowhere. A
// digest holds the marks of the parts it is made of, and those of each digest among them, and what it holds counts once
// the verdict has compared the digest (compare). So a line that is written and dropped compares nothing, whatever was
// read to write it, and neither does a digest no one compares.
//
// The mark of the same reads is the same text on both sides of a verdict, whose lines are written of the same types
// here, so marking them makes no two digests differ. A verdict runs on one goroutine, so none of it is under a lock.
type verdictReads struct {
	// isPassing is set as a function that writes calls itself to be heard, so the call within it is passed over.
	isPassing bool

	// frames are the lines being written, the innermost last, each the reads made for it by number.
	frames []map[int]bool

	// keys are the reads told of so far, by number, and numbers each one's.
	keys    []readKey
	numbers map[readKey]int

	// marked are the reads each mark stands for, and marks each mark's number by the reads', written in order.
	marked [][]int
	marks  map[string]int

	// digests are what each digest made was made of, by its bytes.
	digests map[string]digestReads

	// compared are the reads a verdict compared, and seen the digests already followed.
	compared map[readKey][]uintptr
	seen     map[string]bool
}

// digestReads is what one digest was made of: marks, by number, and other digests, by their bytes.
type digestReads struct {
	marks   []int
	digests []string
}

// The ends of a mark in a line's text: a zero byte, which no line of a type holds, then its number, then another.
const (
	markStart = "\x00reads "
	markEnd   = "\x00"
)

// newVerdictReads is a verdict's reads before it makes any.
func newVerdictReads() *verdictReads {
	return &verdictReads{numbers: map[readKey]int{}, marks: map[string]int{}, digests: map[string]digestReads{},
		compared: map[readKey][]uintptr{}, seen: map[string]bool{}}
}

// entering reports whether a function that writes a line, or makes a digest, was called to be heard, so it calls itself
// again within: true for the outer call and false for the inner.
func (verdict *verdictReads) entering() bool {
	verdict.isPassing = !verdict.isPassing
	return verdict.isPassing
}

// start starts a line.
func (verdict *verdictReads) start() {
	verdict.frames = append(verdict.frames, map[int]bool{})
}

// finish ends the innermost line and returns the mark of what was read for it, empty for nothing. What was read for a
// line within it is told by that line's own mark, in its text.
func (verdict *verdictReads) finish() string {
	last := len(verdict.frames) - 1
	reads := verdict.frames[last]
	verdict.frames = verdict.frames[:last]
	return verdict.mark(reads)
}

// mark is the mark of reads, by number.
func (verdict *verdictReads) mark(reads map[int]bool) string {
	if len(reads) == 0 {
		return ""
	}
	var ordered []int
	for number := range reads {
		ordered = append(ordered, number)
	}
	slices.Sort(ordered)
	var written strings.Builder
	for _, number := range ordered {
		written.WriteString(strconv.Itoa(number) + " ")
	}
	number, isKnown := verdict.marks[written.String()]
	if !isKnown {
		number = len(verdict.marked)
		verdict.marks[written.String()] = number
		verdict.marked = append(verdict.marked, ordered)
	}
	return markStart + strconv.Itoa(number) + markEnd
}

// numberOf is key's number.
func (verdict *verdictReads) numberOf(key readKey) int {
	number, isKnown := verdict.numbers[key]
	if !isKnown {
		number = len(verdict.keys)
		verdict.numbers[key] = number
		verdict.keys = append(verdict.keys, key)
	}
	return number
}

// markOf is the mark of one read alone, for a list no line of its own says is whole.
func (verdict *verdictReads) markOf(key readKey) string {
	return verdict.mark(map[int]bool{verdict.numberOf(key): true})
}

// add tells of a read of key for the innermost line. One made for no line is a read the verdict makes on the way.
func (verdict *verdictReads) add(key readKey) {
	if len(verdict.frames) > 0 {
		verdict.frames[len(verdict.frames)-1][verdict.numberOf(key)] = true
	}
}

// digested tells that digest was made of parts.
func (verdict *verdictReads) digested(digest []byte, parts [][]byte) {
	var made digestReads
	for _, part := range parts {
		made.marks = append(made.marks, marksIn(part)...)
		// A digest is a part of its own, or the end of one that says what it is of.
		if len(part) >= sha256.Size {
			inner := string(part[len(part)-sha256.Size:])
			if _, isDigest := verdict.digests[inner]; isDigest {
				made.digests = append(made.digests, inner)
			}
		}
	}
	verdict.digests[string(digest)] = made
}

// marksIn are the numbers of the marks in text.
func marksIn(text []byte) []int {
	var found []int
	for rest := text; ; {
		_, after, isMarked := bytes.Cut(rest, []byte(markStart))
		if !isMarked {
			return found
		}
		written, beyond, isEnded := bytes.Cut(after, []byte(markEnd))
		number, numberError := strconv.Atoi(string(written))
		if !isEnded || numberError != nil {
			// Invariant: mark alone writes markStart, with a number and markEnd after it, and no caller cuts a line.
			panic("recorded_reads: a line's mark is cut short")
		}
		found = append(found, number)
		rest = beyond
	}
}

// compare tells that the verdict compared digest, and so every read whose mark it holds.
func (verdict *verdictReads) compare(digest string) {
	if verdict.seen[digest] {
		return
	}
	verdict.seen[digest] = true
	made, isKnown := verdict.digests[digest]
	if !isKnown {
		// Invariant: a verdict compares digests cache.DigestOf made, which tells of each.
		panic("recorded_reads: the verdict compares a digest nothing told the parts of")
	}
	for _, number := range made.marks {
		for _, read := range verdict.marked[number] {
			verdict.compared[verdict.keys[read]] = nil
		}
	}
	for _, inner := range made.digests {
		verdict.compare(inner)
	}
}

// compareRead tells that the verdict asked key of both builds and compared the answers, with no digest between.
func (verdict *verdictReads) compareRead(key readKey) { verdict.compared[key] = nil }
