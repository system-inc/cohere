package invalid_struct_tag

import (
	"strings"
	"testing"
)

// TestAnUnterminatedNameIsQuotedInWholeCharacters: a tag's name quoted in part ends before the character its limit of
// ten bytes falls in.
func TestAnUnterminatedNameIsQuotedInWholeCharacters(test *testing.T) {
	test.Parallel()
	_, _, consumeError := consumeTagOption("'aaaaaaaa語 and more")
	if consumeError == nil || !strings.HasSuffix(consumeError.Error(), "not terminated: 'aaaaaaaa...") {
		test.Errorf("got %v", consumeError)
	}
}
