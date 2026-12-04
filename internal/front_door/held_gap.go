package front_door

// heldGap is what a hold kept uncounted (runGaps.Held). Files are the files in scope none of whose fixes was
// proposed, the run's own count of its files in scope once a phase has made it (countInScope), so never more than
// filesInScope says. Lint says lint did not run while it held, so none of their lint findings is counted either. By
// is every input that holds them, with the file that asks for each. Formatting reads no names and is checked as ever.
type heldGap struct {
	Files int         `json:"files"`
	Lint  bool        `json:"lint"`
	By    []heldInput `json:"by"`
}

// heldInput is one input that holds a run's fixes: the name or path it asks for, and the file that asks, relative to
// the project's root, a tsconfig for a types entry.
type heldInput struct {
	Input    string `json:"input"`
	Importer string `json:"importer"`
}

// countInScope makes the hold's files the run's count of its files in scope, inScope, once the type check or lint
// has made it, so the hold never counts a file the run does not, one an ignore pattern leaves out among them. A run
// with no hold is left as it is.
func (held *heldGap) countInScope(inScope int) {
	if held != nil {
		held.Files = inScope
	}
}
