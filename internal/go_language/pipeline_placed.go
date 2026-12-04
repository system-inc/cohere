package go_language

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"

	"github.com/system-inc/cohere/internal/go_language/check"
	"github.com/system-inc/cohere/internal/go_language/contract"
	"github.com/system-inc/cohere/internal/go_language/load"
	"github.com/system-inc/cohere/internal/go_language/project"
)

// placedOutcome is what the placed packages' builds found (#hkd0np1), at the paths of the files on the disk: the
// findings the //cohere:ignore comments left, their directives' own findings, what they withheld, and the compiler's
// findings, each placed file's type errors and a sentence for a module that failed to type-check.
type placedOutcome struct {
	suppressed suppressedFindings
	compiler   []contract.FindingRecord
}

// lintPlaced checks each placed package where it compiles (#hkd0np1): loaded in its module's directory as one package
// at the directory the settings place it at, its files read there through go's `-overlay` and the loader's overlay,
// under its tags, and its root package's files that are ours and in scope linted with the run's rules and settings.
// What is found in a placed file is named at its path on the disk and suppressed by its own //cohere:ignore comments.
// A finding in the module's own packages, which the load reads only to type-check the placed one, is never ours and
// is dropped, while a type error there fails the placed build in words, so a package that never type-checked never
// reads as clean. Nothing is written below the module: the overlay lives in a temporary directory the run removes.
// ran are the rules that ran, as the run's suppression reads them.
func (pipeline *pipeline) lintPlaced(ran []string) placedOutcome {
	var outcome placedOutcome
	var found []check.Finding
	var files []string
	for _, placed := range pipeline.described.placed {
		// A missing module's files are a gap the project record names (project.NotCheckedPlaced), and nothing loads.
		if placed.Missing != "" {
			continue
		}
		ours := map[string]string{}
		for _, file := range placed.Files {
			if pipeline.described.constrainedInScope[file.Real] {
				ours[file.Virtual] = file.Real
			}
		}
		if len(ours) == 0 {
			continue
		}
		placedFound, compiler := pipeline.lintOnePlaced(placed, ours)
		found = append(found, placedFound...)
		outcome.compiler = append(outcome.compiler, compiler...)
		files = append(files, slices.Collect(maps.Values(ours))...)
	}
	slices.Sort(files)
	outcome.suppressed = pipeline.suppress(ran, found, files)
	// A run that fixes writes no placed file: its fix phase fixed the workspace's files before any placed load, so a
	// fix in a placed file is reported as a finding and its suggestion, and said here, never left silent.
	if !pipeline.request.switches["no-fix"] {
		fixable := 0
		for _, kept := range outcome.suppressed.kept {
			if len(kept.Suggestions) > 0 {
				fixable++
			}
		}
		if fixable > 0 {
			pipeline.note("%d findings in placed files have fixes, reported and not written: a run fixes only the "+
				"workspace's own files", fixable)
		}
	}
	return outcome
}

