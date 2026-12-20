package consistency_no_long_file_test

import (
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"

	"github.com/system-inc/cohere/internal/go_language/check/analysistest"
	"github.com/system-inc/cohere/internal/go_language/rule"
	// The registry marks this rule a syntax-only walk as it initializes, wrapping Analyzer in place so it runs on a
	// pass without type information (rules.syntaxOnlyWalks), and only a test binary that links the registry runs
	// the fixtures through that wrap, which is what shows the rule reads nothing the mark forbids.
	_ "github.com/system-inc/cohere/internal/go_language/rules"
	"github.com/system-inc/cohere/internal/go_language/rules/consistency_no_long_file"
	"github.com/system-inc/cohere/policy"
)

// The registry's entry is well formed and its name fits our naming scheme, so the rule reaches a finding line as a
// name a reader can look up.
func TestRuleIsAWellFormedOwnRule(test *testing.T) {
	test.Parallel()
	if validateError := consistency_no_long_file.Rule.Validate(); validateError != nil {
		test.Fatal(validateError)
	}
	if _, parseError := policy.Naming.ParseRuleName("cohere-go", "consistency-no-long-file"); parseError != nil {
		test.Fatal(parseError)
	}
}

// At the standard limit, the flagged fixture of 2,001 lines carries a want at the start of its last line, and
// analysistest fails on a finding no want expects as much as on a want nothing found, so the allowed and lookalike
// fixtures prove the rule stays quiet on a file of exactly 2,000 lines ending in a newline, one of 2,000 with no
// final newline, and a short file a //line directive numbers past the limit.
func TestAnalyzer(test *testing.T) {
	test.Parallel()
	analysistest.Run(
		errorsOnly{test},
		grownTestData(test),
		consistency_no_long_file.NewAnalyzer(),
		"flagged",
		"allowed",
		"lookalike",
	)
}

// With max set to 50, a file of 51 lines is flagged at its 51st and its neighbour of exactly 50 is not, so the
// option is read from the analyzer running the pass and a stricter limit moves the finding with it.
func TestAnalyzerWithAStricterLimit(test *testing.T) {
	test.Parallel()
	analyzer := consistency_no_long_file.NewAnalyzer()
	if setError := analyzer.Flags.Set("max", "50"); setError != nil {
		test.Fatal(setError)
	}
	analysistest.Run(errorsOnly{test}, grownTestData(test), analyzer, "stricter")
}

// A limit that is not a whole number of lines, one or more, is refused when it is set, so a bad setting fails the
// checker's configuration instead of flagging every file or naming a line no file has.
func TestLimitRefusesWhatIsNotALineCount(test *testing.T) {
	test.Parallel()
	for _, text := range []string{"0", "-1", "", "many", "2000.5"} {
		analyzer := consistency_no_long_file.NewAnalyzer()
		if setError := analyzer.Flags.Set("max", text); setError == nil {
			test.Errorf("setting the limit to %q was accepted", text)
		}
	}
}

// With max set to 3,000, a file of 2,100 lines, past the standard limit, is clean and its neighbour of 3,001 is flagged
// at its 3,001st, so a looser limit is taken and moves the finding with it as a stricter one does. Whether the
// settings give a reason for it is cohere-go's check, not this rule's.
func TestAnalyzerWithALooserLimit(test *testing.T) {
	test.Parallel()
	analyzer := consistency_no_long_file.NewAnalyzer()
	if setError := analyzer.Flags.Set("max", "3000"); setError != nil {
		test.Fatal(setError)
	}
	analysistest.Run(errorsOnly{test}, grownTestData(test), analyzer, "looser")
}

// The max option takes a looser limit as it takes a stricter one, and its value says by its own type which it is: a
// limit above the standard 2,000 loosens and names the standard limit, and the standard limit itself and anything below
// it does not, so cohere-go asks for a departure for 2,001 and 3,000 alone.
func TestLimitSaysWhetherItLoosens(test *testing.T) {
	test.Parallel()
	for text, wantLoosens := range map[string]bool{"1": false, "1500": false, "2000": false, "2001": true,
		"3000": true} {
		analyzer := consistency_no_long_file.NewAnalyzer()
		if setError := analyzer.Flags.Set("max", text); setError != nil {
			test.Fatalf("setting the limit to %s was refused: %v", text, setError)
		}
		value := analyzer.Flags.Lookup("max").Value
		if read := value.String(); read != text {
			test.Errorf("the limit set to %s reads back as %s", text, read)
		}
		loosening, isLoosening := value.(rule.Loosening)
		if !isLoosening {
			test.Fatalf("the max option's value is %T, which does not say whether it loosens", value)
		}
		if loosening.Loosens() != wantLoosens {
			test.Errorf("a limit of %s loosens %t, want %t", text, loosening.Loosens(), wantLoosens)
		}
		if standard := loosening.StandardValue(); standard != "2000" {
			test.Errorf("the standard value reads %s, want 2000", standard)
		}
	}
}

