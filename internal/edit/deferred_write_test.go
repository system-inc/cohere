package edit

import (
	"strings"
	"testing"
)

// A result the caller asked to see first is worked out and not written, and writes the same text once asked to. The
// same result without its rules' fixes is the file's own text, formatted.
func TestADeferredResultIsWrittenOnlyWhenAsked(test *testing.T) {
	test.Parallel()
	const text = "let  a = 1;\n"
	fileName := fileHolding(test, "a.ts", text)
	root := rootOf(test, fileName)
	never := func(int) { /* Nobody saves the file. */ }
	fixed := func(result FileResult) bool { return len(result.Applied) > 0 }

	result, fixError := FixAndTransformFileDeferring(root, fileName, proposeConst(never), squeezed(never), 0, fixed)
	if fixError != nil {
		test.Fatal(fixError)
	}
	if held := readText(test, fileName); held != text || !result.Deferred || result.Text != "const a = 1;\n" {
		test.Fatalf("the file holds %q with the result %+v, want it unwritten and deferred", held, result)
	}
	plain, plainError := WithoutFixes(result, squeezed(never), 0)
	if plainError != nil || plain.Text != "let a = 1;\n" || !plain.Changed || !plain.Deferred ||
		len(plain.Applied) != 0 {
		test.Fatalf("without its fixes the result is %+v (%v), want the text formatted alone", plain, plainError)
	}

	written, writeError := WriteDeferred(root, plain)
	if writeError != nil || written.Deferred || !written.Changed {
		test.Fatalf("writing it answered %+v (%v)", written, writeError)
	}
	if held := readText(test, fileName); held != "let a = 1;\n" {
		test.Fatalf("the file holds %q", held)
	}
}

// A file saved after its result was worked out keeps what was saved and is named, rather than fixed again: fixes to the
// new text would be ones nobody judged.
func TestAFileSavedBeforeItsDeferredWriteIsLeftAsSaved(test *testing.T) {
	test.Parallel()
	fileName := fileHolding(test, "a.ts", "let  a = 1;\n")
	root := rootOf(test, fileName)
	never := func(int) { /* Nobody saves the file while it is fixed. */ }
	every := func(FileResult) bool { return true }
	result, fixError := FixAndTransformFileDeferring(root, fileName, proposeConst(never), nil, 0, every)
	if fixError != nil {
		test.Fatal(fixError)
	}
	saveInto(test, fileName)
	saved := readText(test, fileName)

	written, writeError := WriteDeferred(root, result)
	if writeError != nil || !written.LeftAsSaved || written.Changed || written.Deferred || len(written.Applied) != 0 {
		test.Fatalf("writing it answered %+v (%v), want it left as saved", written, writeError)
	}
	if held := readText(test, fileName); held != saved || !strings.Contains(held, "let  a") {
		test.Fatalf("the file holds %q, want what was saved, %q", held, saved)
	}
}
