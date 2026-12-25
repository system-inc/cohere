package driver

import (
	"bufio"
	"bytes"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	typescript "github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	typescriptparser "github.com/microsoft/TypeScript/tsc/shim/parser"
	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/format/native"
	"github.com/system-inc/cohere/internal/go_language/contract"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/option_schema"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// findingMakers prints, for each function of this package that makes a finding, every shape of finding it makes, each
// severity and each place it can have. The functions are read from the package's own code (functionsMakingFindings), so
// a new one with no entry here fails TestEveryFindingMeetsThePublishedSchema by name.
var findingMakers = map[string]func(test *testing.T, invocation *cohereInvocation, out *bufio.Writer){
	"compilerFinding": func(test *testing.T, invocation *cohereInvocation, out *bufio.Writer) {
		file := findingSchemaSource()
		inFile := findingSchemaDiagnostic(file, 2304, "Cannot_find_name_0_2304")
		ofRun := findingSchemaDiagnostic(nil, 5023, "Unknown_compiler_option_0_5023")
		printFinding(invocation, out, compilerFinding(inFile, nil), "")
		printFinding(invocation, out, compilerFinding(inFile, []string{"Node", "Workerd"}), "")
		printFinding(invocation, out, compilerFinding(ofRun, nil), "")
	},
	"ruleFinding": func(test *testing.T, invocation *cohereInvocation, out *bufio.Writer) {
		diagnostic := rule.Diagnostic{
			RuleName:   "a-rule",
			Message:    rule.Message{Id: "said", Description: "A rule's words."},
			SourceFile: findingSchemaSource(),
			Range:      core.NewTextRange(0, 5),
		}
		warned := &settings.Configuration{Rules: map[string]settings.RuleSetting{
			"a-rule": {Severity: settings.SeverityWarn},
		}}
		printFinding(invocation, out, ruleFinding(diagnostic, nil), "")
		printFinding(invocation, out, ruleFinding(diagnostic, warned), "")
		held := ruleFinding(diagnostic, nil)
		held.Runtimes = runtimeNamesOf([]string{"Node"})
		held.FixHeld = fixHeld{Runtimes: runtimeNamesOf([]string{"Workerd"}), Reason: "it reports no such finding"}
		printFindingOffering(invocation, out, held, []findingSuggestion{
			{Message: "Use it.", Edits: []contract.Edit{{Start: 0, End: 5, Text: "it"}}},
			{Message: "Drop it.", Edits: []contract.Edit{{Start: 0, End: 9}}, Deletes: []string{"/* why */"}},
		}, "")
		diagnostic.SourceFile = nil
		printFinding(invocation, out, ruleFinding(diagnostic, nil), "")
	},
	"acceptFinding": func(test *testing.T, invocation *cohereInvocation, out *bufio.Writer) {
		run := newContractRun(invocation, out, contractModeCheck, goLanguage("module"), "", time.Now())
		for _, record := range []contractFindingRecord{
			{Source: "rule", Severity: "error", Rule: "a-rule", MessageId: "said"},
			{Source: "rule", Severity: "warning", Rule: "a-rule", MessageId: "said"},
			{Source: "compiler", Severity: "error"},
			{Source: "compiler", Severity: "warning", Rule: "a-group"},
		} {
			record.File, record.Line, record.Column, record.Message = "/repository/a.go", 3, 7, "A child's words."
			if acceptFindingError := run.acceptFinding(&record); acceptFindingError != nil {
				test.Fatal(acceptFindingError)
			}
		}
	},
	"printMissingInputs": func(test *testing.T, invocation *cohereInvocation, out *bufio.Writer) {
		invocation.streams.output = out
		var missing []program.MissingInput
		for _, kind := range []program.MissingInputKind{
			program.MissingGenerated, program.UnresolvedTypes, program.UnresolvedReference, program.UnresolvedImport,
		} {
			missing = append(missing, program.MissingInput{Kind: kind, Importer: "/repository/a.ts", Line: 1,
				Column: 28, Specifier: "thing", Target: string(rune('a' + len(missing)))})
		}
		printMissingInputs(invocation, missing)
	},
	"restatedFindings": func(test *testing.T, invocation *cohereInvocation, out *bufio.Writer) {
		path := filepath.Join(test.TempDir(), "Cohere.ts")
		reportRestatedSettings(invocation, out, []restatedSettings{{path: path,
			text: "export default {\n    rules: { 'a-rule': 'error' },\n    departures: { 'a-rule': 'Why.' },\n};\n",
			rules: []settings.RestatedRule{
				{File: path, Name: "a-rule", SaidBy: "cohere:typescript", HasRow: true},
				{File: path, Name: "a-rule", SaidBy: "cohere:typescript"},
				{File: path, Name: "another-rule", SaidBy: "cohere:typescript", HasRow: true},
			}}})
	},
	"retiredFindings": func(test *testing.T, invocation *cohereInvocation, out *bufio.Writer) {
		path := filepath.Join(test.TempDir(), "Cohere.ts")
		reportRestatedSettings(invocation, out, []restatedSettings{{path: path,
			text: "export default {\n    rules: { 'a-rule': 'error' },\n};\n",
			retired: []settings.RetiredRule{
				{File: path, Name: "a-rule", Why: "it went"},
				{File: path, Name: "another-rule", Why: "it judges more", RenamedTo: "a-new-rule"},
			}}})
	},
	"printUnchecked": func(test *testing.T, invocation *cohereInvocation, out *bufio.Writer) {
		printUnchecked(invocation, out, []uncheckedFile{
			{FileName: "/repository/a.ts", Reason: "it doesn't parse"},
			{Reason: "it didn't start"},
		})
	},
	"printTransformHolds": func(test *testing.T, invocation *cohereInvocation, out *bufio.Writer) {
		printTransformHolds(invocation, out, edit.NotTransformedFile{
			FileName: "/repository/a.ts", Holds: []edit.TransformHold{{Line: 1, Column: 2, Words: "it would move"}},
		})
	},
	"printNestedDrift": func(test *testing.T, invocation *cohereInvocation, out *bufio.Writer) {
		printNestedDrift(invocation, out, nestedDriftCheck{Drift: []nestedDrift{
			{Repository: "libraries/nested", FileName: "/repository/libraries/nested/a.ts"},
		}})
	},
	"printWouldChange": func(test *testing.T, invocation *cohereInvocation, out *bufio.Writer) {
		printWouldChange(invocation, out, []edit.ChangedFile{
			{FileName: "/repository/a.ts", Changers: []string{"format"}},
		}, nil)
	},
	"reportLeftAsSaved": func(test *testing.T, invocation *cohereInvocation, out *bufio.Writer) {
		reportLeftAsSaved(invocation, out, []string{"/repository/a.ts"})
	},
	"unnamedHoldFinding": func(test *testing.T, invocation *cohereInvocation, out *bufio.Writer) {
		held := unnamedHold{fileName: "/repository/a.ts", rules: []string{"a-rule"},
			reason: "the type error it would leave"}
		warned := &settings.Configuration{Rules: map[string]settings.RuleSetting{
			"a-rule": {Severity: settings.SeverityWarn},
		}}
		printFinding(invocation, out, unnamedHoldFinding(held, nil), "")
		printFinding(invocation, out, unnamedHoldFinding(held, warned), "")
	},
	"unusedIgnoreFinding": func(test *testing.T, invocation *cohereInvocation, out *bufio.Writer) {
		account := ignoreAccount{File: "/repository/Cohere.ts", Pattern: "nowhere/**"}
		printFinding(invocation, out, unusedIgnoreFinding(account, 0), "")
	},
	"formatIgnoreFinding": func(test *testing.T, invocation *cohereInvocation, out *bufio.Writer) {
		for _, kind := range []native.IgnoreFindingKind{native.IgnoreWithoutReason, native.IgnoreOverFormattedNode} {
			finding := formatIgnoreFinding("/repository/a.ts", native.IgnoreFinding{Kind: kind, Line: 3, Column: 7})
			printFinding(invocation, out, finding, "")
		}
	},
	"printFolderFindings": func(test *testing.T, invocation *cohereInvocation, out *bufio.Writer) {
		printFolderFindings(invocation, out, discovery{Root: "/repository", Folders: []folderFinding{
			{Directory: "source/utils", Rule: settings.AbbreviatedFolderName, Severity: settings.SeverityError,
				MessageId: "said", Message: "A folder's words."},
			{Directory: "source/tests/run.ts", IsFile: true, Rule: settings.PascalCaseTestsFileName,
				Severity: settings.SeverityWarn, MessageId: "said", Message: "A file's words."},
		}})
	},
}

// findingSchemaSource is a parsed file a diagnostic can point into.
func findingSchemaSource() *typescript.SourceFile {
	return typescriptparser.ParseSourceFile(
		typescript.SourceFileParseOptions{FileName: "/repository/a.ts"}, "thing;\n", core.ScriptKindTS)
}

// findingSchemaDiagnostic is one of the compiler's own errors, by its code and the key of its message, at the start of
// file, or about the whole program when file is nil. Its category is an error's, the compiler's 1.
func findingSchemaDiagnostic(file *typescript.SourceFile, code int32, key string) *typescript.Diagnostic {
	var zero typescript.Diagnostic
	messageKey := zero.MessageKey()
	reflect.ValueOf(&messageKey).Elem().SetString(key)
	return typescript.NewDiagnosticFromSerialized(file, core.NewTextRange(0, 5), code, 1, messageKey, []string{"thing"},
		nil, nil, false, false, false)
}

// functionsMakingFindings are the functions of this package outside its tests, in every build, that make a finding: one
// that writes a runFinding out, or any other record whose Kind is finding. A record that only wraps a runFinding it was
// handed makes none.
func functionsMakingFindings(test *testing.T) []string {
	test.Helper()
	entries, readError := os.ReadDir(".")
	if readError != nil {
		test.Fatal(readError)
	}
	makers := map[string]bool{}
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, parseError := parser.ParseFile(token.NewFileSet(), name, nil, parser.SkipObjectResolution)
		if parseError != nil {
			test.Fatal(parseError)
		}
		for _, declaration := range file.Decls {
			maker := name
			if function, isFunction := declaration.(*ast.FuncDecl); isFunction {
				maker = function.Name.Name
			}
			ast.Inspect(declaration, func(node ast.Node) bool {
				if literal, isLiteral := node.(*ast.CompositeLit); isLiteral && makesFinding(literal) {
					makers[maker] = true
				}
				return true
			})
		}
	}
	return slices.Sorted(maps.Keys(makers))
}

