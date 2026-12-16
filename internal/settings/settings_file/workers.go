package settings_file

import (
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"

	"github.com/system-inc/cohere/internal/settings/workerd"
	"github.com/system-inc/cohere/modules/jsonc"
)

/*
 * Which files run on workerd (#4j38rwd).
 *
 * A Cloudflare Worker is a wrangler config beside its code: wrangler.json, wrangler.jsonc or wrangler.toml, whose
 * `main` is the file wrangler bundles, and whose `compatibility_date` and `compatibility_flags` decide what workerd
 * defines for it. Which files run on workerd is every file a worker's `main` reaches through the imports that load,
 * which a rule reads from the program; what is read here is the configs themselves, so the run knows each worker's
 * entry and whether workerd gives that entry Node's globals.
 *
 * Every config is looked for in the project's directories through the program's own file system, so the run cache
 * records each probe, the configs found and the configs looked for and absent: an edit to a config, or a config
 * created, judges the files again. A config that can't be read, or a date that is no date, fails the run, since
 * reading either as "no workers" would leave every file it runs unjudged without a word. A `main` that names no file
 * the program holds, a build's output such as `.svelte-kit/cloudflare/_worker.js`, is a worker cohere can't trace: the
 * run names it as a gap (Workers.Gaps) and judges the rest.
 *
 * One build's output is known rather than a gap (#zyqsams): Next's, as OpenNext writes it for workerd, a `main` under
 * `.open-next/` beside the wrangler config, with OpenNext's own `open-next.config.ts` beside it too, where the config
 * gives the worker Node's globals. The worker runs Next's compiled server output, not the project's sources as
 * wrangler would bundle them, so tracing the sources would judge a path they never take, and a gap line nobody can act
 * on would only train a reader to skip the footer. Node's globals are what make Next's output valid there, so without
 * them the same main stays a gap. The run names each such worker under --verbose and in --json
 * (Workers.NextBuildLines).
 */

// wranglerFileNames are the names wrangler reads a Worker's config from, in the order it prefers them when one
// directory holds more than one: the first found is the one wrangler deploys, and the others are never read.
var wranglerFileNames = []string{"wrangler.json", "wrangler.jsonc", "wrangler.toml"}

// nodeGlobalsByFlagDate is the compatibility date from which `nodejs_compat` brings Node's globals with it, as
// `nodejs_compat_v2`. Before it, `nodejs_compat` gives the `node:` modules alone.
const nodeGlobalsByFlagDate = "2024-09-23"

// nodeGlobalsByDefaultDate is the compatibility date from which workerd turns on `nodejs_compat` and
// `nodejs_compat_v2` with no flag written, each until its own `no_` flag turns it off. workerd decides this when the
// worker deploys, by the date alone, so a wrangler that predates the default is no reason to read it otherwise.
const nodeGlobalsByDefaultDate = "2026-08-04"

// openNextDirectory is the folder OpenNext writes Next's build for workerd into, beside the wrangler config, and
// openNextConfigurationFileName is OpenNext's own config, which a project using it holds there too.
const (
	openNextDirectory             = ".open-next"
	openNextConfigurationFileName = "open-next.config.ts"
)

// WorkerFileSystem is what finding the workers asks of the disk, the program's own file system, so the run cache
// records each probe as an input.
type WorkerFileSystem interface {
	FileExists(path tspath.RootedFilePath) bool
	ReadFile(path tspath.RootedFilePath) (string, bool)
}

// Workers is every wrangler config a project holds, and what they run.
type Workers struct {
	// Configurations are the configs found, one per directory at most, absolute and slash separated, sorted. They
	// decide which files run on workerd. The run cache catches a change to one through the probes it records, each
	// config read and each looked for and absent, and the findings cache through the rule's program fingerprint,
	// which holds what each config says of its workers.
	Configurations []string

	// Entries are the distinct pairs of entry and NodeGlobals the configs name, the top level's and each
	// environment's, sorted by entry. Two configs naming one entry in one mode give one, the first config's.
	Entries []workerd.Worker

	// WithoutMain are the configs that name no `main` in any environment, an assets-only Worker's: they run no file
	// of the program, and the run's account line names them so that reads as a fact rather than an oversight.
	WithoutMain []string

	// Untraced are the configs whose `main` names a file the program doesn't hold, in the order found, each with
	// the mains it can't trace: what such a worker runs is judged nowhere, so the run names each as a gap.
	Untraced []UntracedWorker

	// NextBuilds are the configs whose `main` is Next's build as OpenNext writes it, run with Node's globals, in the
	// order found, each with those mains. No workerd rule judges a build's output, and this one is known, so the run
	// names each under --verbose and in --json, never as a gap (Workers.NextBuildLines).
	NextBuilds []UntracedWorker
}

