package adamic

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
)

/*
 * copyAnswers is what answers the questions adamic/no-prototype-member-copy asks of its index as it judges a file. It
 * takes and gives names alone, never a node or a type, so a question kept from one run can be asked again in the next
 * with no checker.
 */
type copyAnswers interface {
	// classesHolding is the name (declarationNames) of each class whose instances hold an accessor of this name
	// (accessorMemberName), in the order a finding picks one. None is an answer.
	classesHolding(accessor string) []string

	// reaches is whether a value of the class of this name can reach a type any of keys names. A class the index doesn't
	// hold reaches none.
	reaches(class string, keys []flowKey) bool

	// fingerprintOf is the component fingerprint (rule.Context.ComponentFingerprint) of the file at this path
	// (rule.FingerprintPath), and false when the program holds no such file.
	fingerprintOf(file string) ([sha256.Size]byte, bool)

	// usesOf is how the program uses the function or const of this name: whether each use is one React rendering it
	// allows, and whether one of them renders it (plainReferences.renderedOnly).
	usesOf(name string) (allowed bool, rendering bool)
}

/*
 * copyQuestions asks for one file as the rule judges it, and keeps each question with its answer. The next run asks the
 * same questions of its own index (answerAgain) and replays the file's findings while the answers' digest is the same.
 * The rule asks its index through this alone, so no early return can come between a question and its record.
 *
 * A question asked again is kept once, since an index gives one answer to it. Each name is spelled whole in the kept
 * bytes, so the findings cache can find the project's root in one: a checkout reached through a link names an installed
 * package's file by its whole path, and a list holding one says nothing true of the tree reached any other way.
 *
 * It belongs to the worker judging the file and is not safe for two at once.
 */
type copyQuestions struct {
	answers copyAnswers
	// isKept is whether the run keeps anything. When it doesn't, each question is only answered.
	isKept bool

	// asked is each question so far, count of them, and seen is each one's bytes.
	asked copyPartWriter
	count int
	seen  map[string]bool

	// given is each answer's bytes, in the order of asked, each saying its own length.
	given []byte
	// isUnanswered is whether one had no answer, or the file asked what no question says (cannotKeep), so the list can't
	// be compared with a later run's.
	isUnanswered bool
}

// copyQuestionKind is one of the questions a judged file asks, as its bytes write it.
type copyQuestionKind int

const (
	// copyQuestionHolding asks which classes hold an accessor.
	copyQuestionHolding copyQuestionKind = iota
	// copyQuestionReach asks whether a class reaches any of some types.
	copyQuestionReach
	// copyQuestionFit asks whether a class fits a type, by the file that declares the class.
	copyQuestionFit
	// copyQuestionUse asks how a function or a const is used.
	copyQuestionUse
)

// newCopyQuestions asks answers for one file, nothing asked yet. isKept is false on a run that keeps nothing.
func newCopyQuestions(answers copyAnswers, isKept bool) *copyQuestions {
	return &copyQuestions{answers: answers, isKept: isKept}
}

func (questions *copyQuestions) classesHolding(accessor string) []string {
	classes := questions.answers.classesHolding(accessor)
	if questions.isNew(copyQuestionHolding, func(asked *copyPartWriter) { asked.name(accessor) }) {
		questions.giveNumber(len(classes))
		for _, class := range classes {
			questions.giveNumber(len(class))
			questions.given = append(questions.given, class...)
		}
	}
	return classes
}

func (questions *copyQuestions) reaches(class string, keys []flowKey) bool {
	isReached := questions.answers.reaches(class, keys)
	if questions.isNew(copyQuestionReach, func(asked *copyPartWriter) {
		asked.name(class)
		asked.number(len(keys))
		for _, key := range keys {
			asked.key(key)
		}
	}) {
		questions.giveBool(isReached)
	}
	return isReached
}

// asksFit keeps that the rule asked its checker whether a class file declares fits a type, before it knows the answer.
// The answer can't be had again without a checker, so what is kept is all that it can depend on beyond the judged
// file's own types: the component fingerprint of the class's file. It is kept for a class that doesn't fit too, since
// an edit to the class can make it fit.
func (questions *copyQuestions) asksFit(file string) {
	if !questions.isNew(copyQuestionFit, func(asked *copyPartWriter) { asked.name(file) }) {
		return
	}
	fingerprint, isFound := questions.answers.fingerprintOf(file)
	questions.isUnanswered = questions.isUnanswered || !isFound
	questions.given = append(questions.given, fingerprint[:]...)
}

