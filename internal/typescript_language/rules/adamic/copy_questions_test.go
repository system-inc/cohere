package adamic

import (
	"bytes"
	"crypto/sha256"
	"slices"
	"testing"
)

// writtenCopyAnswers is an index written out by hand, each answer by what it is asked of.
type writtenCopyAnswers struct {
	holding      map[string][]string
	reached      map[string][]flowKey
	fingerprints map[string][sha256.Size]byte
	uses         map[string][2]bool
}

func (answers writtenCopyAnswers) classesHolding(accessor string) []string {
	return answers.holding[accessor]
}

func (answers writtenCopyAnswers) reaches(class string, keys []flowKey) bool {
	return slices.ContainsFunc(keys, func(key flowKey) bool { return slices.Contains(answers.reached[class], key) })
}

func (answers writtenCopyAnswers) fingerprintOf(file string) ([sha256.Size]byte, bool) {
	fingerprint, isFound := answers.fingerprints[file]
	return fingerprint, isFound
}

func (answers writtenCopyAnswers) usesOf(name string) (bool, bool) {
	return answers.uses[name][0], answers.uses[name][1]
}

const (
	lazyClass  = "source/Lazy.ts#264:Lazy"
	eagerClass = "source/Eager.ts#264:Eager"
	cardName   = "source/Card.tsx#263:Card"
)

var (
	styleKey   = flowKey{declaration: "source/Style.ts#265:Style"}
	openBoxKey = flowKey{declaration: "source/Box.ts#264:Box", open: true}
)

// newWrittenCopyAnswers is an index in which Lazy reaches Style and Eager reaches nothing.
func newWrittenCopyAnswers() writtenCopyAnswers {
	return writtenCopyAnswers{
		holding:      map[string][]string{"width": {lazyClass, eagerClass}},
		reached:      map[string][]flowKey{lazyClass: {styleKey}},
		fingerprints: map[string][sha256.Size]byte{"source/Lazy.ts": {1}, "source/Eager.ts": {2}},
		uses:         map[string][2]bool{cardName: {true, true}},
	}
}

// askEveryCopyQuestion asks each kind of question, one of them of an accessor no class holds.
func askEveryCopyQuestion(answers copyAnswers) *copyQuestions {
	questions := newCopyQuestions(answers, true)
	questions.classesHolding("width")
	questions.reaches(lazyClass, []flowKey{styleKey, openBoxKey})
	questions.asksFit("source/Lazy.ts")
	questions.reaches(eagerClass, []flowKey{styleKey, openBoxKey})
	questions.classesHolding("height")
	questions.usesOf(cardName)
	return questions
}

// TestCopyQuestionsAnswerAlikeWhileTheirAnswersHold asks a kept list again. The index it was asked of gives the same
// digest, as one does that moved only where nothing asked, and an index that answers any one question otherwise gives
// another.
func TestCopyQuestionsAnswerAlikeWhileTheirAnswersHold(test *testing.T) {
	test.Parallel()
	asked, recorded := askEveryCopyQuestion(newWrittenCopyAnswers()).kept()
	if len(asked) == 0 || recorded == [sha256.Size]byte{} {
		test.Fatalf("a file that asked six questions kept %d bytes and the digest %x", len(asked), recorded)
	}
	for name, row := range map[string]struct {
		edit  func(answers writtenCopyAnswers)
		holds bool
	}{
		"nothing moved": {holds: true},
		"what nothing asked moved": {func(answers writtenCopyAnswers) {
			answers.holding["depth"] = []string{lazyClass}
			answers.reached[lazyClass] = append(answers.reached[lazyClass], flowKey{text: "{ width: number; }"})
			answers.fingerprints["source/Eager.ts"] = [sha256.Size]byte{3}
			answers.uses["source/Panel.tsx#263:Panel"] = [2]bool{true, false}
		}, true},
		"a class stops holding an accessor": {func(answers writtenCopyAnswers) {
			answers.holding["width"] = []string{lazyClass}
		}, false},
		"the classes change places": {func(answers writtenCopyAnswers) {
			answers.holding["width"] = []string{eagerClass, lazyClass}
		}, false},
		"an accessor no class held has one": {func(answers writtenCopyAnswers) {
			answers.holding["height"] = []string{lazyClass}
		}, false},
		"a class stops reaching the types": {func(answers writtenCopyAnswers) {
			answers.reached[lazyClass] = nil
		}, false},
		"a class starts to reach an open type": {func(answers writtenCopyAnswers) {
			answers.reached[eagerClass] = []flowKey{openBoxKey}
		}, false},
		"what a class's file can see moves": {func(answers writtenCopyAnswers) {
			answers.fingerprints["source/Lazy.ts"] = [sha256.Size]byte{3}
		}, false},
		"a function is called": {func(answers writtenCopyAnswers) {
			answers.uses[cardName] = [2]bool{false, true}
		}, false},
		"a function is no longer rendered": {func(answers writtenCopyAnswers) {
			answers.uses[cardName] = [2]bool{true, false}
		}, false},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			answers := newWrittenCopyAnswers()
			if row.edit != nil {
				row.edit(answers)
			}
			digest, isAnswered := answerAgain(asked, answers)
			if !isAnswered || (digest == recorded) != row.holds {
				test.Errorf("answered %v, the digest held %v, want it to hold %v",
					isAnswered, digest == recorded, row.holds)
			}
		})
	}
}

