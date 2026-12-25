package load

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/build"
	"go/version"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/system-inc/cohere/internal/go_language/staticcheck_configuration"
	"github.com/system-inc/cohere/internal/go_language/timing"
)

// GoEnvironment is go env's answer for a workspace under an environment, as ReadGoEnvironment reads it: the whole
// environment every go command of a load runs with, the build target, the go environment the inputs record names, and
// every variable of goEnvironmentNames by name. The project's description asks for it beside its census and its reads,
// and judges the census's constraints by it (ExcludedByConstraints), and a load handed it through Caching asks go env
// nothing, so a run asks once where it asked twice (#f53yra8); the load's lister, its kept listing and cohere-go's
// findings cache read their variables from it too, so a build asks go env once where it asked up to five times
// (#4rpt1jh). Nothing a run writes moves it: go env reads the environment, the go env files and the go.mod and go.work
// go finds, and a run rewrites only Go files.
type GoEnvironment struct {
	workspace       string
	environment     []string
	fullEnvironment []string
	buildContext    *build.Context
	reported        reportedEnvironment

	// answer is go env's answer of goEnvironmentNames under the environment as given, by name, `GOFLAGS` as given
	// too (see value).
	answer map[string]string

	// guard runs every go list of a load under it beside a side copy of the go.work in use, so none rewrites the
	// tree's go.work.sum, and as it is when go reads no go.work (see workspaceSumGuard). go env runs without it: it
	// reads the go.work's path and never its sums, and every reader of `GOWORK` reads the tree's own.
	guard *workspaceSumGuard

	// moduleFiles are the module files as they were before any go command listed under the answer, the host's where it
	// reads the host's build list (ShareModulesOf). A listing is kept only where they still were as it was read for
	// (moduleFilesMoved).
	moduleFiles map[string]moduleFileState

	// listerState is the two go commands the in-process lister reads under the answer, run once for every load under
	// it, and early when the run asks (FetchListerState), the build list the host's when an extra build's reads it
	// (ShareModulesOf). A pointer, so a copy of the answer, as a test makes, shares it.
	listerState *listerState

	// early is what go list printed of the workspace's patterns under the answer in the run's early batch, when its
	// lister state failed, for every load under the answer of the same patterns to decode in place of running go list
	// again (ListEarly, #6tj6hxk). Each answer has its own, so a load under another never reads it. A pointer, as
	// listerState is.
	early *earlyListing
}

// CgoToolchainNames are what go env reports of the C toolchain the cgo tool runs, which the cgo-translated loader
// (LoaderCgoTranslated) type-checks a package with cgo files from the outputs of: the compilers, their flags, the
// archiver and pkg-config. Every key of a package checked so holds them (#syscache), since each can change what the
// package checks to. `GOGCCFLAGS` is left out: go env reports it with a `-ffile-prefix-map` naming a build directory
// of its own each time, so it would differ every run, and the rest of it follows `GOARCH` and `CC`, which keys hold.
var CgoToolchainNames = []string{
	"CC", "CXX", "FC", "AR", "GCCGO", "PKG_CONFIG", "CGO_CFLAGS", "CGO_CPPFLAGS", "CGO_CXXFLAGS", "CGO_FFLAGS",
	"CGO_LDFLAGS",
}

// goEnvironmentNames are every variable a reader of a GoEnvironment reads, asked of go env in one command: the kept
// listing's key (listingEnvironment), which holds the lister's `GOVERSION`, `GODEBUG`, `GOFLAGS`, `GOWORK` and
// `GOFIPS140`, and the findings cache's `GOROOT` and build names (go_language's buildNames), then the build target's
// go env file and build cache, which the inputs record names (constraintContext), and the C toolchain the keys hold
// under the cgo-translated loader (CgoToolchainNames).
var goEnvironmentNames = slices.Concat(listingEnvironment, []string{"GOENV", "GOCACHE"}, CgoToolchainNames)

