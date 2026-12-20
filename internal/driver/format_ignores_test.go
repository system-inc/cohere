package driver

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// formatIgnoreTree is a project whose Kept.ts holds a directive with no reason over a line it keeps as written, and
// whose Dead.ts holds one with a reason over a line the formatter prints the same: one finding of each kind.
func formatIgnoreTree(test *testing.T) string {
	test.Helper()
	root := test.TempDir()
	writeTree(test, root, map[string]string{
		"tsconfig.json": strings.Replace(fixScopeTsconfig, `"**/*.ts"`, `"*.ts"`, 1),
		// Formatted as a project that extends a file alone is: double quotes and two spaces, not the standard format's.
		"Cohere.ts": "import type { CohereConfigurationInterface } from " +
			"\"@system-inc/cohere/CohereConfiguration\";\n\n" +
			"export default {\n  extends: \"./NexusCohere.jsonc\",\n  rules: {},\n} " +
			"satisfies CohereConfigurationInterface;\n",
		"NexusCohere.jsonc": "{ \"format\": { \"ignore\": [\"tsconfig.json\"] } }\n",
		".gitignore":        ".cache/\n",
		"Tidy.ts":           "export const tidy = 1;\n",
		"Kept.ts":           "// cohere-format-ignore\nexport const kept   =   [1,0,0];\n",
		"Dead.ts":           "// cohere-format-ignore: laid out by hand\nexport const dead = [1, 0, 0];\n",
	})
	return root
}

// formatIgnoreLines are the verbose finding lines of formatIgnoreTree's two directives.
var formatIgnoreLines = []string{
	"Kept.ts:1:1 - format ignore without a reason [format/ignore-without-reason]",
	"Dead.ts:1:1 - format ignore over a node the formatter prints the same [format/ignore-over-formatted-node]",
}

// TestAFormatIgnoreFindingComesBackOnAReplayAndOnAWarmRecord runs a check three times over the same directives:
// cold, then replayed whole from the run cache, then after an unrelated edit, which the run cache cannot replay
// past and the format record can, for every file but the two the record never holds as formatted. Each run
// reports both findings and fails.
func TestAFormatIgnoreFindingComesBackOnAReplayAndOnAWarmRecord(test *testing.T) {
	test.Parallel()
	root := formatIgnoreTree(test)
	run := func(when string, replayed bool) {
		test.Helper()
		output, code := runInProcess(test, root, nil, "--verbose", "--no-fix", "--format")
		if strings.HasPrefix(output, "cached: ") != replayed {
			test.Fatalf("%s: replayed is %t, want %t:\n%s", when, !replayed, replayed, output)
		}
		if code == 0 {
			test.Fatalf("%s: the run passed over two format-ignore findings:\n%s", when, output)
		}
		for _, line := range formatIgnoreLines {
			if !strings.Contains(output, line) {
				test.Fatalf("%s: the run did not report %q:\n%s", when, line, output)
			}
		}
	}
	run("cold", false)
	run("unchanged", true)
	writeTree(test, root, map[string]string{"Tidy.ts": "export const tidy = 2;\n"})
	run("after an edit elsewhere, with the format record warm", false)
}

// TestAFormatIgnoreFindingIsCountedInTheFooterAndTheJsonSummary holds the two findings to every count a reader
// reads: the footer's findings and the summary line's findings and formatIgnores, beside a finding line each of
// the rule `format`.
func TestAFormatIgnoreFindingIsCountedInTheFooterAndTheJsonSummary(test *testing.T) {
	test.Parallel()
	root := formatIgnoreTree(test)
	human, humanCode := runInProcess(test, root, nil, "--no-fix", "--no-cache")
	if humanCode == 0 || !strings.Contains(human, "2 findings") ||
		!strings.Contains(human, "format ignore without a reason") {
		test.Fatalf("the footer did not count the two findings (exit %d):\n%s", humanCode, human)
	}
	output, code := runInProcess(test, root, nil, "--json", "--no-fix", "--no-cache")
	if code == 0 {
		test.Fatalf("the run passed over two format-ignore findings:\n%s", output)
	}
	messageIds := map[string]bool{}
	var summary struct {
		Verdict       string `json:"verdict"`
		Findings      int    `json:"findings"`
		FormatIgnores int    `json:"formatIgnores"`
	}
	for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
		var fields struct {
			Kind      string `json:"kind"`
			Rule      string `json:"rule"`
			MessageId string `json:"messageId"`
		}
		if json.Unmarshal([]byte(line), &fields) != nil {
			continue
		}
		switch fields.Kind {
		case "finding":
			if fields.Rule == formatIgnoreRule {
				messageIds[fields.MessageId] = true
			}
		case "summary":
			if unmarshalError := json.Unmarshal([]byte(line), &summary); unmarshalError != nil {
				test.Fatal(unmarshalError)
			}
		}
	}
	if !messageIds[formatIgnoreWithoutReasonId] || !messageIds[formatIgnoreOverFormattedNodeId] ||
		summary.Verdict != "fail" || summary.Findings != 2 || summary.FormatIgnores != 2 {
		test.Fatalf("the json run gave message ids %v and the summary %+v:\n%s", messageIds, summary, output)
	}
}

