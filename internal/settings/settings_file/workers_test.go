package settings_file

import (
	"os"
	"path"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"

	"github.com/system-inc/cohere/internal/settings/workerd"
	"github.com/system-inc/cohere/internal/testing/written_project"
)

// diskFileSystem is the disk as FindWorkers asks it, the way the program's file system answers.
type diskFileSystem struct{}

func (diskFileSystem) FileExists(fileName tspath.RootedFilePath) bool {
	information, statError := os.Stat(fileName.AsString())
	return statError == nil && information.Mode().IsRegular()
}

func (diskFileSystem) ReadFile(fileName tspath.RootedFilePath) (string, bool) {
	contents, readError := os.ReadFile(fileName.AsString())
	return string(contents), readError == nil
}

// findWorkersIn finds the workers of a project written by written_project.Files, whose program holds every .ts and
// .tsx file written, and returns them with the root, slash separated.
func findWorkersIn(test *testing.T, files map[string]string) (Workers, string, error) {
	test.Helper()
	root := filepath.ToSlash(written_project.Files(test, files))
	var programFiles []string
	for name := range files {
		if strings.HasSuffix(name, ".ts") || strings.HasSuffix(name, ".tsx") {
			programFiles = append(programFiles, path.Join(root, name))
		}
	}
	holds := func(fileName string) bool {
		for _, programFile := range programFiles {
			if programFile == fileName {
				return true
			}
		}
		return false
	}
	workers, findWorkersError := FindWorkers(root, programFiles, diskFileSystem{}, holds)
	return workers, root, findWorkersError
}

// A wrangler.toml's top-level main is the worker's entry, resolved against the config's directory, and a worker with
// no compatibility flag, dated before workerd's default, has none of Node's globals. Every config found is a source.
func TestAWranglerTomlsTopLevelMainIsTheEntry(test *testing.T) {
	test.Parallel()
	workers, root, findWorkersError := findWorkersIn(test, map[string]string{
		"workers/api/wrangler.toml":    "name = \"api\"\nmain = \"ApiWorkerMain.ts\"\ncompatibility_date = \"2026-07-26\"\n",
		"workers/api/ApiWorkerMain.ts": "export default {};\n",
		"source/Module.ts":             "export const value = 1;\n",
	})
	if findWorkersError != nil {
		test.Fatal(findWorkersError)
	}
	want := Workers{
		Configurations: []string{root + "/workers/api/wrangler.toml"},
		Entries: []workerd.Worker{{
			Configuration: root + "/workers/api/wrangler.toml",
			Entry:         root + "/workers/api/ApiWorkerMain.ts",
		}},
	}
	if !reflect.DeepEqual(workers, want) {
		test.Errorf("found %+v, want %+v", workers, want)
	}
	if account := workers.Account(root); account != "workers: workers/api/wrangler.toml runs "+
		"workers/api/ApiWorkerMain.ts" {
		test.Errorf("the account line is %q", account)
	}
}

// An `[env.*]` section that sets its own main or flags is a worker of its own, and one that leaves a key out inherits
// the top level's, as wrangler deploys it. One entry run in both modes is two pairs.
func TestAnEnvironmentOverridesMainAndFlags(test *testing.T) {
	test.Parallel()
	workers, root, findWorkersError := findWorkersIn(test, map[string]string{
		"wrangler.toml": "main = \"source/Main.ts\"\ncompatibility_date = \"2025-01-01\"\n\n" +
			"[env.staging]\nmain = \"source/StagingMain.ts\"\n\n" +
			"[env.production]\ncompatibility_flags = [\"nodejs_compat\"]\n",
		"source/Main.ts":        "export default {};\n",
		"source/StagingMain.ts": "export default {};\n",
	})
	if findWorkersError != nil {
		test.Fatal(findWorkersError)
	}
	configuration := root + "/wrangler.toml"
	want := []workerd.Worker{
		{Configuration: configuration, Entry: root + "/source/Main.ts"},
		{Configuration: configuration, Entry: root + "/source/Main.ts", NodeGlobals: true},
		{Configuration: configuration, Entry: root + "/source/StagingMain.ts"},
	}
	if !reflect.DeepEqual(workers.Entries, want) {
		test.Errorf("found %+v, want %+v", workers.Entries, want)
	}
}