// makesFinding says whether a composite literal is a finding: a runFinding with any field, or a record whose Kind is
// finding and which holds no runFinding of its own.
func makesFinding(literal *ast.CompositeLit) bool {
	if named, isNamed := literal.Type.(*ast.Ident); isNamed && named.Name == "runFinding" {
		return len(literal.Elts) > 0
	}
	kindIsFinding := false
	for _, element := range literal.Elts {
		field, isField := element.(*ast.KeyValueExpr)
		if !isField {
			continue
		}
		key, isKey := field.Key.(*ast.Ident)
		if !isKey {
			continue
		}
		if key.Name == "runFinding" {
			return false
		}
		text, isText := field.Value.(*ast.BasicLit)
		kindIsFinding = kindIsFinding || key.Name == "Kind" && isText && text.Value == `"finding"`
	}
	return kindIsFinding
}

// publishedOutputSchema is schema/CohereOutput.schema.json over a list of lines, since the validator reads the list of
// a rule's options.
func publishedOutputSchema(test *testing.T) *option_schema.Schema {
	test.Helper()
	raw, readError := os.ReadFile("../../schema/CohereOutput.schema.json")
	if readError != nil {
		test.Fatal(readError)
	}
	var published struct {
		OneOf json.RawMessage `json:"oneOf"`
		Defs  json.RawMessage `json:"$defs"`
	}
	if decodeError := json.Unmarshal(raw, &published); decodeError != nil {
		test.Fatal(decodeError)
	}
	lines, encodeError := json.Marshal(map[string]any{
		"type":  "array",
		"items": map[string]any{"oneOf": published.OneOf},
		"$defs": published.Defs,
	})
	if encodeError != nil {
		test.Fatal(encodeError)
	}
	schema, compileError := option_schema.Compile(lines)
	if compileError != nil {
		test.Fatal(compileError)
	}
	return schema
}