// ReadGoEnvironment asks go env in directory under the current environment plus environment, once, and makes the
// whole environment every go command of a load runs with from its `GOFLAGS`: the same flags, -pgo=off last, as
// go/packages lists, since a command with a default.pgo profile would otherwise have go list print a second variant
// of every package the command builds, unless the flags turn profiles off already (profilesOff), as an extra build's,
// made from the host's, do. -trimpath stays as given, since no cgo tool runs and go list prints nothing
// differently for it. go env is asked under the environment as given, and nothing it reports but `GOFLAGS` itself
// would differ under the whole one: go env defines no flag of `GOFLAGS` but -n and -x, and skips every other (see
// value), so the load's lister and kept listing, which asked under the whole environment, read the same answer with
// `GOFLAGS` rewritten. held is what the build context opens a file from when ExcludedByConstraints judges it, only
// stored as the context is made and never called here, so a caller may ask before it holds the bytes; a load reads it
// through contextFor. children is the run's account of the go commands it starts (see Children), which go env here and
// every go list under the answer are recorded in, nil to record none.
func ReadGoEnvironment(directory string, environment []string, held Held, children *Children) (*GoEnvironment, error) {
	return ReadGoEnvironmentTelling(directory, environment, held, children, nil)
}

// ReadGoEnvironmentTelling is ReadGoEnvironment that calls started, when it is not nil, once go env's child has
// started (askGoEnvironment), and goes on to read its answer: the early start waits for a build that forks nothing
// after its go env only until then, and lets its go env run on beside the host's listing (#sfjj2rh). started is called
// once on every path, as the call returns at the latest, so a go env that never started a child is told too.
func ReadGoEnvironmentTelling(
	directory string,
	environment []string,
	held Held,
	children *Children,
	started func(),
) (*GoEnvironment, error) {
	var tell func()
	if started != nil {
		tell = sync.OnceFunc(started)
		defer tell()
	}
	workspace, absoluteError := filepath.Abs(directory)
	if absoluteError != nil {
		return nil, absoluteError
	}
	given := append(os.Environ(), environment...)
	answer, askError := askGoEnvironment(workspace, given, children, tell)
	if askError != nil {
		return nil, askError
	}
	goEnvironmentHooks.called(workspace, environment, answer)
	// The build cache holds the cgo tool's outputs a load reads, which the staticcheck.conf a package's rules read is
	// never found beside, so the config analyzer skips them, and this is where it learns the run's (#sc5qmy7).
	staticcheck_configuration.AddBuildCache(answer["GOCACHE"])
	buildContext, reported, contextError := constraintContext(workspace, answer, held)
	if contextError != nil {
		return nil, contextError
	}
	reported.goFlags = loadGoFlags(reported.goFlags)
	fullEnvironment := withGoFlags(given, reported.goFlags)
	return &GoEnvironment{
		// Here, once go env has named the go.work and the go.mod, and before any caller can start a listing.
		moduleFiles:     moduleFilesNow(readModuleGraph(workspace, reported)),
		workspace:       workspace,
		environment:     slices.Clone(environment),
		fullEnvironment: fullEnvironment,
		buildContext:    buildContext,
		reported:        reported,
		answer:          answer,
		guard:           newWorkspaceSumGuard(fullEnvironment, answer, children),
		listerState:     &listerState{},
		early:           &earlyListing{fingerprints: NewFingerprints()},
	}, nil
}

// askGoEnvironment is go env's answer of goEnvironmentNames in workspace under environment, the whole environment,
// by name: the one go env cohere-go runs for a run's build (#4rpt1jh). It asks with `PWD` set to workspace, as
// runList does, so the go.mod and go.work it reports, and the modules a go.work uses below it, are spelled under
// workspace as the load names it, never through a link the caller's working directory went through (#hd5bsqh): a run
// through a linked root then names its inputs as a run at the real root does. The command is recorded in children, and
// started, when it is not nil, is called once its child has started, or has failed to. A test's run whose children
// keep answers (Children.Answers) reads one kept under the same key in place of starting the child, recorded and told
// all the same, so every count and hook a test reads sees the ask.
func askGoEnvironment(
	workspace string,
	environment []string,
	children *Children,
	started func(),
) (map[string]string, error) {
	goEnvironmentWatches.counted(workspace)
	arguments := append([]string{"env", "-json"}, goEnvironmentNames...)
	children.started(arguments)
	defer children.ended()
	answers := children.GoAnswers()
	if answers == nil {
		return runGoEnvironment(workspace, environment, arguments, started)
	}
	answer, askError := answers.goEnvironment(workspace, environment, func() (map[string]string, error) {
		return runGoEnvironment(workspace, environment, arguments, started)
	})
	// A kept answer started no child, and is told as one that has: started may be called again, as the early start's
	// is a once (ReadGoEnvironmentTelling).
	if started != nil {
		started()
	}
	return answer, askError
}

