package native

import "fmt"

// FreedDirectiveError is formatting refused, since the formatted text would bring a TypeScript directive to code it
// doesn't reach in the source.
type FreedDirectiveError struct {
	// Directive is the directive as it is written, `@ts-ignore`.
	Directive string
	// Line and Column are where its comment starts in the source, both counted from 1, the column in bytes.
	Line   int
	Column int
}

func (freed FreedDirectiveError) Error() string {
	return fmt.Sprintf("it holds a `%s` that a line in between keeps from the code below, and formatting would "+
		"bring it there, to hide type errors it doesn't hide now: take it out, or put it right above the code it's for",
		freed.Directive)
}
