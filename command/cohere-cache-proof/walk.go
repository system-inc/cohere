package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// step is one tree of a walk and the road it was run by: a commit's, or an edit planted on the last one.
type step struct {
	// Tree is what is laid: a commit, or the name of a planted edit.
	Tree string `json:"tree"`
	Road string `json:"road"`
	// Before is what the cached run before a planted edit reused, which says whether the caches held the answer the
	// edit makes wrong. Absent from a commit's step.
	Before *account `json:"before,omitempty"`
	// Outcome is explained when a cold run gives the cached answer too (Explanation) and the exit code is the same.
	// One that moves the exit code differs, however it is explained, since it changes what a reader does.
	Outcome     outcome  `json:"outcome"`
	Explanation string   `json:"explanation,omitempty"`
	Differences []string `json:"differences,omitempty"`
	Account     account  `json:"account"`
	WarmSeconds float64  `json:"warmSeconds"`
	ColdSeconds float64  `json:"coldSeconds"`
	// ColdMoved is whether the cold answer is another than the step before's, so a cache that replayed it whole would
	// have been caught.
	ColdMoved bool `json:"coldMoved"`
	// AgainWhole is whether the second cached run, over the same tree, was answered whole from the run cache. Then the
	// next tree met a run cache that answers, so a stale whole replay there would have been seen.
	AgainWhole bool `json:"againWhole"`
}

// outcome is how a cached run's answer stands to a cold run's.
type outcome string

const (
	outcomeAgrees    outcome = "Agrees"
	outcomeDiffers   outcome = "Differs"
	outcomeExplained outcome = "Explained"
	// outcomeOpen is a planted case that differs through a hole known and not closed yet (plantedCase.open).
	outcomeOpen outcome = "Open"
	// outcomeEmpty is a planted case that agrees and tested no cache (plantedCase.emptiness), so it proved nothing.
	outcomeEmpty outcome = "Empty"
	// outcomeSpared is an empty case that says why it can't be anything else on its road (plantedCase.empty).
	outcomeSpared outcome = "Spared"
	// outcomeMisstated is a planted case that agrees and isn't what it says of itself (plantedCase.judge): its edit
	// moves no cold answer, or it is marked for a hole that has closed. The case is at fault, and no cached run.
	outcomeMisstated outcome = "Misstated"
)

// walk holds what a walk carries from step to step.
type walk struct {
	// root is the folder cohere runs in.
	root  string
	roads []road
	// kept is the folder a difference's evidence is written under.
	kept string
	// record receives each step as a JSON line, and shown a line a person reads.
	record io.Writer
	shown  io.Writer
	// caches are the folders holding a cache now, for the copy taken before each cached run.
	caches func() ([]string, error)
	// restore puts the tree's own files back as this step laid them, after a run that writes.
	restore func() error
	// lastCold is each road's cold answer at the step before.
	lastCold map[string]answer
	// judge, when set, has the last word on a step before it is recorded.
	judge func(made *step, by road)
	steps []step
}

// settle fills each road's cache as a person's is filled: a bare run, which fixes, formats and keeps what only a
// writing run keeps, then two of the road's own, so the walk's first step starts from a cache a second run has read.
func (taken *walk) settle() error {
	for _, each := range taken.roads {
		if _, fillError := each.run(taken.root, modeFilling); fillError != nil {
			return fillError
		}
		if restoreError := taken.restore(); restoreError != nil {
			return restoreError
		}
		for range 2 {
			settled, runError := taken.runAndRestore(each, modeCached)
			if runError != nil {
				return runError
			}
			taken.lastCold[each.name] = settled.answer
		}
		if checkError := taken.keepFixes(each); checkError != nil {
			return checkError
		}
	}
	return nil
}

// keepFixes ends a step of a road that checks first with a run that only checks, on the road's own cache and over the
// tree as it is laid. A run that writes keeps the findings of the text it leaves, so after one the cache holds nothing
// of a file it fixed, and the next works every fix out afresh: a wrong fix kept in a cache would never be written. The
// check overwrites what the writing run kept, which is why the bare road goes without one.
func (taken *walk) keepFixes(each road) error {
	if !each.checksFirst {
		return nil
	}
	_, checkError := each.run(taken.root, modeChecking)
	return checkError
}

// runBeforeEdit runs each over the tree an edit is about to be planted on, and returns the run's answer and what the
// road's cache held of that tree. A road that checks first is asked by its check: its writing run counts the files of
// the text it leaves, and the cache holds those of the text as it is laid.
func (taken *walk) runBeforeEdit(each road) (answer, account, error) {
	held := account{}
	if each.checksFirst {
		checked, checkError := each.run(taken.root, modeChecking)
		if checkError != nil {
			return answer{}, account{}, checkError
		}
		held = checked.answer.account
	}
	made, runError := taken.runAndRestore(each, modeCached)
	if runError != nil {
		return answer{}, account{}, runError
	}
	if !each.checksFirst {
		held = made.answer.account
	}
	return made.answer, held, taken.keepFixes(each)
}

