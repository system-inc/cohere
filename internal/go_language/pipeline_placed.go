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
// findings the //cohere:ignore comments left, their directives' own findings, what they withheld, the compiler's
// findings (each placed file's type errors and a sentence for a build that could not check its files), the crashes
// of every rule that did not finish, and the findings withheld in generated or copied files.
type placedOutcome struct {
	suppressed          suppressedFindings
	compiler            []contract.FindingRecord
	crashes             []check.Crash
	withheldAsGenerated map[string]int
	withheldAsCopied    map[string]int
}

// placedRun is what one placed package's build found: its findings in its files of ours, at their paths, the
// compiler's findings, its rules' crashes and withheld counts, and whether its rules ran over every file of ours.
type placedRun struct {
	found    []check.Finding
	compiler []contract.FindingRecord
	result   *check.Result
	ran      bool
}

// lintPlaced checks each placed package where it compiles (#hkd0np1): loaded in its module's directory as one package
// at the directory the settings place it at, its files listed there by go through `-overlay` and parsed by the loader
// under their paths on the disk, under its tags, and its files that are ours and in scope linted with the run's rules
// and settings. Every finding, type error and file name a rule reads is the file's own path, and each placed file's
// //cohere:ignore comments suppress its findings, read only for a package whose rules ran. A finding in the module's
// own packages or in a placed file that is not ours is never written, while a type error anywhere in the build fails
// it in words, so a package that never type-checked never reads as clean. Nothing is written below the module: the
// overlay lives in a temporary directory the run removes. ran are the rules that ran, as the run's suppression reads
// them.
func (pipeline *pipeline) lintPlaced(ran []string) placedOutcome {
	outcome := placedOutcome{withheldAsGenerated: map[string]int{}, withheldAsCopied: map[string]int{}}
	var found []check.Finding
	var files []string
	for _, placed := range pipeline.described.placed {
		// Only the files the description counted as this build's to check (project.CheckedByPlaced) are ours here: a
		// missing module's files, and those its constraints leave out, are gaps the project record names.
		ours := map[string]bool{}
		for _, file := range placed.Files {
			if pipeline.described.placedInScope[file.Real] {
				ours[file.Real] = true
			}
		}
		if len(ours) == 0 {
			continue
		}
		run := pipeline.lintOnePlaced(placed, ours)
		outcome.compiler = append(outcome.compiler, run.compiler...)
		if run.result != nil {
			outcome.crashes = append(outcome.crashes, run.result.Crashes...)
			for name, count := range run.result.WithheldAsGenerated {
				outcome.withheldAsGenerated[name] += count
			}
			for name, count := range run.result.WithheldAsCopied {
				outcome.withheldAsCopied[name] += count
			}
		}
		if !run.ran {
			continue
		}
		found = append(found, run.found...)
		files = append(files, slices.Collect(maps.Keys(ours))...)
	}
	slices.Sort(files)
	outcome.suppressed = pipeline.suppress(ran, found, files)
	// A run that fixes writes no placed file: its fix phase fixed the workspace's files before any placed load, so a
	// fix in a placed file is reported as a finding and its suggestion, and said here, never left silent.
	if !pipeline.request.switches["no-fix"] {
		fixable := 0
		for _, kept := range outcome.suppressed.kept {
			if _, renames := renameOf(kept); !renames && len(kept.Suggestions) > 0 {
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

// lintOnePlaced loads and lints placed, whose files of ours in scope are ours, by their paths on the disk.
func (pipeline *pipeline) lintOnePlaced(placed project.Placed, ours map[string]bool) placedRun {
	var run placedRun
	failed := func(cause string) {
		pipeline.incomplete = true
		pipeline.note("the placed package %s was not checked: %s", placed.Label(), cause)
		run.compiler = append(run.compiler, pipeline.compilerFinding(load.Diagnostic{
			Kind:    load.KindType,
			File:    slices.Sorted(maps.Keys(ours))[0],
			Line:    1,
			Column:  1,
			Message: fmt.Sprintf("the placed package %s was not checked: %s", placed.Label(), cause),
		}))
	}
	temporary, temporaryError := os.MkdirTemp("", "cohere-placed-")
	if temporaryError != nil {
		failed(fmt.Sprintf("making its overlay's directory: %v", temporaryError))
		return run
	}
	// Ignored: a temporary directory the run could not remove holds only the overlay, which no later run reads.
	defer func() { _ = os.RemoveAll(temporary) }()
	encoded, encodeError := placed.Overlay()
	if encodeError != nil {
		failed(fmt.Sprintf("writing its overlay: %v", encodeError))
		return run
	}
	overlayFile := filepath.Join(temporary, "overlay.json")
	if writeError := os.WriteFile(overlayFile, encoded, 0o600); writeError != nil {
		failed(fmt.Sprintf("writing its overlay: %v", writeError))
		return run
	}
	overlay := make(map[string][]byte, len(placed.Files))
	names := make(map[string]string, len(placed.Files))
	for _, file := range placed.Files {
		contents, isHeld := pipeline.held(file.Real)
		if !isHeld {
			var readError error
			contents, readError = os.ReadFile(file.Real)
			if readError != nil {
				failed(fmt.Sprintf("reading %s: %v", file.Real, readError))
				return run
			}
		}
		overlay[file.Virtual] = contents
		names[file.Virtual] = file.Real
	}
	loaded, loadError := pipeline.loadPackages(loadRequest{
		environment: placedEnvironment(placed, overlayFile),
		overlay:     overlay,
		fileNames:   names,
		root:        placed.ModuleDirectory,
		patterns:    []string{"./" + placed.Entry.As},
	})
	if loadError != nil {
		failed(fmt.Sprintf("loading it in %s: %v", placed.Entry.Module, loadError))
		return run
	}
	if pipeline.placedLoaded != nil {
		pipeline.placedLoaded(loaded)
	}
	// Every file of ours must be one the build compiled: one its constraints left out under the package's tags was
	// never type-checked, so it fails the build by name rather than read as checked.
	compiled := map[string]bool{}
	var analyzed []*packages.Package
	for _, each := range loaded.Packages {
		holdsOurs := false
		for _, file := range each.GoFiles {
			if real := names[file]; ours[real] {
				compiled[real] = true
				holdsOurs = true
			}
		}
		if holdsOurs {
			analyzed = append(analyzed, each)
		}
	}
	for _, file := range slices.Sorted(maps.Keys(ours)) {
		if !compiled[file] {
			failed(fmt.Sprintf("%s is placed in it, and its build never compiled it", file))
		}
	}
	var moduleErrors []string
	for _, diagnostic := range loaded.Diagnostics {
		// go list's own errors name a placed file at its virtual name, which the record names at the file's path.
		if real, isVirtual := names[diagnostic.File]; isVirtual {
			diagnostic.File = real
		}
		for virtual, real := range names {
			diagnostic.Message = strings.ReplaceAll(diagnostic.Message, virtual, real)
		}
		if ours[diagnostic.File] {
			run.compiler = append(run.compiler, pipeline.compilerFinding(diagnostic))
			continue
		}
		moduleErrors = append(moduleErrors, fmt.Sprintf("%s:%d: %s", diagnostic.File, diagnostic.Line,
			diagnostic.Message))
	}
	if len(moduleErrors) > 0 {
		slices.Sort(moduleErrors)
		failed(fmt.Sprintf("%d type errors outside its files of ours, the first %s", len(moduleErrors),
			moduleErrors[0]))
	}
	if len(loaded.Diagnostics) > 0 || len(compiled) < len(ours) {
		// As the host's lint does, a load with type errors runs no rule.
		return run
	}
	enabled, _ := pipeline.enabledRules()
	result, checkError := check.Run(analyzed, enabled, check.Options{
		Root:     pipeline.described.workspace.Root,
		Pool:     pipeline.workPool(),
		ReadFile: pipeline.sourceReader(nil, loaded.Rewritten),
		Counted:  func(file string) bool { return ours[file] },
	})
	if checkError != nil {
		failed(fmt.Sprintf("its rules could not run: %v", checkError))
		return run
	}
	// check names a crash at its package's first listed file, a virtual name, so it is named at the file's own path.
	for index, crash := range result.Crashes {
		if real, isNamed := names[crash.File]; isNamed {
			result.Crashes[index].File = real
		}
	}
	run.result, run.ran = result, true
	for _, finding := range result.Findings {
		if !ours[finding.File] {
			continue
		}
		finding.Suggestions = placedSuggestions(finding.Suggestions, ours)
		run.found = append(run.found, finding)
	}
	return run
}

// placedSuggestions are suggestions without any one an edit of which falls outside the placed files of ours, since
// its offsets are into a file the run does not judge.
func placedSuggestions(suggestions []check.Suggestion, ours map[string]bool) []check.Suggestion {
	var kept []check.Suggestion
	for _, suggestion := range suggestions {
		if !slices.ContainsFunc(suggestion.Edits, func(edit check.Edit) bool { return !ours[edit.File] }) {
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

// placedLabels are the labels of every placed package the settings name, sorted, which the summary carries so the
// front door never records a run with one, whatever it found: its verdict turns on another module's tree, which no
// inputs record names, so a type error there that is fixed, or a missing module that is laid, never replays stale.
func (pipeline *pipeline) placedLabels() []string {
	var labels []string
	for _, placed := range pipeline.described.placed {
		labels = append(labels, placed.Label())
	}
	slices.Sort(labels)
	return labels
}
