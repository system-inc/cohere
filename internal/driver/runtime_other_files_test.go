//go:build cohere_rules

package driver

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/registry"
)

// A rule that reads other files judges a fact about the project, a file's importers, whether a module is reachable,
// from the program it is handed, so a runtime's program, which holds only what its roots load, never runs it: the
// project's own program does, over the files the runtimes lint.

// A runtime keeps every directive verdict in a file the project's own program never walks for lack of a rule that
// reads other files to apply: with those rules off, the blanket, the dead name and the unknown name are each reported,
// and the file counts toward the footer's dead suppressions, as with no runtimes.
func TestARuntimeJudgesAFilesDirectivesWholeWhereNoRuleThatReadsOtherFilesApplies(test *testing.T) {
	test.Parallel()
	off := ""
	for _, registered := range registry.All() {
		if registered.ReadsOtherFiles() {
			off += `,"` + registered.Name + `":"off"`
		}
	}
	files := map[string]string{
		"source/tools/Blanket.ts": "// eslint-disable-next-line\nexport const blanket = 1;\n",
		"source/tools/Named.ts":   "// eslint-disable-next-line no-debugger\nexport const named = 1;\n",
		"source/tools/Unknown.ts": "// eslint-disable-next-line nexus/no-such-rule-anywhere\nexport const unknown = 1;\n",
	}
	run := func(runtimes string) (map[string]int, string, string) {
		test.Helper()
		root := writeRuntimesProject(test, `{"rules":{"no-debugger":"error"`+off+`}`+runtimes+`}`, files)
		output, _ := runInProcess(test, root, nil, "--no-fix", "--no-format", "--json", "--no-cache")
		found := map[string]int{}
		for _, ruleName := range []string{"unused-disable", "nexus/no-such-rule-anywhere"} {
			for _, finding := range ruleFindingsIn(test, root, output, ruleName) {
				found[finding.Path]++
			}
		}
		footer, _ := runInProcess(test, root, nil, "--no-fix", "--no-format", "--no-cache", "--verbose")
		return found, output, footerCount(footer)
	}
	want, _, wantFooter := run("")
	if len(want) != 3 || wantFooter != "2" {
		test.Fatalf("with no runtimes the directive findings are %v and the footer counts %q, want one in each of "+
			"the three files and 2", want, wantFooter)
	}
	const nodeRuntime = `,"runtimes":{"Node":{"configuration":"tsconfig.node.json","roots":["source/tools/**"]}}`
	got, output, gotFooter := run(nodeRuntime)
	if fmt.Sprint(got) != fmt.Sprint(want) {
		test.Errorf("under a runtime the directive findings are %v, want %v\n%s", got, want, output)
	}
	if gotFooter != wantFooter {
		test.Errorf("under a runtime the footer counts %q disable comments that silenced nothing, want %q", gotFooter,
			wantFooter)
	}
}

// deadFooter matches the footer's count of disable comments that silenced nothing.
var deadFooter = regexp.MustCompile(`(\d+) disable comments? silenced nothing`)

// footerCount is that count in a run's text output, empty when the footer says none.
func footerCount(output string) string {
	if match := deadFooter.FindStringSubmatch(output); match != nil {
		return match[1]
	}
	return ""
}

// The fixing run removes the blanket and the dead name from a file the project's own program never walks for the rules
// that read other files, as it does with no runtimes: the runtime judged the file whole, so nothing is held.
func TestAFixRemovesADirectiveFromAFileOnlyARuntimeJudges(test *testing.T) {
	test.Parallel()
	off := ""
	for _, registered := range registry.All() {
		if registered.ReadsOtherFiles() {
			off += `,"` + registered.Name + `":"off"`
		}
	}
	root := writeRuntimesProject(test, `{"rules":{"no-debugger":"error"`+off+`},`+
		`"runtimes":{"Node":{"configuration":"tsconfig.node.json","roots":["source/tools/**"]}}}`,
		map[string]string{"source/tools/Blanket.ts": "// eslint-disable-next-line\nexport const blanket = 1;\n"})
	output, _ := runInProcess(test, root, nil, "--no-format", "--no-cache")
	contents, readError := os.ReadFile(filepath.Join(root, "source", "tools", "Blanket.ts"))
	if readError != nil {
		test.Fatal(readError)
	}
	if strings.Contains(string(contents), "eslint-disable") || strings.Contains(output, "alone judges") {
		test.Errorf("the blanket was held, not removed:\n%s\n%s", contents, output)
	}
}

// On a disk that folds case a runtime may spell a file as an import of it does, `value.ts` for Value.ts, and a glob of
// the settings matches one spelling. The runtime asks whether the project's own program walks the file by the spelling
// that program uses, so when an override turns every rule that reads other files off for Value.ts, the two agree that
// the runtime judges the blanket in it whole, and it is reported once.
func TestARuntimeAsksAboutAFileByTheProjectsSpellingOfIt(test *testing.T) {
	test.Parallel()
	off := ""
	for _, registered := range registry.All() {
		if registered.ReadsOtherFiles() {
			off += `"` + registered.Name + `":"off",`
		}
	}
	const casing = `,"forceConsistentCasingInFileNames":false`
	root := writeRuntimesProject(test, `{"rules":{"no-debugger":"error"},`+twoRuntimes+
		`,"overrides":[{"files":["source/shared/Value.ts"],"rules":{`+strings.TrimSuffix(off, ",")+`}}]}`,
		map[string]string{
			"tsconfig.json":          runtimesTsconfig(`"lib":["ES2022"],"types":["node"]` + casing),
			"tsconfig.web.json":      runtimesTsconfig(`"lib":["ES2021","DOM"],"types":[]` + casing),
			"source/shared/Value.ts": "// eslint-disable-next-line\nexport const value = 1;\n",
			"source/web/Page.ts":     "'use client';\nimport { value } from '../shared/value';\nexport const page = value;\n",
			"source/tools/Script.ts": "export const script = 1;\n",
		})
	if _, statError := os.Stat(filepath.Join(root, "source", "shared", "value.ts")); statError != nil {
		test.Skip("this disk tells value.ts from Value.ts, so the import names no file and there is one spelling")
	}
	output, _ := runInProcess(test, root, nil, "--no-fix", "--no-format", "--json", "--no-cache")
	found := ruleFindingsIn(test, root, output, "unused-disable")
	if len(found) != 1 || !strings.EqualFold(found[0].Path, "source/shared/Value.ts") {
		test.Errorf("the unused-disable findings are %+v, want one at source/shared/Value.ts\n%s", found, output)
	}
}