// runAndRestore runs each over the tree and puts the tree back if the road's runs write.
func (taken *walk) runAndRestore(each road, ran mode) (ranRun, error) {
	made, runError := each.run(taken.root, ran)
	if runError != nil || !each.cold.writes {
		return made, runError
	}
	return made, taken.restore()
}

// compare runs the laid tree by every road, warm on the cache the last step left and then cold, and records whether
// they agree. A cached run is then run once more, which the run cache answers whole when nothing moved, and is held to
// the same cold answer.
func (taken *walk) compare(tree string) error {
	colds := map[coldKind]ranRun{}
	for _, each := range taken.roads {
		before, copyError := taken.copyCaches()
		if copyError != nil {
			return copyError
		}
		warm, warmError := taken.runAndRestore(each, modeCached)
		if warmError != nil {
			return warmError
		}
		cold, isRun := colds[each.cold]
		if !isRun {
			ran, coldError := taken.runAndRestore(each, modeCold)
			if coldError != nil {
				return coldError
			}
			cold = ran
			colds[each.cold] = cold
		}
		again, againError := taken.runAndRestore(each, modeCached)
		if againError != nil {
			return againError
		}
		made := step{Tree: tree, Road: each.name, Outcome: outcomeAgrees, Account: warm.answer.account,
			WarmSeconds: warm.seconds, ColdSeconds: cold.seconds, AgainWhole: again.answer.account.ReplayedWhole,
			ColdMoved: len(differences(taken.lastCold[each.name], cold.answer)) > 0}
		cached, judgeError := taken.judgeCached(&made, each, []answer{warm.answer, again.answer}, cold.answer)
		if judgeError != nil {
			return judgeError
		}
		if made.Outcome != outcomeAgrees {
			if keepError := taken.keep(made, before, cached, cold.answer); keepError != nil {
				return keepError
			}
		}
		if removeError := removeCopies(before); removeError != nil {
			return removeError
		}
		if checkError := taken.keepFixes(each); checkError != nil {
			return checkError
		}
		taken.lastCold[each.name] = cold.answer
		if taken.judge != nil {
			taken.judge(&made, each)
		}
		if recordError := taken.recordStep(made); recordError != nil {
			return recordError
		}
	}
	return nil
}

// secondRun opens each difference of a step's second cached run.
const secondRun = "on the second cached run, "

// judgeCached holds each cached answer of a step to its cold one, the first cached run's and then the second's, and
// returns the one whose evidence is kept. A step is explained only when every cached run that differs is, each by a
// cold run that says the same as it, exit code included. A second run that says what the first did was judged with it.
//
// Mutates: made its outcome, differences and explanation become what the answers come to
func (taken *walk) judgeCached(made *step, by road, cached []answer, cold answer) (answer, error) {
	kept := cached[0]
	for index, each := range cached {
		found := differences(each, cold)
		if len(found) == 0 || index > 0 && len(differences(each, cached[0])) == 0 {
			continue
		}
		explanation, explainError := taken.explain(by, each)
		if explainError != nil {
			return answer{}, explainError
		}
		isExplained := explanation != "" && each.exitCode == cold.exitCode
		if made.Outcome == outcomeAgrees || made.Outcome == outcomeExplained && !isExplained {
			kept = each
			made.Outcome, made.Explanation = outcomeDiffers, explanation
			if isExplained {
				made.Outcome = outcomeExplained
			}
		}
		for _, line := range found {
			if index > 0 {
				line = secondRun + line
			}
			made.Differences = append(made.Differences, line)
		}
	}
	return kept, nil
}

// recordStep keeps made, writes it as a JSON line and shows it.
func (taken *walk) recordStep(made step) error {
	taken.steps = append(taken.steps, made)
	encoded, encodeError := json.Marshal(made)
	if encodeError != nil {
		return encodeError
	}
	if _, writeError := fmt.Fprintf(taken.record, "%s\n", encoded); writeError != nil {
		return writeError
	}
	lint := "lint ran"
	if !made.Account.LintReached {
		lint = "lint not reached"
	}
	more := ""
	if made.Account.TypesReplayed > 0 {
		more = fmt.Sprintf(", %d files' types", made.Account.TypesReplayed)
	}
	if made.Account.RulesReplayed+made.Account.RulesRanAgain > 0 {
		more += fmt.Sprintf(", rules that read other files %d times and %d run again", made.Account.RulesReplayed,
			made.Account.RulesRanAgain)
	}
	if made.Account.FilesFixed > 0 {
		more += fmt.Sprintf(", %d files fixed", made.Account.FilesFixed)
	}
	if made.Account.SlowFiles > 0 {
		more += ", a file said to be slow"
	}
	if _, writeError := fmt.Fprintf(taken.shown,
		"%-9s %s, %s: %d of %d files replayed%s, %s; cached %.1f s, cold %.1f s\n",
		made.Outcome, made.Tree, made.Road, made.Account.FilesReplayed, made.Account.FilesInScope, more, lint,
		made.WarmSeconds, made.ColdSeconds); writeError != nil {
		return writeError
	}
	if made.Explanation != "" {
		if _, writeError := fmt.Fprintf(taken.shown, "    %s\n", made.Explanation); writeError != nil {
			return writeError
		}
	}
	for _, line := range made.Differences {
		if _, writeError := fmt.Fprintf(taken.shown, "    %s\n", line); writeError != nil {
			return writeError
		}
	}
	return nil
}