// Whether workerd defines Node's globals is decided by the flags and the date: nodejs_compat brings them from
// 2024-09-23, and from 2026-08-04 they come with no flag, unless a `no_` flag turns them off.
func TestNodeGlobalsFollowTheCompatibilityDateAndFlags(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name  string
		date  string
		flags string
		want  bool
	}{
		{"nodejs_compat the day before its globals", "2024-09-22", `["nodejs_compat"]`, false},
		{"nodejs_compat on the day of its globals", "2024-09-23", `["nodejs_compat"]`, true},
		{"nodejs_compat with its globals turned off", "2025-01-01", `["nodejs_compat", "no_nodejs_compat_v2"]`, false},
		{"nodejs_compat_v2 before either date", "2024-01-01", `["nodejs_compat_v2"]`, true},
		{"no flag the day before the default", "2026-08-03", `[]`, false},
		{"no flag on the day of the default", "2026-08-04", `[]`, true},
		{"no_nodejs_compat after the default", "2026-09-01", `["no_nodejs_compat"]`, false},
		{"no compatibility date", "", `["nodejs_compat"]`, false},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			configuration := "main = \"Main.ts\"\ncompatibility_flags = " + row.flags + "\n"
			if row.date != "" {
				configuration += "compatibility_date = \"" + row.date + "\"\n"
			}
			workers, _, findWorkersError := findWorkersIn(test, map[string]string{
				"wrangler.toml": configuration,
				"Main.ts":       "export default {};\n",
			})
			if findWorkersError != nil {
				test.Fatal(findWorkersError)
			}
			if len(workers.Entries) != 1 || workers.Entries[0].NodeGlobals != row.want {
				test.Errorf("found %+v, want one entry with NodeGlobals %v", workers.Entries, row.want)
			}
		})
	}
}

// A wrangler.jsonc is read with its comments and trailing commas, and wrangler.json is preferred to it and to a
// wrangler.toml in the same directory, as wrangler prefers it. A config whose main sits in a folder below it is found
// from that folder's files.
func TestAWranglerJsonIsReadAndPreferred(test *testing.T) {
	test.Parallel()
	workers, root, findWorkersError := findWorkersIn(test, map[string]string{
		"workers/mail/wrangler.jsonc": "{\n  // the mail worker\n  \"main\": \"./source/Main.tsx\",\n" +
			"  \"compatibility_date\": \"2026-08-04\",\n}\n",
		"workers/mail/source/Main.tsx": "export default {};\n",
		"workers/shop/wrangler.json":   `{"main": "Shop.ts", "compatibility_date": "2025-01-01"}`,
		"workers/shop/wrangler.toml":   "this is not read",
		"workers/shop/Shop.ts":         "export default {};\n",
	})
	if findWorkersError != nil {
		test.Fatal(findWorkersError)
	}
	want := Workers{
		Configurations: []string{root + "/workers/mail/wrangler.jsonc", root + "/workers/shop/wrangler.json"},
		Entries: []workerd.Worker{
			{
				Configuration: root + "/workers/mail/wrangler.jsonc",
				Entry:         root + "/workers/mail/source/Main.tsx",
				NodeGlobals:   true,
			},
			{Configuration: root + "/workers/shop/wrangler.json", Entry: root + "/workers/shop/Shop.ts"},
		},
	}
	if !reflect.DeepEqual(workers, want) {
		test.Errorf("found %+v, want %+v", workers, want)
	}
}

// A config that names no main, an assets-only Worker's, runs no file of the program, and the account line names it.
func TestAConfigWithNoMainIsNamedInTheAccount(test *testing.T) {
	test.Parallel()
	workers, root, findWorkersError := findWorkersIn(test, map[string]string{
		"site/wrangler.toml": "name = \"site\"\ncompatibility_date = \"2026-07-26\"\n[assets]\ndirectory = \"./public\"\n",
		"site/Page.ts":       "export const page = 1;\n",
	})
	if findWorkersError != nil {
		test.Fatal(findWorkersError)
	}
	if len(workers.Entries) != 0 || !reflect.DeepEqual(workers.WithoutMain, []string{root + "/site/wrangler.toml"}) {
		test.Errorf("found %+v, want one config without main and no entry", workers)
	}
	want := "workers: site/wrangler.toml names no main, so it runs no file of the program"
	if account := workers.Account(root); account != want {
		test.Errorf("the account line is %q, want %q", account, want)
	}
}

// A config that can't be read and a date that is no date each fail, so neither is ever read as a project with no
// workers.
func TestAWorkerThatCantBeReadFails(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name          string
		configuration string
		want          string
	}{
		{"an unparsable config", "main = \"Main.ts\n", "wrangler.toml to find which files run on workerd"},
		{"a main of the wrong type", "main = 5\n", "wrangler.toml to find which files run on workerd"},
		{
			"a date that is no date",
			"main = \"Main.ts\"\ncompatibility_date = \"July 2026\"\n",
			"which is no date written as 2026-07-26 is",
		},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			_, _, findWorkersError := findWorkersIn(test, map[string]string{
				"wrangler.toml": row.configuration,
				"Main.ts":       "export default {};\n",
			})
			if findWorkersError == nil || !strings.Contains(findWorkersError.Error(), row.want) {
				test.Errorf("the error is %v, want one saying %q", findWorkersError, row.want)
			}
		})
	}
}