// A file over the limit whose base name has the `*.generated.*` shape, long.generated.go with no generated header,
// gets no finding, while its neighbour generated_long.go, the word without the shape, carries a want, so the
// exemption is by the shape of the name and not by the word in it.
func TestAnalyzerExemptsAGeneratedName(test *testing.T) {
	test.Parallel()
	analysistest.Run(errorsOnly{test}, grownTestData(test), consistency_no_long_file.NewAnalyzer(), "named")
}

// The finding runs from the start of the first line over the limit to the end of the file, the offset of its last
// byte as written, which the wants above can't see, since analysistest matches a want by its line alone. Both a file
// at the standard limit and one at a stricter limit end there.
func TestFindingRunsToTheEndOfTheFile(test *testing.T) {
	test.Parallel()
	stricter := consistency_no_long_file.NewAnalyzer()
	if setError := stricter.Flags.Set("max", "50"); setError != nil {
		test.Fatal(setError)
	}
	for _, run := range []struct {
		name      string
		analyzer  *analysis.Analyzer
		firstLine int
	}{
		{"flagged", consistency_no_long_file.NewAnalyzer(), 2001},
		{"stricter", stricter, 51},
	} {
		results := analysistest.Run(errorsOnly{test}, grownTestData(test), run.analyzer, run.name)
		reported := 0
		for _, result := range results {
			for _, diagnostic := range result.Diagnostics {
				reported++
				start := result.Pass.Fset.PositionFor(diagnostic.Pos, false)
				if start.Line != run.firstLine || start.Column != 1 {
					test.Errorf("%s's finding starts at %d:%d, not at the start of line %d", run.name, start.Line,
						start.Column, run.firstLine)
				}
				if !diagnostic.End.IsValid() {
					test.Errorf("%s's finding at %s has no end", run.name, start)
					continue
				}
				end := result.Pass.Fset.PositionFor(diagnostic.End, false)
				contents, readError := os.ReadFile(end.Filename)
				if readError != nil {
					test.Fatalf("reading %s: %v", end.Filename, readError)
				}
				if end.Offset != len(contents) {
					test.Errorf("%s's finding ends at offset %d, and the file ends at %d", run.name, end.Offset,
						len(contents))
				}
			}
		}
		if reported != 1 {
			test.Errorf("%s reported %d findings, where it has one file over the limit", run.name, reported)
		}
	}
}

// LineCount reads a file's lines as the parsed file's line table does, which is what the rule's run counts: a final
// newline ends the last line, no final newline still ends one, a blank last line counts, and a newline inside a raw
// string or a comment counts like any other.
func TestLineCountIsTheParsedLineTable(test *testing.T) {
	test.Parallel()
	for _, source := range []string{
		"package fixture\n",
		"package fixture",
		"package fixture\n\n",
		"package fixture\n\nvar Text = `one\ntwo`\n\n// a\n// b\n",
		"package fixture\r\n\r\nvar Count = 1\r\n",
	} {
		fileSet := token.NewFileSet()
		file, parseError := parser.ParseFile(fileSet, "fixture.go", source, parser.ParseComments)
		if parseError != nil {
			test.Fatalf("parsing %q: %v", source, parseError)
		}
		parsed := fileSet.File(file.FileStart).LineCount()
		if counted := consistency_no_long_file.LineCount([]byte(source)); counted != parsed {
			test.Errorf("%q counts %d lines, and its parse holds %d", source, counted, parsed)
		}
	}
}

// Reports answers as the rule's run does: a file past the limit is reported, one at it is not, and a file past it
// whose base name has the `*.generated.*` shape is not, while the word alone in a name is no exemption. LimitOf reads
// the limit the max option set on the analyzer, and the standard limit from an analyzer with no such option.
func TestReportsAndLimitOfAreTheRulesJudgment(test *testing.T) {
	test.Parallel()
	for _, testCase := range []struct {
		name      string
		lineCount int
		want      bool
	}{
		{"fixture.go", 51, true},
		{"fixture.go", 50, false},
		{"directory/schema.generated.go", 51, false},
		{"generated_long.go", 51, true},
	} {
		reported, reportsError := consistency_no_long_file.Reports(testCase.name, testCase.lineCount, 50)
		if reportsError != nil || reported != testCase.want {
			test.Errorf("%s at %d lines: reported %t (%v), want %t", testCase.name, testCase.lineCount, reported,
				reportsError, testCase.want)
		}
	}
	stricter := consistency_no_long_file.NewAnalyzer()
	if setError := stricter.Flags.Set("max", "50"); setError != nil {
		test.Fatal(setError)
	}
	if limit := consistency_no_long_file.LimitOf(stricter); limit != 50 {
		test.Errorf("the limit set to 50 reads %d", limit)
	}
	if limit := consistency_no_long_file.LimitOf(&analysis.Analyzer{Name: "bare"}); limit != 2000 {
		test.Errorf("an analyzer with no max option reads %d, want the standard 2000", limit)
	}
}

