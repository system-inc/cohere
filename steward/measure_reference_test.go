package steward

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/modules/jsonc"
)

// decodedMeasureFile is Measure.jsonc as a test reads it on its own, encoding/json straight into the file's shape,
// apart from the reader (measureReferenceOf), so a test can hold what the reader reads to what the file says.
type decodedMeasureFile struct {
	Reference struct {
		Tag       string            `json:"tag"`
		TagObject string            `json:"tagObject"`
		Commit    string            `json:"commit"`
		Pins      map[string]string `json:"pins"`
	} `json:"reference"`
}

// decodedMeasure is the embedded Measure.jsonc, read as decodedMeasureFile.
func decodedMeasure(test *testing.T) decodedMeasureFile {
	test.Helper()
	standard, standardError := jsonc.Standardize(MeasureFile())
	if standardError != nil {
		test.Fatal(standardError)
	}
	decoded := decodedMeasureFile{}
	if decodeError := json.Unmarshal(standard, &decoded); decodeError != nil {
		test.Fatal(decodeError)
	}
	if decoded.Reference.Tag == "" || decoded.Reference.Commit == "" {
		test.Fatalf("Measure.jsonc, decoded on its own, names no tag or commit: %+v", decoded)
	}
	return decoded
}

// replacedOnce is file with its first old made new, failing the test when file holds no old to replace.
func replacedOnce(test *testing.T, file string, old string, new string) string {
	test.Helper()
	if !strings.Contains(file, old) {
		test.Fatalf("Measure.jsonc holds no %q to replace", old)
	}
	return strings.Replace(file, old, new, 1)
}

// The reference is the one Measure.jsonc names, read apart here, and a Measure.jsonc naming another tag and commit
// reads as that one: a reader that reads another member, or names a tag of its own whatever the file says, fails
// here, so a refresh of the reference is an edit to Measure.jsonc alone.
func TestTheReferenceIsTheOneMeasureJsoncNames(test *testing.T) {
	test.Parallel()
	file := decodedMeasure(test)
	named := Reference{Tag: file.Reference.Tag, Commit: file.Reference.Commit}
	if reference, readError := MeasureReference(); readError != nil || reference != named {
		test.Errorf("the reader reads %+v (%v) from Measure.jsonc, which names %+v", reference, readError, named)
	}
	refreshed := Reference{Tag: "performance/2099-01-02", Commit: strings.Repeat("7", 40)}
	contents := replacedOnce(test, string(MeasureFile()), `"`+named.Tag+`"`, `"`+refreshed.Tag+`"`)
	contents = replacedOnce(test, contents, `"`+named.Commit+`"`, `"`+refreshed.Commit+`"`)
	if reference, readError := measureReferenceOf([]byte(contents)); readError != nil || reference != refreshed {
		test.Errorf("a Measure.jsonc naming %+v reads as %+v (%v)", refreshed, reference, readError)
	}
}

// Measure.jsonc is read strictly, as Loom reads it: reference alone, holding exactly its tag, tagObject, commit and
// pins, its tag performance/ and a version, its tagObject, commit and each pin a whole commit. Anything else is
// refused in words naming what, never read as a default, while comments and trailing commas read.
func TestAMeasureFileThatDoesntReadIsRefused(test *testing.T) {
	test.Parallel()
	file := string(MeasureFile())
	reference := decodedMeasure(test).Reference
	replaced := func(old string, new string) string {
		test.Helper()
		return replacedOnce(test, file, old, new)
	}
	const refused = "steward/Measure.jsonc doesn't read: "
	for _, row := range []struct{ name, contents, said string }{
		{"a fifth key", replaced(`"pins": {`, `"mirror": "cohere.git", "pins": {`), refused +
			"its reference holds commit, mirror, pins, tag, tagObject, where it holds tag, tagObject, commit, pins"},
		{"a key missing", replaced(`"commit": "`+reference.Commit+`",`, ""), refused +
			"its reference holds pins, tag, tagObject, where it holds tag, tagObject, commit, pins"},
		{"a short commit", replaced(reference.Commit, reference.Commit[:12]), refused + "its reference's commit is " +
			`"` + reference.Commit[:12] + `", not a whole commit's 40 hex digits`},
		{"a commit in capitals", replaced(reference.Commit, strings.ToUpper(reference.Commit)), refused +
			"its reference's commit is \"" + strings.ToUpper(reference.Commit) + "\", not a whole commit's 40 hex " +
			"digits"},
		{"a short tag object", replaced(`"tagObject": "`, `"tagObject": "0`), refused + "its reference's tagObject " +
			"is \"0" + reference.TagObject + "\", not a whole commit's 40 hex digits"},
		{"a tag of another series", replaced(reference.Tag, "v1.2.3"), refused +
			`its reference's tag is "v1.2.3", where a tag is performance/ and its version`},
		{"a tag a shell would read apart", replaced(reference.Tag, reference.Tag+`\"; rm -f x; \"`), refused +
			"its reference's tag is " + strconv.Quote(reference.Tag+`"; rm -f x; "`) + ", where a tag is " +
			"performance/ and its version"},
		{"a tag that is no string", replaced(`"`+reference.Tag+`"`, "12"), refused +
			"its reference's tag is 12, not a string"},
		{"a short pin", replaced(`"pins": {`, `"pins": {"libraries/a": "4c94707",`), refused +
			`its reference pins "libraries/a" at "4c94707", where a pin is a path and a whole commit's 40 hex digits`},
		{"a second setting beside the reference", replaced(`"reference": {`, `"rounds": 3, "reference": {`), refused +
			"it holds reference, rounds, where it holds reference alone"},
		{"a key set twice", replaced(`"commit": "`, `"commit": "`+reference.Commit+`", "commit": "`), refused +
			"its reference sets commit twice"},
		{"no object", "[]", refused + "the file is not an object"},
	} {
		if _, readError := measureReferenceOf([]byte(row.contents)); readError == nil || readError.Error() != row.said {
			test.Errorf("%s: the file reads with %v, want it refused saying %q", row.name, readError, row.said)
		}
	}
}
