// Package looser is run with a limit of 3,000: this file of 3,001 lines is flagged at its 3,001st.
package looser

// fill to 3001 lines
const valueLast = 0 // want "This file is 3001 lines, over the 3000 a file may hold"