// lintOnePlaced loads and lints placed, whose files of ours in scope are ours, each virtual name to its path on the
// disk, and returns the findings in those files at their paths, in order, and the compiler's findings.
func (pipeline *pipeline) lintOnePlaced(placed project.Placed, ours map[string]string) ([]check.Finding,
	[]contract.FindingRecord) {
	failed := func(cause string) []contract.FindingRecord {
		pipeline.incomplete = true
		pipeline.note("the placed package %s was not checked: %s", placed.Label(), cause)
		first := slices.Sorted(maps.Values(ours))[0]
		return []contract.FindingRecord{pipeline.compilerFinding(load.Diagnostic{
			Kind:    load.KindType,
			File:    first,
			Line:    1,
			Column:  1,
			Message: fmt.Sprintf("the placed package %s was not checked: %s", placed.Label(), cause),
		})}
	}
	temporary, temporaryError := os.MkdirTemp("", "cohere-placed-")
	if temporaryError != nil {
		return nil, failed(fmt.Sprintf("making its overlay's directory: %v", temporaryError))
	}
	// Ignored: a temporary directory the run could not remove holds only the overlay, which no later run reads.
	defer func() { _ = os.RemoveAll(temporary) }()
	encoded, encodeError := placed.Overlay()
	if encodeError != nil {
		return nil, failed(fmt.Sprintf("writing its overlay: %v", encodeError))
	}
	overlayFile := filepath.Join(temporary, "overlay.json")
	if writeError := os.WriteFile(overlayFile, encoded, 0o600); writeError != nil {
		return nil, failed(fmt.Sprintf("writing its overlay: %v", writeError))
	}
	overlay := make(map[string][]byte, len(placed.Files))
	for _, file := range placed.Files {
		contents, isHeld := pipeline.held(file.Real)
		if !isHeld {
			var readError error
			contents, readError = os.ReadFile(file.Real)
			if readError != nil {
				return nil, failed(fmt.Sprintf("reading %s: %v", file.Real, readError))
			}
		}
		overlay[file.Virtual] = contents
	}
	loaded, loadError := pipeline.loadPackages(loadRequest{
		environment: placedEnvironment(placed, overlayFile),
		overlay:     overlay,
		withOverlay: true,
		root:        placed.ModuleDirectory,
		patterns:    []string{"./" + placed.Entry.As},
	})
	if loadError != nil {
		return nil, failed(fmt.Sprintf("loading it in %s: %v", placed.Entry.Module, loadError))
	}
	var compiler []contract.FindingRecord
	var moduleErrors []string
	for _, diagnostic := range loaded.Diagnostics {
		if real, isOurs := ours[diagnostic.File]; isOurs {
			diagnostic.File = real
			compiler = append(compiler, pipeline.compilerFinding(diagnostic))
			continue
		}
		moduleErrors = append(moduleErrors, fmt.Sprintf("%s:%d: %s", diagnostic.File, diagnostic.Line,
			diagnostic.Message))
	}
	if len(moduleErrors) > 0 {
		slices.Sort(moduleErrors)
		compiler = append(compiler, failed(fmt.Sprintf("%d type errors outside its files, the first %s",
			len(moduleErrors), moduleErrors[0]))...)
	}
	if len(loaded.Diagnostics) > 0 {
		// As the host's lint does, a load with type errors runs no rule.
		return nil, compiler
	}
	analyzed := slices.DeleteFunc(slices.Clone(loaded.Packages), func(each *packages.Package) bool {
		return !slices.ContainsFunc(each.GoFiles, func(file string) bool {
			_, isOurs := ours[file]
			return isOurs
		})
	})
	enabled, _ := pipeline.enabledRules()
	result, checkError := check.Run(analyzed, enabled, check.Options{
		Root:     pipeline.described.workspace.Root,
		Pool:     pipeline.workPool(),
		ReadFile: pipeline.sourceReader(overlay, loaded.Rewritten),
		Counted: func(file string) bool {
			_, isOurs := ours[file]
			return isOurs
		},
	})
	if checkError != nil {
		return nil, append(compiler, failed(fmt.Sprintf("its rules could not run: %v", checkError))...)
	}
	var found []check.Finding
	for _, finding := range result.Findings {
		real, isOurs := ours[finding.File]
		if !isOurs {
			continue
		}
		finding.File = real
		finding.Suggestions = placedSuggestions(finding.Suggestions, ours)
		found = append(found, finding)
	}
	return found, compiler
}

// placedSuggestions are suggestions with each edit's file named at its path on the disk, and a suggestion any of whose
// edits falls outside the placed files of ours left out, since its offsets are into a file the run does not judge.
func placedSuggestions(suggestions []check.Suggestion, ours map[string]string) []check.Suggestion {
	var kept []check.Suggestion
	for _, suggestion := range suggestions {
		edits := make([]check.Edit, 0, len(suggestion.Edits))
		for _, edit := range suggestion.Edits {
			real, isOurs := ours[edit.File]
			if !isOurs {
				break
			}
			edit.File = real
			edits = append(edits, edit)
		}
		if len(edits) == len(suggestion.Edits) {
			suggestion.Edits = edits
			kept = append(kept, suggestion)
		}
	}
	return kept
}

// placedEnvironment is the environment placed's load appends to the run's: `GOFLAGS` set whole as the run's own
// without its `-tags`, with the package's tags and its overlay, so go list reads the files at their virtual names.
func placedEnvironment(placed project.Placed, overlayFile string) []string {
	var flags []string
	for _, flag := range strings.Fields(os.Getenv("GOFLAGS")) {
		name := strings.TrimLeft(flag, "-")
		if strings.HasPrefix(name, "tags=") || strings.HasPrefix(name, "overlay=") {
			continue
		}
		flags = append(flags, flag)
	}
	if len(placed.Entry.Tags) > 0 {
		flags = append(flags, "-tags="+strings.Join(placed.Entry.Tags, ","))
	}
	flags = append(flags, "-overlay="+overlayFile)
	return []string{"GOFLAGS=" + strings.Join(flags, " ")}
}

// placedLabels are the labels of the placed packages the run checked, sorted, none in a run whose lint phase was not
// asked for, since only that phase loads them (lintPlaced).
func (pipeline *pipeline) placedLabels() []string {
	if !pipeline.request.requests(contract.PhaseLint) {
		return nil
	}
	var labels []string
	for _, placed := range pipeline.described.placed {
		if placed.Missing == "" {
			labels = append(labels, placed.Label())
		}
	}
	slices.Sort(labels)
	return labels
}
