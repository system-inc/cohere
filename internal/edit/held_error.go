package edit

// TransformHold is one place in a file that kept the transform from it, counted from 1, and what to say there.
type TransformHold struct {
	Line   int
	Column int
	Words  string
}

// HeldError is what a transform returns to decline a file for something in it that a person has to change. It is an
// ErrorSkipped, so the fixes land without it.
type HeldError struct {
	Reason string
	Holds  []TransformHold
}

func (held *HeldError) Error() string { return held.Reason }

// Unwrap makes it a skip.
func (held *HeldError) Unwrap() error { return ErrorSkipped }
