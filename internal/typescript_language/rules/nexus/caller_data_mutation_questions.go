package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
)

// callerDataMutationQuestions are the questions about what's new that come up again and again in a file, each asked
// once by itself (callerDataMutationOnlyNew.settle), and their answers.
//
// Two names may each be made from the other. A question that is come back to while it's still open is taken for a yes,
// and a yes that rests on it is kept only for as long as it's open. If the first of such a group closes with a yes,
// nothing any of them came to spoke against it, so all of them are settled together. If it closes with a no, every yes
// found since it was opened is forgotten. A no needs no such care: it was come to with more taken for new than may be.
type callerDataMutationQuestions struct {
	settled map[callerDataMutationNewness]callerDataMutationSettled
	// open are the questions being asked, and provisional those among settled whose yes rests on one of them.
	open        map[callerDataMutationNewness]callerDataMutationOpen
	provisional []callerDataMutationNewness
}

// callerDataMutationNewness is one such question: whether what a function answers is new where what it takes by the
// parameters at some places is, a bit for each, or whether every value is that a variable is ever given.
type callerDataMutationNewness struct {
	declared    *ast.Node
	places      uint64
	isAnswering bool
	// isInAnswer says that it's asked on the way to what a function answers, where another's running total isn't asked
	// about (callerDataMutationOnlyNew.isTotalNew).
	isInAnswer bool
}

// callerDataMutationOpen is a question while it's being asked: how many were open before it, and where the value it
// asks about is used.
type callerDataMutationOpen struct {
	opened int
	place  *ast.Node
}

// callerDataMutationSettled is the answer to a question, and what it rests on.
type callerDataMutationSettled struct {
	isNew  bool
	ground *callerDataMutationGround
}

// callerDataMutationGround is what an answer rests on beside what its question names.
type callerDataMutationGround struct {
	// place is where the value that's asked about is used, and isPlaced says the answer holds for that place alone.
	place    *ast.Node
	isPlaced bool
	// parameters are those that weren't taken to hold something new, where the answer might be another if they were.
	parameters []*ast.Node
	// open is how many questions were open before the first one that a yes rests on, and callerDataMutationNever where
	// it rests on none that is open.
	open int
}

// callerDataMutationNewGround is the ground of a question about a value that is used at place, before it's asked.
func callerDataMutationNewGround(place *ast.Node) *callerDataMutationGround {
	return &callerDataMutationGround{place: place, open: callerDataMutationNever}
}

// ask asks a question that hasn't been, with answer to work it out and to note what it rests on.
func (questions *callerDataMutationQuestions) ask(
	question callerDataMutationNewness,
	place *ast.Node,
	answer func(ground *callerDataMutationGround) bool,
) callerDataMutationSettled {
	opened, first := len(questions.open), len(questions.provisional)
	questions.open[question] = callerDataMutationOpen{opened: opened, place: place}
	ground := callerDataMutationNewGround(place)
	settled := callerDataMutationSettled{isNew: answer(ground), ground: ground}
	delete(questions.open, question)
	questions.settled[question] = settled

	// Those found since rest on this one, or on one that was opened before it.
	since := questions.provisional[first:]
	switch {
	case !settled.isNew:
		ground.open = callerDataMutationNever
		for _, found := range since {
			delete(questions.settled, found)
		}
	case ground.open < opened:
		// This one rests on one that is still open, and so does whatever rests on this one.
		for _, found := range since {
			questions.settled[found].ground.open = min(questions.settled[found].ground.open, ground.open)
		}
		questions.provisional = append(questions.provisional, question)
		return settled
	default:
		ground.open = callerDataMutationNever
		for _, found := range since {
			questions.settled[found].ground.open = callerDataMutationNever
		}
	}
	questions.provisional = questions.provisional[:first]
	return settled
}
