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
 * created, judges the files again. A config that can't be read, or a `main` that names no file the program holds,
 * fails the run, since reading either as "no workers" would leave every file it runs unjudged without a word.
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

// WorkerFileSystem is what finding the workers asks of the disk, the program's own file system, so the run cache
// records each probe as an input.
type WorkerFileSystem interface {
	FileExists(path tspath.RootedFilePath) bool
	ReadFile(path tspath.RootedFilePath) (string, bool)
}

// Worker is one entry a wrangler config runs on workerd, and whether workerd defines Node's globals for it.
type Worker struct {
	// Configuration is the wrangler config that names Entry, absolute and slash separated.
	Configuration string

	// Entry is the config's `main`, resolved against the config's directory, absolute and slash separated as the
	// program names its files.
	Entry string

	// NodeGlobals is whether workerd defines Node's globals for Entry (`Buffer`, `process`, `global`,
	// `setImmediate`, `clearImmediate`): `nodejs_compat` in its v2 mode, by the config's flags and date.
	NodeGlobals bool
}

// Workers is every wrangler config a project holds, and what they run.
type Workers struct {
	// Configurations are the configs found, one per directory at most, absolute and slash separated, sorted. They
	// decide which files run on workerd, so they are sources of the configuration.
	Configurations []string

	// Entries are the distinct pairs of entry and NodeGlobals the configs name, the top level's and each
	// environment's, sorted by entry. Two configs naming one entry in one mode give one Worker, the first config's.
	Entries []Worker

	// WithoutMain are the configs that name no `main` in any environment, an assets-only Worker's: they run no file
	// of the program, and the run's account line names them so that reads as a fact rather than an oversight.
	WithoutMain []string
}

// wranglerEnvironment is the part of a wrangler config one environment reads, as written: nil where the config
// leaves a key out, so an environment that leaves it out inherits the top level's, as wrangler does.
type wranglerEnvironment struct {
	Main               *string   `json:"main"                toml:"main"`
	CompatibilityDate  *string   `json:"compatibility_date"  toml:"compatibility_date"`
	CompatibilityFlags *[]string `json:"compatibility_flags" toml:"compatibility_flags"`
}

// wranglerConfiguration is the part of a wrangler config that decides which files run on workerd and how: the top
// level's keys and each `[env.*]`'s. Every other key is wrangler's alone and left unread.
type wranglerConfiguration struct {
	Main               *string                        `json:"main"                toml:"main"`
	CompatibilityDate  *string                        `json:"compatibility_date"  toml:"compatibility_date"`
	CompatibilityFlags *[]string                      `json:"compatibility_flags" toml:"compatibility_flags"`
	Environments       map[string]wranglerEnvironment `json:"env"                 toml:"env"`
}

// FindWorkers reads every wrangler config in the project's directories: each directory at or under projectRoot that
// holds one of projectFiles, and each directory between it and the root, since a config's `main` may sit in a folder
// below it. projectFiles are the program's file names, slash separated; holds says whether the program holds a file,
// by its slash separated absolute name.
func FindWorkers(
	projectRoot string,
	projectFiles []string,
	fileSystem WorkerFileSystem,
	holds func(fileName string) bool,
) (Workers, error) {
	root := strings.TrimSuffix(tspath.NormalizePath(projectRoot), "/")
	var workers Workers
	seen := map[Worker]bool{}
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
		entries, readWorkerError := readWorker(configurationPath, fileSystem, holds)
		if readWorkerError != nil {
			return Workers{}, readWorkerError
		}
		if len(entries) == 0 {
			workers.WithoutMain = append(workers.WithoutMain, configurationPath)
		}
		for _, entry := range entries {
			key := Worker{Entry: entry.Entry, NodeGlobals: entry.NodeGlobals}
			if seen[key] {
				continue
			}
			seen[key] = true
			workers.Entries = append(workers.Entries, entry)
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
// environment's, an environment inheriting each key it leaves out from the top level. None when no environment names
// a `main`.
func readWorker(
	configurationPath string,
	fileSystem WorkerFileSystem,
	holds func(fileName string) bool,
) ([]Worker, error) {
	contents, read := fileSystem.ReadFile(tspath.RootedFilePath(configurationPath))
	if !read {
		return nil, fmt.Errorf("reading %s to find which files run on workerd: it could not be read",
			configurationPath)
	}
	var configuration wranglerConfiguration
	if strings.HasSuffix(configurationPath, ".toml") {
		if _, decodeError := toml.Decode(contents, &configuration); decodeError != nil {
			return nil, fmt.Errorf("reading %s to find which files run on workerd: %w", configurationPath, decodeError)
		}
	} else {
		standardized, standardizeError := jsonc.Standardize([]byte(contents))
		if standardizeError != nil {
			return nil, fmt.Errorf("reading %s to find which files run on workerd: %w", configurationPath,
				standardizeError)
		}
		if decodeError := json.Unmarshal(standardized, &configuration); decodeError != nil {
			return nil, fmt.Errorf("reading %s to find which files run on workerd: %w", configurationPath, decodeError)
		}
	}

	environments := []wranglerEnvironment{{
		Main:               configuration.Main,
		CompatibilityDate:  configuration.CompatibilityDate,
		CompatibilityFlags: configuration.CompatibilityFlags,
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

	var entries []Worker
	for _, environment := range environments {
		if environment.Main == nil {
			continue
		}
		entry := *environment.Main
		if !path.IsAbs(entry) {
			entry = path.Join(path.Dir(configurationPath), entry)
		}
		if !holds(entry) {
			return nil, fmt.Errorf("%s names main %q, which is %s, a file the program does not hold: which files "+
				"run on workerd is read from what main imports, so name a file the tsconfig's program includes",
				configurationPath, *environment.Main, entry)
		}
		date := ""
		if environment.CompatibilityDate != nil {
			date = *environment.CompatibilityDate
			if _, parseError := time.Parse(time.DateOnly, date); parseError != nil {
				return nil, fmt.Errorf("%s names compatibility_date %q, which is no date written as 2026-07-26 is: "+
					"what workerd defines for the worker is decided by it", configurationPath, date)
			}
		}
		var flags []string
		if environment.CompatibilityFlags != nil {
			flags = *environment.CompatibilityFlags
		}
		worker := Worker{Configuration: configurationPath, Entry: entry, NodeGlobals: nodeGlobals(date, flags)}
		if !slices.ContainsFunc(entries, func(found Worker) bool {
			return found.Entry == worker.Entry && found.NodeGlobals == worker.NodeGlobals
		}) {
			entries = append(entries, worker)
		}
	}
	return entries, nil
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
// of the program`. Paths are from root. Empty when the project holds no config.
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
		if len(runs) == 0 {
			runs = append(runs, "only entries another config runs too")
		}
		terms = append(terms, relativeTo(base, configurationPath)+" runs "+strings.Join(runs, " and "))
	}
	return "workers: " + strings.Join(terms, "; ")
}
