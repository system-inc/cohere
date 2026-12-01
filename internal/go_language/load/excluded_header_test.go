package load

import (
	"fmt"
	"go/build"
	"os"
	"path/filepath"
	"testing"
)

// An exclusion reason reads a file's imports from the header readGoInfo keeps alone, as project's builds do, so it
// never moves when only a body moves (#7b9japd). For a header go/build's import reader takes and go/parser does not,
// two imports on one line in parentheses, go/parser's recovery walks into the body and reads a string there as an
// import; with cgo off, a body's "C" then read as an import of cgo and excluded the file.
func TestAnExclusionReasonReadsOnlyTheHeader(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	buildContext := build.Default
	buildContext.CgoEnabled = false
	reasons := map[string]string{}
	for _, body := range []string{"C", "D"} {
		file := filepath.Join(directory, "native_"+body+".go")
		source := fmt.Sprintf("package p\n\nimport (\"os\" \"fmt\")\n\nfunc f() {\n\tgo g(1, %q)\n}\n", body)
		if writeError := os.WriteFile(file, []byte(source), 0o600); writeError != nil {
			test.Fatal(writeError)
		}
		reason, reasonError := exclusionReason(&buildContext, file)
		if reasonError != nil {
			test.Fatal(reasonError)
		}
		reasons[body] = reason
	}
	if reasons["C"] != reasons["D"] {
		test.Errorf("a body's string moved the file's exclusion: %q with \"C\" in the body, %q with \"D\"",
			reasons["C"], reasons["D"])
	}
}
