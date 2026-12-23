package recorded_reads

import "maps"

// gap is one read no verdict on the package that made it compares: what kind of read, of what, who read it and where,
// and the first package that did.
type gap struct {
	Kind    string
	Of      string
	Name    string
	By      string
	Reader  string
	Package string
}

// decline is a package no verdict could be held to, and why.
type decline struct {
	Package string
	Why     string
}

// declinedForErrors is why a package with type errors is declined: the host keeps no entry of one, so no build takes
// its findings.
const declinedForErrors = "it has type errors, and the host keeps nothing of it"

// judged is what the judgment of some packages came to.
type judged struct {
	// Packages is how many had their reads held to a verdict, and Declined how many have none, by why: no build takes
	// the host's findings for one of them.
	Packages int
	Declined []decline

	// Held is how many reads of rules a verdict compares, HeldOfAsking how many askingRule alone made, and
	// HeldOfChecker how many the type checker alone did, each once a package, and Readers the rules' analyzers that
	// made theirs.
	Held          int
	HeldOfAsking  int
	HeldOfChecker int
	Readers       map[string]bool

	// Asked is what askingRule read a part of, by name, and Unplaced how many reads are of no type or package that
	// the package judged can reach: an unnamed type's, or the type checker's of a package it made up.
	Asked    map[string]bool
	Unplaced int

	// Unheld is each read none does.
	Unheld []gap
}

// add adds what another judgment came to.
func (total *judged) add(came judged) {
	total.Packages += came.Packages
	total.Held += came.Held
	total.HeldOfAsking += came.HeldOfAsking
	total.HeldOfChecker += came.HeldOfChecker
	total.Unheld = append(total.Unheld, came.Unheld...)
	total.Unplaced += came.Unplaced
	total.Declined = append(total.Declined, came.Declined...)
	maps.Copy(total.Asked, came.Asked)
	maps.Copy(total.Readers, came.Readers)
}
