package check

import (
	"golang.org/x/tools/go/packages"
)

// The walk (#154dr43, #qbvtkfm, #prdxg5m): an extra build leaves untouched every package the host's run kept whose own
// inputs are the build's and whose import closure holds nothing that changed, never judging or analyzing it, and hands
// it the host's findings. What changed, D, is every package of the build's listing with list errors, with a reload
// pending or declined by an earlier load's check, whose portable digest is not the host entry's, that the host kept no
// entry of, or one that does not decode, and each the rules run on that has assembly files, when the build's platform
// is not the host's. A standard-library package the build holds in its own system store, which the host kept no entry
// of, is outside D when its portable digest is the host's: the host restored the same inputs from its own store. A
// package outside D whose closure holds a package of D is visited: restored by its own key when the build's own store
// holds it, declined when no verdict can judge its reads (unrestorableReads), and otherwise decided late by TypesHold.
//
// Soundness, by induction in topological order. Take an untouched package, P. Its own inputs are the host's, so it
// compiles the host's files and imports, by ID, what they import. Nothing its closure holds is in D, so each package
// it imports is outside D over a closure that holds nothing of D either, and by the hypothesis renders in the build as
// on the host, declares the same facts and gives the same answers. The base case imports nothing. A type check, a fact,
// an answer and a finding read a package's own files, what its imports export, and two inputs of the build's that no
// file or import holds, each kept by a guard outside the walk:
//
//   - its type sizes, which the checks of shifts, of atomic fields and of every `unsafe.Sizeof` read: a build measured
//     by other sizes than the host's restores nothing from it, so it has no walk (hostSizesDiffer);
//   - its platform, which asmdecl and framepointer judge assembly by: a package with assembly files that the rules run
//     on is checked from source on another platform than the host's, never restored (restoreFromHost). Their findings
//     are all they make of the platform, so what imports it reads the same, and its being in D only costs visits.
//
// So all P's are the host's, its findings among them. This asks nothing of what P's reads were, so it holds for a
// package kept with no reads a verdict can judge, never recorded or none at all.
//
// The closure is the build's, by package and never by path, and it cannot miss a change by differing from the host's.
// Follow the host's imports from P to a package the build lacks, or resolves to another test variant of the same path:
// the first package on the way whose imports are not the host's is in D, since the portable digest holds each import by
// its ID, and every package before it imports what it did on the host, so the build's closure of P holds it. Its files
// can be the host's all the same: `p_test` imports `p [p.test]` where p has tests in its own package, and p where a
// build leaves them all out.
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
