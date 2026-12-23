package driver

import (
	"testing"

	"github.com/system-inc/cohere/internal/edit"
)

// A cause says what broke, without the file it broke on: the crash line names that, and one defect met on many files
// has to read as one cause to be said once.
func TestAFormatFailuresCauseNamesNoFile(test *testing.T) {
	test.Parallel()
	const fileName = "/project/Source.ts"
	for _, fixture := range []struct {
		reason string
		cause  string
	}{
		{reason: edit.ReasonTransformFailed + " (formatting " + fileName + ": index out of range [3])",
			cause: "index out of range [3]"},
		{reason: edit.ReasonTransformFailed + " (markdown: bounds (a) and (b))", cause: "markdown: bounds (a) and (b)"},
		{reason: edit.ReasonParseFailure + " (TS1005: ';' expected.)",
			cause: edit.ReasonParseFailure + " (TS1005: ';' expected.)"},
	} {
		if cause := formatFailureCause(edit.NotTransformedFile{FileName: fileName, Reason: fixture.reason}); cause !=
			fixture.cause {
			test.Errorf("the cause of %q is %q, want %q", fixture.reason, cause, fixture.cause)
		}
	}
}
