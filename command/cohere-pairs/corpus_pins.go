package main

import (
	"slices"

	measuresettings "github.com/system-inc/cohere/steward"
)

// The corpora's pins. A pair measured here reads beside every pair measured on the same pins: a new pin moves every
// number at once and starts a new series, which is a decision of its own, made here and said in the commit that makes
// it. The reference corpus's tag is the one exception: it follows steward/Measure.jsonc (measureReference), so the
// reference a pair times is the one every landing's performance record times, and a refresh of it, a decision made
// there, moves both at once. Each nested pin, a submodule's commit, is read from the tree that pins it (gitlinkOf),
// never written down, so it cannot disagree with the commit above it.
const (
	// adamicCommit is adamic, which pins cohere at cohere/, and cohere its compiler at cohere/TypeScript/: adamic's
	// go.work uses ./cohere/TypeScript/tsc, so a corpus without both checks a workspace that does not build.
	adamicCommit = "217863c10426a4a9e03f74cefb9d789721d45d3f"
	// loomCommit is loom, release-0.8.1195, which has no submodules.
	loomCommit = "9510c6baddda7b04f1ac4fa5f927d627f9a01cb3"
)

// measureReference is the reference steward/Measure.jsonc names, read by steward's own reader
// (measuresettings.MeasureReference): its tag is the annotated tag of cohere the reference corpus is checked out at,
// and its name. A ruleset on GitHub keeps every `performance/` tag from moving or going, so its commit is read from the
// tag as the pair runs (referenceCommitOf). A file that doesn't read leaves it empty, and the pair refuses in the
// reader's words before it reads anything else (run).
var measureReference, measureReferenceError = measuresettings.MeasureReference()

// The corpora's names, which are their directories under --out's corpora and the first word of each raw output. The
// reference's name is its tag's, whose slash makes its directory and its raw outputs' one level deeper.
const (
	corpusRoot   = "root"
	corpusAdamic = "adamic"
	corpusLoom   = "loom"
)

// corpusReference is the reference corpus's name, its tag (measureReference).
var corpusReference = measureReference.Tag

// corpusOrder is the order the corpora are measured in: the smallest first, so a pair that is going to fail on
// something every corpus shares fails in the first minutes.
var corpusOrder = []string{corpusRoot, corpusReference, corpusLoom, corpusAdamic}

// measuredCorpora is corpusOrder without the corpora --skip names, in the same order: every corpus when it names none.
func measuredCorpora(skipped []string) []string {
	measured := []string{}
	for _, name := range corpusOrder {
		if !slices.Contains(skipped, name) {
			measured = append(measured, name)
		}
	}
	return measured
}

// The clones under --corpora the pins are read from.
const (
	adamicCloneName = "adamic"
	loomCloneName   = "loom"
)