// runGoEnvironment runs go env with arguments in workspace under environment, the whole one, and reads its answer
// (askGoEnvironment), calling started, when it is not nil, once its child has started, or has failed to.
//
// It runs with no cache program, whatever `GOCACHEPROG` names in environment (#b4esgzx). Asked for the C flags, go env
// makes `GOGCCFLAGS` too, trying the C compiler's flags, and looks each answer up in the build cache, for which go
// starts the program and waits until it answers: once for each build a run checks, 0.8 s of a run whose program took
// 0.4 s to start. With none it reads the same answers from the disk cache, which go opens under a program too. Nothing
// asked for here moves with it: `GOCACHEPROG` and `GOGCCFLAGS` are the only two that could, and neither is asked
// (goEnvironmentNames). The commands after it run under environment as it is, so go list -compiled still builds
// through the program. One a go env file names still runs, as for the lister (goOutput).
func runGoEnvironment(
	workspace string,
	environment []string,
	arguments []string,
	started func(),
) (map[string]string, error) {
	command := exec.Command("go", arguments...)
	command.Dir = workspace
	// exec keeps the last of a name.
	command.Env = append(slices.Clone(environment), "GOCACHEPROG=", "PWD="+workspace)
	var output bytes.Buffer
	var standardError bytes.Buffer
	command.Stdout = &output
	command.Stderr = &standardError
	// Start returns only once the child has run exec, or failed to: syscall.forkExec opens a pipe whose ends close on
	// exec, forks, and reads the pipe until exec closes the child's end, or the child writes why it failed. So the
	// child no longer shares this process's pages once Start returns, and the copy-on-write fault the early start
	// avoids is behind it (#sktb2y8). Wait follows on every path that started it.
	startError := command.Start()
	if started != nil {
		started()
	}
	if startError != nil {
		return nil, fmt.Errorf("reading the go environment with go env in %s: %w", workspace, startError)
	}
	if waitError := command.Wait(); waitError != nil {
		return nil, fmt.Errorf("reading the go environment with go env in %s: %w: %s", workspace, waitError,
			strings.TrimSpace(standardError.String()))
	}
	answer := map[string]string{}
	if decodeError := json.Unmarshal(output.Bytes(), &answer); decodeError != nil {
		return nil, fmt.Errorf("reading the go environment with go env in %s: %w", workspace, decodeError)
	}
	return answer, nil
}

// withModulesReadOnly is goFlags, the flags a go command of a load runs with, with -mod=readonly last when their last
// -mod is mod. A user's -mod=mod lets go list write a requirement go.mod lacks, and sums go.sum lacks, so a check
// would edit tracked files without a word (#ycf4240). go keeps the last -mod, so the command runs at -mod=readonly,
// go's default, under which go reports what is missing as the load's diagnostics and writes nothing. Every place a
// load makes a go command's flags, or predicts them, makes them through here, so none of them can miss it.
func withModulesReadOnly(goFlags []string) []string {
	if goFlagsRewriteModules(strings.Join(goFlags, " ")) {
		return append(goFlags, "-mod=readonly")
	}
	return goFlags
}

