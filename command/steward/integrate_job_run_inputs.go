package main

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/system-inc/steward-go/source/report"
	"github.com/system-inc/steward-go/source/steward"
)

// The steward contract names the variables a runner hands every steward (nexus's contract/Commands.md, Inputs), and
// verify reads them as its run's facts: STEWARD_RUN_REASON says which run it is, STEWARD_CHANGE_COMMIT the change it
// judges, STEWARD_BASE_COMMIT the base it is judged against, STEWARD_GIT_REPOSITORY the history holding both, and
// STEWARD_TASK the task it finishes. Loom's runner hands verify those and its own older names for two of the facts
// beside them (#2eac2mg): LOOM_JOB_HISTORY beside STEWARD_GIT_REPOSITORY, and COHERE_PERFORMANCE_BASELINE beside
// STEWARD_PREVIOUS_BASELINE. Each such fact is one value read from either name: one given alone is that value, both
// given and equal is that value, and both given and different is refused (exit 2) naming both, never a silent pick,
// since whichever verify picked, it would judge what the other never said. A name that isn't set is none, never empty.
// The names the standard retired, STEWARD_EVENT, STEWARD_CANDIDATE and the rest, are the library's to refuse, and it
// does, exit 2, before any step (steward.Run).
//
// STEWARD_CACHE_DIRECTORY is no such fact (system_cohere's ruling (1) on #zw1p37e): it names the runner's shared Go
// cache, which verify's tests read from `GOCACHE` and the runner's own variables, so verify holds it to that folder and
// never takes a cache from it (stewardCacheRefusal). Verify's older COHERE_INTEGRATE_CACHE named a kept cache of the
// integrate job's own, which nothing in production set, and is refused when set at all (integrateJobCacheVariable).

// stewardInputs are the runner's variables verify reads, each read by the contract's grammar as verify starts, before
// any step, and nil when the runner set none. The library reads them again by the same grammar as its run begins
// (steward.Run), and they are read here as well since verify's options and its job are made before the library runs.
type stewardInputs struct {
	// runReason is STEWARD_RUN_REASON, Local when it isn't set.
	runReason report.RunReason
	change    *string
	base      *string
	// gitRepository is the repository STEWARD_GIT_REPOSITORY names, as a whole path: one given relative is read from
	// the working directory, as the library reads it.
	gitRepository *string
	task          *string
	// baseline is STEWARD_PREVIOUS_BASELINE as the runner set it, base64 of one JSON value, or empty for none.
	baseline *string
	// cache is the directory STEWARD_CACHE_DIRECTORY names, as a whole path, read as gitRepository is, and only ever
	// checked (stewardCacheRefusal).
	cache  *string
	replay *steward.Replay
}

// readStewardInputs reads the runner's variables verify reads from variables, the process's environment, a relative
// directory read from directory, the working directory. A variable set but unreadable by its grammar is refused,
// naming it and never its value when that is a path on the machine, and never read as unset. integrateJobCacheVariable
// set at all, even empty, is refused too, in words naming the runner's shared Go cache, which the tests run on in its
// place.
func readStewardInputs(variables map[string]string, directory string) (stewardInputs, error) {
	if _, set := variables[integrateJobCacheVariable]; set {
		return stewardInputs{}, fmt.Errorf("%s is set, and verify keeps no Go cache of its own: its tests run on the "+
			"runner's shared Go cache, GOCACHE with %s naming the same folder, and what it keeps between jobs is "+
			"kept in %s", integrateJobCacheVariable, runnerSharedCacheVariable, runnerStewardCacheVariable)
	}
	inputs := stewardInputs{runReason: report.RunReasonLocal}
	if value, set := variables[steward.VariableRunReason]; set {
		if !slices.Contains(report.RunReasons, report.RunReason(value)) {
			return stewardInputs{}, fmt.Errorf("%s is %q, and a run reason is %s", steward.VariableRunReason, value,
				strings.Join(runReasonNames(), ", "))
		}
		inputs.runReason = report.RunReason(value)
	}
	for _, commitInput := range []struct {
		name  string
		place **string
	}{
		{name: steward.VariableChangeCommit, place: &inputs.change},
		{name: steward.VariableBaseCommit, place: &inputs.base},
	} {
		value, set := variables[commitInput.name]
		if !set {
			continue
		}
		if !fullCommit.MatchString(value) {
			return stewardInputs{}, fmt.Errorf("%s is %q, and a commit is 40 lowercase hex digits", commitInput.name,
				value)
		}
		*commitInput.place = &value
	}
	for _, directoryInput := range []struct {
		name  string
		place **string
	}{
		{name: steward.VariableGitRepository, place: &inputs.gitRepository},
		{name: steward.VariableCacheDirectory, place: &inputs.cache},
	} {
		value, set := variables[directoryInput.name]
		if !set {
			continue
		}
		named, directoryError := stewardDirectory(directoryInput.name, value, directory)
		if directoryError != nil {
			return stewardInputs{}, directoryError
		}
		*directoryInput.place = &named
	}
	if value, set := variables[steward.VariableTask]; set {
		if value == "" {
			return stewardInputs{}, fmt.Errorf("%s is set but empty, and names no task", steward.VariableTask)
		}
		inputs.task = &value
	}
	baseline, baselineError := stewardBaseline(variables)
	if baselineError != nil {
		return stewardInputs{}, baselineError
	}
	inputs.baseline = baseline
	if value, set := variables[steward.VariableReplay]; set {
		switch replay := steward.Replay(value); replay {
		case steward.ReplayKept, steward.ReplayNone:
			inputs.replay = &replay
		default:
			return stewardInputs{}, fmt.Errorf("%s is %q, and a replay is Kept or None", steward.VariableReplay,
				value)
		}
	}
	return inputs, nil
}

