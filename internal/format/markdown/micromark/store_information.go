package micromark

// storeInformation is upstream's Info: where events were when an attempt started, and how to go back. Upstream's
// restore is a closure over the saved state; here the state is the struct's own fields and restore a method,
// so taking one allocates only the copy of the stack it must keep.
type storeInformation struct {
	from int

	context          *TokenizeContext
	point            Point
	previous         Code
	currentConstruct *Construct
	stack            []*Token
}

// restore puts the tokenizer back where store found it.
func (storeInformation *storeInformation) restore() {
	context := storeInformation.context
	context.point = storeInformation.point
	context.Previous = storeInformation.previous
	context.CurrentConstruct = storeInformation.currentConstruct
	context.Events = context.Events[:storeInformation.from]
	// Copied into the stack's own array rather than taking the saved copy's: that copy has no room past
	// its length, so the next enter would reallocate it, after every attempt that fails (#vbjv3d6).
	context.stack = append(context.stack[:0], storeInformation.stack...)
	context.accountForPotentialSkip()
}