// TestFixRemovesADirectiveOverAFormattedNodeAndKeepsOneWithoutAReason runs `--fix`: Dead.ts loses its directive
// and its line, and formats to itself, and Kept.ts keeps its own, which has no fix and is still reported, by that
// run and by the check after it.
func TestFixRemovesADirectiveOverAFormattedNodeAndKeepsOneWithoutAReason(test *testing.T) {
	test.Parallel()
	root := formatIgnoreTree(test)
	output, code := runInProcess(test, root, nil, "--verbose", "--fix", "--no-cache")
	if code == 0 || !strings.Contains(output, formatIgnoreLines[0]) || strings.Contains(output, formatIgnoreLines[1]) {
		test.Fatalf("--fix reported the wrong findings (exit %d):\n%s", code, output)
	}
	dead, readError := os.ReadFile(filepath.Join(root, "Dead.ts"))
	if readError != nil {
		test.Fatal(readError)
	}
	if string(dead) != "export const dead = [1, 0, 0];\n" {
		test.Fatalf("--fix left Dead.ts as %q", dead)
	}
	check, checkCode := runInProcess(test, root, nil, "--verbose", "--no-fix", "--no-cache")
	if checkCode == 0 || !strings.Contains(check, formatIgnoreLines[0]) || strings.Contains(check, "Dead.ts") {
		test.Fatalf("the check after --fix reported the wrong findings (exit %d):\n%s", checkCode, check)
	}
}

// TestANestedRepositorysFormatIgnoreFindingsOutliveAParentRun runs a check in a project whose submodule holds a
// directive without a reason and one over a line the formatter prints the same, then a check inside the submodule.
// The parent's nested pass reports both, and records neither file as formatted in the submodule's own record, which
// the submodule's run trusts, so that run reports both again.
func TestANestedRepositorysFormatIgnoreFindingsOutliveAParentRun(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeTree(test, root, map[string]string{
		"tsconfig.json": strings.Replace(fixScopeTsconfig, `"**/*.ts"`, `"*.ts"`, 1),
		// Formatted as a project that extends a file alone is: double quotes and two spaces, not the standard format's.
		"Cohere.ts": "import type { CohereConfigurationInterface } from " +
			"\"@system-inc/cohere/CohereConfiguration\";\n\n" +
			"export default {\n  extends: \"./NexusCohere.jsonc\",\n  rules: {},\n} " +
			"satisfies CohereConfigurationInterface;\n",
		"NexusCohere.jsonc":  "{ \"format\": { \"ignore\": [\"tsconfig.json\"] } }\n",
		".gitignore":         ".cache/\n",
		"Tidy.ts":            "export const tidy = 1;\n",
		".gitmodules":        "[submodule \"library\"]\n\tpath = library\n\turl = ../library\n",
		"library/.git":       "gitdir: ../.git/modules/library\n",
		"library/Kept.ts":    "// cohere-format-ignore\nexport const kept   =   [1,0,0];\n",
		"library/Dead.ts":    "// cohere-format-ignore: laid out by hand\nexport const dead = [1, 0, 0];\n",
		"library/Tidy.ts":    "export const tidy = 2;\n",
		"library/.gitignore": ".cache/\n",
	})
	for _, run := range []struct{ where, directory string }{
		{"the parent", root},
		{"the submodule after the parent", filepath.Join(root, "library")},
	} {
		output, code := runInProcess(test, run.directory, nil, "--verbose", "--no-fix", "--format")
		if code == 0 {
			test.Fatalf("%s: the run passed over two format-ignore findings:\n%s", run.where, output)
		}
		for _, line := range []string{
			"library/Kept.ts:1:1 - format ignore without a reason [format/ignore-without-reason]",
			"library/Dead.ts:1:1 - format ignore over a node the formatter prints the same " +
				"[format/ignore-over-formatted-node]",
		} {
			if !strings.Contains(output, line) {
				test.Fatalf("%s: the run did not report %q:\n%s", run.where, line, output)
			}
		}
	}
}

// TestACheckReportsAFormatIgnoreWhereTheFileOnDiskHoldsIt runs a check over a CSS file whose directive is on its
// third line, and on its fifth once formatted: the finding names the third, where a person opening the file finds it.
func TestACheckReportsAFormatIgnoreWhereTheFileOnDiskHoldsIt(test *testing.T) {
	test.Parallel()
	root := formatIgnoreTree(test)
	writeTree(test, root, map[string]string{
		"Style.css": "a{color:red}\n\n/* cohere-format-ignore */\nb{color:RED;   margin:0 0 0 0}\n",
	})
	output, code := runInProcess(test, root, nil, "--verbose", "--no-fix", "--no-cache")
	if code == 0 || !strings.Contains(output, "Style.css:3:1 - format ignore without a reason") {
		test.Fatalf("the check did not place the finding at the directive's own line (exit %d):\n%s", code, output)
	}
}