// checkerCounts are the numbers of checkers a difference is asked about.
var checkerCounts = []string{"1", "2", "8"}

// explain says why cached, the answer that differs, isn't cold when the cache isn't the reason, and nothing when it
// can't: a cold run of the same tree by the same road, or one with another number of checkers, that gives the cached
// answer to the letter.
// The compiler orders some unnamed types by when a checker made them (#q58hggf), so which files a run checks, and on
// how many checkers, can move a union's words. A stale answer that a cold run on some number of checkers happens to
// give too is excused with it, so each excuse is counted and said, and one that moves the exit code is never taken.
func (taken *walk) explain(each road, cached answer) (string, error) {
	repeated, repeatError := taken.runAndRestore(each, modeCold)
	if repeatError != nil {
		return "", repeatError
	}
	if len(differences(cached, repeated.answer)) == 0 {
		return "a second cold run gives the cached answer too, so two cold runs of this tree differ and the cache " +
			"isn't what decides", nil
	}
	for _, count := range checkerCounts {
		counted, countedError := taken.runAndRestore(each.on(count), modeCold)
		if countedError != nil {
			return "", countedError
		}
		// Under the variable cohere says its count on stderr, which no other run does. Every other line is held.
		counted.answer.errorLines = slices.DeleteFunc(counted.answer.errorLines, func(line string) bool {
			return line == "checkers: "+count+", under "+checkersVariable
		})
		if len(differences(cached, counted.answer)) == 0 {
			return "a cold run on " + count + " checkers gives the cached answer too, so the order types were made " +
				"in decides it and not the cache (#q58hggf)", nil
		}
	}
	return "", nil
}

// cacheCopy is a cache folder as it stood before a run.
type cacheCopy struct {
	original string
	copied   string
}

// copyCaches copies every cache folder aside, so a difference can be run again from the cache that made it.
func (taken *walk) copyCaches() ([]cacheCopy, error) {
	folders, folderError := taken.caches()
	if folderError != nil {
		return nil, folderError
	}
	copies := []cacheCopy{}
	for index, folder := range folders {
		each := cacheCopy{original: folder, copied: filepath.Join(taken.kept, fmt.Sprintf("before-%d", index))}
		if copyError := copyPath(folder, each.copied); copyError != nil {
			return nil, copyError
		}
		copies = append(copies, each)
	}
	return copies, nil
}

// removeCopies removes the copies copyCaches made that keep left in place.
func removeCopies(copies []cacheCopy) error {
	joined := []error{}
	for _, each := range copies {
		joined = append(joined, os.RemoveAll(each.copied))
	}
	return errors.Join(joined...)
}

// keep writes what a difference needs to be run again: both answers, the caches as the last step left them, and the
// commands, in a folder named for the step.
func (taken *walk) keep(made step, before []cacheCopy, cached answer, cold answer) error {
	folder := filepath.Join(taken.kept, fmt.Sprintf("%03d-%s-%s", len(taken.steps),
		strings.ReplaceAll(made.Tree, "/", "-"), strings.ReplaceAll(made.Road, " ", "-")))
	if makeError := os.MkdirAll(folder, 0o755); makeError != nil {
		return makeError
	}
	restore := ""
	for index, each := range before {
		name := fmt.Sprintf("cache-%d", index)
		if renameError := os.Rename(each.copied, filepath.Join(folder, name)); renameError != nil {
			return renameError
		}
		restore += fmt.Sprintf("%s holds what %s held before the cached run.\n", name, each.original)
	}
	contents := map[string]string{
		"cached.jsonl": strings.Join(cached.lines, "\n") + "\n",
		"cold.jsonl":   strings.Join(cold.lines, "\n") + "\n",
		"again.txt": fmt.Sprintf("%s by the road %q: %s\n\nTo run it again: lay %s in %s, put each cache back in its "+
			"place, and run the road's command once as it is and once with --no-cache.\n\n%s\n%s\n",
			made.Tree, made.Road, made.Outcome, made.Tree, taken.root, restore, strings.Join(made.Differences, "\n")),
	}
	for name, text := range contents {
		if writeError := os.WriteFile(filepath.Join(folder, name), []byte(text), 0o644); writeError != nil {
			return writeError
		}
	}
	return nil
}
