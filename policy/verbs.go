package policy

import (
	_ "embed"
	"fmt"
	"strconv"
	"strings"
	"sync"
)

// Verbs.txt is every English verb of one word, the most used first, each with how often WordNet's tagged texts use it
// as a verb, then its irregular forms, then the words that make another verb with it, `check` and out. NotVerbs.txt is
// the words WordNet knows as a noun, an adjective or an adverb and never as a verb, of those Words.txt holds and gives
// no `-ing` form, under which of them each is. policy/tools/generate_verbs writes both from Princeton WordNet 3.1, and
// its header says how to run it.
//
// They are data rather than code, and neither is edited by hand: a rule that needs a word added asks too much of its
// list, and should do less. The license they come under is in `Verbs.NOTICE`.
//
//go:embed Verbs.txt
var verbsFile []byte

// JoinedWordMark opens a word in Verbs.txt that makes another verb with the verb of its line.
const JoinedWordMark = "+"

// Verbs is a list of lowercase verbs, read from Verbs.txt.
type Verbs struct {
	// known is every verb.
	known map[string]bool
	// used is the verbs WordNet's texts use, the most used first.
	used []string
	// verbOfForm is the verb an irregular form is of, `sent` of send, the most used verb where two share a form.
	verbOfForm map[string]string
	// joined is the verbs of two words, with JoinedWordMark between the two, `check+out`.
	joined map[string]bool
}

// Has reports whether word is a verb in its plain form, spelled in lowercase.
func (verbs Verbs) Has(word string) bool {
	return verbs.known[word]
}

// Used is the verbs WordNet's texts use, the most used first. A message that suggests a verb takes it from these, since
// the rest of the list holds rare words, and rude ones, that nobody meant. The caller reads it and changes nothing.
func (verbs Verbs) Used() []string {
	return verbs.used
}

// OfIrregularForm is the verb an irregular form is of, and whether word is one: send for `sent`.
func (verbs Verbs) OfIrregularForm(word string) (string, bool) {
	verb, isForm := verbs.verbOfForm[word]
	return verb, isForm
}

// HasJoined reports whether verb and second are together a verb of two words that people also write as one: check and
// out.
func (verbs Verbs) HasJoined(verb string, second string) bool {
	return verbs.joined[verb+JoinedWordMark+second]
}

// KnownVerbs is the embedded Verbs.txt, read the first time a caller asks and never again, since only a project with an
// Api in it needs a verb. An invalid file panics on that first read, as KnownWords does and for its reason.
var KnownVerbs = sync.OnceValue(func() Verbs {
	verbs, loadError := loadVerbs(verbsFile)
	if loadError != nil {
		// Invariant: the file is embedded and its loader is tested, so a refusal here is a broken build of policy.
		panic(fmt.Sprintf("Verbs.txt: %v", loadError))
	}
	return verbs
})

// loadVerbs reads the file: the comment lines that open it, then one verb a line, how often it is used, its irregular
// forms, and after JoinedWordMark each word that makes another verb with it, a space between, each word lowercase ASCII
// letters alone. A verb listed twice or after one used less
// is refused, since the order is what chooses between two suggestions.
func loadVerbs(data []byte) (Verbs, error) {
	text, endsWithNewline := strings.CutSuffix(string(data), "\n")
	if !endsWithNewline {
		return Verbs{}, fmt.Errorf("the file does not end with a newline, so its last verb may be cut short")
	}
	verbs := Verbs{known: map[string]bool{}, verbOfForm: map[string]string{}, joined: map[string]bool{}}
	previousUses := 0
	for index, line := range strings.Split(text, "\n") {
		if len(verbs.known) == 0 && strings.HasPrefix(line, wordsCommentPrefix) {
			continue
		}
		verb, rest, _ := strings.Cut(line, " ")
		usesText, formsText, hasForms := strings.Cut(rest, " ")
		uses, usesError := strconv.Atoi(usesText)
		if !isLowercaseLetters(verb) || usesError != nil || uses < 0 {
			return Verbs{}, fmt.Errorf("line %d, %q, is not a lowercase verb and how often it is used", index+1, line)
		}
		if len(verbs.known) > 0 && uses > previousUses {
			return Verbs{}, fmt.Errorf("line %d, %q, is used more than the verb before it", index+1, line)
		}
		previousUses = uses
		if verbs.known[verb] {
			return Verbs{}, fmt.Errorf("line %d, %q, is listed twice", index+1, verb)
		}
		verbs.known[verb] = true
		if uses > 0 {
			verbs.used = append(verbs.used, verb)
		}
		if !hasForms {
			continue
		}
		for _, marked := range strings.Split(formsText, " ") {
			form, isJoined := strings.CutPrefix(marked, JoinedWordMark)
			if !isLowercaseLetters(form) {
				return Verbs{}, fmt.Errorf("line %d, %q, has a form that is not lowercase letters", index+1, line)
			}
			if isJoined {
				verbs.joined[verb+JoinedWordMark+form] = true
				continue
			}
			if _, isTaken := verbs.verbOfForm[form]; !isTaken {
				verbs.verbOfForm[form] = verb
			}
		}
	}
	if len(verbs.known) == 0 {
		return Verbs{}, fmt.Errorf("the file holds no verbs")
	}
	return verbs, nil
}
