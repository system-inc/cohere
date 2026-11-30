// A file of 2,000 lines whose last line has no newline after it, still 2,000 lines.
package lookalike

const unterminatedRawText = `a raw string
whose newlines are lines too`

/*
A block comment, whose lines count as well.
*/
// fill to 2000 lines, no final newline
const valueNoFinalNewline = 0
