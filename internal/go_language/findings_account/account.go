// Package findings_account counts what became of every finding a Go check makes, so one a step drops without saying so
// is named rather than read as a clean run. What came in is counted as each rule reports, and each way out counts its
// own where it happens. Neither count is ever computed from the other, so a step that loses a finding, whichever it is,
// leaves the two apart, and Settle says for which rule and file.
package findings_account

import (
	"cmp"
	"maps"
	"path/filepath"
	"slices"
)

// cgoTypesFile is the name cgo gives the file it writes of its own for each package that imports "C", which declares
// what its translations of the package's files call. go reads no file of a project whose name opens with `_`, so no
// file a person wrote is compiled under it.
const cgoTypesFile = "_cgo_gotypes.go"

// Account is what became of the findings of one build's rules, or, once each build's is joined into one (Join), of a
// run's. It's held by rule and file, never by finding, since one tree can hold over a hundred thousand of them. One
// goroutine at a time may use it.
type Account struct {
	made    map[place]int
	taken   map[place]int
	printed map[place]int
	dropped map[Reason]map[place]int

	// writtenByCgo are the files cgo made of its own for the packages the rules ran on (WrittenByCgo).
	writtenByCgo map[string]bool
}

// place is one rule in one file.
type place struct {
	rule string
	file string
}

// New is an account of nothing yet.
func New() *Account {
	return &Account{
		made:         map[place]int{},
		taken:        map[place]int{},
		printed:      map[place]int{},
		dropped:      map[Reason]map[place]int{},
		writtenByCgo: map[string]bool{},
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

// WrittenByCgo marks the file cgo made of its own for a package, the one of compiled, the files the package's build
// compiled, that is named as cgo names it and is none of written, the package's files as their authors wrote them.
// Whatever step then drops a finding in it, the reason is WrittenByCgo. The package's own lists decide it, never where
// the file lies, since cgo's translation of a file the project does hold lies beside it in the build cache, and a
// finding lost there is a real one.
func (account *Account) WrittenByCgo(compiled []string, written []string) {
	for _, file := range compiled {
		if filepath.Base(file) == cgoTypesFile && !slices.Contains(written, file) {
			account.writtenByCgo[file] = true
		}
	}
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
	maps.Copy(account.writtenByCgo, joined.writtenByCgo)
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
// dropped for no reason, whatever the step said, since every reason but WrittenByCgo is a claim about a file of the
// project's.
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
			explained := reason
			switch isHeld := holds(where.file); {
			case isHeld && reason == WrittenByCgo, !isHeld && !account.writtenByCgo[where.file]:
				continue
			case !isHeld:
				explained = WrittenByCgo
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
