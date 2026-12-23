package edit

import (
	"strings"
	"testing"
)

// A settled file is on disk only once it is written, and the same file without its rules' fixes is its own text,
// formatted.
func TestAJudgedFileIsWrittenWithoutItsFixes(test *testing.T) {
	test.Parallel()
	const text = "let  a = 1;\n"
	fileName := fileHolding(test, "a.ts", text)
	root := rootOf(test, fileName)
	never := func(int) { /* Nobody saves the file. */ }

	settled, settleError := SettleFile(fileName, proposeConst(never), squeezed(never), 0)
	if settleError != nil {
		test.Fatal(settleError)
	}
	if held := readText(test, fileName); held != text || settled.Result.Text != "const a = 1;\n" {
		test.Fatalf("the file holds %q with the result %+v, want it unwritten and fixed", held, settled.Result)
	}
	plain, plainError := settled.WithoutFixes()
	if plainError != nil || plain.Result.Text != "let a = 1;\n" || !plain.Result.Changed ||
		len(plain.Result.Applied) != 0 {
		test.Fatalf("without its fixes the result is %+v (%v), want the text formatted alone", plain.Result, plainError)
	}

	written, writeError := plain.WriteJudged(root)
	if writeError != nil || !written.Changed {
		test.Fatalf("writing it answered %+v (%v)", written, writeError)
	}
	if held := readText(test, fileName); held != "let a = 1;\n" {
		test.Fatalf("the file holds %q", held)
	}
}

// A file saved after it was judged keeps what was saved and is named, rather than fixed again: fixes to the new text
// would be ones nobody judged.
func TestAFileSavedAfterItWasJudgedIsLeftAsSaved(test *testing.T) {
	test.Parallel()
	fileName := fileHolding(test, "a.ts", "let  a = 1;\n")
	root := rootOf(test, fileName)
	never := func(int) { /* Nobody saves the file while it is fixed. */ }
	settled, settleError := SettleFile(fileName, proposeConst(never), nil, 0)
	if settleError != nil {
		test.Fatal(settleError)
	}
	saveInto(test, fileName)
	saved := readText(test, fileName)

	written, writeError := settled.WriteJudged(root)
	if writeError != nil || !written.LeftAsSaved || written.Changed || len(written.Applied) != 0 {
		test.Fatalf("writing it answered %+v (%v), want it left as saved", written, writeError)
	}
	if held := readText(test, fileName); held != saved || !strings.Contains(held, "let  a") {
		test.Fatalf("the file holds %q, want what was saved, %q", held, saved)
	}
}
