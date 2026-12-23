package main

import (
	"path/filepath"
	"slices"
	"strings"
)

// wholeTreeAnswer is what root's run of steward whole-tree answered on its standard output, as the integrate job reads
// it on the runner's verb road (readWholeTreeAnswer, wholeTreeAsked): binaries, the folder its first line names, empty
// when that line names none; each outcome line in its order, a red one with the failures said after it; each note;
// and each line that reads as none of those, which the job holds red (wholeTreeAnswerRefusals).
type wholeTreeAnswer struct {
	binaries string
	outcomes []wholeTreeOutcome
	notes    []string
	unread   []string
}

// wholeTreeNoteWords open the notes steward whole-tree says after its outcomes, one word each (wholeTreeNotes).
var wholeTreeNoteWords = []string{"gated", "unkeyed", "unlisted"}

// wholeTreeOutcomeWords open the outcome lines, one word each (wholeTreeOutcome.line).
var wholeTreeOutcomeWords = []string{wholeTreeSkipped, wholeTreePassed, wholeTreeRed, wholeTreeUnkept}

// readWholeTreeAnswer reads output, what root's run of steward whole-tree wrote on its standard output, as
// sayWholeTreeCommand and sayWholeTreeOutcomes write it: `binaries <folder>` first, then each outcome line,
// `<said> <directory>[ -race][: <why>]`, each red one's failures after it, then the notes. Root runs the steward the
// base built, so the reader reads every writer a base may hold: a line after a red that is none of those is the red's
// own, its failures as failureReport says them, whose last output line may end with no newline and run into the line
// after it; and one after an unkept with a why is the rest of that why, an error's text an older writer said over
// several lines, unless it opens as a line of the answer's own does (opensAsAnswer), since that is a line gone wrong
// and no error's text. Any other such line is unread, one after a skip among them, whose why is always one line, and
// so is a last line with no newline after it outside a red's failures, as a stream cut short leaves. A line a red
// holds can never hide a red, since it is red already.
func readWholeTreeAnswer(output string) wholeTreeAnswer {
	answer := wholeTreeAnswer{}
	// The outcome the lines after it belong to, -1 before the first and after a note.
	open := -1
	for index, line := range strings.SplitAfter(output, "\n") {
		// SplitAfter ends on an empty string when output ends with a newline, and is one when output is empty.
		if line == "" {
			continue
		}
		text, ended := strings.CutSuffix(line, "\n")
		if index == 0 {
			if folder, named := strings.CutPrefix(text, "binaries "); named && ended && filepath.IsAbs(folder) {
				answer.binaries = folder
				continue
			}
		}
		if outcome, isOutcome := readWholeTreeOutcomeLine(text); isOutcome && ended {
			answer.outcomes = append(answer.outcomes, outcome)
			open = len(answer.outcomes) - 1
			continue
		}
		if word, _, _ := strings.Cut(text, " "); slices.Contains(wholeTreeNoteWords, word) && ended {
			answer.notes = append(answer.notes, text)
			open = -1
			continue
		}
		switch {
		case open >= 0 && answer.outcomes[open].said == wholeTreeRed:
			answer.outcomes[open].failures += line
		case open >= 0 && answer.outcomes[open].said == wholeTreeUnkept && answer.outcomes[open].why != "" && ended &&
			!opensAsAnswer(text):
			answer.outcomes[open].why += "\n" + text
		default:
			answer.unread = append(answer.unread, text)
		}
	}
	return answer
}

// opensAsAnswer is whether text opens as a line of the answer's own does, whatever follows: with an outcome's word,
// with `binaries`, or with the marker the runner's client says a refusal by (wholeTreeAskRefusedMarker).
func opensAsAnswer(text string) bool {
	word, _, _ := strings.Cut(text, " ")
	return word == "binaries" || slices.Contains(wholeTreeOutcomeWords, word) ||
		strings.HasPrefix(text, wholeTreeAskRefusedMarker)
}

// readWholeTreeOutcomeLine reads text as an outcome's line (wholeTreeOutcome.line), its failures empty, and whether it
// is one: one of the outcomes' words, a space, a directory holding no space, ` -race` for a -race run, and `: ` and
// its why when it has one.
func readWholeTreeOutcomeLine(text string) (wholeTreeOutcome, bool) {
	said, rest, spaced := strings.Cut(text, " ")
	if !spaced || !slices.Contains(wholeTreeOutcomeWords, said) {
		return wholeTreeOutcome{}, false
	}
	head, why, _ := strings.Cut(rest, ": ")
	directory, race := strings.CutSuffix(head, raceSaid(true))
	if directory == "" || strings.ContainsAny(directory, " \t") {
		return wholeTreeOutcome{}, false
	}
	return wholeTreeOutcome{directory: directory, race: race, said: said, why: why}, true
}
