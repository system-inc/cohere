package rules

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings/workerd"
	"github.com/system-inc/cohere/internal/typescript_language/registry"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// shapesClaimRow is one rule that claims TypeReachShapes, seen reading what another file declares: a project, the
// file judged, and an edit to another file's syntax that changes what the rule finds.
//
// The declaration a rule reads should not open its file. A node's Pos is where the comment ahead of it starts, so the
// first statement's is 0 however far down a comment moves it, and a rule comparing places there answers the same.
type shapesClaimRow struct {
	rule   string
	files  map[string]string
	judged string
	// option is the rule's one option element as JSON, or the whole list for a rule that takes one, empty for a bare
	// severity.
	option string
	// worker is the file a Cloudflare worker of the project starts from, empty for a project with none.
	worker string
	// edited is the files the edit writes, by name. The judged file is never one of them.
	edited map[string]string
}

// shapesClaimRows are the rules that claim TypeReachShapes and can reach another file's declaration, each plugin's in
// its own file. The guard (requireShapesClaimRows) reads the names from the source of every shapes_claim_rows file,
// so each is a string literal.
var shapesClaimRows = slices.Concat(
	adamicShapesClaimRows,
	baseShapesClaimRows,
	coreShapesClaimRows,
	nexusShapesClaimRows,
	nexusFingerprintedShapesClaimRows,
	nexusLoopShapesClaimRows,
	reactShapesClaimRows,
	structureShapesClaimRows,
	typescriptShapesClaimRows,
)

// A rule that claims TypeReachShapes replays its findings while the shapes of the files it imports hold, and the
// harness holds it to that on every fixture of more than one file: comments, spacing and places in the other files
// move, and nothing it says may (#posgrd1). That proves something only where the verdict rests on another file, so a
// row's edit to another file's syntax must change the findings. The harness checks the claim on both runs.
func TestARuleOnShapesReadsOnlyWhatAShapeHolds(test *testing.T) {
	test.Parallel()
	entries := map[string]rule.Entry{}
	for _, entry := range registry.All() {
		entries[entry.Name] = entry
	}
	for _, row := range shapesClaimRows {
		test.Run(row.rule, func(test *testing.T) {
			test.Parallel()
			entry, isRegistered := entries[row.rule]
			if !isRegistered || entry.TypeReach != rule.TypeReachShapes {
				test.Fatalf("%s is not a rule that claims TypeReachShapes, so the harness holds it to nothing",
					row.rule)
			}
			if _, editsTheJudged := row.edited[row.judged]; editsTheJudged {
				test.Fatal("the edit writes the judged file, so it says nothing of what the rule reads in another")
			}
			// A rule that reads where its project sits is bound there, a bare severity too, as a run binds it.
			bindAt := func(directory string) rule.Bound {
				if row.option == "" && entry.Arity != rule.OptionArityAt {
					return entry.Unconfigured
				}
				base := rule.OptionsBase{ProjectRoot: directory}
				if row.worker != "" {
					base.Workers = []workerd.Worker{{
						Configuration: directory + "/wrangler.toml",
						Entry:         directory + "/" + row.worker,
					}}
				}
				bound, bindError := entry.Bind([]byte(row.option), base)
				if bindError != nil {
					test.Fatal(bindError)
				}
				return bound
			}

			edited := maps.Clone(row.files)
			maps.Copy(edited, row.edited)
			// The fixture's folder is named for its files, so a message that names it differs after any edit at
			// all. The harness binds the rule again in the folder of each project it derives from this one, so
			// each is left out.
			written := func(files map[string]string) string {
				var folders []string
				result := rule_testing.RunTypedVerbatimFilesBoundAt(test, func(directory string) rule.Bound {
					folders = append(folders, directory)
					return bindAt(directory)
				}, files, row.judged)
				if len(folders) == 0 {
					test.Fatal("the rule was bound in no folder, so what a message says of it can't be left out")
				}
				found := findingsWritten(result)
				for _, folder := range folders {
					found = strings.ReplaceAll(found, folder, "<fixture>")
				}
				return found
			}
			before, after := written(row.files), written(edited)
			if before == after {
				test.Errorf("the edit to another file changed nothing it found, so the row never reached what the "+
					"rule reads there:\n%s", before)
			}
		})
	}
}

// findingsWritten is a run's findings, a line each, and a line for each edit they propose: whether a repair is a fix or
// a suggestion can be all that rests on another file.
func findingsWritten(result rule_testing.Result) string {
	var lines strings.Builder
	edits := func(kind string, fixes []rule.Fix) {
		for _, fix := range fixes {
			fmt.Fprintf(&lines, "    %s %d-%d: %q\n", kind, fix.Range.Pos(), fix.Range.End(), fix.Text)
		}
	}
	for _, diagnostic := range result.Diagnostics {
		fmt.Fprintf(&lines, "%d-%d %s: %s\n", diagnostic.Range.Pos(), diagnostic.Range.End(),
			diagnostic.Message.Id, diagnostic.Message.Description)
		edits("fix", diagnostic.Fixes)
		for _, suggestion := range diagnostic.Suggestions {
			edits("suggestion", suggestion.Fixes)
		}
	}
	return lines.String()
}
