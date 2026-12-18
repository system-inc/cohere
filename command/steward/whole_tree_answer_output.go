package main

import "bytes"

// wholeTreeAnswerOutput keeps the standard output of root's run of steward whole-tree as the runner forwards it
// (askWholeTree): its first wholeTreeAnswerMost bytes, and whether more came, so an answer without end can't fill the
// job's memory and one cut by the bound is never read as whole. exec copies a command's output on one goroutine and
// Wait returns only once the copy has ended, so it is read after Wait alone.
type wholeTreeAnswerOutput struct {
	kept bytes.Buffer
	over bool
}

// wholeTreeAnswerMost is the most bytes of root's answer the job reads, the bound root keeps its own copy of the
// command's output to (loom-node's whole-tree verb).
const wholeTreeAnswerMost = 64 << 20

// Write keeps what of data fits under wholeTreeAnswerMost and notes whether any didn't. It takes all of data, so the
// runner's client is never stopped by a write that failed.
func (output *wholeTreeAnswerOutput) Write(data []byte) (int, error) {
	room := wholeTreeAnswerMost - output.kept.Len()
	if len(data) > room {
		output.over = true
		// Ignored: a bytes.Buffer's Write returns no error but a panic when it can't grow.
		_, _ = output.kept.Write(data[:max(room, 0)])
		return len(data), nil
	}
	// Ignored: a bytes.Buffer's Write returns no error but a panic when it can't grow.
	_, _ = output.kept.Write(data)
	return len(data), nil
}