// UntracedWorker is one wrangler config whose `main` names no file the program holds, a build's output the
// program never includes: one cohere can't trace (Workers.Untraced), or Next's build (Workers.NextBuilds).
type UntracedWorker struct {
	// Configuration is the config, absolute and slash separated.
	Configuration string

	// Name is the config's `name`, empty when it names none.
	Name string

	// Mains are the mains it runs that the program doesn't hold, resolved against the config's directory, absolute
	// and slash separated, in the order its environments name them.
	Mains []string
}

// wranglerEnvironment is the part of a wrangler config one environment reads, as written: nil where the config
// leaves a key out, so an environment that leaves it out inherits the top level's, as wrangler does.
//
// Define is never inherited: wrangler gives an environment only the `define` it writes itself.
type wranglerEnvironment struct {
	Main               *string           `json:"main"                toml:"main"`
	CompatibilityDate  *string           `json:"compatibility_date"  toml:"compatibility_date"`
	CompatibilityFlags *[]string         `json:"compatibility_flags" toml:"compatibility_flags"`
	Define             map[string]string `json:"define"              toml:"define"`
}

// wranglerConfiguration is the part of a wrangler config that decides which files run on workerd and how: the top
// level's keys and each `[env.*]`'s, and the worker's `name`, which a gap names it by. Every other key is wrangler's
// alone and left unread.
type wranglerConfiguration struct {
	Name               *string                        `json:"name"                toml:"name"`
	Main               *string                        `json:"main"                toml:"main"`
	CompatibilityDate  *string                        `json:"compatibility_date"  toml:"compatibility_date"`
	CompatibilityFlags *[]string                      `json:"compatibility_flags" toml:"compatibility_flags"`
	Define             map[string]string              `json:"define"              toml:"define"`
	Environments       map[string]wranglerEnvironment `json:"env"                 toml:"env"`
}

// wranglerWorker is what one wrangler config runs: the entries the program holds, the mains it doesn't, and those of
// them that are Next's build.
type wranglerWorker struct {
	entries    []workerd.Worker
	untraced   []string
	nextBuilds []string
	name       string
}

// FindWorkers reads every wrangler config in the project's directories: each directory at or under projectRoot that
// holds one of projectFiles, and each directory between it and the root, since a config's `main` may sit in a folder
// below it. projectFiles are the program's file names, slash separated; holds says whether the program holds a file,
// by its slash separated absolute name. A main it doesn't hold is untraced (Workers.Untraced), never an error.
func FindWorkers(
	projectRoot string,
	projectFiles []string,
	fileSystem WorkerFileSystem,
	holds func(fileName string) bool,
) (Workers, error) {
	root := strings.TrimSuffix(tspath.NormalizePath(projectRoot), "/")
	var workers Workers
	for _, directory := range projectDirectories(root, projectFiles) {
		configurationPath := ""
		for _, name := range wranglerFileNames {
			candidate := path.Join(directory, name)
			if fileSystem.FileExists(tspath.RootedFilePath(candidate)) {
				configurationPath = candidate
				break
			}
		}
		if configurationPath == "" {
			continue
		}
		workers.Configurations = append(workers.Configurations, configurationPath)
		read, readWorkerError := readWorker(configurationPath, fileSystem, holds)
		if readWorkerError != nil {
			return Workers{}, readWorkerError
		}
		if len(read.entries) == 0 && len(read.untraced) == 0 && len(read.nextBuilds) == 0 {
			workers.WithoutMain = append(workers.WithoutMain, configurationPath)
		}
		if len(read.untraced) > 0 {
			workers.Untraced = append(workers.Untraced, UntracedWorker{
				Configuration: configurationPath,
				Name:          read.name,
				Mains:         read.untraced,
			})
		}
		if len(read.nextBuilds) > 0 {
			workers.NextBuilds = append(workers.NextBuilds, UntracedWorker{
				Configuration: configurationPath,
				Name:          read.name,
				Mains:         read.nextBuilds,
			})
		}
		for _, entry := range read.entries {
			if !slices.ContainsFunc(workers.Entries, entry.SameRun) {
				workers.Entries = append(workers.Entries, entry)
			}
		}
	}
	sort.SliceStable(workers.Entries, func(left int, right int) bool {
		return workers.Entries[left].Entry < workers.Entries[right].Entry
	})
	return workers, nil
}

// projectDirectories are the directories a wrangler config is looked for in, sorted: each one holding a project
// file, and each above it up to the root, every one at or under the root. A package's own files are the package's,
// so a directory under node_modules is never among them.
func projectDirectories(root string, projectFiles []string) []string {
	inside := map[string]bool{}
	for _, fileName := range projectFiles {
		if strings.Contains(fileName, "/node_modules/") {
			continue
		}
		directory := path.Dir(fileName)
		for !inside[directory] && (directory == root || strings.HasPrefix(directory, root+"/")) {
			inside[directory] = true
			directory = path.Dir(directory)
		}
	}
	directories := make([]string, 0, len(inside))
	for directory := range inside {
		directories = append(directories, directory)
	}
	sort.Strings(directories)
	return directories
}

