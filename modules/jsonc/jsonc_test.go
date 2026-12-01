package jsonc_test

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/modules/jsonc"
)

// Each mutant below must make a test fail:
//
//	Standardize keeping a trailing comma: TestStandardizeMakesJsoncJson
//	Standardize reading // inside a string as a comment: TestStandardizeMakesJsoncJson
//	Standardize blanking a block comment's newline: TestStandardizeMakesJsoncJson
//	ObjectMembers keeping the last of a key set twice: TestObjectMembersRefusesWhatIsNotOneObject

// Standardize makes each comment and trailing comma spaces and leaves every other byte where it was, so the
// result is as long as the file and its newlines are the file's own.
func TestStandardizeMakesJsoncJson(test *testing.T) {
	test.Parallel()
	for name, testCase := range map[string]struct {
		contents string
		want     string
	}{
		"a line comment": {
			contents: "{} // x\n",
			want:     "{}     \n",
		},
		"a block comment keeps its newlines": {
			contents: "{/* a\r\nb */}",
			want:     "{    \r\n    }",
		},
		"a trailing comma in an array": {
			contents: "[1, 2,]",
			want:     "[1, 2 ]",
		},
		"a trailing comma in an object": {
			contents: `{"a": 1,}`,
			want:     `{"a": 1 }`,
		},
		"a trailing comma before white space and a comment": {
			contents: "[1, // x\n]",
			want:     "[1      \n]",
		},
		"comment marks inside strings": {
			contents: `["a//b", "c/*d*/", "e\"//f"]`,
			want:     `["a//b", "c/*d*/", "e\"//f"]`,
		},
		"a comma and a bracket inside a string": {
			contents: `["a,]"]`,
			want:     `["a,]"]`,
		},
		"a string ending in an escaped backslash": {
			contents: "[\"a\\\\\", // x\n]",
			want:     "[\"a\\\\\"      \n]",
		},
		"commas with no value before them, left for the decoder": {
			contents: "[,] {,} [1,,]",
			want:     "[,] {,} [1,,]",
		},
	} {
		standardized, standardizeError := jsonc.Standardize([]byte(testCase.contents))
		if standardizeError != nil || string(standardized) != testCase.want {
			test.Errorf("%s: standardized as %q (%v), want %q", name, standardized, standardizeError, testCase.want)
		}
	}
}

// Standardize refuses a block comment that never closes, since what follows its opening is no longer JSON.
func TestStandardizeRefusesABlockCommentNeverClosed(test *testing.T) {
	test.Parallel()
	standardized, standardizeError := jsonc.Standardize([]byte(`{"include": [] /* `))
	if want := "a /* comment is never closed"; standardizeError == nil || standardizeError.Error() != want {
		test.Errorf("standardized as %q (%v), want %q", standardized, standardizeError, want)
	}
}

// ObjectMembers reads an object's members, each left as the JSON the file wrote.
func TestObjectMembersReadsAnObject(test *testing.T) {
	test.Parallel()
	members, membersError := jsonc.ObjectMembers([]byte(`{"a": 1, "b": [true, "c"]}`), "the project")
	if membersError != nil {
		test.Fatal(membersError)
	}
	if got, want := slices.Sorted(maps.Keys(members)), []string{"a", "b"}; !slices.Equal(got, want) {
		test.Errorf("the members are %q, want %q", got, want)
	}
	if string(members["a"]) != "1" || string(members["b"]) != `[true, "c"]` {
		test.Errorf("a is %s and b is %s", members["a"], members["b"])
	}
}

// ObjectMembers refuses anything but one object with each key once, naming the object by its subject.
func TestObjectMembersRefusesWhatIsNotOneObject(test *testing.T) {
	test.Parallel()
	for name, testCase := range map[string]struct {
		contents string
		want     string
	}{
		"a key set twice": {
			contents: `{"a": 1, "a": 2}`,
			want:     "the project sets a twice",
		},
		"a key set twice to the same value": {
			contents: `{"a": 1, "b": 2, "a": 1}`,
			want:     "the project sets a twice",
		},
		"an array": {
			contents: `[1]`,
			want:     "the project is not an object",
		},
		"a string": {
			contents: `"a"`,
			want:     "the project is not an object",
		},
		"nothing": {
			contents: "",
			want:     "the project is empty",
		},
		"white space alone": {
			contents: " \n\t",
			want:     "the project is empty",
		},
		"a second object": {
			contents: `{} {}`,
			want:     "the project is followed by more than white space",
		},
		"text after the object": {
			contents: `{} x`,
			want:     "the project is followed by more than white space",
		},
		"a value missing": {
			contents: `{"a": }`,
			want:     "invalid character '}' looking for beginning of value",
		},
	} {
		members, membersError := jsonc.ObjectMembers([]byte(testCase.contents), "the project")
		if membersError == nil {
			test.Errorf("%s: read as %v, want %q", name, members, testCase.want)
			continue
		}
		if membersError.Error() != testCase.want {
			test.Errorf("%s: refused as %q, want %q", name, membersError, testCase.want)
		}
	}
}

// A syntax error in a standardized file is encoding/json's own, at the offset of the byte in the file as
// written, comments and all, so a caller can point at the line.
func TestASyntaxErrorIsAtTheFilesOwnOffset(test *testing.T) {
	test.Parallel()
	contents := "/* a\n comment */ {\"a\": [1,], // b\n\"b\": }"
	standardized, standardizeError := jsonc.Standardize([]byte(contents))
	if standardizeError != nil {
		test.Fatal(standardizeError)
	}
	members, membersError := jsonc.ObjectMembers(standardized, "the project")
	var syntaxError *json.SyntaxError
	if !errors.As(membersError, &syntaxError) {
		test.Fatalf("read as %v (%v), want a syntax error", members, membersError)
	}
	// The decoder's offset is just past the byte it refused.
	if want := int64(strings.LastIndex(contents, "}") + 1); syntaxError.Offset != want {
		test.Errorf("the syntax error is at %d, want %d", syntaxError.Offset, want)
	}
}