// TestNoTwoListsOfCopyQuestionsSpellAlike pairs lists whose letters run together the same, so that only a length or a
// count tells them apart.
func TestNoTwoListsOfCopyQuestionsSpellAlike(test *testing.T) {
	test.Parallel()
	holding := func(first []string, second []string) writtenCopyAnswers {
		return writtenCopyAnswers{holding: map[string][]string{"width": first, "height": second}}
	}
	both := func(questions *copyQuestions) {
		questions.classesHolding("width")
		questions.classesHolding("height")
	}
	for name, row := range map[string]struct {
		one, other           writtenCopyAnswers
		askOne, askTheOther  func(questions *copyQuestions)
		isTheSameListOfAsked bool
	}{
		"a letter moves between two classes' names": {
			holding([]string{"ab", "c"}, nil), holding([]string{"a", "bc"}, nil), both, both, true,
		},
		"a class moves between two accessors": {
			holding([]string{"a", "b"}, []string{"c"}), holding([]string{"a"}, []string{"b", "c"}), both, both, true,
		},
		"a letter moves between two accessors' names": {
			one: writtenCopyAnswers{}, other: writtenCopyAnswers{},
			askOne: func(questions *copyQuestions) {
				questions.classesHolding("ab")
				questions.classesHolding("c")
			},
			askTheOther: func(questions *copyQuestions) {
				questions.classesHolding("a")
				questions.classesHolding("bc")
			},
		},
		"a key's declaration is another's text": {
			one: writtenCopyAnswers{}, other: writtenCopyAnswers{},
			askOne: func(questions *copyQuestions) {
				questions.reaches(lazyClass, []flowKey{{declaration: "Box"}})
			},
			askTheOther: func(questions *copyQuestions) {
				questions.reaches(lazyClass, []flowKey{{text: "Box"}})
			},
		},
		"one name asked about in two ways": {
			one: writtenCopyAnswers{}, other: writtenCopyAnswers{},
			askOne:      func(questions *copyQuestions) { questions.classesHolding(cardName) },
			askTheOther: func(questions *copyQuestions) { questions.usesOf(cardName) },
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			one, other := newCopyQuestions(row.one, true), newCopyQuestions(row.other, true)
			row.askOne(one)
			row.askTheOther(other)
			oneAsked, oneDigest := one.kept()
			otherAsked, otherDigest := other.kept()
			if bytes.Equal(oneAsked, otherAsked) != row.isTheSameListOfAsked {
				test.Errorf("the questions' bytes are the same: %v", !row.isTheSameListOfAsked)
			}
			if oneDigest == otherDigest {
				test.Error("two lists have one digest")
			}
		})
	}
}

// TestACopyQuestionWithNoAnswerIsNeverHeld takes a class's file away: a list kept while it was there isn't answered,
// and one made without it has questions, so the file isn't taken for one that asked nothing, and no digest.
func TestACopyQuestionWithNoAnswerIsNeverHeld(test *testing.T) {
	test.Parallel()
	asked, _ := askEveryCopyQuestion(newWrittenCopyAnswers()).kept()
	answers := newWrittenCopyAnswers()
	delete(answers.fingerprints, "source/Lazy.ts")
	if digest, isAnswered := answerAgain(asked, answers); isAnswered || digest != [sha256.Size]byte{} {
		test.Errorf("with the class's file gone the list was answered %v, with the digest %x", isAnswered, digest)
	}
	if asked, digest := askEveryCopyQuestion(answers).kept(); len(asked) == 0 || digest != [sha256.Size]byte{} {
		test.Errorf("a list with a question unanswered kept %d bytes and the digest %x", len(asked), digest)
	}
	alone, among := newCopyQuestions(answers, true), askEveryCopyQuestion(newWrittenCopyAnswers())
	for name, questions := range map[string]*copyQuestions{"alone": alone, "among others": among} {
		questions.cannotKeep()
		asked, digest := questions.kept()
		if len(asked) == 0 || digest != [sha256.Size]byte{} {
			test.Errorf("what no question asks for, %s, kept %d bytes and the digest %x", name, len(asked), digest)
		}
	}
}