// readWorker reads one wrangler config and returns the distinct entries it runs, the top level's and each
// environment's, an environment inheriting each key it leaves out from the top level but `define`, and the mains the
// program doesn't hold. None of either when no environment names a `main`.
func readWorker(
	configurationPath string,
	fileSystem WorkerFileSystem,
	holds func(fileName string) bool,
) (wranglerWorker, error) {
	contents, read := fileSystem.ReadFile(tspath.RootedFilePath(configurationPath))
	if !read {
		return wranglerWorker{}, fmt.Errorf("reading %s to find which files run on workerd: it could not be read",
			configurationPath)
	}
	var configuration wranglerConfiguration
	if strings.HasSuffix(configurationPath, ".toml") {
		if _, decodeError := toml.Decode(contents, &configuration); decodeError != nil {
			return wranglerWorker{}, fmt.Errorf("reading %s to find which files run on workerd: %w", configurationPath,
				decodeError)
		}
	} else {
		standardized, standardizeError := jsonc.Standardize([]byte(contents))
		if standardizeError != nil {
			return wranglerWorker{}, fmt.Errorf("reading %s to find which files run on workerd: %w", configurationPath,
				standardizeError)
		}
		if decodeError := json.Unmarshal(standardized, &configuration); decodeError != nil {
			return wranglerWorker{}, fmt.Errorf("reading %s to find which files run on workerd: %w", configurationPath,
				decodeError)
		}
	}

	environments := []wranglerEnvironment{{
		Main:               configuration.Main,
		CompatibilityDate:  configuration.CompatibilityDate,
		CompatibilityFlags: configuration.CompatibilityFlags,
		Define:             configuration.Define,
	}}
	names := make([]string, 0, len(configuration.Environments))
	for name := range configuration.Environments {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		environment := configuration.Environments[name]
		if environment.Main == nil {
			environment.Main = configuration.Main
		}
		if environment.CompatibilityDate == nil {
			environment.CompatibilityDate = configuration.CompatibilityDate
		}
		if environment.CompatibilityFlags == nil {
			environment.CompatibilityFlags = configuration.CompatibilityFlags
		}
		environments = append(environments, environment)
	}

	worker := wranglerWorker{}
	if configuration.Name != nil {
		worker.name = *configuration.Name
	}
	for _, environment := range environments {
		if environment.Main == nil {
			continue
		}
		entry := *environment.Main
		if !path.IsAbs(entry) {
			entry = path.Join(path.Dir(configurationPath), entry)
		}
		date := ""
		if environment.CompatibilityDate != nil {
			date = *environment.CompatibilityDate
			if _, parseError := time.Parse(time.DateOnly, date); parseError != nil {
				return wranglerWorker{}, fmt.Errorf("%s names compatibility_date %q, which is no date written as "+
					"2026-07-26 is: what workerd defines for the worker is decided by it", configurationPath, date)
			}
		}
		var flags []string
		if environment.CompatibilityFlags != nil {
			flags = *environment.CompatibilityFlags
		}
		if !holds(entry) {
			switch {
			case isNextBuild(configurationPath, entry, date, flags, fileSystem):
				if !slices.Contains(worker.nextBuilds, entry) {
					worker.nextBuilds = append(worker.nextBuilds, entry)
				}
			case !slices.Contains(worker.untraced, entry):
				worker.untraced = append(worker.untraced, entry)
			}
			continue
		}
		var defines []string
		for key := range environment.Define {
			defines = append(defines, key)
		}
		sort.Strings(defines)
		entryWorker := workerd.Worker{
			Configuration: configurationPath,
			Entry:         entry,
			NodeGlobals:   nodeGlobals(date, flags),
			Defines:       defines,
		}
		if !slices.ContainsFunc(worker.entries, entryWorker.SameRun) {
			worker.entries = append(worker.entries, entryWorker)
		}
	}
	return worker, nil
}

// isNextBuild says whether an entry the program doesn't hold is Next's build as OpenNext writes it: under
// `.open-next/` in the wrangler config's directory, run with Node's globals as this date and these flags decide them
// (nodeGlobals), and with OpenNext's `open-next.config.ts` beside the config. The config is probed last, through the
// program's file system so the run cache records it, and only for a main the other two already hold for.
func isNextBuild(
	configurationPath string,
	entry string,
	date string,
	flags []string,
	fileSystem WorkerFileSystem,
) bool {
	directory := path.Dir(configurationPath)
	return strings.HasPrefix(entry, path.Join(directory, openNextDirectory)+"/") && nodeGlobals(date, flags) &&
		fileSystem.FileExists(tspath.RootedFilePath(path.Join(directory, openNextConfigurationFileName)))
}

