//go:build cohere_rules

package driver

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// repairFiles are the files of the repairs fixture, each type-checked by WebBrowser, whose root loads Counter.ts and
// Owns.ts at run time, so WebBrowser lints them, and names Value.ts by a type alone, so the project's own program
// lints it: Counter.ts holds a let prefer-const repairs, which both programs judge alike; Value.ts a boolean compare
// that is needless under the project's types, where `flag` is a boolean, and needed under WebBrowser's, where it may
// be undefined; Owns.ts a call prefer-object-has-own repairs to Object.hasOwn, which WebBrowser reports alike and
// whose ES2021 lib does not declare.
var repairFiles = map[string]string{
	"source/shared/Counter.ts": "let counter = 1;\nexport const count = counter;\n",
	"source/shared/Value.ts": "export const on: boolean = config.flag === true;\n" +
		"export interface SwitchInterface {\n    on: boolean;\n}\n",
	"source/shared/Owns.ts": "export function owns(value: object, key: string): boolean {\n" +
		"    return Object.prototype.hasOwnProperty.call(value, key);\n}\n",
}

// writeRepairsProject writes the repairs fixture, its WebBrowser tsconfig's lib webLib, a JSON list.
func writeRepairsProject(test *testing.T, webLib string) string {
	test.Helper()
	files := map[string]string{
		"tsconfig.json":      runtimesTsconfig(`"lib":["ES2022"],"types":["node-config"]`),
		"tsconfig.node.json": runtimesTsconfig(`"lib":["ES2022"],"types":["node-config"]`),
		"tsconfig.web.json":  runtimesTsconfig(`"lib":` + webLib + `,"types":["web-config"]`),
		"node_modules/@types/node-config/package.json": `{"name":"@types/node-config","types":"index.d.ts"}`,
		"node_modules/@types/node-config/index.d.ts":   "declare const config: { flag: boolean };\n",
		"node_modules/@types/web-config/package.json":  `{"name":"@types/web-config","types":"index.d.ts"}`,
		"node_modules/@types/web-config/index.d.ts":    "declare const config: { flag: boolean | undefined };\n",
		"source/web/Page.ts": "'use client';\nimport { count } from '../shared/Counter';\n" +
			"import type { SwitchInterface } from '../shared/Value';\nimport { owns } from '../shared/Owns';\n" +
			"export const page: [number, SwitchInterface | undefined, typeof owns] = [count, undefined, owns];\n",
		"source/tools/Script.ts": "export const script = 1;\n",
	}
	for name, contents := range repairFiles {
		files[name] = contents
	}
	return writeRuntimesProject(test,
		`{"rules":{"prefer-const":"error","@typescript-eslint/no-unnecessary-boolean-literal-compare":"error",`+
			`"prefer-object-has-own":"error"},`+twoRuntimes+`}`,
		files)
}

// heldFinding is a rule finding as `--json` prints it, with what held its repair.
type heldFinding struct {
	Path    string `json:"path"`
	Rule    string `json:"rule"`
	Message string `json:"message"`
	FixHeld struct {
		Runtimes []string `json:"runtimes"`
		Reason   string   `json:"reason"`
	} `json:"fixHeld"`
}

// heldFindingsIn is each finding of a `--json` run's output whose repair was held, by its file's base name and rule.
func heldFindingsIn(test *testing.T, output string) map[string]heldFinding {
	test.Helper()
	found := map[string]heldFinding{}
	for line := range strings.SplitSeq(output, "\n") {
		if !strings.HasPrefix(line, `{"kind":"finding"`) {
			continue
		}
		var finding heldFinding
		if decodeError := json.Unmarshal([]byte(line), &finding); decodeError != nil {
			test.Fatalf("a finding line that does not decode (%v): %s", decodeError, line)
		}
		if finding.FixHeld.Reason != "" {
			found[filepath.Base(finding.Path)+" "+finding.Rule] = finding
		}
	}
	return found
}

// changedRepairFiles is the repairs fixture's files whose text is no longer what the fixture wrote, by base name.
func changedRepairFiles(test *testing.T, root string) []string {
	test.Helper()
	var changed []string
	for name, contents := range repairFiles {
		read, readError := os.ReadFile(filepath.Join(root, name))
		if readError != nil {
			test.Fatal(readError)
		}
		if string(read) != contents {
			changed = append(changed, filepath.Base(name))
		}
	}
	slices.Sort(changed)
	return changed
}

