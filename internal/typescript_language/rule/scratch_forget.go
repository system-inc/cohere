package rule

// ScratchForgets are the clears a scratch run calls.
var ScratchForgets []func()

func init() {
	ScratchForgets = append(ScratchForgets, func() { defaultLibraryGlobals.byChecker = nil })
}