// runReasonNames are the run reasons as a refusal says them.
func runReasonNames() []string {
	names := make([]string, len(report.RunReasons))
	for index, runReason := range report.RunReasons {
		names[index] = string(runReason)
	}
	return names
}

// stewardDirectory is value, the directory the variable name holds, as a whole path, a relative one read from
// directory, or the refusal of one that names no directory, which says the variable and not the path.
func stewardDirectory(name string, value string, directory string) (string, error) {
	if value == "" {
		return "", fmt.Errorf("%s is set but empty, and names no directory", name)
	}
	path := value
	if !filepath.IsAbs(path) {
		path = filepath.Join(directory, path)
	}
	information, statError := os.Stat(path)
	if statError != nil {
		return "", fmt.Errorf("%s names no directory that can be read", name)
	}
	if !information.IsDir() {
		return "", fmt.Errorf("%s names a file, and it must name a directory", name)
	}
	return filepath.Clean(path), nil
}

// stewardBaseline is STEWARD_PREVIOUS_BASELINE as variables hold it, nil when it isn't set, and empty when the runner
// set it empty to say there is none. One that holds anything else must be base64 of one JSON value as the report's own
// reader reads it, or it is refused, naming it. It is read alone where a command reads no other runner's variable:
// `steward measure` reads it and nothing else of the runner's.
func stewardBaseline(variables map[string]string) (*string, error) {
	value, set := variables[steward.VariablePreviousBaseline]
	if !set {
		return nil, nil
	}
	if value != "" {
		decoded, decodeError := base64.StdEncoding.Strict().DecodeString(value)
		if decodeError != nil {
			return nil, fmt.Errorf("%s isn't base64: %w", steward.VariablePreviousBaseline, decodeError)
		}
		if !report.ValidJSON(decoded) {
			return nil, fmt.Errorf("%s is base64, but what it holds isn't one JSON value as the report reads it",
				steward.VariablePreviousBaseline)
		}
	}
	return &value, nil
}

// oneValue is the one value verify reads of a fact the runner's variable stewardName may hold, stewardValue, nil when
// it isn't set, and verify's own older name olderName may hold, older, empty when it holds none: either alone, or
// both when they are equal. Both given and different is refused, naming both and what each holds.
func oneValue(stewardName string, stewardValue *string, olderName string, older string) (string, error) {
	switch {
	case stewardValue == nil:
		return older, nil
	case older == "" || older == *stewardValue:
		return *stewardValue, nil
	}
	return "", fmt.Errorf("%s is %q and %s is %q: they name one fact and say different things, so verify refuses "+
		"rather than pick one", stewardName, *stewardValue, olderName, older)
}

// onePath is oneValue for a directory, each name's path compared cleaned, so a trailing slash or a `./` is no
// difference.
func onePath(stewardName string, stewardValue *string, olderName string, older string) (string, error) {
	olderCleaned := ""
	if older != "" {
		olderCleaned = filepath.Clean(older)
	}
	var stewardCleaned *string
	if stewardValue != nil {
		stewardCleaned = new(filepath.Clean(*stewardValue))
	}
	return oneValue(stewardName, stewardCleaned, olderName, olderCleaned)
}

// stewardCacheRefusal is nil when cache, the folder STEWARD_CACHE_DIRECTORY names as stewardInputs read it, is the
// shared Go cache folder the runner's verdict-cache program serves (runnerVerdictCacheFolder), which the tests read,
// and else the refusal naming both (system_cohere's ruling (1) on #zw1p37e). A STEWARD_CACHE_DIRECTORY verify followed
// off that folder would move its tests onto a cache that holds none of main's builds, minutes slower on every job, and
// one handed where no such program serves a folder names a cache verify can't hold to the one its tests read.
func stewardCacheRefusal(cache string) error {
	served := runnerVerdictCacheFolder()
	if served == "" {
		return fmt.Errorf(
			"%s is %s, and no verdict-cache program of the runner's serves a Go cache here (GOCACHEPROG "+
				"is %q), so verify can't hold it to the folder its tests read, and refuses it",
			steward.VariableCacheDirectory,
			cache,
			strings.TrimSpace(os.Getenv("GOCACHEPROG")),
		)
	}
	if filepath.Clean(served) != filepath.Clean(cache) {
		return fmt.Errorf("%s is %s, and the runner's verdict-cache program serves %s: the tests read the folder the "+
			"program serves, so verify refuses a %s that names another", steward.VariableCacheDirectory, cache, served,
			steward.VariableCacheDirectory)
	}
	return nil
}

