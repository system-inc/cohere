package option_schema

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestARefusedValueIsQuotedInWholeCharacters: a long option quoted in a refusal ends before the character its limit
// falls in. The quote's first byte is the text's opening quote.
func TestARefusedValueIsQuotedInWholeCharacters(test *testing.T) {
	test.Parallel()
	schema, compileError := Compile([]byte(`{"type": "array", "items": {"type": "number"}}`))
	if compileError != nil {
		test.Fatal(compileError)
	}
	start := strings.Repeat("a", 55)
	violation := schema.Validate([]json.RawMessage{json.RawMessage(`"` + start + `語 and more"`)})
	if violation == nil || !strings.HasSuffix(violation.Error(), `got "`+start+`...`) {
		test.Errorf("got %v", violation)
	}
}
