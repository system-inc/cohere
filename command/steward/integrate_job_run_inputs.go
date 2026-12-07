package main

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/system-inc/steward-go/source/report"
	"github.com/system-inc/steward-go/source/steward"
)

// The steward contract names the variables a runner hands every steward (nexus's contract/Commands.md, Inputs), and
// verify reads them beside its own older names for the same facts (#qfykcda, the move Loom agreed on #mqnd074):
// STEWARD_EVENT and STEWARD_CANDIDATE beside --merge and --fill, STEWARD_TASK beside --task, STEWARD_HISTORY beside
// LOOM_JOB_HISTORY and STEWARD_BASELINE beside COHERE_PERFORMANCE_BASELINE. Each fact is one value read from either
// name: one given alone is that value, both given and equal is that value, and both given and different is refused
// (exit 2) naming both, never a silent pick, since whichever verify picked, it would judge what the other never said.
// A name that isn't set is none, never empty.
//
// STEWARD_CACHE is no such fact (system_cohere's ruling (1) on #zw1p37e): it names the runner's shared Go cache, which
// verify's tests read from `GOCACHE` and the runner's own variables, so verify holds it to that folder and never takes
// a cache from it (stewardCacheRefusal). Verify's older COHERE_INTEGRATE_CACHE named a kept cache of the integrate
// job's own, which nothing in production set, and is refused when set at all (integrateJobCacheVariable).

