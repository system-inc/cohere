package driver

import (
	"fmt"
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule_names"
)

// workerRuleNames are the rules that read the run's workers: two judge a file by the workers that run it, two leave a
// worker's main as an entry, and one judges a worker's main as an entry.
var workerRuleNames = []string{
	rule_names.CorrectnessNoNodeGlobalOnWorkerd,
	rule_names.BoundaryNoWorkerTranslationsImport,
	rule_names.CorrectnessNoLoadTimeWork,
	rule_names.CorrectnessRequireEnvironmentEnteredFirst,
	rule_names.CorrectnessNoEnterModuleOutsideEntry,
}

// attachWorkers finds the wrangler configs in the project's directories and what each runs on workerd
// (settings_file.FindWorkers), and keeps them on the configuration. The program must be built first: a config is
// looked for beside the program's files, and its `main` must be one of them to be traced.
//
// Only the rules workerRuleNames lists read the workers, so a run where none of them is on for any file of the
// program reads no wrangler config at all, and a config there can neither fail the run nor be named as a gap.
//
// The probes go through the program's own file system, so the run cache records each config read and each looked for
// and absent, and an edit to one, or one created, is a changed input. The findings cache learns the same from each
// rule's program fingerprint, which holds what that rule's verdict reads of the workers.
//
// Mutates: lintConfiguration its Workers are the configs found
func attachWorkers(graph *program.Graph, lintConfiguration *settings.Configuration, projectRoot string) error {
	projectFiles := graph.ProjectFiles()
	fileNames := make([]string, 0, len(projectFiles))
	for _, projectFile := range projectFiles {
		fileNames = append(fileNames, projectFile.FileName().AsString())
	}
	if !slices.ContainsFunc(workerRuleNames, func(ruleName string) bool {
		return ruleOnForSomeFile(lintConfiguration, ruleName, fileNames)
	}) {
		return nil
	}
	workers, findWorkersError := settings_file.FindWorkers(
		projectRoot,
		fileNames,
		graph.Program.Host().FS(),
		func(fileName string) bool { return graph.Program.GetSourceFile(tspath.RootedFilePath(fileName)) != nil },
	)
	if findWorkersError != nil {
		return findWorkersError
	}
	lintConfiguration.Workers = workers
	return nil
}

// ruleOnForSomeFile says whether the configuration turns ruleName on for any of fileNames. Each file is resolved as
// the walk resolves it, so an override or a variant of the detected sets that turns the rule on for one folder counts,
// and a file every rule ignores doesn't.
func ruleOnForSomeFile(lintConfiguration *settings.Configuration, ruleName string, fileNames []string) bool {
	for _, fileName := range fileNames {
		if lintConfiguration.Resolve(fileName).Enabled(ruleName) {
			return true
		}
	}
	return false
}

// noteUntracedWorkers keeps, for the summary's gaps (runGaps.UntracedWorkers), each worker whose `main` the program
// doesn't hold, and says each on its own line in every view but `--json`, whose summary carries them. Written to the
// run's output and not as an invocation line: which workers go untraced is true of the tree, so a replay says it too.
//
// Mutates: invocation the run's gaps hold the untraced workers
func noteUntracedWorkers(invocation *cohereInvocation, lintConfiguration *settings.Configuration) {
	invocation.untracedWorkers = lintConfiguration.Workers.Gaps(lintConfiguration.Root)
	if invocation.output.Mode == outputJson {
		return
	}
	for _, gap := range invocation.untracedWorkers {
		fmt.Fprintln(invocation.streams.output, gap)
	}
}

// noteKnownBuilds keeps, for the summary (runSummary.KnownBuilds), each worker that runs Next's build as OpenNext
// writes it (settings_file.Workers.NextBuildLines), and says each once under --verbose. It is never a gap and never a
// line of the default view: no workerd rule judges a build's output, and this one is known, so a line on every run
// would only train a reader to skip it. Written to the run's output, as the untraced workers are, so a replay says it.
//
// Mutates: invocation the run's summary holds the known builds
func noteKnownBuilds(invocation *cohereInvocation, lintConfiguration *settings.Configuration) {
	invocation.knownBuilds = lintConfiguration.Workers.NextBuildLines(lintConfiguration.Root)
	out := accountOutput(invocation, invocation.streams.output)
	for _, line := range invocation.knownBuilds {
		fmt.Fprintln(out, line)
	}
}
