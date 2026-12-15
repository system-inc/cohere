// Package formatter_inputs holds the guard that the formatter's identity covers what can change its output. It
// links internal/release/dispatch, which makes links (committed.go, swift.go), so guard, whose keyed proof refuses a
// binary that can make a link, can't hold it, and it stays under go's own key (#a7n5308).
package formatter_inputs

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/release/dispatch"
)

// The formatter's identity keys the format record, so it must move with everything that can change what
// the formatter prints and with nothing else (see internal/release/dispatch/formatter.go). The check below
// reads the real module's formatter sources, so it lives among the whole-source guards rather than in
// dispatch, where every format edit reran dispatch's Swift and build tests with it (#nxgt2ca).

// TestFormatterInputsCoverWhatCanChangeTheOutput reads the real module's inputs and checks each class
// is there: the printers, the options they resolve, the typescript-go parser they parse with, the pass loop and
// the ignore check, and that no lint rule is.
func TestFormatterInputsCoverWhatCanChangeTheOutput(test *testing.T) {
	test.Parallel()

	// This package sits four directories below the module root.
	module, absolutePathError := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if absolutePathError != nil {
		test.Fatal(absolutePathError)
	}

	inputs, formatterInputsError := dispatch.FormatterInputs(nil, module, nil)
	if formatterInputsError != nil {
		test.Fatal(formatterInputsError)
	}
	names := map[string]bool{}
	for _, input := range inputs {
		names[input.Name] = true
		if strings.Contains(input.Name, "/internal/typescript_language/rules/") {
			test.Errorf(
				"a lint rule is a formatter input, so a rule commit would throw the record away: %s",
				input.Name,
			)
		}
		if len(input.Sum) != 64 {
			test.Errorf("%s has no content hash: %q", input.Name, input.Sum)
		}
	}
	for _, class := range []struct{ what, contains string }{
		{"the printers", "github.com/system-inc/cohere/internal/format/native/"},
		{"the options they resolve", "github.com/system-inc/cohere/internal/format/format_options/"},
		{"the parser they parse with", "github.com/microsoft/TypeScript/tsc/"},
	} {
		present := false
		for name := range names {
			present = present || strings.Contains(name, class.contains)
		}
		if !present {
			test.Errorf("%s (%s) are not among the formatter's inputs", class.what, class.contains)
		}
	}
	// The format phase's ignore check and the record's skip decide whether a formatted text is recorded at all
	// (#ft27ahs).
	for _, name := range []string{dispatch.FormatterIgnoreCheck, dispatch.FormatterRecord} {
		if !names[name] {
			test.Errorf("%s, which decides what a format record holds, is not among the formatter's inputs", name)
		}
	}
	// The pass loop is whichever of its places this tree holds, on either side of the run's move (#kvxzwaa).
	if !slices.ContainsFunc(dispatch.FormatterPassLoops(), func(passLoop string) bool { return names[passLoop] }) {
		test.Errorf("the pass loop, one of %s, is not among the formatter's inputs", dispatch.FormatterPassLoops())
	}
}