// stewardInputs are the runner's variables verify reads, each read by the contract's grammar as verify starts, before
// any step, and nil when the runner set none. The library reads them again by the same grammar as its run begins
// (steward.Run), and they are read here as well since verify's options and its job are made before the library runs.
type stewardInputs struct {
	event     *report.RunEvent
	candidate *string
	// history is the repository STEWARD_HISTORY names, as a whole path: one given relative is read from the working
	// directory, as the library reads it.
	history *string
	task    *string
	// baseline is STEWARD_BASELINE as the runner set it, base64 of one JSON value, or empty for none.
	baseline *string
	// cache is the directory STEWARD_CACHE names, as a whole path, read as history is, and only ever checked
	// (stewardCacheRefusal).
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
	inputs := stewardInputs{}
	if value, set := variables[steward.VariableEvent]; set {
		switch event := report.RunEvent(value); event {
		case report.RunEventLand, report.RunEventProof, report.RunEventFill, report.RunEventPush, report.RunEventAsk:
			inputs.event = &event
		default:
			return stewardInputs{}, fmt.Errorf("%s is %q, and an event is Land, Proof, Fill, Push or Ask",
				steward.VariableEvent, value)
		}
	}
	if value, set := variables[steward.VariableCandidate]; set {
		if !fullCommit.MatchString(value) {
			return stewardInputs{}, fmt.Errorf("%s is %q, and a commit is 40 lowercase hex digits",
				steward.VariableCandidate, value)
		}
		inputs.candidate = &value
	}
	for _, directoryInput := range []struct {
		name  string
		place **string
	}{
		{name: steward.VariableHistory, place: &inputs.history},
		{name: steward.VariableCache, place: &inputs.cache},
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

// stewardBaseline is STEWARD_BASELINE as variables hold it, nil when it isn't set, and empty when the runner set it
// empty to say there is none. One that holds anything else must be base64 of one JSON value as the report's own
// reader reads it, or it is refused, naming it. It is read alone where a command reads no other runner's variable:
// `steward measure` reads it and nothing else of the runner's.
func stewardBaseline(variables map[string]string) (*string, error) {
	value, set := variables[steward.VariableBaseline]
	if !set {
		return nil, nil
	}
	if value != "" {
		decoded, decodeError := base64.StdEncoding.Strict().DecodeString(value)
		if decodeError != nil {
			return nil, fmt.Errorf("%s isn't base64: %w", steward.VariableBaseline, decodeError)
		}
		if !report.ValidJSON(decoded) {
			return nil, fmt.Errorf("%s is base64, but what it holds isn't one JSON value as the report reads it",
				steward.VariableBaseline)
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

// stewardCacheRefusal is nil when cache, the folder STEWARD_CACHE names as stewardInputs read it, is the shared Go
// cache folder the runner's verdict-cache program serves (runnerVerdictCacheFolder), which the tests read, and else the
// refusal naming both (system_cohere's ruling (1) on #zw1p37e). A STEWARD_CACHE verify followed off that folder would
// move its tests onto a cache that holds none of main's builds, minutes slower on every job, and one handed where no
// such program serves a folder names a cache verify can't hold to the one its tests read.
func stewardCacheRefusal(cache string) error {
	served := runnerVerdictCacheFolder()
	if served == "" {
		return fmt.Errorf("%s is %s, and no verdict-cache program of the runner's serves a Go cache here (GOCACHEPROG "+
			"is %q), so verify can't hold it to the folder its tests read, and refuses it", steward.VariableCache,
			cache, strings.TrimSpace(os.Getenv("GOCACHEPROG")))
	}
	if filepath.Clean(served) != filepath.Clean(cache) {
		return fmt.Errorf("%s is %s, and the runner's verdict-cache program serves %s: the tests read the folder the "+
			"program serves, so verify refuses a %s that names another", steward.VariableCache, cache, served,
			steward.VariableCache)
	}
	return nil
}

// performanceBaselineSetting is the baseline a measurement reads, as base64 of its JSON, empty for none: stewardValue,
// STEWARD_BASELINE as stewardBaseline read it, or performanceBaselineVariable, one value of the two (oneValue). Both
// hold base64 of main's last landed record, the same shape, so either is read as readPerformanceBaseline reads it.
func performanceBaselineSetting(stewardValue *string) (string, error) {
	return oneValue(steward.VariableBaseline, stewardValue, performanceBaselineVariable,
		strings.TrimSpace(os.Getenv(performanceBaselineVariable)))
}

// takeStewardInputs is options, verify's options as its command line gave them, with what the runner's variables say
// verify judges read in, named the options the command line named: STEWARD_EVENT as the run --merge or --fill names,
// STEWARD_CANDIDATE as the commit --merge or --proof names, and STEWARD_TASK as --task, each one value of the two, and
// the run's Event. It refuses what verify can't run: a Push, a Proof, a STEWARD_REPLAY of None, and a candidate on a
// run that judges none.
func takeStewardInputs(
	options integrateJobOptions,
	named map[string]bool,
	inputs stewardInputs,
) (integrateJobOptions, error) {
	taken := options
	// A cold run reads nothing kept, and verify keeps verdicts in more places than it can turn off today: its replay
	// store, the gate's passed skips, the whole tree readers' passes and Go's own test cache. Refused in words rather
	// than run warm under a word that asked for cold.
	if inputs.replay != nil && *inputs.replay == steward.ReplayNone {
		return integrateJobOptions{}, fmt.Errorf("%s is None, a run that reads nothing kept, and verify replays what "+
			"its replay store, the gate's passed skips and Go's test cache kept, with no road yet that reads none of "+
			"them, so it refuses rather than run warm", steward.VariableReplay)
	}
	// The run the command line names, as an event: --merge judges Loom's merge before it lands, a Land, and --fill
	// judges main's tip to warm what is kept, a Fill.
	olderEvent, olderName := report.RunEvent(""), ""
	switch {
	case options.Fill:
		olderEvent, olderName = report.RunEventFill, "--fill"
	case named["merge"]:
		olderEvent, olderName = report.RunEventLand, "--merge"
	}
	event := report.RunEventAsk
	if inputs.event != nil {
		event = *inputs.event
		switch {
		case event == report.RunEventPush:
			return integrateJobOptions{}, fmt.Errorf("%s is Push, a run after a change landed, and verify judges "+
				"Loom's merge before it lands (Land) or main's tip to warm what is kept (Fill): a Push measures, as a "+
				"fill doesn't, and has no merge to judge, as an integration does, so it is neither and is refused",
				steward.VariableEvent)
		case event == report.RunEventProof:
			// The contract's Proof is what --proof runs: it judges a test merge, STEWARD_CANDIDATE or --proof, measures
			// nothing and lands nothing. Beside --merge or --fill it names another run.
			if olderName != "" {
				return integrateJobOptions{}, fmt.Errorf("%s is Proof and %s is a %s: they name one fact and say "+
					"different things, so verify refuses rather than pick one", steward.VariableEvent, olderName,
					olderEvent)
			}
		case named["proof"]:
			// A proof is verify's own: it judges a candidate as a Land does and lands nothing as an Ask does.
			if event != report.RunEventLand && event != report.RunEventAsk {
				return integrateJobOptions{}, fmt.Errorf("%s is %s, and --proof judges GitHub's test merge and "+
					"lands nothing, which runs on a Land or an Ask alone", steward.VariableEvent, event)
			}
		case olderName != "" && event != olderEvent:
			return integrateJobOptions{}, fmt.Errorf("%s is %s and %s is a %s: they name one fact and say "+
				"different things, so verify refuses rather than pick one", steward.VariableEvent, event, olderName,
				olderEvent)
		case event == report.RunEventFill:
			taken.Fill = true
		}
	}
	if inputs.candidate != nil {
		var candidateError error
		switch {
		case taken.Fill:
			// A fill judges the commit it runs at, which is read only once the job starts, so the candidate is kept
			// and held to that commit there (startIntegrateJob).
			taken.FillCandidate = *inputs.candidate
		case named["proof"] || event == report.RunEventProof:
			taken.Proof, candidateError = oneValue(steward.VariableCandidate, inputs.candidate, "--proof",
				options.Proof)
		case named["merge"] || event == report.RunEventLand:
			taken.Merge, candidateError = oneValue(steward.VariableCandidate, inputs.candidate, "--merge",
				options.Merge)
		default:
			return integrateJobOptions{}, fmt.Errorf("%s names the merge to judge on a Land alone, and %s is %s",
				steward.VariableCandidate, steward.VariableEvent, event)
		}
		if candidateError != nil {
			return integrateJobOptions{}, candidateError
		}
	}
	if inputs.task != nil {
		// Read as --task is, so `#abc` and `abc` name one task.
		task := strings.TrimPrefix(strings.TrimSpace(*inputs.task), "#")
		var taskError error
		if taken.Task, taskError = oneValue(steward.VariableTask, &task, "--task", options.Task); taskError != nil {
			return integrateJobOptions{}, taskError
		}
	}
	// The run's event, read here once so nothing after reads it from the flags again: a fill's Fill, a proof's Proof,
	// Land or Ask as STEWARD_EVENT said it, and an integration's Land.
	switch {
	case taken.Fill:
		taken.Event = report.RunEventFill
	case named["proof"] || event == report.RunEventProof:
		taken.Event = event
	default:
		taken.Event = report.RunEventLand
	}
	return taken, nil
}