// goFlagsRewriteModules reports whether go commands under goFlags, `GOFLAGS` as go env reports it, run with -mod=mod,
// under which go list may rewrite go.mod and go.sum, so the load's own go commands run at -mod=readonly instead
// (withModulesReadOnly). go reads `GOFLAGS` as fields, each `-name=value`, one dash or two, and the last -mod is
// the one it keeps.
func goFlagsRewriteModules(goFlags string) bool {
	mode := ""
	for _, flag := range strings.Fields(goFlags) {
		if value, found := strings.CutPrefix(strings.TrimLeft(flag, "-"), "mod="); found {
			mode = value
		}
	}
	return mode == "mod"
}

// loadGoFlags is goFlags, the fields of `GOFLAGS` a load's go commands are given, as every one of them runs with:
// -pgo=off last unless the flags turn profiles off already, then -mod=readonly where withModulesReadOnly says. Each
// flag once (#x8z9myf): an extra build's `GOFLAGS` is the host's, which hold the host load's -pgo=off, so adding it
// again gave every key reading `GOFLAGS` a doubled spelling of the same command. ReadGoEnvironment makes a load's
// flags here, and every prediction of them (predictedContextKey, ModulesPredictedShared) makes them here too, so a
// prediction never drifts from the answer it predicts.
func loadGoFlags(goFlags []string) []string {
	if profilesOff(goFlags) {
		return withModulesReadOnly(goFlags)
	}
	return withModulesReadOnly(append(goFlags, "-pgo=off"))
}

// profilesOff reports whether go commands under goFlags, the fields of `GOFLAGS`, run with -pgo=off: go reads each
// field as `-name=value`, the name before the first `=`, one dash or two, and the last -pgo is the one it keeps
// (cmd/go's base.SetFromGOFLAGS).
func profilesOff(goFlags []string) bool {
	off := false
	for _, flag := range goFlags {
		name, value, _ := strings.Cut(flag, "=")
		if name == "-pgo" || name == "--pgo" {
			off = value == "off"
		}
	}
	return off
}

// withGoFlags is environment without any `GOFLAGS`, then `GOFLAGS` as flags, so the value is the one go reads
// whatever the go env file says, as long as flags are not empty.
func withGoFlags(environment []string, flags []string) []string {
	result := []string{}
	for _, variable := range environment {
		if !strings.HasPrefix(variable, "GOFLAGS=") {
			result = append(result, variable)
		}
	}
	return append(result, "GOFLAGS="+strings.Join(flags, " "))
}

// answers reports whether the answer is for workspace, absolute, under environment, so a load asking for another
// never reads it.
func (goEnvironment *GoEnvironment) answers(workspace string, environment []string) bool {
	return goEnvironment != nil && goEnvironment.workspace == workspace &&
		slices.Equal(goEnvironment.environment, environment)
}

// value is what go env reports of name, one of goEnvironmentNames, under the whole environment every go command of a
// load runs with: the answer under the environment as given, but for `GOFLAGS`, which is the whole environment's own,
// -pgo=off last unless the given flags turn profiles off already. go env prints `GOFLAGS` as it reads it, raw, and
// reads no flag of it but -n and -x, which it skips besides when it is not go env's own (cmd/go's envcmd and
// base.SetFromGOFLAGS), so -pgo=off moves nothing else it reports (#4rpt1jh). A test pins it
// (TestGoEnvironmentUnderTheWholeEnvironmentIsTheGivenOnes).
func (goEnvironment *GoEnvironment) value(name string) string {
	if name == "GOFLAGS" {
		return strings.Join(goEnvironment.reported.goFlags, " ")
	}
	return goEnvironment.answer[name]
}

// given is name's value in the whole environment every go command of a load runs with, the last of the name as exec
// keeps it, and empty when it is not there, which go reads as an empty one.
func (goEnvironment *GoEnvironment) given(name string) string {
	value := ""
	for _, variable := range goEnvironment.fullEnvironment {
		if entry, entryValue, found := strings.Cut(variable, "="); found && entry == name {
			value = entryValue
		}
	}
	return value
}