// performanceBaselineSetting is the baseline a measurement reads, as base64 of its JSON, empty for none: stewardValue,
// STEWARD_PREVIOUS_BASELINE as stewardBaseline read it, or performanceBaselineVariable, one value of the two
// (oneValue). Both hold base64 of main's last landed record, the same shape, so either is read as
// readPerformanceBaseline reads it.
func performanceBaselineSetting(stewardValue *string) (string, error) {
	return oneValue(steward.VariablePreviousBaseline, stewardValue, performanceBaselineVariable,
		strings.TrimSpace(os.Getenv(performanceBaselineVariable)))
}

// takeStewardInputs is options, verify's options as its command line gave them, with what the runner's variables say
// verify judges read in: the run reason, the change it judges and the base, and STEWARD_TASK as --task, one value of
// the two. An Integrate judges the merge Loom built, STEWARD_CHANGE_COMMIT, before it integrates; a Preview judges a
// test merge and integrates nothing; a Warm judges the base itself, STEWARD_BASE_COMMIT with no change, to warm what is
// kept; and a Local run, a person's, judges the checkout's own commit as a Warm does and keeps nothing a runner reads.
// The library holds a change's first parent to STEWARD_BASE_COMMIT (its FirstParent step). It refuses what verify can't
// run: an Integrated or ReleaseCandidate run, a STEWARD_REPLAY of None, a change on a run that judges none, and an
// Integrate or Preview with none.
func takeStewardInputs(options integrateJobOptions, inputs stewardInputs) (integrateJobOptions, error) {
	taken := options
	// A cold run reads nothing kept, and verify keeps verdicts in more places than it can turn off today: its replay
	// store, the gate's passed skips, the whole tree readers' passes and Go's own test cache. Refused in words rather
	// than run warm under a word that asked for cold.
	if inputs.replay != nil && *inputs.replay == steward.ReplayNone {
		return integrateJobOptions{}, fmt.Errorf("%s is None, a run that reads nothing kept, and verify replays what "+
			"its replay store, the gate's passed skips and Go's test cache kept, with no road yet that reads none of "+
			"them, so it refuses rather than run warm", steward.VariableReplay)
	}
	taken.RunReason = inputs.runReason
	switch inputs.runReason {
	case report.RunReasonIntegrated, report.RunReasonReleaseCandidate:
		return integrateJobOptions{}, fmt.Errorf("%s is %s, and verify judges Loom's merge before it is "+
			"integrated (Integrate), a test merge (Preview), or a commit itself (Warm, Local): an %s run has none of "+
			"those to judge, so it is refused", steward.VariableRunReason, inputs.runReason, inputs.runReason)
	case report.RunReasonIntegrate, report.RunReasonPreview:
		if inputs.change == nil {
			return integrateJobOptions{}, fmt.Errorf("%s is %s, and %s names no change to judge",
				steward.VariableRunReason, inputs.runReason, steward.VariableChangeCommit)
		}
		// The library holds the change's first parent to the base only when one is named, so a change judged against
		// no base would be integrated with nothing having checked what it was merged onto. Refused rather than
		// guessed, as the contract says.
		if inputs.base == nil {
			return integrateJobOptions{}, fmt.Errorf("%s is %s, and %s names no base to judge the change against",
				steward.VariableRunReason, inputs.runReason, steward.VariableBaseCommit)
		}
		if inputs.runReason == report.RunReasonIntegrate {
			taken.Merge = *inputs.change
		} else {
			taken.Proof = *inputs.change
		}
	default:
		// A Warm or a Local run judges a commit itself, the one it runs at, which is read only once the job starts, so
		// a base it was handed is held to that commit there (startIntegrateJob).
		if inputs.change != nil {
			return integrateJobOptions{}, fmt.Errorf("%s is %s, a run that judges the commit it runs at, and %s "+
				"names a change beside it", steward.VariableRunReason, inputs.runReason, steward.VariableChangeCommit)
		}
		taken.Fill = true
	}
	if inputs.base != nil {
		taken.Base = *inputs.base
	}
	if inputs.task != nil {
		// Read as --task is, so `#abc` and `abc` name one task.
		task := strings.TrimPrefix(strings.TrimSpace(*inputs.task), "#")
		var taskError error
		if taken.Task, taskError = oneValue(steward.VariableTask, &task, "--task", options.Task); taskError != nil {
			return integrateJobOptions{}, taskError
		}
	}
	return taken, nil
}
