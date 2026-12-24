package check

import (
	"golang.org/x/tools/go/packages"
)

// The walk (#154dr43, #qbvtkfm, #prdxg5m): an extra build leaves untouched every package the host's run kept whose own
// inputs are the build's and whose import closure holds nothing that changed, never judging or analyzing it, and hands
// it the host's findings. What changed, D, is every package of the build's listing the host kept no entry of, whose
// portable digest is not the host entry's, with list errors, with a reload pending, or that an earlier load's check
// declined. A package outside D whose closure holds a package of D is visited: decided late by TypesHold, and held or
// declined.
//
// Soundness, by induction in topological order. Take an untouched package, P. Its own inputs are the host's, so it
// compiles the host's files and imports what they import. Nothing its closure holds is in D, so each package it imports
// is outside D over a closure that holds nothing of D either, and by the hypothesis renders in the build as on the
// host, declares the same facts and gives the same answers. A type check, a fact and an answer read a package's own
// files and what its imports export, so P's are the host's too, and so are its findings. The base case imports nothing.
// This asks nothing of what P's reads were, so it holds for a package kept with no reads a verdict can judge, never
// recorded or none at all.
//
// The closure is the build's, by package and never by path, and it cannot miss a change by differing from the host's.
// Follow the host's imports from P to a package the build lacks, or resolves to another test variant of the same path:
// the first package on the way whose imports are not the host's has other files than the host's, so it is in D, and
// every package before it imports what it did on the host, so the build's closure of P holds it.
//
// An untouched package loses only its root actions: no rule runs on it, and the build has no say on its files. When a
// package the build checks or visits imports it, the analyzers that learn facts run over it as over any import, and
// those actions restore its facts from the host's entry, on its types read from the host's export data.
//
// A decline at check reloads the build with the declined package in D, so every package above it is visited in the
// reload, and judged again against it as checked from source (decideHostRestores).

// untouchedOf are the packages of candidates, each outside changed, whose import closure holds no package of changed,
// which is D.
func untouchedOf(
	candidates []*packages.Package,
	changed map[*packages.Package]bool,
) map[*packages.Package]bool {
	reachesChange := closureHolds(changed)
	untouched := map[*packages.Package]bool{}
	for _, candidate := range candidates {
		if !reachesChange(candidate) {
			untouched[candidate] = true
		}
	}
	return untouched
}

// closureHolds is whether an importer's import closure holds a package of held, each importer's answer kept once
// asked.
func closureHolds(held map[*packages.Package]bool) func(importer *packages.Package) bool {
	answers := map[*packages.Package]bool{}
	var holds func(importer *packages.Package) bool
	holds = func(importer *packages.Package) bool {
		if known, isKnown := answers[importer]; isKnown {
			return known
		}
		answers[importer] = false
		for _, imported := range importer.Imports {
			if held[imported] || holds(imported) {
				answers[importer] = true
				return true
			}
		}
		return false
	}
	return holds
}
