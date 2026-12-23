package recorded_reads

import (
	"encoding/json"
	"errors"
	"fmt"
	"go/types"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/packages"
	"honnef.co/go/tools/config"

	"github.com/system-inc/cohere/internal/go_language/build_reads"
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

	// gathered are every action's collectors, every answer's and the type checker's, by the package whose reads they
	// are, each package's whole once its tree has run.
	lock     sync.Mutex
	gathered map[*types.Package][]*collector
	goReads  map[string]bool
	report   report
}

// macThreads is the most threads the child runs on a Mac. Its trees come and go, so its heap keeps taking new pages,
// and there the more threads ask for pages at once, the longer each waits: on 14 cores the main test took 107 s and
// 1,074 s of CPU, 835 of them the system's, and with 3 threads 71 s and 229. With 2 or 6 it took longer than that.
const macThreads = 3

// runChild hears what the request at requestPath asks and writes the report it names.
func runChild(requestPath string) error {
	if runtime.GOOS == "darwin" {
		runtime.GOMAXPROCS(min(runtime.GOMAXPROCS(0), macThreads))
	}
	encoded, readError := os.ReadFile(requestPath)
	if readError != nil {
		return readError
	}
	var asked request
	if decodeError := json.Unmarshal(encoded, &asked); decodeError != nil {
		return fmt.Errorf("reading the request at %s: %w", requestPath, decodeError)
	}
	run := &hearing{rules: rules.All(), gathered: map[*types.Package][]*collector{}, goReads: map[string]bool{},
		report: report{IllTyped: map[string]int{}, Findings: map[string]int{}, Heard: map[string]int{},
			Judged: judged{Asked: map[string]bool{}, Readers: map[string]bool{}}}}
	heard, isInstrumented := newListener(run.keep)
	if !isInstrumented {
		return errors.New("this child was built without the overlay, so it hears nothing")
	}
	run.heard = heard
	if asked.PastRecorder {
		run.rules = append(run.rules, pastRecorder)
	}
	if asked.Asking {
		run.rules = append(run.rules, askingRule)
	}
	if asked.Planted {
		planted, plantedError := hearPlanted(heard)
		if plantedError != nil {
			return plantedError
		}
		run.report.Planted = planted
	}
	if above := configuredAbove(asked.Beneath); above != "" {
		return fmt.Errorf("%s decides what rules find in the tree below it, and no key of the tree's holds it", above)
	}
	if len(asked.Trees) > 0 {
		if optionError := run.configure(asked.Options); optionError != nil {
			return optionError
		}
		run.hearTrees(asked.Trees)
	}
	run.report.Kept, run.report.Unjudged = heard.kept(), run.unjudged()
	run.report.GoReads = slices.Sorted(maps.Keys(run.goReads))
	run.report.Entered = maps.Clone(heard.entered)
	written, encodeError := json.Marshal(run.report)
	if encodeError != nil {
		return encodeError
	}
	return os.WriteFile(asked.Report, written, 0o600)
}

// configuredAbove is the staticcheck.conf in a directory above root, which staticcheck's rules read for any package
// below it, whether root is given by its real path or through a link, and empty when there is none or root is.
func configuredAbove(root string) string {
	if root == "" {
		return ""
	}
	spelled := []string{root}
	if real, resolveError := filepath.EvalSymlinks(root); resolveError == nil {
		spelled = append(spelled, real)
	}
	for _, directory := range spelled {
		for filepath.Dir(directory) != directory {
			directory = filepath.Dir(directory)
			configuration := filepath.Join(directory, config.ConfigName)
			if _, statError := os.Lstat(configuration); statError == nil {
				return configuration
			}
		}
	}
	return ""
}

// keep keeps gathered, to be counted and judged once its tree has run (hearTree).
func (run *hearing) keep(gathered *collector) {
	run.lock.Lock()
	defer run.lock.Unlock()
	run.gathered[gathered.own] = append(run.gathered[gathered.own], gathered)
}

// unjudged are the packages whose reads were gathered and no tree took, each by its path and whoever read them.
func (run *hearing) unjudged() []string {
	left := []string{}
	for own, gathered := range run.gathered {
		for _, each := range gathered {
			left = append(left, own.Path()+" by "+each.by)
		}
	}
	slices.Sort(left)
	return slices.Compact(left)
}

