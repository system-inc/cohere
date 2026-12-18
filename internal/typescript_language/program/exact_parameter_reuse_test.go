package program_test

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rules/adamic"
)

// adamic/single-spread holds every call of a function whose parameter is tagged `@exact` to the contract, and every
// type a tagged method is seen as to the tag. Each finding lands in the file of the call or the heritage clause, whose
// import closure holds the declaration it reads, so no verdict reads a file outside its closure, and the content-keyed
// reach is what has to carry an edit to the tag. The one read beyond the closure, whether the program holds any tag,
// is in the rule's fingerprint, so other.ts holds an unrelated tag in every run here and the fingerprint never moves:
// what these rows see is the reach alone. They prove it each way: an edit to the declaring file re-runs the rule on
// the caller's file and the implementer's, and an edit to a file neither imports replays them.

// exactProject is caller.ts calling lib.ts's merged with a value it can't see is exact, sub.ts implementing lib.ts's
// Merger with a tagged merge, and other.ts, which neither imports and which tags a function of its own.
func exactProject(test *testing.T, libSource string) string {
	test.Helper()
	return writeProject(test, map[string]string{
		"tsconfig.json": minimalConfiguration,
		"lib.ts":        libSource,
		"caller.ts": "import { merged } from \"./lib\";\n" +
			"declare const wide: { a: number };\n" +
			"export const result = merged(wide);\n",
		"sub.ts": "import { type Merger } from \"./lib\";\n" +
			"export class Mine implements Merger {\n" +
			"    /** @exact shape */\n" +
			"    merge(shape: { a: number }): object { return { z: 1, ...shape }; }\n" +
			"}\n",
		"other.ts": otherTagged(1),
	})
}

// otherTagged is other.ts at a version, a tagged function nothing calls.
func otherTagged(version int) string {
	return fmt.Sprintf("/** @exact shape */\nexport function other(shape: { v: number }): number { return %d; }\n",
		version)
}

// exactLibrary is lib.ts with merged's and Merger.merge's parameters tagged when tagged is set.
func exactLibrary(tagged bool) string {
	tag := ""
	if tagged {
		tag = "/** @exact shape */\n"
	}
	return tag + "export function merged(shape: { a: number }): object { return { z: 1, ...shape }; }\n" +
		"export interface Merger {\n" + tag +
		"    merge(shape: { a: number }): object;\n" +
		"}\n"
}

// exactConfiguration turns single-spread and every guard of its held trust on.
func exactConfiguration(root string) *settings.Configuration {
	on := settings.RuleSetting{Severity: settings.SeverityError}
	return &settings.Configuration{
		Root: root,
		Rules: map[string]settings.RuleSetting{
			adamic.SingleSpread.Name:       on,
			adamic.NoOptionalWidening.Name: on,
			adamic.NoHiddenKeyWrite.Name:   on,
			adamic.NominalClass.Name:       on,
			adamic.InvariantMutable.Name:   on,
		},
	}
}

// exactFindings are the walk's findings in one file, by id.
func exactFindings(result program.Result, file string) []string {
	var ids []string
	for _, diagnostic := range result.Diagnostics {
		if filepath.Base(diagnostic.SourceFile.FileName().AsString()) == file {
			ids = append(ids, diagnostic.Message.Id)
		}
	}
	return ids
}