func (questions *copyQuestions) usesOf(name string) (allowed bool, rendering bool) {
	allowed, rendering = questions.answers.usesOf(name)
	if questions.isNew(copyQuestionUse, func(asked *copyPartWriter) { asked.name(name) }) {
		questions.giveBool(allowed)
		questions.giveBool(rendering)
	}
	return allowed, rendering
}

// cannotKeep says the file's findings rest on something of another file's that no question here asks for, as every
// reference to a global script's name is, so the file is judged again on every run.
func (questions *copyQuestions) cannotKeep() {
	questions.isUnanswered = true
}

// isNew writes one question, its kind and then what writeSubject writes, and is whether its answer is to be kept: not
// for one already asked, nor on a run that keeps nothing.
func (questions *copyQuestions) isNew(kind copyQuestionKind, writeSubject func(asked *copyPartWriter)) bool {
	if !questions.isKept {
		return false
	}
	if questions.seen == nil {
		questions.seen, questions.asked.numbers = map[string]bool{}, map[string]int{}
	}
	start := len(questions.asked.lists)
	questions.asked.number(int(kind))
	writeSubject(&questions.asked)
	question := string(questions.asked.lists[start:])
	if questions.seen[question] {
		questions.asked.lists = questions.asked.lists[:start]
		return false
	}
	questions.seen[question] = true
	questions.count++
	return true
}

func (questions *copyQuestions) giveNumber(value int) {
	questions.given = binary.AppendUvarint(questions.given, uint64(value))
}

func (questions *copyQuestions) giveBool(value bool) {
	number := 0
	if value {
		number = 1
	}
	questions.giveNumber(number)
}

// kept is every question the file asked, and the digest of them all with their answers, as rule.KeptParts.WhenJudged
// takes them. The bytes are empty for a file that asked nothing, which replays whatever the index holds. For a list that
// can't be compared the digest is zero, which no later run's is, and the bytes are never empty.
//
// Both are empty on a run that keeps nothing too, where they say nothing of what the file asked.
func (questions *copyQuestions) kept() (asked []byte, digest [sha256.Size]byte) {
	if questions.count == 0 && !questions.isUnanswered {
		return nil, digest
	}
	asked = questions.asked.withNames(
		append(binary.AppendUvarint(nil, uint64(questions.count)), questions.asked.lists...))
	if questions.isUnanswered {
		return asked, digest
	}
	// The questions say how many answers follow and of what kind, and each answer its own length, so no two lists make
	// the same bytes.
	hash := sha256.New()
	hash.Write(asked)
	hash.Write(questions.given)
	copy(digest[:], hash.Sum(nil))
	return asked, digest
}

// answerAgain asks answers every question in asked, the bytes copyQuestions.kept gave in an earlier run, and is the
// digest kept would give of them now. False when one has no answer, or for bytes kept never gives.
func answerAgain(asked []byte, answers copyAnswers) (digest [sha256.Size]byte, isAnswered bool) {
	reader := &copyPartReader{rest: asked}
	reader.readNames()
	questions := newCopyQuestions(answers, true)
	reader.each(func() {
		kind, name := copyQuestionKind(reader.number()), reader.name()
		var keys []flowKey
		if kind == copyQuestionReach {
			reader.each(func() { keys = append(keys, reader.key()) })
		}
		switch kind {
		case copyQuestionHolding:
			questions.classesHolding(name)
		case copyQuestionReach:
			questions.reaches(name, keys)
		case copyQuestionFit:
			questions.asksFit(name)
		case copyQuestionUse:
			questions.usesOf(name)
		}
	})
	// The same questions in the same order make the same bytes, so bytes that come out otherwise are damaged, those the
	// reader failed on among them.
	again, digest := questions.kept()
	if len(again) == 0 || questions.isUnanswered || !bytes.Equal(again, asked) {
		return [sha256.Size]byte{}, false
	}
	return digest, true
}

// withNames is lists after the table of the names they use, as copyPartReader reads them back.
func (writer *copyPartWriter) withNames(lists []byte) []byte {
	encoded := binary.AppendUvarint(nil, uint64(len(writer.names)))
	for _, name := range writer.names {
		encoded = binary.AppendUvarint(encoded, uint64(len(name)))
		encoded = append(encoded, name...)
	}
	return append(encoded, lists...)
}

// readNames reads the table withNames writes, which every later read of a name looks in.
func (reader *copyPartReader) readNames() {
	reader.each(func() {
		length := reader.number()
		if length > len(reader.rest) {
			reader.failed = true
			return
		}
		reader.names = append(reader.names, string(reader.rest[:length]))
		reader.rest = reader.rest[length:]
	})
}
