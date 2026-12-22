package findings_account

// Settlement is an account's totals and every rule and file they don't add up for. Made and Taken together are always
// Printed, every count of Dropped and every Count of Unaccounted, so a reader can add it up again.
type Settlement struct {
	Made    int
	Taken   int
	Printed int

	// Dropped is how many findings each reason explains, with no entry for one that explains none.
	Dropped map[Reason]int

	// Unaccounted are sorted by file, then rule, and nil when every finding is accounted for.
	Unaccounted []Unaccounted
}

// Unaccounted is one rule in one file whose findings don't add up. Count is how many came in and never went out, a
// finding lost, or, below 0, how many went out that never came in, a finding counted or written twice.
type Unaccounted struct {
	Rule  string
	File  string
	Count int
}