// nodeGlobals says whether workerd defines Node's globals for a worker with this compatibility date, written as
// 2026-07-26 is or empty when the config names none, and these flags: `nodejs_compat_v2` written; or `nodejs_compat`
// written on or after nodeGlobalsByFlagDate, and not turned off by `no_nodejs_compat_v2`; or a date on or after
// nodeGlobalsByDefaultDate, where both are on unless a `no_` flag turns either off.
func nodeGlobals(date string, flags []string) bool {
	switch {
	case slices.Contains(flags, "nodejs_compat_v2"):
		return true
	case slices.Contains(flags, "nodejs_compat") && date >= nodeGlobalsByFlagDate &&
		!slices.Contains(flags, "no_nodejs_compat_v2"):
		return true
	}
	return date >= nodeGlobalsByDefaultDate && !slices.Contains(flags, "no_nodejs_compat") &&
		!slices.Contains(flags, "no_nodejs_compat_v2")
}

// Account is the sentence that says which wrangler configs the run found and what each runs, for --verbose: `workers:
// workers/api/wrangler.toml runs workers/api/ApiWorkerMain.ts; workers/image/wrangler.toml runs
// workers/image/ImageWorkerMain.ts with Node's globals; workers/site/wrangler.toml names no main, so it runs no file
// of the program`. A main the program doesn't hold is said `.svelte-kit/cloudflare/_worker.js, not traced`, and Gaps
// says what that leaves, or, for Next's build, `.open-next/worker.js, Next's build`, and NextBuildLines says what that
// means. Paths are from root. Empty when the project holds no config.
func (workers Workers) Account(root string) string {
	if len(workers.Configurations) == 0 {
		return ""
	}
	base := strings.TrimSuffix(tspath.NormalizePath(root), "/")
	terms := make([]string, 0, len(workers.Configurations))
	for _, configurationPath := range workers.Configurations {
		if slices.Contains(workers.WithoutMain, configurationPath) {
			terms = append(terms,
				relativeTo(base, configurationPath)+" names no main, so it runs no file of the program")
			continue
		}
		var runs []string
		for _, entry := range workers.Entries {
			if entry.Configuration != configurationPath {
				continue
			}
			run := relativeTo(base, entry.Entry)
			if entry.NodeGlobals {
				run += " with Node's globals"
			}
			runs = append(runs, run)
		}
		for _, untraced := range workers.Untraced {
			if untraced.Configuration != configurationPath {
				continue
			}
			for _, main := range untraced.Mains {
				runs = append(runs, relativeTo(base, main)+", not traced")
			}
		}
		for _, build := range workers.NextBuilds {
			if build.Configuration != configurationPath {
				continue
			}
			for _, main := range build.Mains {
				runs = append(runs, relativeTo(base, main)+", Next's build")
			}
		}
		if len(runs) == 0 {
			runs = append(runs, "only entries another config runs too")
		}
		terms = append(terms, relativeTo(base, configurationPath)+" runs "+strings.Join(runs, " and "))
	}
	return "workers: " + strings.Join(terms, "; ")
}

// Gaps are the run's lines for the workers it can't trace, one per config whose `main` the program doesn't hold:
// `worker site runs .svelte-kit/cloudflare/_worker.js, which cohere can't trace, so nothing is judged as its code`.
// Next's build is no gap (NextBuildLines). Paths are from root. Nil when every main is the program's or Next's build.
func (workers Workers) Gaps(root string) []string {
	return workerLines(root, workers.Untraced, ", which cohere can't trace, so nothing is judged as its code")
}

// NextBuildLines are the run's lines for the workers that run Next's build, one per config, said once under
// --verbose and carried in --json as known builds, never as a gap: `worker site runs .open-next/worker.js, Next's
// build of the app, which no workerd rule judges`. Paths are from root. Nil when no worker runs Next's build.
func (workers Workers) NextBuildLines(root string) []string {
	return workerLines(root, workers.NextBuilds, ", Next's build of the app, which no workerd rule judges")
}

// workerLines are a line for each of workers, `worker <name> runs <mains>` and then what follows: a config that names
// no `name` is named by its path. Paths are from root.
func workerLines(root string, workers []UntracedWorker, follows string) []string {
	base := strings.TrimSuffix(tspath.NormalizePath(root), "/")
	var lines []string
	for _, worker := range workers {
		name := worker.Name
		if name == "" {
			name = relativeTo(base, worker.Configuration)
		}
		mains := make([]string, 0, len(worker.Mains))
		for _, main := range worker.Mains {
			mains = append(mains, relativeTo(base, main))
		}
		lines = append(lines, "worker "+name+" runs "+strings.Join(mains, " and ")+follows)
	}
	return lines
}
