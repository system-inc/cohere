package format

// Rewrite is what a run would make of one file: the bytes it holds and the bytes it is to hold.
type Rewrite struct {
	// From is the bytes To was made from, as the run read them. The file is written only while it still holds them, so
	// a line somebody saved while the run was on is never written over by a run that did not read it.
	From []byte

	// To is the bytes the file is to hold.
	To []byte
}