// TestATagEditReachesTheCallersAndTheImplementersVerdicts: lib.ts tags nothing in the recorded run, so caller.ts's
// call is clean and sub.ts's tagged merge is seen through lib.ts's untagged Merger, reported at the clause. Tagging
// both in lib.ts must report the call's argument and clear the clause, in a warm run keyed on the recorded one exactly
// as in a cold run, with the rule run again on both files.
func TestATagEditReachesTheCallersAndTheImplementersVerdicts(test *testing.T) {
	test.Parallel()
	root := exactProject(test, exactLibrary(false))
	counter := &countingRule{ran: map[string]int{}}
	rules := spreadRule(test, counter)
	key := program.HashRuleSet([]string{"fixture"})

	before, recorded, shapes := spreadWalk(test, root, rules, exactConfiguration(root), key, nil, nil)
	if got := exactFindings(before, "caller.ts"); len(got) != 0 {
		test.Fatalf("caller.ts reports %v before any tag, so its finding after proves nothing", got)
	}
	if got := exactFindings(before, "sub.ts"); !reflect.DeepEqual(got, []string{"untaggedHeritage"}) {
		test.Fatalf("sub.ts reports %v before lib.ts tags Merger, want the clause", got)
	}

	if writeError := os.WriteFile(filepath.Join(root, "lib.ts"), []byte(exactLibrary(true)), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	counter.ran = map[string]int{}
	after, _, _ := spreadWalk(test, root, rules, exactConfiguration(root), key, recorded, shapes)
	ran := counter.snapshot()
	truth, _, _ := spreadWalk(test, root, rules, exactConfiguration(root), key, nil, nil)

	if got := exactFindings(truth, "caller.ts"); !reflect.DeepEqual(got, []string{"inexactArgument"}) {
		test.Fatalf("a cold run after the tag reports %v in caller.ts, want the argument", got)
	}
	if got := exactFindings(truth, "sub.ts"); len(got) != 0 {
		test.Fatalf("a cold run after the tag reports %v in sub.ts, whose clause now keeps the tag", got)
	}
	if !reflect.DeepEqual(diagnosticKeys(after.Diagnostics), diagnosticKeys(truth.Diagnostics)) {
		test.Errorf("a warm run after the tag differs from a cold run:\n warm %v\n cold %v",
			diagnosticKeys(after.Diagnostics), diagnosticKeys(truth.Diagnostics))
	}
	for _, file := range []string{"caller.ts", "sub.ts"} {
		if ran[file] == 0 {
			test.Errorf("the rule replayed on %s after the declaration it reads was tagged", file)
		}
	}
}

// TestAnEditOutsideTheClosureReplaysTheCallersVerdict: with lib.ts tagged throughout, an edit to other.ts, which no
// file imports, leaves caller.ts and sub.ts replayed, their findings what a cold run gives.
func TestAnEditOutsideTheClosureReplaysTheCallersVerdict(test *testing.T) {
	test.Parallel()
	root := exactProject(test, exactLibrary(true))
	counter := &countingRule{ran: map[string]int{}}
	rules := spreadRule(test, counter)
	key := program.HashRuleSet([]string{"fixture"})

	_, recorded, shapes := spreadWalk(test, root, rules, exactConfiguration(root), key, nil, nil)
	if writeError := os.WriteFile(filepath.Join(root, "other.ts"), []byte(otherTagged(2)),
		0o644); writeError != nil {
		test.Fatal(writeError)
	}
	counter.ran = map[string]int{}
	after, _, _ := spreadWalk(test, root, rules, exactConfiguration(root), key, recorded, shapes)
	ran := counter.snapshot()
	truth, _, _ := spreadWalk(test, root, rules, exactConfiguration(root), key, nil, nil)

	if !reflect.DeepEqual(diagnosticKeys(after.Diagnostics), diagnosticKeys(truth.Diagnostics)) {
		test.Errorf("a warm run after an unrelated edit differs from a cold run:\n warm %v\n cold %v",
			diagnosticKeys(after.Diagnostics), diagnosticKeys(truth.Diagnostics))
	}
	if len(exactFindings(truth, "caller.ts")) == 0 {
		test.Fatalf("the cold run reports nothing in caller.ts, so its replay proves nothing: %v",
			diagnosticKeys(truth.Diagnostics))
	}
	for _, file := range []string{"caller.ts", "sub.ts"} {
		if ran[file] != 0 {
			test.Errorf("the rule ran on %s again after an edit outside its closure", file)
		}
	}
}
