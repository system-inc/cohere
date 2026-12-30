package rule_testing

import (
	"bufio"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/documentation_data/capture"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// captureProbe reports every debugger statement and proposes deleting it, a rule written to exercise
// the docs capture rather than to ship.
var captureProbe = rule.Rule[rule.NoOptions]{
	Name: "probe-docs-capture",
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		return rule.Listeners{
			ast.KindDebuggerStatement: func(node *ast.Node) {
				ruleContext.ReportNodeWithFixes(
					node,
					rule.Message{Id: "debugger", Description: "A debugger statement."},
					rule.Fix{Range: rule.TokenRange(ruleContext.SourceFile, node)},
				)
			},
		}
	},
}

// captureHelperCase names the case TestDocsCaptureHelper runs in a subprocess; unset, it runs nothing.
const captureHelperCase = "COHERE_DOCS_CAPTURE_HELPER_CASE"

const captureProbeSource = "let a = 1;\n  debugger;\n"

// captureProbeJoined parses, and so it does with either of its statements deleted. With both gone the label has no
// statement left to name.
const captureProbeJoined = "again: debugger; debugger;"

// TestDocsCaptureHelper is the body of each case TestDocsCaptureRecordsOnlyAssertedCases runs. It runs in
// a subprocess because capture.Directory reads the environment once per process, so only a process
// started with COHERE_DOCS_CAPTURE set can show what the hook does with it.
func TestDocsCaptureHelper(test *testing.T) {
	test.Parallel()
	switch os.Getenv(captureHelperCase) {
	case "":
		test.Skip("run by TestDocsCaptureRecordsOnlyAssertedCases")
	case "Findings":
		ExpectFindings(test, Run(test, captureProbe, "subject.ts", captureProbeSource), "debugger")
	case "NoFindings":
		ExpectFindings(test, Run(test, captureProbe, "subject.ts", "let a = 1;\n"))
	case "Clean":
		ExpectClean(test, Run(test, captureProbe, "subject.ts", "let a = 1;\n"))
	case "HalfWritten":
		ExpectFindings(test, Run(test, captureProbe, "subject.ts", "debugger; let a = ;"), "debugger")
	case "FixedToHalfWritten":
		ExpectFixedSource(test, Run(test, captureProbe, "subject.ts", captureProbeJoined), "again:  ")
	case "FixedMismatch":
		ExpectFixedSource(test, Run(test, captureProbe, "subject.ts", captureProbeSource), "not what the fix writes")
	}
}

