package driver

import (
	"errors"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// TestFormattingIsHeldOnlyForCodeItParts gives a formatter that writes what a row says, for a file whose comment
// silences test-typed and test-plain on `kept`. A relinter was asked about each text but the last row's.
func TestFormattingIsHeldOnlyForCodeItParts(test *testing.T) {
	test.Parallel()
	const walked = "// cohere-disable-next-line\nif(kept) { kept; }\n"
	const repaired = "added;\n" + walked
	const parting = "// cohere-disable-next-line\nif(kept) {\n    kept;\n}\n"
	refusal := errors.New("the formatter's own words")
	inBlock := func(text string, ruleName string) program.SilencedFinding {
		return program.SilencedFinding{
			RuleName: ruleName, Position: strings.LastIndex(text, "kept"), Comment: strings.Index(text, "//"),
		}
	}
	for _, row := range []struct {
		name, fileName, text, formatted string
		refusal                         error
		// asked is what a relinter found in the text, and isAsked whether one was.
		asked   []program.SilencedFinding
		isAsked bool
		// line is where the hold is, 0 for none.
		line int
	}{
		{name: "the walk's text", fileName: "/repository/Code.ts", text: walked, formatted: parting, line: 1},
		{name: "the same file by another name", fileName: "/repository/./Code.ts", text: walked, formatted: parting,
			line: 1},
		{name: "a file that opens with a byte order mark", fileName: "/repository/Code.ts", text: "\ufeff" + walked,
			formatted: "\ufeff" + parting, line: 1},
		{name: "another file", fileName: "/repository/Other.ts", text: walked, formatted: parting},
		{name: "nothing to format", fileName: "/repository/Code.ts", text: walked, formatted: walked},
		{name: "the formatter refuses", fileName: "/repository/Code.ts", text: walked, refusal: refusal},
		{name: "the formatter breaks the code", fileName: "/repository/Code.ts", text: walked,
			formatted: "// cohere-disable-next-line\nif(kept) {\n    kept;\n"},
		{name: "a repaired text, where only the typed rule has a finding", fileName: "/repository/Code.ts",
			text: repaired, formatted: "added;\n" + parting, isAsked: true, line: 2},
		{name: "a repaired text nothing asked about", fileName: "/repository/Code.ts", text: repaired,
			formatted: "added;\n" + parting, line: 2},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			silenced := newSilencedCode(map[string]program.SilencedCode{"/repository/./Code.ts": {
				Text:     walked,
				Findings: []program.SilencedFinding{inBlock(walked, "test-typed"), inBlock(walked, "test-plain")},
			}}, map[string]bool{"test-typed": true})
			if row.isAsked {
				silenced.keep(row.fileName, row.text, row.asked)
			}
			formatted, holdingError := silenced.holding(func(string, string, *ast.SourceFile) (string, error) {
				return row.formatted, row.refusal
			})(row.fileName, row.text, nil)
			var held *edit.HeldError
			if row.line == 0 {
				if formatted != row.formatted || !errors.Is(holdingError, row.refusal) ||
					errors.As(holdingError, &held) {
					test.Errorf("got %q and %v, want the formatter's own answer", formatted, holdingError)
				}
				return
			}
			if !errors.As(holdingError, &held) || len(held.Holds) != 1 || held.Holds[0].Line != row.line ||
				held.Holds[0].Column != 1 {
				test.Fatalf("got %q and %+v, want one hold on line %d", formatted, holdingError, row.line)
			}
			names := "test-plain, test-typed"
			if row.isAsked {
				names = "test-typed"
			}
			if !strings.Contains(held.Holds[0].Words, "cohere-disable "+names+" --") {
				test.Errorf("it should name %s alone: %s", names, held.Holds[0].Words)
			}
		})
	}
}

// TestAFileOfNoProgramIsFormatted: a save of one has no silencedCode to ask, and a run without formatting no transform.
func TestAFileOfNoProgramIsFormatted(test *testing.T) {
	test.Parallel()
	var none *silencedCode
	none.keep("/repository/Code.css", "a{}", nil)
	formatted, holdingError := none.holding(func(string, string, *ast.SourceFile) (string, error) {
		return "a {}", nil
	})("/repository/Code.css", "a{}", nil)
	if formatted != "a {}" || holdingError != nil {
		test.Errorf("got %q and %v, want the formatter's own answer", formatted, holdingError)
	}
	if none.holding(nil) != nil {
		test.Error("where nothing is formatted there is nothing to hold")
	}
}

// TestAFindingOfARuleWithoutTypesIsTheRelintersToSay: in a text a relinter was asked about, only what it found counts.
func TestAFindingOfARuleWithoutTypesIsTheRelintersToSay(test *testing.T) {
	test.Parallel()
	const walked = "// cohere-disable-next-line\nif(kept) { kept; }\n"
	const repaired = "// cohere-disable-next-line\nif(kept) { mended; }\n"
	const formatted = "// cohere-disable-next-line\nif(kept) {\n    mended;\n}\n"
	for name, asked := range map[string][]program.SilencedFinding{
		"it found nothing": nil,
		"it found some": {{RuleName: "test-plain", Position: strings.Index(repaired, "mended"),
			Comment: 0}},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			silenced := newSilencedCode(map[string]program.SilencedCode{"/repository/Code.ts": {
				Text: walked, Findings: []program.SilencedFinding{{RuleName: "test-plain",
					Position: strings.LastIndex(walked, "kept"), Comment: 0}},
			}}, nil)
			silenced.keep("/repository/Code.ts", repaired, asked)
			_, holdingError := silenced.holding(func(string, string, *ast.SourceFile) (string, error) {
				return formatted, nil
			})("/repository/Code.ts", repaired, nil)
			if isHeld := holdingError != nil; isHeld != (len(asked) > 0) {
				test.Errorf("held: %v, though the relinter found %v", holdingError, asked)
			}
		})
	}
}

// TestAFixOneProgramHoldsIsHeldOfEveryProgram: two runtimes that lint a file may silence different code in it, so one
// may hold a fix the other would make. The finding is one, and says why it is held whichever walked first.
func TestAFixOneProgramHoldsIsHeldOfEveryProgram(test *testing.T) {
	test.Parallel()
	free := rule.Diagnostic{RuleName: "test-moves", Fixes: []rule.Fix{{Text: "moved"}}}
	held := rule.Diagnostic{RuleName: "test-moves", WouldPart: "the fix would move the code"}
	walkOf := func(name string, finding rule.Diagnostic) runtimeLint {
		return runtimeLint{name: name, result: program.Result{Diagnostics: []rule.Diagnostic{finding}}}
	}
	for name, lints := range map[string][]runtimeLint{
		"held first":  {walkOf("Node", held), walkOf("Browser", free)},
		"held second": {walkOf("Node", free), walkOf("Browser", held)},
	} {
		merged := mergeLint(program.Result{}, nil, lints).result.Diagnostics
		if len(merged) != 1 || heldByWalk(merged[0]).Reason != held.WouldPart || len(merged[0].Fixes) > 0 {
			test.Errorf("%s: the merged findings are %+v", name, merged)
		}
	}
}