// taken are the collectors of own's reads, which are the caller's from here.
func (run *hearing) taken(own *types.Package) []*collector {
	run.lock.Lock()
	defer run.lock.Unlock()
	taken := run.gathered[own]
	delete(run.gathered, own)
	return taken
}

// count adds each read every one of actions, but the type checker's, recorded of another package than its own to the
// report, by kind, and askingRule's left out, since it makes every kind. It counts what was recorded and not what
// go/types told of, so a listener that knows no package's types, or takes every read for the action's own, or records
// those alone, counts none. The caller holds the lock.
func (run *hearing) count(actions []*collector) {
	for _, gathered := range actions {
		if gathered.by == byChecker || gathered.by == askingRule.Analyzer.Name {
			continue
		}
		isForeign := func(of *types.TypeName) bool { return of.Pkg() != gathered.own }
		reads := maps.Clone(gathered.reads)
		for _, walked := range gathered.walks {
			maps.Copy(reads, walked.reads)
		}
		for key := range reads {
			if key.scope != nil {
				run.report.Heard[key.kind]++
				continue
			}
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
	run.report.Failures = slices.Compact(run.report.Failures)
}

// hearTree runs every rule over heardTree, loaded as a run with extra builds loads, each package with reads to record,
// and holds what each package it loads, a dependency too, read of others to what a verdict on its recorded reads
// compares: the host keeps and restores dependencies as it does any other.
func (run *hearing) hearTree(heardTree tree) error {
	loaded, loadError := load.PackagesCached(heardTree.Root, heardTree.Patterns, heardTree.Environment, nil,
		load.Caching{RecordReads: load.EveryPackage})
	if loadError != nil {
		return loadError
	}
	if len(loaded.Packages) == 0 {
		return errors.New("it holds no package")
	}
	run.keepGoReads(loaded.Packages)
	declaring := map[*types.Package]bool{}
	for owner := range loaded.Reads {
		if owner.Types != nil {
			run.heard.learn(owner.Types)
			declaring[owner.Types] = true
		}
	}
	defer run.heard.forget(declaring)
	result, runError := check.Run(loaded.Packages, run.rules, check.Options{Reads: loaded.Reads})
	if runError != nil {
		return runError
	}
	result.ReadWalks.Wait()
	for owner := range loaded.Reads {
		if owner.Types == nil {
			continue
		}
		actions := run.taken(owner.Types)
		run.lock.Lock()
		// Nothing type-checks unsafe. Any other package's check is heard as its own unless it ran inside another's
		// (listener.Check), and then its reads were counted as the other's and held to nothing of its own.
		if owner.Types != types.Unsafe && !slices.ContainsFunc(actions, func(gathered *collector) bool {
			return gathered.by == byChecker
		}) {
			run.report.Failures = append(run.report.Failures, owner.PkgPath+": its own type check was never heard")
		}
		run.count(actions)
		run.lock.Unlock()
		if judgeError := run.judge(owner, result.Reads[owner], actions); judgeError != nil {
			return judgeError
		}
		run.heard.release(actions...)
	}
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
			run.report.IllTyped[heardTree.Root]++
		}
	}
	for name, count := range result.FindingsByRule {
		run.report.Findings[name] += count
	}
	return nil
}

// keepGoReads keeps each file go names of roots and of every package they import: those a build reads, those it leaves
// out and the module's go.mod.
func (run *hearing) keepGoReads(roots []*packages.Package) {
	run.lock.Lock()
	defer run.lock.Unlock()
	packages.Visit(roots, nil, func(visited *packages.Package) {
		for _, files := range [][]string{visited.GoFiles, visited.OtherFiles, visited.EmbedFiles,
			visited.IgnoredFiles} {
			for _, file := range files {
				run.goReads[file] = true
			}
		}
		if visited.Module != nil && visited.Module.GoMod != "" {
			run.goReads[visited.Module.GoMod] = true
		}
	})
}

// judge adds the judgment of owner's reads, those actions made held to a verdict on those recorded, to the report.
func (run *hearing) judge(owner *packages.Package, reads *build_reads.Reads, actions []*collector) error {
	came := judged{Asked: map[string]bool{}, Readers: map[string]bool{}}
	if judgeError := judge(run.heard, owner, reads, actions, &came); judgeError != nil {
		return judgeError
	}
	run.lock.Lock()
	defer run.lock.Unlock()
	run.report.Judged.add(came)
	return nil
}