// TestDamagedCopyQuestionsAreNotAnswered cuts a list's bytes at every length, adds one more, and changes each byte to
// every other value. None gives the digest the whole list was recorded with, and a cut or a longer one gives none.
func TestDamagedCopyQuestionsAreNotAnswered(test *testing.T) {
	test.Parallel()
	answers := newWrittenCopyAnswers()
	asked, recorded := askEveryCopyQuestion(answers).kept()
	for length := range asked {
		if _, isAnswered := answerAgain(asked[:length], answers); isAnswered {
			test.Errorf("the first %d of %d bytes were answered", length, len(asked))
		}
	}
	if _, isAnswered := answerAgain(append(bytes.Clone(asked), 0), answers); isAnswered {
		test.Error("a list with a byte after it was answered")
	}
	if _, isAnswered := answerAgain([]byte{0, 0}, answers); isAnswered {
		test.Error("a list of no questions, which is never kept, was answered")
	}
	for position := range asked {
		for change := 1; change < 256; change++ {
			damaged := bytes.Clone(asked)
			damaged[position] ^= byte(change)
			if digest, isAnswered := answerAgain(damaged, answers); isAnswered && digest == recorded {
				test.Errorf("byte %d changed by %#x and the digest held", position, change)
			}
		}
	}
}

// TestCopyQuestionsKeepOnlyWhatARunKeeps holds what is kept to what was asked: nothing where nothing was asked or the
// run keeps nothing, though each question is still answered, and a question asked again once.
func TestCopyQuestionsKeepOnlyWhatARunKeeps(test *testing.T) {
	test.Parallel()
	answers := newWrittenCopyAnswers()
	if asked, _ := newCopyQuestions(answers, true).kept(); len(asked) != 0 {
		test.Errorf("a file that asked nothing kept %d bytes", len(asked))
	}

	unkept := newCopyQuestions(answers, false)
	allowed, rendering := unkept.usesOf(cardName)
	unkept.asksFit("source/Lazy.ts")
	if !slices.Equal(unkept.classesHolding("width"), []string{lazyClass, eagerClass}) || !allowed || !rendering ||
		!unkept.reaches(lazyClass, []flowKey{styleKey}) || unkept.reaches(eagerClass, []flowKey{styleKey}) {
		test.Error("on a run that keeps nothing, a question wasn't answered as the index answers it")
	}
	if asked, _ := unkept.kept(); len(asked) != 0 {
		test.Errorf("a run that keeps nothing kept %d bytes", len(asked))
	}

	once, twice := askEveryCopyQuestion(answers), askEveryCopyQuestion(answers)
	twice.classesHolding("width")
	twice.reaches(lazyClass, []flowKey{styleKey, openBoxKey})
	twice.asksFit("source/Lazy.ts")
	twice.usesOf(cardName)
	onceAsked, onceDigest := once.kept()
	twiceAsked, twiceDigest := twice.kept()
	if !bytes.Equal(onceAsked, twiceAsked) || onceDigest != twiceDigest {
		test.Error("a question asked again was kept again")
	}
}

// TestCopyQuestionsSpellEachNameWhole holds the kept bytes to what the findings cache searches for the project's root.
func TestCopyQuestionsSpellEachNameWhole(test *testing.T) {
	test.Parallel()
	const file = "/linked/repository/node_modules/carbon/index.d.ts"
	questions := newCopyQuestions(writtenCopyAnswers{}, true)
	questions.reaches(file+"#264:Carbon", []flowKey{
		{declaration: file + "#265:Options"}, {text: "import(" + file + ")"},
	})
	questions.asksFit(file)
	asked, _ := questions.kept()
	if count := bytes.Count(asked, []byte(file)); count != 4 {
		test.Errorf("the kept bytes spell the file's path %d times, not in each of the 4 names holding it", count)
	}
}
