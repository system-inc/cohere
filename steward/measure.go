// Package steward holds the settings steward's measure reads, written by hand beside it and embedded, so steward's
// binary carries the reference of the tree it was built from. Loom's runner reads the same file at the base it judges
// and puts that reference's tag in the job's history, and steward refuses a tag that peels to any commit but the one
// its own file names (performanceReferenceIn), so a change that moves the reference is measured against it only once
// its base names it too.
package steward

import (
	"bytes"
	_ "embed"
)

//go:embed Measure.jsonc
var measureFile []byte

// MeasureFile is Measure.jsonc exactly as embedded: the reference every landing's measurement also times. A copy, so a
// caller that writes into it cannot change what the next caller reads.
func MeasureFile() []byte {
	return bytes.Clone(measureFile)
}
