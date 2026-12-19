package file_name_words

import (
	"slices"
	"testing"
)

// The house's PascalCase test reads a name's stem and its role segments, never its extension or a declaration file's
// `d`: a test's fixtures, goldens and pages pass whatever their extension, and a lowercase, kebab-case or snake_case
// stem, or a segment in any spelling but PascalCase, fails, naming which. A segment opening on a listed brand is
// spelled as the brand's owner spells it.
func TestThePascalCaseTestReadsTheStemAndEachRoleSegment(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		fileName        string
		stemPascalCase  bool
		failingSegments []int
	}{
		{"VerdictCases.json", true, nil},
		{"StackGiftAnswers.golden", true, nil},
		{"WebBrowserPage.html", true, nil},
		{"Board.Node.Test.ts", true, nil},
		{"Environment.d.ts", true, nil},
		{"source/tests/Run.Test.ts", true, nil},
		{"README", true, nil},
		{"Board.iMessage.Test.ts", true, nil},
		{"verdict-cases.json", false, nil},
		{"stack_gift.golden", false, nil},
		{"webBrowserPage.html", false, nil},
		{"_Private.ts", false, nil},
		{"Board.node.test.ts", true, []int{0, 1}},
		{"Stream.snapshot.json", true, []int{0}},
		{"Board.d.Test.ts", true, []int{0}},
		{"board.web-browser.Test.tsx", false, []int{0}},
		{".gitkeep", false, nil},
	} {
		read := ReadPascalCaseFileName(row.fileName)
		if read.StemPascalCase != row.stemPascalCase || !slices.Equal(read.FailingSegments, row.failingSegments) {
			test.Errorf("ReadPascalCaseFileName(%q) = stem %t, failing %v, want stem %t, failing %v", row.fileName,
				read.StemPascalCase, read.FailingSegments, row.stemPascalCase, row.failingSegments)
		}
		if want := row.stemPascalCase && len(row.failingSegments) == 0; read.Passes() != want {
			test.Errorf("ReadPascalCaseFileName(%q).Passes() = %t, want %t", row.fileName, read.Passes(), want)
		}
	}
}

// A stem opens on a listed brand when it is the brand as spelled, alone or before a PascalCase rest, and on no brand
// otherwise.
func TestANameOpensOnAListedBrandSpelledAsListed(test *testing.T) {
	test.Parallel()
	for name, want := range map[string]bool{
		"iMessage":           true,
		"iMessageWherePlace": true,
		"iMessagewhere":      false,
		"imessageWhere":      false,
		"WherePlace":         false,
	} {
		if got := OpensOnListedBrand(name); got != want {
			test.Errorf("OpensOnListedBrand(%q) = %t, want %t", name, got, want)
		}
	}
}
