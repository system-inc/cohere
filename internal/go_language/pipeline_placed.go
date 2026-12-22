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
	"github.com/system-inc/cohere/internal/go_language/findings_account"
	"github.com/system-inc/cohere/internal/go_language/load"
	"github.com/system-inc/cohere/internal/go_language/project"
	"github.com/system-inc/cohere/internal/go_language/rules/consistency_no_long_line"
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
//
// scoped holds the findings with their account, whose drops are the build's findings in the package's other files.
type placedRun struct {
	scoped   scopedFindings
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
	scoped := scopedFindings{account: findings_account.New()}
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
		// Counted whether or not its build succeeds: a failed build is judged too, in words, never a replay.
		pipeline.placedChecked++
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
		scoped.found = append(scoped.found, run.scoped.found...)
		scoped.account.Join(run.scoped.account)
		files = append(files, slices.Collect(maps.Keys(ours))...)
	}
	slices.Sort(files)
	outcome.suppressed = pipeline.suppress(ran, scoped, files)
	// A run writes no placed file: its fix phase wrote the workspace's files before any placed load. A placed finding
	// of a kind that phase fixes in the workspace's own files, a rename the naming rules ask for or a long line the
	// wrap would wrap, stays a finding, and is said here, never left silent. No other finding is counted, since no run
	// writes any other rule's suggestion in any file (FixingRules).
	renames, wraps := pipeline.renamesNames(), pipeline.wrapsLongLines()
	unwritten := 0
	for _, kept := range outcome.suppressed.kept {
		_, isRename := renameOf(kept)
		if (isRename && renames) || (wraps && kept.Rule == consistency_no_long_line.Name) {
			unwritten++
		}
	}
	if unwritten > 0 {
		pipeline.note("%d findings in placed files are renames or long lines, which a run fixes in the workspace's "+
			"own files, and stay findings: a run writes no placed file", unwritten)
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
	// Each file's bytes by its path on the disk, which the load names it by from its listing on (load.PackagesPlaced).
	overlay := make(map[string][]byte, len(placed.Files))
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
		overlay[file.Real] = contents
	}
	loaded, loadError := pipeline.loadPackages(loadRequest{
		environment: placedEnvironment(placed, overlayFile),
		overlay:     overlay,
		fileNames:   project.RealNames(placed.Files),
		root:        placed.ModuleDirectory,
		patterns:    []string{"./" + placed.Entry.As},
	})
	if loadError != nil {
		failed(fmt.Sprintf("loading it in %s: %v", placed.Entry.Module, loadError))
		return run
	}
	// Collected here, while the overlay is still on the disk, and kept for the inputs record at the paths on the disk.
	pipeline.placedLoads = append(pipeline.placedLoads, placedLoadInputs(loaded.Inputs(), placed, temporary))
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
			if ours[file] {
				compiled[file] = true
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
		Platform: platformOf(pipeline.described.goEnvironment),
		ReadFile: pipeline.sourceReader(nil, loaded.Rewritten),
		Counted:  func(file string) bool { return ours[file] },
	})
	if checkError != nil {
		failed(fmt.Sprintf("its rules could not run: %v", checkError))
		return run
	}
	run.result, run.ran = result, true
	run.scoped = scopeFindings(result, func(file string) bool { return ours[file] }, pipeline.reasonNotPlacedOurs)
	// Only a file the census doesn't hold is explained by being placed, which the account judges.
	for _, file := range placed.Files {
		run.scoped.account.PlacedNotOurs(file.Real)
	}
	for index := range run.scoped.found {
		run.scoped.found[index].Suggestions = placedSuggestions(run.scoped.found[index].Suggestions, ours)
	}
	return run
}