// TestEveryFindingMeetsThePublishedSchema: every line `--json` prints for a finding, from each function that makes one,
// is a line the published schema allows, so a program that checks cohere's output against the schema refuses no run.
func TestEveryFindingMeetsThePublishedSchema(test *testing.T) {
	test.Parallel()
	schema := publishedOutputSchema(test)
	made := functionsMakingFindings(test)
	for _, name := range made {
		if findingMakers[name] == nil {
			test.Errorf("%s makes a finding, and findingMakers prints none of its: add it, with every severity and "+
				"place its findings can have", name)
		}
	}
	for name, printFindings := range findingMakers {
		if !slices.Contains(made, name) {
			test.Errorf("findingMakers names %s, which makes no finding", name)
			continue
		}
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			invocation := isolatedInvocation()
			invocation.output, invocation.summary = outputSettings{Mode: outputJson}, runSummary{}
			var printed bytes.Buffer
			stream := bufio.NewWriter(&printed)
			printFindings(test, invocation, stream)
			flushStream(test, stream)
			findings := 0
			for line := range strings.Lines(printed.String()) {
				if strings.HasPrefix(line, `{"kind":"finding"`) {
					findings++
				}
				if violation := schema.Validate([]json.RawMessage{json.RawMessage(line)}); violation != nil {
					test.Errorf("the published schema refuses a line this prints: %v\n%s", violation, line)
				}
			}
			if findings == 0 {
				test.Error("it printed no finding, so nothing was held to the schema")
			}
		})
	}
}

