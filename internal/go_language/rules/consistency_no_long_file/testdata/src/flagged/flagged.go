// Package flagged is a file of 2,001 lines, one over the limit, flagged at the start of its last line.
package flagged

const flaggedRawText = `a raw string
whose newlines are lines too`

/*
A block comment, whose lines count as well.
*/
// fill to 2001 lines
const valueLast = 0 // want "This file is 2001 lines, over the 2000 a file may hold"
