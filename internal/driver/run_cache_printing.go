package driver

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// invocationTag marks a line that is true of this invocation and false of any replay of it.
//
// A recorded report says "graph built in 436ms" and "types ran in 409ms". Replayed, those lines claim
// a graph was built that was not, and durations this run did not spend. So each line describing the
// invocation rather than the tree is printed through printInvocation, which tags it; the tee strips
// the tag before the terminal and keeps the line out of what is replayed. The tag is a record
// separator, which no line of cohere's output contains.
var invocationTag = []byte("\x1ecohere-invocation\x1e")

// provenanceTag marks a line that is true of the tree but was produced by a phase, so a replay prints it
// with where it came from.
//
// "fix: 0 of 5 files rewritten, 5 not formatted" is true of an unchanged tree and its not-formatted count
// is actionable, so a replay keeps it. Printed bare it would claim the fix phase ran on a run where
// nothing ran, so it is replayed as "fix (from the cached run at 03:41): ...". Unlike invocationTag the
// line stays in the recording, tagged, so the replay can find it without matching on its text.
var provenanceTag = []byte("\x1ecohere-provenance\x1e")

// cacheNote says something about the cache in directory: on stderr while the caller is still waiting, and to
// the next run once it has its verdict.
func cacheNote(invocation *cohereInvocation, directory string, text string) {
	if !invocation.verdictSent {
		sayOfThisRun(invocation, text)
		return
	}
	keepNoteForNextRun(directory, text)
}

// sayOfThisRun says a note under `--verbose` that is true of this run and not of the tree, as what another run did to
// the cache is, so it is no part of the run's recording and a replay never repeats it.
func sayOfThisRun(invocation *cohereInvocation, note string) {
	printInvocation(invocation, accountOutput(invocation, invocation.streams.errors), "note: %s\n", note)
	showWarning(invocation)
}

// tableNotWritten says a run wrote no table because another held it, for the next run to say: this one's report is out
// by then, whether or not anybody took its verdict early.
func tableNotWritten() string {
	return "the cache table was not written: " + tableHeld
}