// TestThePublishedSchemaRefusesAFindingNothingPrints: the schema still says something, each line here being one field
// away from a finding a run prints.
func TestThePublishedSchemaRefusesAFindingNothingPrints(test *testing.T) {
	test.Parallel()
	schema := publishedOutputSchema(test)
	for name, row := range map[string]struct {
		place    string
		severity string
		allowed  bool
	}{
		"a file's finding":       {`"path":"/a.ts","line":1,"column":1`, "warn", true},
		"a run's finding":        {`"path":"","line":0,"column":0`, "error", true},
		"a folder's finding":     {`"path":"/a"`, "error", true},
		"another severity word":  {`"path":"/a.ts","line":1,"column":1`, "warning", false},
		"a folder's other word":  {`"path":"/a"`, "warning", false},
		"a file with no line":    {`"path":"/a.ts","line":0,"column":0`, "error", false},
		"a line with no file":    {`"path":"","line":1,"column":1`, "error", false},
		"a line with no column":  {`"path":"/a.ts","line":1`, "error", false},
		"a folder with no path":  {`"path":""`, "error", false},
		"a field no finding has": {`"path":"/a","extra":1`, "error", false},
	} {
		line := `{"kind":"finding",` + row.place + `,"severity":"` + row.severity +
			`","rule":"a-rule","messageId":"said","message":"Words.","suggestions":[]}`
		violation := schema.Validate([]json.RawMessage{json.RawMessage(line)})
		if (violation == nil) != row.allowed {
			test.Errorf("%s: allowed %t, want %t: %v", name, violation == nil, row.allowed, violation)
		}
	}
}
