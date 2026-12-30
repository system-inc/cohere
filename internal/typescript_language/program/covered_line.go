package program

import (
	"slices"
)

// coveredLine is text, the lines some fixes change, with its words before and after them, and what of them is on the
// line a disable comment covers. The silenced finding starts at position, and its line ends at end.
type coveredLine struct {
	text          string
	position, end int
	before, after []placedWord
	// isCovered is whether a place after the fixes is on the covered line.
	isCovered func(place int) bool
}

// move is what became of the finding's code, known by its first word and as many of those behind it on the line, or
// else in front of it, as it takes for one place alone to have them.
func (line coveredLine) move() codeMove {
	first := len(line.before) - len(line.wordsBetween(line.position, len(line.text)))
	if first == len(line.before) || line.before[first].start >= line.end {
		// Of a finding at a sign with no word behind it, the word in front says where its line went.
		first--
		if first < 0 || line.before[first].start < startOfLine(line.text, line.position) {
			return codeMayMove
		}
	}
	moveOfRun := func(from int, end int) (move codeMove, isAlone bool) {
		run := line.before[from:end]
		places := placesOfWord(line.after, run, first-from)
		if len(places) != 1 || len(placesOfWord(line.before, run, 0)) != 1 {
			return codeMayMove, false
		}
		if line.isCovered(places[0]) {
			return line.moveOfTheRest(codeStays), true
		}
		return codeMoves, true
	}
	for end := first + 1; end <= len(line.before) && line.before[end-1].start < line.end; end++ {
		if move, isAlone := moveOfRun(first, end); isAlone {
			return move
		}
	}
	for from := first - 1; from >= 0 && line.before[from].start >= startOfLine(line.text, line.position); from-- {
		if move, isAlone := moveOfRun(from, first+1); isAlone {
			return move
		}
	}
	places := placesOfWord(line.after, line.before[first:first+1], 0)
	switch {
	case len(places) == 0:
		return line.moveOfTheRest(codeGoes)
	case line.countCovered(places) == len(places):
		return line.moveOfTheRest(codeStays)
	}
	return line.moveOfTheRest(codeMayMove)
}

// moveOfTheRest is first, what became of the code's first word, unless the rest of its line says otherwise.
//
//   - Where the first word is nowhere, the code is gone if none of the rest is anywhere either, and written anew if one
//     is still covered. Any of them on another line may be the code.
//   - Where it is in several places, the rest says which is the code's.
//   - Where it is still there, some of the rest on another line may be what the finding is about: when the finding
//     starts at a sign, as at the brace around some names, or at a word that is written once more than before, as the
//     `import` of a statement made into two. So may a part in front of such a word, as the names before the module's.
func (line coveredLine) moveOfTheRest(first codeMove) codeMove {
	words := line.wordsBetween(line.position, line.end)
	if len(words) == 0 {
		return first
	}
	isCovered, isUncovered := line.partsOf(words[1:])
	_, isFrontUncovered := line.partsOf(line.wordsBetween(startOfLine(line.text, line.position), line.position))
	isWrittenAgain := line.isWrittenAgain(words[0])
	switch {
	case first != codeGoes && (isUncovered && words[0].start > line.position ||
		isWrittenAgain && (isUncovered || isFrontUncovered || line.isAnyTakenOff())):
		return codeMayMove
	case first == codeStays || isCovered:
		return codeStays
	case isUncovered:
		return codeMayMove
	}
	return first
}

// isAnyWrittenAgain is whether a word of the finding's line is written once more than before, as the `import` of a
// statement made into two, the second of which may be reported on its own line.
func (line coveredLine) isAnyWrittenAgain() bool {
	return slices.ContainsFunc(line.wordsBetween(startOfLine(line.text, line.position), line.end), line.isWrittenAgain)
}

func (line coveredLine) isWrittenAgain(word placedWord) bool {
	run := []placedWord{word}
	return len(placesOfWord(line.after, run, 0)) > len(placesOfWord(line.before, run, 0))
}

// partsOf is whether one of words, of those that stood once, is only on the covered line now, and whether one is only
// on others.
func (line coveredLine) partsOf(words []placedWord) (isCovered bool, isUncovered bool) {
	for _, word := range words {
		places := placesOfWord(line.after, []placedWord{word}, 0)
		if len(places) > 0 && len(placesOfWord(line.before, []placedWord{word}, 0)) == 1 {
			covered := line.countCovered(places)
			isCovered = isCovered || covered == len(places)
			isUncovered = isUncovered || covered == 0
		}
	}
	return isCovered, isUncovered
}

// wordsBetween is the words before the fixes that end behind start and start in front of end.
func (line coveredLine) wordsBetween(start int, end int) []placedWord {
	return slices.DeleteFunc(slices.Clone(line.before), func(word placedWord) bool {
		return word.end <= start || word.start >= end
	})
}

func (line coveredLine) countCovered(places []int) int {
	covered := 0
	for _, place := range places {
		if line.isCovered(place) {
			covered++
		}
	}
	return covered
}

// placedWord is a name, keyword or number of a text and where it stands. A piece of a path or of a rule's name, as
// `log` in '@nexus/log/Log' and `console` in another comment's `no-console`, isn't the same as one in code.
type placedWord struct {
	word       string
	isPiece    bool
	start, end int
}

// placesOfWord is where the word at an index of wanted stands, for each run of words in all that is wanted.
func placesOfWord(all []placedWord, wanted []placedWord, index int) []int {
	var places []int
	for place := 0; place+len(wanted) <= len(all); place++ {
		if slices.EqualFunc(all[place:place+len(wanted)], wanted, func(one placedWord, other placedWord) bool {
			return one.word == other.word && one.isPiece == other.isPiece
		}) {
			places = append(places, all[place+index].start)
		}
	}
	return places
}

// isAnyTakenOff is whether a word of the finding's line stands on the covered line fewer times than before, and on
// others more.
func (line coveredLine) isAnyTakenOff() bool {
	own := line.wordsBetween(startOfLine(line.text, line.position), line.end)
	return slices.ContainsFunc(own, func(word placedWord) bool {
		run := []placedWord{word}
		before, after := placesOfWord(line.before, run, 0), placesOfWord(line.after, run, 0)
		covered := len(placesOfWord(own, run, 0))
		return line.countCovered(after) < covered && len(after)-line.countCovered(after) > len(before)-covered
	})
}
