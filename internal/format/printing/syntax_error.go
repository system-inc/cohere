package printing

// SyntaxFailure is where a parser stopped reading a source that doesn't parse, and why.
type SyntaxFailure struct {
	// Reason is the parser's own words, without the place, which Line and Column hold.
	Reason string
	// Line and Column are the place, both counted from 1, the column as the parser counts it. Zero where the parser
	// named none.
	Line   int
	Column int
}

type syntaxError struct {
	error
	failure SyntaxFailure
}

func (marked syntaxError) Unwrap() error { return marked.error }
