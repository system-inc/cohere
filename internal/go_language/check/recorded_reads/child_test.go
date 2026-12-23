package recorded_reads

import (
	"encoding/json"
	"errors"
	"fmt"
	"go/types"
	"maps"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"

	"golang.org/x/tools/go/analysis"

	"github.com/system-inc/cohere/internal/go_language/check"
	"github.com/system-inc/cohere/internal/go_language/load"
	"github.com/system-inc/cohere/internal/go_language/rule"
	"github.com/system-inc/cohere/internal/go_language/rules"
)

// skippedForErrors is what the checker says of a rule it didn't run on a package with type errors (checker.Action).
const skippedForErrors = "analysis skipped due to errors in package"

// hearing is a child's run: the listener, the rules, and what it has heard so far, under lock.
type hearing struct {
	heard *listener
	rules []rule.Rule

	// gathered are every action's collectors, and every answer's, whole once every tree has run.
	lock     sync.Mutex
	gathered []*collector
	report   report
}

// runChild hears what the request at requestPath asks and writes the report it names.
func runChild(requestPath string) error {
	encoded, readError := os.ReadFile(requestPath)
	if readError != nil {
		return readError
	}
	var asked request
	if decodeError := json.Unmarshal(encoded, &asked); decodeError != nil {
		return fmt.Errorf("reading the request at %s: %w", requestPath, decodeError)
	}
	run := &hearing{rules: rules.All(), report: report{Findings: map[string]int{}, Heard: map[string]int{}}}
	heard, isInstrumented := newListener(run.keep)
	if !isInstrumented {
		return errors.New("this child was built without the overlay, so it hears nothing")
	}
	run.heard = heard
	if asked.Planted {
		planted, plantedError := hearPlanted(heard)
		if plantedError != nil {
			return plantedError
		}
		run.report.Planted = planted
	}
	if len(asked.Trees) > 0 {
		if optionError := run.configure(asked.Options); optionError != nil {
			return optionError
		}
		run.hearTrees(asked.Trees)
	}
	run.count()
	run.report.Entered = maps.Clone(heard.entered)
	written, encodeError := json.Marshal(run.report)
	if encodeError != nil {
		return encodeError
	}
	return os.WriteFile(asked.Report, written, 0o600)
}

// keep keeps gathered, to be counted once every tree has run (count).
func (run *hearing) keep(gathered *collector) {
	run.lock.Lock()
	defer run.lock.Unlock()
	run.gathered = append(run.gathered, gathered)
}

// count adds each read every collector recorded of another package than its own to the report, by kind. It counts what
// was recorded and not what go/types told of, so a listener that knows no package's types, or takes every read for the
// action's own, or records those alone, counts none.
func (run *hearing) count() {
	for _, gathered := range run.gathered {
		isForeign := func(of *types.TypeName) bool { return of.Pkg() != gathered.own }
		for key := range gathered.reads {
			of := run.heard.ownersOf(key.under)
			if key.of != nil {
				of = []*types.TypeName{key.of}
			}
			if slices.ContainsFunc(of, isForeign) {
				run.report.Heard[key.kind]++
			}
		}
	}
}

// configure sets options on the rules it names.
func (run *hearing) configure(options map[string]map[string]string) error {
	for _, each := range run.rules {
		for option, value := range options[each.Name] {
			if setError := each.Analyzer.Flags.Set(option, value); setError != nil {
				return fmt.Errorf("setting %s's %s to %q: %w", each.Name, option, value, setError)
			}
		}
	}
	return nil
}

// hearTrees runs every rule over each of trees, half as many at once as there are cores, since each runs its own
// packages side by side.
func (run *hearing) hearTrees(trees []tree) {
	var analyzers []*analysis.Analyzer
	for _, each := range run.rules {
		analyzers = append(analyzers, each.Analyzer)
		if each.Listener != nil {
			analyzers = append(analyzers, each.Listener.Requires...)
		}
	}
	run.heard.wrap(analyzers)
	slots := make(chan struct{}, max(1, runtime.NumCPU()/2))
	var group sync.WaitGroup
	for _, each := range trees {
		group.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			if treeError := run.hearTree(each); treeError != nil {
				run.lock.Lock()
				defer run.lock.Unlock()
				run.report.Failures = append(run.report.Failures, each.Root+": "+treeError.Error())
			}
		})
	}
	group.Wait()
	slices.Sort(run.report.Failures)
}

// hearTree runs every rule over heardTree, loaded as a run with extra builds loads, each package with reads to record.
func (run *hearing) hearTree(heardTree tree) error {
	loaded, loadError := load.PackagesCached(heardTree.Root, heardTree.Patterns, heardTree.Environment, nil,
		load.Caching{RecordReads: load.EveryPackage})
	if loadError != nil {
		return loadError
	}
	if len(loaded.Packages) == 0 {
		return errors.New("it holds no package")
	}
	for owner := range loaded.Reads {
		if owner.Types != nil {
			run.heard.learn(owner.Types)
		}
	}
	result, runError := check.Run(loaded.Packages, run.rules, check.Options{Reads: loaded.Reads})
	if runError != nil {
		return runError
	}
	result.ReadWalks.Wait()
	run.lock.Lock()
	defer run.lock.Unlock()
	for _, crash := range result.Crashes {
		// A rule that needs a package's types is skipped on one that has errors, which the fixtures hold on purpose.
		if !strings.Contains(crash.Error, skippedForErrors) {
			run.report.Failures = append(run.report.Failures, crash.File+": "+crash.Error)
		}
	}
	run.report.Packages += len(loaded.Packages)
	for _, each := range loaded.Packages {
		if each.IllTyped {
			run.report.IllTyped++
		}
	}
	for name, count := range result.FindingsByRule {
		run.report.Findings[name] += count
	}
	return nil
}