// TestDocsCaptureRecordsOnlyAssertedCases: a passing assertion writes one record of what it asserted,
// a failing one writes nothing, and with capture off no file is created.
func TestDocsCaptureRecordsOnlyAssertedCases(test *testing.T) {
	test.Parallel()
	run := func(test *testing.T, helperCase string, captureOn bool) ([]capture.Record, string, error) {
		test.Helper()
		directory := test.TempDir()
		command := exec.Command(os.Args[0], "-test.run=^TestDocsCaptureHelper$", "-test.count=1")
		command.Env = append(os.Environ(), captureHelperCase+"="+helperCase)
		if captureOn {
			command.Env = append(command.Env, capture.Variable+"="+directory)
		} else {
			command.Env = append(command.Env, capture.Variable+"=")
		}
		output, outputError := command.CombinedOutput()
		paths, globError := filepath.Glob(filepath.Join(directory, "*"))
		if globError != nil {
			test.Fatal(globError)
		}
		var records []capture.Record
		for _, path := range paths {
			file, openError := os.Open(path)
			if openError != nil {
				test.Fatal(openError)
			}
			scanner := bufio.NewScanner(file)
			for scanner.Scan() {
				var record capture.Record
				if decodeError := json.Unmarshal(scanner.Bytes(), &record); decodeError != nil {
					test.Fatalf("%s: %v", path, decodeError)
				}
				records = append(records, record)
			}
			if scanError := scanner.Err(); scanError != nil {
				test.Fatalf("%s: %v", path, scanError)
			}
			if closeError := file.Close(); closeError != nil {
				test.Fatalf("%s: %v", path, closeError)
			}
		}
		if !captureOn && len(paths) > 0 {
			test.Errorf("capture off created %v", paths)
		}
		return records, string(output), outputError
	}

	test.Run("a passing ExpectFindings writes one record of the finding", func(test *testing.T) {
		test.Parallel()
		records, output, runError := run(test, "Findings", true)
		if runError != nil {
			test.Fatalf("the helper failed: %v\n%s", runError, output)
		}
		if len(records) != 1 {
			test.Fatalf("%d records, want 1: %+v", len(records), records)
		}
		record := records[0]
		if record.Rule != captureProbe.Name || record.File != "subject.ts" || record.Source != captureProbeSource ||
			record.Outcome != capture.OutcomeFindings || record.Unparsed {
			test.Errorf("record %+v", record)
		}
		// The statement opens line 2 at its third character, and its range ends after the semicolon, so
		// the end column is the twelfth: one past the last character, as a range end is.
		want := capture.Finding{
			Line:      2,
			Column:    3,
			EndLine:   2,
			EndColumn: 12,
			MessageId: "debugger",
			Message:   "A debugger statement.",
			Fix:       true,
		}
		if len(record.Findings) != 1 || record.Findings[0] != want {
			test.Errorf("findings %+v, want [%+v]", record.Findings, want)
		}
	})

	test.Run("an ExpectFindings that expects none writes nothing", func(test *testing.T) {
		test.Parallel()
		records, output, runError := run(test, "NoFindings", true)
		if runError != nil {
			test.Fatalf("the helper failed: %v\n%s", runError, output)
		}
		if len(records) != 0 {
			test.Errorf("a case with no finding was recorded: %+v", records)
		}
	})

	test.Run("a passing ExpectClean writes a Clean record", func(test *testing.T) {
		test.Parallel()
		records, output, runError := run(test, "Clean", true)
		if runError != nil {
			test.Fatalf("the helper failed: %v\n%s", runError, output)
		}
		if len(records) != 1 || records[0].Outcome != capture.OutcomeClean || len(records[0].Findings) != 0 {
			test.Errorf("records %+v", records)
		}
	})

	for _, helperCase := range []string{"HalfWritten", "FixedToHalfWritten"} {
		test.Run("a case that shows code that doesn't parse says so: "+helperCase, func(test *testing.T) {
			test.Parallel()
			records, output, runError := run(test, helperCase, true)
			if runError != nil {
				test.Fatalf("the helper failed: %v\n%s", runError, output)
			}
			if len(records) != 1 || !records[0].Unparsed {
				test.Errorf("records %+v, want one marked as not parsing", records)
			}
		})
	}

	test.Run("a failing ExpectFixedSource writes nothing", func(test *testing.T) {
		test.Parallel()
		records, output, runError := run(test, "FixedMismatch", true)
		if runError == nil {
			test.Fatalf("the helper passed, so the mismatch was never asserted:\n%s", output)
		}
		if len(records) != 0 {
			test.Errorf("a failed assertion recorded %+v", records)
		}
	})

	test.Run("with capture off nothing is written", func(test *testing.T) {
		test.Parallel()
		records, output, runError := run(test, "Findings", false)
		if runError != nil {
			test.Fatalf("the helper failed: %v\n%s", runError, output)
		}
		if len(records) != 0 {
			test.Errorf("capture off recorded %+v", records)
		}
	})
}

func TestParsesAsShown(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		file   string
		source string
		want   bool
	}{
		{"a.ts", "", true},
		{"a.ts", "debugger;", true},
		{"a.ts", "interface Derived<", false},
		{"a.ts", "a[0755];", false},

		// The file's name says which language it is.
		{"a.tsx", "const page = <main />;", true},
		{"a.ts", "const page = <main />;", false},
		{"pages/_document", "debugger;", false},
		{"a.css", "main { color: red }", false},

		// A module is named by a string, wherever one is named.
		{"a.ts", "import Head from 'next/head';", true},
		{"a.ts", "import Head from next/head;", false},
		{"a.ts", "import Head from ;", false},
		{"a.ts", "import Head from `next`;", false},
		{"a.ts", "import 'next';", true},
		{"a.ts", "export * from 'next';", true},
		{"a.ts", "export * from next;", false},
		{"a.ts", "export { Head } from next;", false},
		{"a.ts", "import head = require('next');", true},
		{"a.ts", "import head = require(next);", false},
		{"a.ts", "declare module 'mine' {\n    export * from next;\n}", false},

		// These name no module there, or may name one with any expression.
		{"a.ts", "const head = 1;\nexport { head };", true},
		{"a.ts", "import head = Next.Head;", true},
		{"a.ts", "const head = import(next);", true},
		{"a.ts", "const head = require(next);", true},
	} {
		if got := ParsesAsShown(row.file, row.source); got != row.want {
			test.Errorf("%s, %q: parses as shown is %v, want %v", row.file, row.source, got, row.want)
		}
	}
}