// A repair from a rule that reads the program, in a file a runtime type-checks, lands only where every program that
// type-checks the file reports the same finding with the same edit and the runtime's type check finds nothing new
// after it (review 1246 delta N3): prefer-const's lands in Counter.ts; the boolean compare's is held in Value.ts,
// since WebBrowser does not report it; Object.hasOwn's is held in Owns.ts, since WebBrowser reports it alike and its
// lib does not declare what it writes. Each held finding says why, in the human view and in `--json`, the footer counts
// them, and `--no-fix` names as changing exactly the files `--fix` writes.
func TestARuntimesRepairLandsOnlyWhereEveryProgramAgreesAndStillChecks(test *testing.T) {
	test.Parallel()
	root := writeRepairsProject(test, `["ES2021","DOM"]`)

	check, _ := runInProcess(test, root, nil, "--no-fix", "--no-format", "--no-cache")
	var wouldChange []string
	for name := range repairFiles {
		if wouldRewrite(check, filepath.Base(name)) {
			wouldChange = append(wouldChange, filepath.Base(name))
		}
	}
	slices.Sort(wouldChange)
	for _, said := range []string{
		"not fixed: WebBrowser does not report it",
		"not fixed: under WebBrowser it makes TS2550",
		"⚠ 2 repairs held",
	} {
		if !strings.Contains(check, said) {
			test.Errorf("the check does not say %q:\n%s", said, check)
		}
	}

	checkJson, _ := runInProcess(test, root, nil, "--no-fix", "--no-format", "--no-cache", "--json")
	held := heldFindingsIn(test, checkJson)
	value := held["Value.ts @typescript-eslint/no-unnecessary-boolean-literal-compare"]
	if !slices.Equal(value.FixHeld.Runtimes, []string{"WebBrowser"}) ||
		value.FixHeld.Reason != "WebBrowser does not report it" {
		test.Errorf("Value.ts's held repair is %+v, want WebBrowser's, which does not report it\n%s", value, checkJson)
	}
	owns := held["Owns.ts prefer-object-has-own"]
	if !slices.Equal(owns.FixHeld.Runtimes, []string{"WebBrowser"}) ||
		!strings.HasPrefix(owns.FixHeld.Reason, "under WebBrowser it makes TS2550: ") {
		test.Errorf("Owns.ts's held repair is %+v, want WebBrowser's TS2550\n%s", owns, checkJson)
	}
	if len(held) != 2 || summaryOfRun(test, checkJson).RepairsHeld != 2 {
		test.Errorf("the held repairs are %+v and the summary counts %d, want two\n%s", held,
			summaryOfRun(test, checkJson).RepairsHeld, checkJson)
	}

	fixing, _ := runInProcess(test, root, nil, "--no-format", "--json")
	changed := changedRepairFiles(test, root)
	if !slices.Equal(changed, []string{"Counter.ts"}) {
		test.Errorf("the fix changed %v, want Counter.ts alone\n%s", changed, fixing)
	}
	if !slices.Equal(wouldChange, changed) {
		test.Errorf("the check named %v as changing and the fix changed %v\n%s", wouldChange, changed, check)
	}
	if found := typeErrorsIn(test, root, fixing); len(found) != 0 {
		test.Errorf("the type errors are %+v, want none\n%s", found, fixing)
	}
}

// A runtime asked about a repair is walked with the project's rules, whose caches then keep what they derived from its
// program, so the run lets go of that program too, whether or not it goes on to build one over the repair.
func TestARuntimeAskedAboutARepairIsLetGo(test *testing.T) {
	test.Parallel()
	root := writeRepairsProject(test, `["ES2021","DOM"]`)
	output, _ := runInProcess(test, root, []string{testLetGoVariable + "=1"}, "--verbose", "--no-fix", "--no-format",
		"--no-cache")
	if said := strings.Count(output, "let go: the WebBrowser runtime's program is gone"); said != 1 {
		test.Errorf("the run said %d times that WebBrowser's program is gone, want once:\n%s", said, output)
	}
	if strings.Contains(output, "still held") {
		test.Errorf("the run still held a program it let go:\n%s", output)
	}
}

// A `--no-fix` run whose only change is the runtime's tsconfig misses the run cache, since that tsconfig decides which
// repairs the runtime lets land: with ES2021, Owns.ts's Object.hasOwn repair is held; with ES2022 it would land, and
// the run says so rather than replaying the held one.
func TestARunWhoseRuntimesTsconfigChangedMissesTheReplay(test *testing.T) {
	test.Parallel()
	root := writeRepairsProject(test, `["ES2021","DOM"]`)
	arguments := []string{"--no-fix", "--no-format", "--json"}
	first, _ := runInProcess(test, root, nil, arguments...)
	if summaryOfRun(test, first).RepairsHeld != 2 {
		test.Fatalf("the first run held %d repairs, want 2\n%s", summaryOfRun(test, first).RepairsHeld, first)
	}
	// The control: with nothing changed the same run replays, held repairs and all.
	again, _ := runInProcess(test, root, nil, arguments...)
	if summary := summaryOfRun(test, again); !summary.Cache.Replayed || summary.RepairsHeld != 2 ||
		len(heldFindingsIn(test, again)) != 2 {
		test.Fatalf("an unchanged tree did not replay its held repairs, replayed %v, held %d\n%s",
			summary.Cache.Replayed, summary.RepairsHeld, again)
	}
	writeTree(test, root, map[string]string{
		"tsconfig.web.json": runtimesTsconfig(`"lib":["ES2022","DOM"],"types":["web-config"]`),
	})
	after, _ := runInProcess(test, root, nil, arguments...)
	summary := summaryOfRun(test, after)
	if summary.Cache.Replayed || summary.RepairsHeld != 1 || !wouldRewriteJson(after, "Owns.ts") {
		test.Errorf("after the runtime's lib took Object.hasOwn: replayed %v, held %d, want a fresh run holding 1 "+
			"and naming Owns.ts as changing\n%s", summary.Cache.Replayed, summary.RepairsHeld, after)
	}
}

// wouldRewriteJson is whether a `--no-fix --json` run's output names the file called name as one it would rewrite.
func wouldRewriteJson(output string, name string) bool {
	for line := range strings.SplitSeq(output, "\n") {
		if strings.HasPrefix(line, `{"kind":"finding"`) && strings.Contains(line, "/"+name+`"`) &&
			strings.Contains(line, "would rewrite") {
			return true
		}
	}
	return false
}