// ToolchainLanguage is the language version of the go command the answer is from, by its `GOVERSION`, "go1.27" for
// go1.27.4: the version cmd/go compiles a package in no module at (-lang), and the one go/packages checks such a
// package at, the minor version it asks the same go command for (gocommand.GoVersion). Never runtime.Version(), which
// is the release cohere-go was built with and may be another (GoVersionsDiffer). A development toolchain reports
// `devel go1.28-...` and one built with experiments adds ` X:...`, so it is the first field that names a version, and
// empty when none does.
func (goEnvironment *GoEnvironment) ToolchainLanguage() string {
	for _, field := range strings.Fields(goEnvironment.value("GOVERSION")) {
		if language := version.Lang(field); language != "" {
			return language
		}
	}
	return ""
}

// Values is go env's answer of every variable a reader reads, by name, as it reports them under the environment as
// given, a copy: `GOFLAGS` is the given flags, without the -pgo=off every load adds, which the findings cache's key
// has always read.
func (goEnvironment *GoEnvironment) Values() map[string]string {
	return maps.Clone(goEnvironment.answer)
}

// Target is the build target go env reported, a copy of the context the census judged the files by, and the
// `GOFLAGS` every load under the answer runs with, so cohere-go reads the host's build (project.HostBuild) from
// what its loads read rather than asking go env again.
func (goEnvironment *GoEnvironment) Target() (*build.Context, []string) {
	buildContext := *goEnvironment.buildContext
	return &buildContext, slices.Clone(goEnvironment.reported.goFlags)
}

// FetchListerState runs the two go commands the in-process lister reads in the workspace under the whole environment,
// now, unless they have run already, so every load under the answer reads what they printed and starts neither: the
// run fetches each build's before the host's first load, while the heap is small (#sktb2y8). The commands, their
// environment and their guard are the ones a load would start, only earlier. What they spend, and what starting them
// and reading their answers costs this process, is added to collector, by whichever call ran them, so it is counted
// once.
func (goEnvironment *GoEnvironment) FetchListerState(collector *timing.Collector) {
	goEnvironment.listerState.fetch(goEnvironment, collector)
}

// BuildListFailed reports whether the answer's `go list -m -json all` failed, as a vendored workspace's does, running
// it now unless it has run, under whichever answer this one reads it of (ShareModulesOf): the run's early batch asks it
// of the host's answer before deciding an extra build forks nothing after its go env, since a build whose shared build
// list fails lists by go list in that batch (ListEarly, #6tj6hxk). The command is the one fetch runs, under its once,
// so asking first starts nothing fetch would not. Untimed: the batch runs only outside `--timing`.
func (goEnvironment *GoEnvironment) BuildListFailed() bool {
	_, failure := goEnvironment.listerState.ran(buildList, goEnvironment, nil)
	return failure != nil
}

// ShareModulesOf has every lister under the answer read host's `go list -m -json all`, its output and its failure,
// in place of running its own, when modulesSharedWith says it prints the same, and reports whether it does: an extra
// build's go env, read beside the host's before the first load, then forks one go list where it forked two
// (#sfjj2rh). host is the host's answer, nil for none, and timed whether the run is under `--timing`. Called once the
// answer is read and before anything fetches its lister state, as the early start does. A load that reads an answer
// of its own (PackagesCached, when the one it is handed does not answer its environment) shares nothing.
func (goEnvironment *GoEnvironment) ShareModulesOf(host *GoEnvironment, timed bool) bool {
	if host == nil || host == goEnvironment || !modulesSharedWith(goEnvironment, host, timed) {
		return false
	}
	goEnvironment.listerState.modulesFrom = host
	// The host's build list may have been read before this answer was, so a module file saved between the two moved
	// under this answer's listing too.
	goEnvironment.moduleFiles = host.moduleFiles
	// And what the host's early listing read ahead of itself, this answer's reads ahead of its own (ListEarly).
	goEnvironment.early.fingerprints = host.early.fingerprints
	return true
}

// contextFor is the build target as a build context that opens a file held holds from its held bytes, and any other
// on disk, whichever bytes the asker held.
func (goEnvironment *GoEnvironment) contextFor(held Held) *build.Context {
	buildContext := *goEnvironment.buildContext
	buildContext.OpenFile = held.openFile()
	return &buildContext
}