// keepNoteForNextRun keeps what a run has to say of the cache in directory once its report is out, beside the table,
// for the next run to say (printPreviousNotes).
func keepNoteForNextRun(directory string, text string) {
	file, openError := os.OpenFile(previousNotesPath(directory), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if openError != nil {
		return
	}
	// Ignored: the caller has its verdict and its terminal may hold someone else's prompt, so a note that cannot be
	// kept for the next run has nowhere left to be said, as one whose file cannot be opened above.
	_, _ = fmt.Fprintln(file, text)
	_ = file.Close() // Ignored: as the write's, above.
}

// previousNotesPath is where a run that answered its caller early keeps what it had to say afterward.
func previousNotesPath(directory string) string {
	return filepath.Join(directory, "notes-after-return.txt")
}

// printPreviousNotes says, once, what the last run recorded after it had already returned, and clears it: under
// `--verbose` here, and in `--json` in the summary (cacheUse.LastRun). A cache write that failed in the background
// otherwise fails silently forever, the saving quietly gone.
//
// Mutates: invocation it holds the notes for the summary
func printPreviousNotes(invocation *cohereInvocation, directory string) {
	path := previousNotesPath(directory)
	contents, readError := os.ReadFile(path)
	if readError != nil {
		return
	}
	// Ignored: notes that cannot be cleared are said again by the next run, which repeats what is true rather
	// than losing it.
	_ = os.Remove(path)
	for line := range strings.SplitSeq(strings.TrimSpace(string(contents)), "\n") {
		// Several runs may have come and gone beside one that is stuck, each with the same to say.
		if line != "" && !slices.Contains(invocation.lastRunNotes, line) {
			invocation.lastRunNotes = append(invocation.lastRunNotes, line)
			fmt.Fprintf(
				accountOutput(invocation, invocation.streams.errors),
				"note: after the last run returned, %s\n",
				line,
			)
		}
	}
	showWarning(invocation)
}

// previousCrashPath is where the stderr of a run that has answered its caller goes (Request.ReleaseStandardFiles). Such
// a run says what it has to in its notes, so whatever lands here is a crash.
func previousCrashPath(directory string) string {
	return filepath.Join(directory, "crash-after-return.txt")
}

// keptCrashPath is where the last crash said is kept whole, for whoever reads it.
func keptCrashPath(directory string) string {
	return filepath.Join(directory, "last-crash.txt")
}

// printPreviousCrash says once, in every view, that the last run crashed after it had returned: its first line, and
// where the whole of it is kept. Its caller was given a right answer, so it is a warning and changes no exit code.
//
// The file is emptied rather than removed, and one already empty is left alone: the last run may still be finishing
// with its stderr on it, and a crash it has yet to write must stay where the run after this one reads.
func printPreviousCrash(invocation *cohereInvocation, directory string) {
	path := previousCrashPath(directory)
	contents, readError := os.ReadFile(path)
	if readError != nil || len(contents) == 0 {
		return
	}
	kept := keptCrashPath(directory)
	if writeError := os.WriteFile(kept, contents, 0o644); writeError != nil {
		// Left where it is, and said again by the next run, rather than emptied with nothing kept.
		kept = path
	} else {
		// Ignored: a crash that cannot be cleared is said again by the next run, which repeats what is true.
		_ = os.Truncate(path, 0)
	}
	fmt.Fprintf(invocation.streams.errors, "warning: cohere crashed after the last run had returned, so what it "+
		"checked may not be in the cache: %s (all of it is in %s)\n", firstLine(string(contents)), kept)
	showWarning(invocation)
}

func firstLine(text string) string {
	if index := strings.IndexByte(text, '\n'); index >= 0 {
		return text[:index]
	}
	return text
}

// printInvocation prints a line that describes this invocation rather than the tree. While a recording is in
// progress each of its lines is tagged (see invocationTag); without one it prints exactly what it always did.
func printInvocation(invocation *cohereInvocation, out *bufio.Writer, format string, arguments ...any) {
	printTagged(invocation, out, invocationTag, fmt.Sprintf(format, arguments...))
}

// printProvenance prints a line that is true of the tree and was produced by a phase, tagged while a recording
// is in progress (see provenanceTag).
func printProvenance(invocation *cohereInvocation, out *bufio.Writer, format string, arguments ...any) {
	printTagged(invocation, out, provenanceTag, fmt.Sprintf(format, arguments...))
}

// printTagged prints text, tagged when a recording is in progress. The text is whole before it is tagged, so every
// line of it starts with the tag however the stream later splits its writes.
func printTagged(invocation *cohereInvocation, out *bufio.Writer, tag []byte, text string) {
	printed := text
	if invocation.runCache != nil {
		printed = tagLines(text, tag)
	}
	fmt.Fprint(out, printed)
}

// tagLines is text with tag at the start of every line. A text that ends without a newline ends on a tagged
// line, and an empty one stays empty.
func tagLines(text string, tag []byte) string {
	var tagged strings.Builder
	for line := range strings.SplitAfterSeq(text, "\n") {
		if line != "" {
			tagged.Write(tag)
			tagged.WriteString(line)
		}
	}
	return tagged.String()
}

// replayLines is a recording made printable: each provenance-tagged line "label: rest" becomes
// "label (from the cached run at recorded): rest", and no tag survives.
func replayLines(output []byte, recorded string) []byte {
	var replayed bytes.Buffer
	for _, line := range bytes.SplitAfter(output, []byte("\n")) {
		rest, tagged := bytes.CutPrefix(line, provenanceTag)
		if !tagged {
			replayed.Write(line)
			continue
		}
		label, detail, found := bytes.Cut(rest, []byte(": "))
		if !found {
			// A line with no label still must not claim to be current, so the source goes in front.
			fmt.Fprintf(&replayed, "(from the cached run at %s) %s", recorded, rest)
			continue
		}
		fmt.Fprintf(&replayed, "%s (from the cached run at %s): %s", label, recorded, detail)
	}
	return replayed.Bytes()
}

// rootTag stands for the project root in a recorded run's output, so a replay prints its paths as the replaying
// run spells the root rather than as the recording run did (#547dhjz).
var rootTag = []byte("\x1ecohere-root\x1e")

// recordedOutput is output with the project root, by either the spelling this run was given or its resolved
// target, replaced by rootTag. Only a whole path component is replaced: a root of /work/app leaves
// /work/application alone.
func recordedOutput(output []byte, anchor program.PathAnchor) []byte {
	recorded := output
	for _, root := range []string{anchor.Root(), anchor.Resolved()} {
		if root == "" {
			continue
		}
		recorded = replaceRoot(recorded, []byte(root), rootTag)
	}
	return recorded
}

// spelledOutput is a recording's output with rootTag replaced by the root as this run spells it.
func spelledOutput(output []byte, anchor program.PathAnchor) []byte {
	return bytes.ReplaceAll(output, rootTag, []byte(anchor.Root()))
}

// replaceRoot replaces each occurrence of root that is a whole path: one that starts where a path does, after the
// start of the text, whitespace, a quote or a bracket, an `=`, a colon, comma or semicolon, or a color sequence, and
// not after a separator or inside a name (/tmp/x inside /private/tmp/x is not a root), and ends where a path
// component does, at a separator, at the end, or at whitespace, a quote, a bracket or a colon, comma or semicolon.
// A byte that may be part of a file name, `~`, `+`, `@` among them, does not end it, so /work/app~old is not /work/app.
func replaceRoot(output []byte, root []byte, replacement []byte) []byte {
	return replaceRootAfter(output, nil, root, replacement)
}

// replaceRootAfter is replaceRoot of output as the text that follows context, which is read for the bytes before
// output's first and is not part of what is returned.
func replaceRootAfter(output []byte, context []byte, root []byte, replacement []byte) []byte {
	whole := append(append([]byte(nil), context...), output...)
	start := len(context)
	var replaced bytes.Buffer
	cursor := start
	for {
		position := bytes.Index(whole[cursor:], root)
		if position < 0 {
			replaced.Write(whole[cursor:])
			return replaced.Bytes()
		}
		position += cursor
		end := position + len(root)
		// A root right after an earlier replaced or skipped one, inside the text, has no byte before it to read.
		hasBefore := position > cursor || cursor == start && start > 0
		if hasBefore && !endsEscape(whole[:position]) && !startsPath(whole[position-1]) ||
			end < len(whole) && !endsPath(whole[end]) {
			replaced.Write(whole[cursor:end])
			cursor = end
			continue
		}
		replaced.Write(whole[cursor:position])
		replaced.Write(replacement)
		cursor = end
	}
}

// startsPath reports whether a byte before a root lets a path begin there: whitespace or another control byte, a quote,
// an opening bracket, or a mark that introduces a path in our own text, as `root=/x` or `file:/x`.
func startsPath(before byte) bool {
	return before <= ' ' || strings.IndexByte("\"'`=:,;([{<>|", before) >= 0
}

// endsPath reports whether a byte after a root ends the path: a separator, whitespace or another control byte, a
// quote, a closing bracket, or a colon, comma or semicolon, as `/x:3:1` and `(/x)`.
func endsPath(after byte) bool {
	return after <= ' ' || strings.IndexByte("/\\\"'`:,;)]}>|", after) >= 0
}

// endsEscape reports whether text ends with a terminal's color sequence, ESC [ digits and semicolons, m, which a
// colored report prints right before a path.
func endsEscape(text []byte) bool {
	// A color sequence is a few bytes, so only the tail is searched: a report with thousands of paths and no
	// color would otherwise be scanned back to its start for each one.
	tail := text[max(0, len(text)-16):]
	start := bytes.LastIndexByte(tail, 0x1b)
	if start < 0 || len(tail)-start < 3 || tail[start+1] != '[' || tail[len(tail)-1] != 'm' {
		return false
	}
	for _, character := range tail[start+2 : len(tail)-1] {
		if character != ';' && (character < '0' || character > '9') {
			return false
		}
	}
	return true
}
