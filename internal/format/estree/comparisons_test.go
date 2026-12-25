package estree

import "testing"

// The two readings of a file agree on what is code only when they find the same comments, so one that finds another
// is not trusted, whatever tree it gives (#ac18der).
func TestTwoReadingsThatFindDifferentCommentsAreNotTrusted(test *testing.T) {
	test.Parallel()
	const fileName = "a.js"
	read := ParseSourceFile(fileName, "f(a < b, c > (d)); // one\n")
	comments := collectComments(read)
	if len(comments) != 1 {
		test.Fatalf("the file holds %d comments, want 1", len(comments))
	}
	if _, isTrusted := parseComparisons(read, fileName, comments, nil); !isTrusted {
		test.Error("a file both readings find the same comment in is refused")
	}
	moved := New("Line", comments[0].Start()+1, comments[0].End(), []Property{{"value", String(" one")}})
	for name, other := range map[string][]*Node{"none": nil, "one that starts elsewhere": {moved}} {
		if _, isTrusted := parseComparisons(read, fileName, other, nil); isTrusted {
			test.Errorf("a first reading that found %s is trusted", name)
		}
	}
}