// fillLine is the one line of a long fixture's template that stands for its filler: `// fill to N lines`, and with
// `, no final newline` after it for a file whose last line has no newline after it, which gofmt would never leave in
// a committed file.
var fillLine = regexp.MustCompile(`(?m)^// fill to ([0-9]+) lines(, no final newline)?\n`)

// grownTestData is a copy of the fixtures in the test's own temporary directory, each long fixture grown there from
// its template (#1mcvp3r). The rule counts lines and nothing else, so the filler that brings a file to its length is a
// pattern, not a record: the fill line becomes as many `//` lines as bring the file to N, counted as the rule counts
// them, every other line kept as written. A file that comes out at any other length fails the test, so a template
// whose header grew can't quietly move a fixture off its limit.
func grownTestData(test *testing.T) string {
	test.Helper()
	source := "testdata"
	grown := test.TempDir()
	walkError := filepath.WalkDir(source, func(path string, entry fs.DirEntry, pathError error) error {
		if pathError != nil {
			return pathError
		}
		relative, relativeError := filepath.Rel(source, path)
		if relativeError != nil {
			return relativeError
		}
		if entry.IsDir() {
			return os.MkdirAll(filepath.Join(grown, relative), 0o755)
		}
		contents, readError := os.ReadFile(path)
		if readError != nil {
			return readError
		}
		if fill := fillLine.FindSubmatchIndex(contents); fill != nil {
			contents, readError = grownFixture(contents, fill)
			if readError != nil {
				return fmt.Errorf("%s: %w", relative, readError)
			}
		}
		return os.WriteFile(filepath.Join(grown, relative), contents, 0o644)
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	return grown
}

// Each grown fixture is what its template's fill line says: the lines it names, each line the template didn't fill
// kept as written, and for the lookalike, a last line with no newline after it, which a committed file can't hold since
// gofmt adds one. Its finding, none either way, can't show that, so this does.
func TestEachGrownFixtureIsWhatItsFillLineSays(test *testing.T) {
	test.Parallel()
	grown := grownTestData(test)
	for path, length := range map[string]int{
		"src/allowed/exactly_the_limit.go":  2000,
		"src/flagged/flagged.go":            2001,
		"src/lookalike/no_final_newline.go": 2000,
		"src/looser/over.go":                3001,
		"src/looser/within.go":              2100,
		"src/named/generated_long.go":       2001,
		"src/named/long.generated.go":       2001,
		"src/lookalike/line_directive.go":   6,
		"src/stricter/at_the_limit.go":      50,
		"src/stricter/over.go":              51,
	} {
		contents, readError := os.ReadFile(filepath.Join(grown, filepath.FromSlash(path)))
		if readError != nil {
			test.Fatal(readError)
		}
		if counted := consistency_no_long_file.LineCount(contents); counted != length {
			test.Errorf("%s is %d lines, want %d", path, counted, length)
		}
		template, templateError := os.ReadFile(filepath.Join("testdata", filepath.FromSlash(path)))
		if templateError != nil {
			test.Fatal(templateError)
		}
		for line := range strings.SplitSeq(strings.TrimSuffix(string(template), "\n"), "\n") {
			if !fillLine.MatchString(line+"\n") && !strings.Contains(string(contents), line+"\n") &&
				!strings.HasSuffix(string(contents), line) {
				test.Errorf("%s lost its template's line %q", path, line)
			}
		}
		if endsInNewline := strings.HasSuffix(string(contents), "\n"); endsInNewline ==
			(path == "src/lookalike/no_final_newline.go") {
			test.Errorf("%s ends in a newline %t", path, endsInNewline)
		}
	}
}

// grownFixture is template with its fill line, at fill's indexes, grown into the `//` lines that bring it to the
// length the line names.
func grownFixture(template []byte, fill []int) ([]byte, error) {
	length, parseError := strconv.Atoi(string(template[fill[2]:fill[3]]))
	if parseError != nil {
		return nil, parseError
	}
	// The template's own lines, the fill line among them, and the fill line stands for the rest.
	filler := length - consistency_no_long_file.LineCount(template) + 1
	if filler < 1 {
		return nil, fmt.Errorf("its template is already %d lines, so it can't be filled to %d",
			consistency_no_long_file.LineCount(template), length)
	}
	grown := append(append(append([]byte{}, template[:fill[0]]...), strings.Repeat("//\n", filler)...),
		template[fill[1]:]...)
	if fill[4] >= 0 {
		grown = grown[:len(grown)-1]
	}
	if counted := consistency_no_long_file.LineCount(grown); counted != length {
		return nil, fmt.Errorf("it grew to %d lines, not the %d its fill line names", counted, length)
	}
	return grown, nil
}

// errorsOnly hands analysistest.Run a reporter that isn't a testing.TB. Given a testing.TB, Run first proves the go
// command works by building a throwaway program, and a runner of prebuilt test binaries refuses a test that builds.
// Loading the fixtures needs only go list.
type errorsOnly struct{ test *testing.T }

func (reporter errorsOnly) Errorf(format string, arguments ...any) {
	reporter.test.Helper()
	reporter.test.Errorf(format, arguments...)
}