// A main that names a file the program doesn't hold, a build's output, is untraced: no entry, no error, and a gap line
// that names the worker, by its `name` or, wanting one, by its config's path. An environment naming the same output
// is one main of one gap.
func TestAMainTheProgramDoesntHoldIsUntraced(test *testing.T) {
	test.Parallel()
	workers, root, findWorkersError := findWorkersIn(test, map[string]string{
		"wrangler.jsonc": `{"name": "site", "main": ".open-next/worker.js", "compatibility_date": "2026-07-26",
			"env": {"staging": {"name": "site-staging"}}}`,
		"workers/mail/wrangler.toml": "main = \".svelte-kit/cloudflare/_worker.js\"\n",
		"workers/mail/Mail.ts":       "export default {};\n",
	})
	if findWorkersError != nil {
		test.Fatal(findWorkersError)
	}
	want := []UntracedWorker{
		{Configuration: root + "/wrangler.jsonc", Name: "site", Mains: []string{root + "/.open-next/worker.js"}},
		{Configuration: root + "/workers/mail/wrangler.toml", Mains: []string{
			root + "/workers/mail/.svelte-kit/cloudflare/_worker.js",
		}},
	}
	if len(workers.Entries) != 0 || len(workers.WithoutMain) != 0 || !reflect.DeepEqual(workers.Untraced, want) {
		test.Errorf("found %+v, want no entry and the untraced %+v", workers, want)
	}
	wantGaps := []string{
		"worker site runs .open-next/worker.js, which cohere can't trace, so nothing is judged as its code",
		"worker workers/mail/wrangler.toml runs workers/mail/.svelte-kit/cloudflare/_worker.js, which cohere can't " +
			"trace, so nothing is judged as its code",
	}
	if gaps := workers.Gaps(root); !reflect.DeepEqual(gaps, wantGaps) {
		test.Errorf("the gaps are %q, want %q", gaps, wantGaps)
	}
	wantAccount := "workers: wrangler.jsonc runs .open-next/worker.js, not traced; workers/mail/wrangler.toml runs " +
		"workers/mail/.svelte-kit/cloudflare/_worker.js, not traced"
	if account := workers.Account(root); account != wantAccount {
		test.Errorf("the account line is %q, want %q", account, wantAccount)
	}
}

// Next's build as OpenNext writes it, a main under `.open-next/` beside the config with OpenNext's
// `open-next.config.ts` there too, is a known build where the config gives the worker Node's globals, read as
// nodeGlobals reads the flags and the date: no gap, named on a line of its own and in the account. Without Node's
// globals, without OpenNext's config, or with a main outside `.open-next/`, the same build is a gap.
func TestNextsBuildIsKnownWhereItRunsWithNodesGlobals(test *testing.T) {
	test.Parallel()
	openNextConfiguration := "export default {};\n"
	for _, row := range []struct {
		name          string
		main          string
		date          string
		flags         string
		openNext      bool
		wantNextBuild bool
	}{
		{"OpenNext with nodejs_compat", ".open-next/worker.js", "2026-07-26", `["nodejs_compat"]`, true, true},
		{"OpenNext dated past nodejs_compat's default with no flag", ".open-next/worker.js", "2026-08-04", `[]`, true,
			true},
		{"OpenNext without nodejs_compat", ".open-next/worker.js", "2026-07-26", `[]`, true, false},
		{"OpenNext with nodejs_compat dated before its globals", ".open-next/worker.js", "2024-09-22",
			`["nodejs_compat"]`, true, false},
		{"OpenNext past the default with no_nodejs_compat", ".open-next/worker.js", "2026-09-01",
			`["no_nodejs_compat"]`, true, false},
		{"an .open-next main with no open-next.config.ts", ".open-next/worker.js", "2026-07-26", `["nodejs_compat"]`,
			false, false},
		{"another build's main beside open-next.config.ts", "dist/worker.js", "2026-07-26", `["nodejs_compat"]`, true,
			false},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			files := map[string]string{
				"wrangler.jsonc": `{"name": "site", "main": "` + row.main + `", "compatibility_date": "` + row.date +
					`", "compatibility_flags": ` + row.flags + `}`,
				"app/Page.tsx": "export const page = 1;\n",
			}
			if row.openNext {
				files["open-next.config.ts"] = openNextConfiguration
			}
			workers, root, findWorkersError := findWorkersIn(test, files)
			if findWorkersError != nil {
				test.Fatal(findWorkersError)
			}
			build := []UntracedWorker{{
				Configuration: root + "/wrangler.jsonc",
				Name:          "site",
				Mains:         []string{root + "/" + row.main},
			}}
			if !row.wantNextBuild {
				if !reflect.DeepEqual(workers.Untraced, build) || len(workers.NextBuilds) != 0 {
					test.Errorf("found %+v, want the main untraced and no Next build", workers)
				}
				if lines := workers.NextBuildLines(root); lines != nil {
					test.Errorf("the Next build lines are %q, want none", lines)
				}
				return
			}
			if !reflect.DeepEqual(workers.NextBuilds, build) || len(workers.Untraced) != 0 ||
				len(workers.Entries) != 0 || len(workers.WithoutMain) != 0 {
				test.Errorf("found %+v, want the main a Next build and nothing untraced", workers)
			}
			if gaps := workers.Gaps(root); gaps != nil {
				test.Errorf("the gaps are %q, want none", gaps)
			}
			wantLines := []string{
				"worker site runs .open-next/worker.js, Next's build of the app, which no workerd rule judges",
			}
			if lines := workers.NextBuildLines(root); !reflect.DeepEqual(lines, wantLines) {
				test.Errorf("the Next build lines are %q, want %q", lines, wantLines)
			}
			wantAccount := "workers: wrangler.jsonc runs .open-next/worker.js, Next's build"
			if account := workers.Account(root); account != wantAccount {
				test.Errorf("the account line is %q, want %q", account, wantAccount)
			}
		})
	}
}

