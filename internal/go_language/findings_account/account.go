// Package findings_account counts what became of every finding a Go check makes, so one a step drops without saying so
// is named rather than read as a clean run. What came in is counted as each rule reports, and each way out counts its
// own where it happens. Neither count is ever computed from the other, so a step that loses a finding, whichever it is,
// leaves the two apart, and Settle says for which rule and file.
package findings_account

import (
	"cmp"
	"maps"
	"slices"
)

// Account is what became of the findings of one build's rules, or, once each build's is joined into one (Join), of a
// run's. It's held by rule and file, never by finding, since one tree can hold over a hundred thousand of them. So one
// finding lost and another counted twice, of one rule in one file, cancel, and the account reads as adding up. One
// goroutine at a time may use it.
type Account struct {
	made    map[place]int
	taken   map[place]int
	printed map[place]int
	dropped map[Reason]map[place]int

	moved map[move]int

	// outside is the one reason that is true of each file named outside the project's census (WrittenByCgo, Translated,
	// PlacedNotOurs), whatever reason the step that drops a finding there gives.
	outside map[string]Reason

	// originals is, by each translation cgo made, the file it translates (Translated), the one file a finding made in
	// the translation can move to.
	originals map[string]string
}

// move is one rule's findings made in one file and placed in another.
type move struct {
	rule string
	from string
	to   string
}

// place is one rule in one file.
type place struct {
	rule string
	file string
}

// New is an account of nothing yet.
func New() *Account {
	return &Account{
		made:      map[place]int{},
		taken:     map[place]int{},
		printed:   map[place]int{},
		dropped:   map[Reason]map[place]int{},
		moved:     map[move]int{},
		outside:   map[string]Reason{},
		originals: map[string]string{},
	}
}

// Made counts findings the rule made in file.
func (account *Account) Made(rule string, file string, findings int) {
	account.made[place{rule: rule, file: file}] += findings
}

// Taken counts findings of the rule in file that a build took from the host's run rather than make: the host's account
// holds them as made, so a run's findings are each made once, however many builds show them.
func (account *Account) Taken(rule string, file string, findings int) {
	account.taken[place{rule: rule, file: file}] += findings
}

// Moved counts findings the rule made in the file from that the run holds in the file to from then on, as one made in
// cgo's translation of a file is placed in the file as written. It explains nothing: it takes them out of the one and
// puts them in the other, where they are printed or dropped as any other. Settle takes a move only from a translation
// to the file it translates (Translated), so a finding placed in any other file is named as lost in the one and as
// never made in the other.
func (account *Account) Moved(rule string, from string, to string, findings int) {
	account.moved[move{rule: rule, from: from, to: to}] += findings
}

// Dropped counts findings of the rule in file that a step did not hand on, and why, Unexplained when the step knows no
// reason. The step that drops them calls it, where it drops them.
func (account *Account) Dropped(reason Reason, rule string, file string, findings int) {
	if account.dropped[reason] == nil {
		account.dropped[reason] = map[place]int{}
	}
	account.dropped[reason][place{rule: rule, file: file}] += findings
}

// Printed counts findings of the rule in file written as records.
func (account *Account) Printed(rule string, file string, findings int) {
	account.printed[place{rule: rule, file: file}] += findings
}

// WrittenByCgo marks file as one cgo made of its own for a package the rules ran on, so whatever step drops a finding
// in it, the reason is WrittenByCgo. The caller reads the file to know it for cgo's own, never where it lies, since
// cgo's translation of a file the project does hold lies beside it in the build cache, both named by their contents'
// hash (Translated).
func (account *Account) WrittenByCgo(file string) {
	account.outside[file] = WrittenByCgo
}

// Translated marks translation as cgo's of original, a file of a package the rules ran on. A finding in the author's
// own text moves to original (Moved), so one still in translation is in the text cgo wrote around it, and whatever step
// drops it, the reason is WrittenByCgo.
func (account *Account) Translated(translation string, original string) {
	account.outside[translation] = WrittenByCgo
	account.originals[translation] = original
}

// PlacedNotOurs marks file as one the settings place in a package the rules ran on, so whatever step drops a finding
// in it, the reason is PlacedNotOurs while the census doesn't hold it.
func (account *Account) PlacedNotOurs(file string) {
	account.outside[file] = PlacedNotOurs
}

// Join adds every count of joined to account's own, as a run adds each build's to one. A nil joined, a build's whose
// load found a type error and ran no rule, adds none.
func (account *Account) Join(joined *Account) {
	if joined == nil {
		return
	}
	addCounts(account.made, joined.made)
	addCounts(account.taken, joined.taken)
	addCounts(account.printed, joined.printed)
	for reason, counts := range joined.dropped {
		if account.dropped[reason] == nil {
			account.dropped[reason] = map[place]int{}
		}
		addCounts(account.dropped[reason], counts)
	}
	for moving, count := range joined.moved {
		account.moved[moving] += count
	}
	maps.Copy(account.outside, joined.outside)
	maps.Copy(account.originals, joined.originals)
}

// addCounts adds each count of added to the same place's of counts.
//
// Mutates: counts gains added's counts
func addCounts(counts map[place]int, added map[place]int) {
	for where, count := range added {
		counts[where] += count
	}
}

// Settle compares, for each rule and file, what came in, made and taken, with what went out, printed and dropped, once
// each move is made. holds is whether the project's census holds a file, Go or assembly, and says what the project says
// of any path, Unexplained when it says nothing.
//
// In a file the census holds, a finding is dropped for the reason its step gave. In any other, as a C header beside a
// package's Go files or an output of cgo in the build cache, it's dropped for the one reason true of the file, the one
// the account names it by (outside) or else the one the project says, whatever the step said, and where nothing speaks
// for the file, for none. A crash alone is of the rule and the package, so it stands in any file that has a reason.
func (account *Account) Settle(holds func(file string) bool, says func(file string) Reason) Settlement {
	settled := Settlement{Dropped: map[Reason]int{}}
	// What came in less what went out, by rule and file: nothing where every finding is accounted for.
	difference := map[place]int{}
	for where, count := range account.made {
		settled.Made += count
		difference[where] += count
	}
	for where, count := range account.taken {
		settled.Taken += count
		difference[where] += count
	}
	for where, count := range account.printed {
		settled.Printed += count
		difference[where] -= count
	}
	for reason, counts := range account.dropped {
		for where, count := range counts {
			explained := reason
			switch isHeld := holds(where.file); {
			case isHeld && (reason == WrittenByCgo || reason == PlacedNotOurs):
				explained = Unexplained
			case !isHeld:
				explained = cmp.Or(account.outside[where.file], says(where.file))
				if reason == Crashed && explained != Unexplained {
					explained = Crashed
				}
			}
			if explained == Unexplained {
				continue
			}
			settled.Dropped[explained] += count
			difference[where] -= count
		}
	}
	for moving, count := range account.moved {
		if account.originals[moving.from] != moving.to {
			continue
		}
		difference[place{rule: moving.rule, file: moving.from}] -= count
		difference[place{rule: moving.rule, file: moving.to}] += count
	}
	for where, count := range difference {
		if count != 0 {
			settled.Unaccounted = append(settled.Unaccounted,
				Unaccounted{Rule: where.rule, File: where.file, Count: count})
		}
	}
	slices.SortFunc(settled.Unaccounted, func(left Unaccounted, right Unaccounted) int {
		return cmp.Or(cmp.Compare(left.File, right.File), cmp.Compare(left.Rule, right.Rule))
	})
	return settled
}
