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

	// outside is the one reason that is true of each file named outside the project's census (WrittenByCgo,
	// PlacedNotOurs), whatever reason the step that drops a finding there gives.
	outside map[string]Reason
}

// place is one rule in one file.
type place struct {
	rule string
	file string
}

// New is an account of nothing yet.
func New() *Account {
	return &Account{
		made:    map[place]int{},
		taken:   map[place]int{},
		printed: map[place]int{},
		dropped: map[Reason]map[place]int{},
		outside: map[string]Reason{},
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

// Dropped counts findings of the rule in file that a step did not hand on, and why. The step that drops them calls it,
// where it drops them.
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
// hash, and a finding lost there is a real one.
func (account *Account) WrittenByCgo(file string) {
	account.outside[file] = WrittenByCgo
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
	maps.Copy(account.outside, joined.outside)
}

// addCounts adds each count of added to the same place's of counts.
//
// Mutates: counts gains added's counts
func addCounts(counts map[place]int, added map[place]int) {
	for where, count := range added {
		counts[where] += count
	}
}

// Settle compares, for each rule and file, what came in, made and taken, with what went out, printed and dropped. holds
// is whether the project's census holds a file, Go or assembly, and a finding dropped in a file it doesn't hold is
// dropped for no reason but the one the account holds of that file (outside), whatever the step said, since every other
// reason is a claim about a file of the project's.
func (account *Account) Settle(holds func(file string) bool) Settlement {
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
			explained, isExplained := reason, reason != WrittenByCgo && reason != PlacedNotOurs
			if !holds(where.file) {
				explained, isExplained = account.outside[where.file]
			}
			if !isExplained {
				continue
			}
			settled.Dropped[explained] += count
			difference[where] -= count
		}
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