// Next's build is read against the wrangler config's own directory, where OpenNext writes it beside its config: a
// root config whose main is an app's `.open-next/` is a gap even with OpenNext's config beside the root config, and the
// same main is a known build where the wrangler config and OpenNext's config both sit in the app.
func TestNextsBuildIsReadAgainstTheConfigsDirectory(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name          string
		configuration string
		main          string
		wantNextBuild bool
	}{
		{"a root config running an app's .open-next main", "wrangler.toml", "apps/web/.open-next/worker.js",
			false},
		{"the app's own config running its .open-next main", "apps/web/wrangler.toml", ".open-next/worker.js", true},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			directory := path.Dir(row.configuration)
			workers, root, findWorkersError := findWorkersIn(test, map[string]string{
				row.configuration: "name = \"web\"\nmain = \"" + row.main + "\"\n" +
					"compatibility_date = \"2026-07-26\"\ncompatibility_flags = [\"nodejs_compat\"]\n",
				path.Join(directory, "open-next.config.ts"): "export default {};\n",
				"apps/web/app/Page.tsx":                     "export const page = 1;\n",
			})
			if findWorkersError != nil {
				test.Fatal(findWorkersError)
			}
			want := []UntracedWorker{{
				Configuration: root + "/" + row.configuration,
				Name:          "web",
				Mains:         []string{root + "/apps/web/.open-next/worker.js"},
			}}
			found, other := workers.Untraced, workers.NextBuilds
			if row.wantNextBuild {
				found, other = workers.NextBuilds, workers.Untraced
			}
			if !reflect.DeepEqual(found, want) || len(other) != 0 {
				test.Errorf("found %+v, want the main a Next build %v", workers, row.wantNextBuild)
			}
		})
	}
}

// A config's `define` keys are its worker's, sorted, and an environment's are its own alone, since wrangler never
// inherits `define`: an environment that writes none defines nothing, and one entry with two sets of defines is two
// workers.
func TestDefinesAreReadPerEnvironment(test *testing.T) {
	test.Parallel()
	workers, root, findWorkersError := findWorkersIn(test, map[string]string{
		"wrangler.toml": "main = \"Main.ts\"\ncompatibility_date = \"2025-01-01\"\n\n" +
			"[define]\n\"process.env.API_URL\" = \"'https://api'\"\n__VERSION__ = \"'1'\"\n\n" +
			"[env.staging]\n\n" +
			"[env.production.define]\n\"process.env.API_URL\" = \"'https://production'\"\n",
		"Main.ts": "export default {};\n",
	})
	if findWorkersError != nil {
		test.Fatal(findWorkersError)
	}
	configuration := root + "/wrangler.toml"
	want := []workerd.Worker{
		{
			Configuration: configuration,
			Entry:         root + "/Main.ts",
			Defines:       []string{"__VERSION__", "process.env.API_URL"},
		},
		{Configuration: configuration, Entry: root + "/Main.ts", Defines: []string{"process.env.API_URL"}},
		{Configuration: configuration, Entry: root + "/Main.ts"},
	}
	if !reflect.DeepEqual(workers.Entries, want) {
		test.Errorf("found %+v, want %+v", workers.Entries, want)
	}
}
