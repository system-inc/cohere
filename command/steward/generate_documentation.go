package main

import (
	"github.com/system-inc/cohere/internal/documentation_data/paths"
	"github.com/system-inc/steward-go/source/steward"
)

// documentationExamplesNote is what generate's Documentation step says on every run and in explain: which files it
// owns it can't find drift in, and what checks them.
const documentationExamplesNote = "documentation/generated/examples is read back from the committed files, not " +
	"recaptured, so this step finds no drift in what an example holds; verify's Documentation step recaptures and " +
	"checks them"

// documentationDataGenerator runs documentationGenerator, which writes the website's data into
// documentation/generated, a directory the program alone writes, and every language's rule names into
// internal/rule_names/rule_names.generated.go, owned by name since the tests beside it are written by hand. Every run
// builds ./command/cohere into a temporary directory for cli.json.
//
// Its write runs without -capture, since recapturing the examples from the lint tests takes minutes, so it reads
// documentation/generated/examples back from the committed files. Generate then finds drift in every file rendered
// from them, and in an example the write removes as orphaned, but never in what an example holds, and its step says so
// on every run (documentationExamplesNote). Verify's Documentation step, whose -check recaptures, checks the examples.
// Owns names the whole directory, examples included, so an orphan the write removes is a Generated finding rather
// than a change left in the tree unseen. It is paths.Owned, which documentation_data's tests hold to what Build makes,
// read from a package that imports nothing, so steward links none of the rule registries Build reads. Its Check is
// -check-rendering, which judges what the write would change without writing.
var documentationDataGenerator = steward.Generator{
	Name:    "documentation",
	Owns:    paths.Owned(),
	InPlace: &steward.Tool{Name: "go", Arguments: []string{"run", documentationGenerator}},
	Check:   &steward.Tool{Name: "go", Arguments: []string{"run", documentationGenerator, "-check-rendering"}},
	Rerun:   "go run ./command/steward exec -- go run " + documentationGenerator,
}
