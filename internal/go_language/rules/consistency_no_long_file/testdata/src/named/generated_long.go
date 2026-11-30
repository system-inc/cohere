// Package named is a file of 2,001 lines whose name holds the word generated without the *.generated.* shape.
package named

const lookalikeRawText = `a raw string
whose newlines are lines too`

/*
A block comment, whose lines count as well.
*/
// fill to 2001 lines
const lookalikeValueLast = 0 // want "This file is 2001 lines, over the 2000 a file may hold"