// reasonNotPlacedOurs is what the project says of file that makes a finding of a placed package's build in it not the
// build's to write. The whole package is linted however few of its files the run names, and whatever git or the
// settings say of one placed only so the rest compile, so it's what the project says in any build (reasonOutOfScope),
// but for the two reasons that say another build reads the file: that the host's constraints leave it out, as they do
// every placed file, and that this very build checks it.
func (pipeline *pipeline) reasonNotPlacedOurs(file string) findings_account.Reason {
	switch reason := pipeline.described.reasonOutOfScope(file); reason {
	case findings_account.LeftOutByConstraints, findings_account.CheckedWherePlaced:
		return findings_account.Unexplained
	default:
		return reason
	}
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

// placedLoadInputs is inputs, what placed's load read, as the inputs record names it. Each virtual name is the file's
// path on the disk, since no disk holds a virtual name and a replay would read it as missing. Nothing in temporary is
// named, the directory the load's overlay was written to and the run removes, so a replay would always miss it; the
// overlay follows from the settings file and the placed files, named already. Nothing at or below the package's
// directory is named but the directory itself, as absent: no disk holds it, ResolvePlaced refuses a run once one
// does, and a directory created there misses.
func placedLoadInputs(inputs load.Inputs, placed project.Placed, temporary string) load.Inputs {
	reals := project.RealNames(placed.Files)
	// The temporary directory as the overlay's flag spells it and with its links resolved, as go may report either.
	unnamed := []string{filepath.Clean(temporary), placed.Directory}
	if resolved, resolveError := filepath.EvalSymlinks(temporary); resolveError == nil {
		unnamed = append(unnamed, resolved)
	}
	kept := func(paths []string) []string {
		var kept []string
		for _, path := range paths {
			if real, isVirtual := reals[path]; isVirtual {
				path = real
			}
			if !insideScope(path, unnamed) {
				kept = append(kept, path)
			}
		}
		return kept
	}
	return load.Inputs{
		Files:       kept(inputs.Files),
		Directories: kept(inputs.Directories),
		Absent:      append(kept(inputs.Absent), placed.Directory),
	}
}

// placedInputs are what the placed packages read beyond the workspace's loads, for the inputs record: each placed
// load's (placedLoads), and for every placed package, loaded or not, what resolving it read (placedResolved).
func (pipeline *pipeline) placedInputs() []load.Inputs {
	inputs := slices.Clone(pipeline.placedLoads)
	for _, placed := range pipeline.described.placed {
		inputs = append(inputs, placedResolved(placed, pipeline.request.placedFrom))
	}
	return inputs
}

// placedResolved is what ResolvePlaced read for placed at from, the settings file's directory: each of its files; its
// module's go.mod, absent for a module that is Missing, so adding the module misses; its directory, absent; and what
// each pattern of its files read (placedPatternReads).
func placedResolved(placed project.Placed, from string) load.Inputs {
	resolved := load.Inputs{Absent: []string{placed.Directory}}
	for _, file := range placed.Files {
		resolved.Files = append(resolved.Files, file.Real)
	}
	moduleFile := filepath.Join(placed.ModuleDirectory, "go.mod")
	if _, statError := os.Stat(moduleFile); statError == nil {
		resolved.Files = append(resolved.Files, moduleFile)
	} else {
		resolved.Absent = append(resolved.Absent, moduleFile)
	}
	for _, pattern := range placed.Entry.Files {
		directories, absent := placedPatternReads(from, pattern)
		resolved.Directories = append(resolved.Directories, directories...)
		resolved.Absent = append(resolved.Absent, absent...)
	}
	return resolved
}

// placedPatternReads are the directories whose listing decides what pattern matched from directory, as filepath.Glob
// reads them, and the paths whose absence does. Glob joins the segments before the first that holds a glob character
// and reads nothing there; from that segment on it lists its directory for each segment, and each match that is a
// directory is listed in turn for the next. A pattern with no glob character is one path, there or absent. A match
// that is a file is named by the caller, as a placed file.
func placedPatternReads(directory string, pattern string) ([]string, []string) {
	segments := strings.Split(pattern, "/")
	first := slices.IndexFunc(segments, func(segment string) bool { return strings.ContainsAny(segment, `*?[\`) })
	if first < 0 {
		path := filepath.Join(directory, filepath.FromSlash(pattern))
		if _, statError := os.Lstat(path); statError != nil {
			return nil, []string{path}
		}
		return nil, nil
	}
	prefix := filepath.Join(append([]string{directory}, segments[:first]...)...)
	if _, statError := os.Stat(prefix); statError != nil {
		return nil, []string{prefix}
	}
	var directories []string
	current := []string{prefix}
	for index, segment := range segments[first:] {
		var next []string
		for _, listed := range current {
			directories = append(directories, listed)
			if first+index == len(segments)-1 {
				continue
			}
			// Ignored: a directory that cannot be listed is named, and the driver, which cannot list it either,
			// counts it as moved.
			entries, _ := os.ReadDir(listed)
			for _, entry := range entries {
				// Ignored: the segment's pattern was read by path.Match when the settings were, so it is well formed.
				if matched, _ := filepath.Match(segment, entry.Name()); !matched {
					continue
				}
				// As Glob reads it, a match that is neither a directory nor a link to one holds nothing for the next
				// segment.
				match := filepath.Join(listed, entry.Name())
				if information, statError := os.Stat(match); statError == nil && information.IsDir() {
					next = append(next, match)
				}
			}
		}
		current = next
	}
	return directories, nil
}

// placedLabels are the labels of every placed package the settings name, sorted, which the summary carries to say
// which packages the run checked in another module. The inputs record names what each read there (placedInputs), so
// the driver records and replays such a run as any other.
func (pipeline *pipeline) placedLabels() []string {
	var labels []string
	for _, placed := range pipeline.described.placed {
		labels = append(labels, placed.Label())
	}
	slices.Sort(labels)
	return labels
}
