package rules

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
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
	// isBesideGuards is whether every rule this one asks about (rule.Traits.Guards) is on beside it at an error, with
	// no options. A row without it runs the rule alone, where each of them reads as off, so what a rule does only
	// while another is on is never reached there.
	isBesideGuards bool
	// stylesheets are the files of the design system a Tailwind rule reads, by name, nil for a row whose finding needs
	// none. Tailwind reads them off the disk, where no fixture is, so they are written to a folder of their own, which
	// option names as stylesheetsFolder.
	stylesheets map[string]string
	// edited is the files the edit writes, by name. The judged file is never one of them.
	edited map[string]string
}

// stylesheetsFolder is what a row's option writes for the folder its stylesheets are in.
const stylesheetsFolder = "<stylesheets>"

// writeStylesheets writes a row's stylesheets to a folder on disk, and returns that folder and the row's files with the
// stylesheets among them, named by their place on disk. A rule looks for its stylesheet through the program's own file
// system, which holds the fixture alone, two folders down (rule_testing's memoryFixtureRoot).
func writeStylesheets(test *testing.T, row shapesClaimRow) (string, map[string]string) {
	test.Helper()
	files := maps.Clone(row.files)
	if row.stylesheets == nil {
		return "", files
	}
	folder := filepath.ToSlash(test.TempDir())
	for name, contents := range row.stylesheets {
		path := folder + "/" + name
		if createDirectoryError := os.MkdirAll(filepath.Dir(path), 0o755); createDirectoryError != nil {
			test.Fatal(createDirectoryError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
		files["../.."+path] = contents
	}
	return folder, files
}

// shapesClaimRows are the rules that claim TypeReachShapes and can reach another file's declaration, each plugin's in
// its own file. The guard (requireShapesClaimRows) reads the names from the source of every shapes_claim_rows file,
// so each is a string literal.
var shapesClaimRows = slices.Concat(
	adamicShapesClaimRows,
	baseShapesClaimRows,
	coreShapesClaimRows,
	nexusShapesClaimRows,
	nexusApiKeyShapesClaimRows,
	nexusFingerprintedShapesClaimRows,
	nexusLoopShapesClaimRows,
	nexusTimeShapesClaimRows,
	ownTextShapesClaimRows,
	reactShapesClaimRows,
	structureShapesClaimRows,
	tailwindShapesClaimRows,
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
			folder, files := writeStylesheets(test, row)
			option := strings.ReplaceAll(row.option, stylesheetsFolder, folder)
			// A rule that reads where its project sits is bound there, a bare severity too, as a run binds it.
			bindAt := func(directory string) rule.Bound {
				if row.option == "" && entry.Arity != rule.OptionArityAt {
					return entry.Unconfigured
				}
				// The folders Base keeps its modules and workers in, which only its own rules ask for.
				base := rule.OptionsBase{
					ProjectRoot:       directory,
					BaseModulesFolder: directory + "/source/modules",
					BaseWorkersFolder: directory + "/workers",
				}
				if row.worker != "" {
					base.Workers = []workerd.Worker{{
						Configuration: directory + "/wrangler.toml",
						Entry:         directory + "/" + row.worker,
					}}
				}
				bound, bindError := entry.Bind([]byte(option), base)
				if bindError != nil {
					test.Fatal(bindError)
				}
				return bound
			}

			edited := maps.Clone(files)
			maps.Copy(edited, row.edited)
			// The fixture's folder is named for its files, so a message that names it differs after any edit at
			// all. The harness binds the rule again in the folder of each project it derives from this one, so
			// each is left out.
			written := func(files map[string]string) string {
				if row.isBesideGuards {
					return findingsWritten(runBesideGuards(test, entries, entry, files, row))
				}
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
			before, after := written(files), written(edited)
			if before == after {
				test.Errorf("the edit to another file changed nothing it found, so the row never reached what the "+
					"rule reads there:\n%s", before)
			}
			if row.isBesideGuards && before != "" && after != "" {
				test.Errorf("a row beside its guards is quiet before its edit or after it, since a message naming the "+
					"fixture's folder would differ by that alone:\nbefore:\n%s\nafter:\n%s", before, after)
			}
		})
	}
}

// runBesideGuards runs entry over a row's files with every rule it asks about on at an error, each with no options.
func runBesideGuards(
	test *testing.T,
	entries map[string]rule.Entry,
	entry rule.Entry,
	files map[string]string,
	row shapesClaimRow,
) rule_testing.Result {
	test.Helper()
	if len(entry.Guards) == 0 || row.option != "" {
		test.Fatalf("%s asks about no other rule, or its row gives it an option, which a row beside its guards can't",
			entry.Name)
	}
	guards, options := rule_testing.Guards{}, rule_testing.GuardOptions{}
	for _, guard := range entry.Guards {
		guards[guard] = rule_testing.GuardOnEverywhere
		options[guard] = entries[guard].Unconfigured
	}
	return rule_testing.RunTypedVerbatimFilesGuarded(test, entry.Unconfigured, files, row.judged, guards, options)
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
