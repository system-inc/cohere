package gate_test

import (
	"testing"

	"example.test/gate"
)

// externalAnswer stands in windows's build of the external test variant, `gate_test [gate.test]`.
func externalAnswer() string { return gate.Answer() }

// TestExternal keeps externalAnswer used.
func TestExternal(test *testing.T) {
	test.Parallel()
	if externalAnswer() != "a" {
		test.Fatal("Answer is not a")
	}
}
