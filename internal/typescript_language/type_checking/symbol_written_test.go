package type_checking

import "testing"

// TestSymbolWrittenUnderFailsClosedOnANilSymbol: a binding the checker couldn't name reads as written, so a caller
// asking whether it may trust the binding is told no. The answer comes before the checker or the node is read.
func TestSymbolWrittenUnderFailsClosedOnANilSymbol(test *testing.T) {
	test.Parallel()
	if !SymbolWrittenUnder(nil, nil, nil) {
		test.Fatal("a nil symbol read as never written, want written")
	}
}
