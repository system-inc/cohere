//go:build unix

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/testing/executable_testing"
	"github.com/system-inc/cohere/internal/testing/needs"
)

// The measurement's script, run with bash against mirrors and a toolchain of its own (#6wnsnq2): it waits for the
// mirror, lays the root at the commit and deeafbf4 at its own, each with TypeScript at its pin, under
// ~/scratch/system_cohere_tools/performance, checks the toolchain by its digest, builds the binary on the Go cache it
// keeps there, and runs cohere 2 fills and 3 rounds cold at the root, 2 and 2 at deeafbf4, 1 and 1 warm and one
// timeline run, each over the binary's own system store under /usr/bin/time -l, saying each in lines readPerformance
// reads as a whole measurement, with the files walked and findings cohere's own records say. Run again, it keeps
// deeafbf4 as laid, and clears what the runs before left in either tree. Both runs leave no configuration file behind.
// A run whose cohere printed no lint record or no summary refuses, naming its row and cohere's last words.
func TestThePerformanceScriptMeasuresInItsScratch(test *testing.T) {
	test.Parallel()
	needs.Platform(test, "darwin", "the script reads a Mac's sysctl and /usr/bin/time -l, and Shackler is one")
	needs.Tool(test, "bash", "the script is a bash script")
	directory := test.TempDir()
	// The test's own process may run under a runner's Go cache program, which the script reads, so it starts from none
	// and the row that is the runner's names a stand-in.
	environment := append(slices.DeleteFunc(withoutModuleCache(os.Environ()), func(entry string) bool {
		return strings.HasPrefix(entry, "GOCACHEPROG=")
	}), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com", "GIT_COMMITTER_NAME=test",
		"GIT_COMMITTER_EMAIL=test@example.com")
	git := func(where string, arguments ...string) string {
		test.Helper()
		command := exec.Command("git", arguments...)
		command.Dir, command.Env = where, environment
		output, gitError := command.CombinedOutput()
		if gitError != nil {
			test.Fatalf("git %v in %s: %v\n%s", arguments, where, gitError, output)
		}
		return strings.TrimSpace(string(output))
	}
	// TypeScript, its one commit the pin, and cohere, whose commits record it as a gitlink.
	typeScript := filepath.Join(directory, "TypeScript")
	writeFixtureFile(test, filepath.Join(typeScript, "README.md"), "TypeScript\n")
	git(typeScript, "init", "-q", "-b", "main")
	git(typeScript, "add", ".")
	git(typeScript, "commit", "-q", "-m", "TypeScript")
	pin := git(typeScript, "rev-parse", "HEAD")
	source := filepath.Join(directory, "cohere")
	writeFixtureFile(test, filepath.Join(source, "command", "cohere", "main.go"), "package main\n")
	git(source, "init", "-q", "-b", "main")
	git(source, "add", ".")
	git(source, "update-index", "--add", "--cacheinfo", "160000,"+pin+",TypeScript")
	git(source, "commit", "-q", "-m", "the older cohere")
	reference := git(source, "rev-parse", "HEAD")
	writeFixtureFile(test, filepath.Join(source, "command", "cohere", "landed.go"), "package main\n")
	git(source, "add", "command")
	git(source, "commit", "-q", "-m", "the cohere being landed")
	commit := git(source, "rev-parse", "HEAD")
	mirrors := filepath.Join(directory, "mirrors")
	for name, from := range map[string]string{"cohere.git": source, "TypeScript.git": typeScript} {
		git(directory, "init", "-q", "--bare", filepath.Join(mirrors, name))
		git(from, "push", "-q", filepath.Join(mirrors, name), "HEAD:refs/heads/main")
	}

	// A toolchain whose go answers what the script asks, records each go mod with the tree it ran in, its module cache
	// and its proxy, records each build, and builds a stand-in for cohere that records each run, walks 2 files at the
	// root and finds 1 thing in 1 file at deeafbf4, exiting 1 there as the real one does, its lint and summary records
	// saying so. With PERFORMANCE_COHERE_UNLINTED set it prints no lint
	// record, with PERFORMANCE_COHERE_UNSUMMARIZED no summary, and with PERFORMANCE_COHERE_TYPES_BAILED it ends as a
	// run whose types bail does, saying so only in its records: its lint phase not reached, one finding, exit 1 and
	// nothing on stderr (J-2gcpc6k).
	builds := filepath.Join(directory, "builds")
	modules := filepath.Join(directory, "modules")
	runs := filepath.Join(directory, "runs")
	binary := filepath.Join(directory, "stand-in-cohere")
	binaryScript := "#!/bin/sh\necho \"$PWD $COHERE_SYSTEM_CACHE $COHERE_GO_CHILD $*\" >> '" + runs + "'\n" +
		"root=''; timeline=''\n" +
		"while [ \"$#\" -gt 0 ]; do case \"$1\" in --root) root=\"$2\"; shift ;; --timeline) timeline=1 ;; esac; " +
		"shift; done\n" +
		"[ -z \"$timeline\" ] || echo '{\"kind\":\"timeline\",\"stamps\":[{\"label\":\"host.listing.end\"," +
		"\"wallMicroseconds\":1500,\"userMicroseconds\":0,\"systemMicroseconds\":0},{\"label\":\"run.end\"," +
		"\"wallMicroseconds\":4000,\"userMicroseconds\":0,\"systemMicroseconds\":0}]}'\n" +
		"[ -z \"$PERFORMANCE_COHERE_UNLINTED\" ] || { echo 'the lint phase never ran' >&2; " +
		"echo '{\"kind\":\"summary\",\"findings\":0,\"complete\":false,\"exitCode\":0}'; exit 0; }\n" +
		"[ -z \"$PERFORMANCE_COHERE_TYPES_BAILED\" ] || { " +
		"echo '{\"kind\":\"finding\",\"source\":\"compiler\",\"file\":\"'\"$root\"'/a.go\",\"line\":71,' " +
		"'\"column\":58,\"message\":\"not enough arguments in call to CompiledModules\\n\\thave (string)\"}'; " +
		"echo '{\"kind\":\"phase\",\"name\":\"lint\",\"outcome\":\"notReached\",\"elapsedMilliseconds\":0,' " +
		"'\"detail\":\"types bailed: 1 type errors\"}'; " +
		"echo '{\"kind\":\"summary\",\"findings\":1,\"complete\":false,\"exitCode\":1}'; exit 1; }\n" +
		"[ -z \"$PERFORMANCE_COHERE_UNSUMMARIZED\" ] || { echo 'cohere was killed' >&2; " +
		"echo '{\"kind\":\"lint\",\"findings\":0,\"rulesRun\":237,\"filesWalked\":2,\"nodesVisited\":80}'; " +
		"exit 0; }\n" +
		"case \"$root\" in */deeafbf4) echo '{\"kind\":\"finding\"}'; " +
		"echo '{\"kind\":\"lint\",\"findings\":1,\"rulesRun\":237,\"filesWalked\":1,\"nodesVisited\":40}'; " +
		"echo '{\"kind\":\"summary\",\"findings\":1,\"complete\":true,\"exitCode\":1}'; exit 1 ;; esac\n" +
		"echo '{\"kind\":\"lint\",\"findings\":0,\"rulesRun\":237,\"filesWalked\":2,\"nodesVisited\":80}'\n" +
		"echo '{\"kind\":\"summary\",\"findings\":0,\"complete\":true,\"exitCode\":0}'\n"
	writeFixtureFile(test, binary, binaryScript)
	goroot := filepath.Join(directory, "go")
	goScript := "#!/bin/sh\ncase \"$1\" in\n" +
		"mod) echo \"$2 ${PWD##*/} GOMODCACHE=${GOMODCACHE:-} GOPROXY=${GOPROXY:-} GOSUMDB=${GOSUMDB:-}\" >> '" +
		modules +
		"'; exit 0 ;;\n" +
		"env) case \"$2\" in GOOS) echo darwin ;; GOARCH) echo arm64 ;; GOVERSION) echo go1.27.1 ;; esac; exit 0 ;;\n" +
		"build) echo \"GOCACHE=$GOCACHE CGO_ENABLED=$CGO_ENABLED $*\" >> '" +
		builds +
		"'\n" +
		"  while [ \"$#\" -gt 0 ]; do [ \"$1\" != -o ] || output=\"$2\"; shift; done\n" +
		"  cp '" +
		binary +
		"' \"$output\"; chmod +x \"$output\"; exit 0 ;;\nesac\n" +
		"echo \"the stand-in go has no answer for: $*\" >&2; exit 2\n"
	if makeError := os.MkdirAll(filepath.Join(goroot, "bin"), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if writeError := executable_testing.WriteFile(filepath.Join(goroot, "bin", "go"), []byte(goScript),
		0o755); writeError != nil {
		test.Fatal(writeError)
	}
	script := strings.Replace(performanceScript, macBoxMirrorLine, "mirrors="+mirrors+"; tries=2; pause=0", 1)
	script = strings.Replace(script, `goroot="`+macBoxGoroot+`"; digest="`+macBoxToolchainDigest+`"`,
		`goroot="`+goroot+`"; digest="`+toolchainDigestOf(test, goroot)+`"`, 1)
	// Her CPU as a stand-in says it, never the machine running the test: an idle share of 90, a sample every tenth of
	// a second, so the samples are read whatever this box is doing.
	script = strings.Replace(script, performanceCpuSampleLine, `cpuSample() { sleep 0.1; echo "3 7 90 1.0 1.0 1.0"; }`,
		1)
	if strings.Count(script, mirrors) != 1 ||
		strings.Count(script, goroot) != 1 ||
		strings.Contains(script, "iostat -n") {
		test.Fatal("the script's mirror line, toolchain or cpu sample was not found to replace")
	}
	home := filepath.Join(directory, "home")
	scratch := filepath.Join(home, "scratch", "system_cohere_tools", "performance")
	// readScript runs text, the script as the test laid it or as the integrate job sets it, once, with extra in its
	// environment, and reads what it said; read runs the script as the test laid it.
	readScript := func(text string, extra ...string) ([]byte, performanceMeasurement, string) {
		test.Helper()
		bash := exec.Command("bash", "-s", "--", commit, reference, "2", "3", "2", fmt.Sprint(performanceWarmRounds))
		bash.Dir, bash.Stdin = test.TempDir(), strings.NewReader(text)
		// One sample of her CPU, never a wait for it to settle: the stand-in's sample is quiet, and a sampler that
		// gives no report would otherwise wait to the bound.
		bash.Env = slices.Concat(environment, []string{"HOME=" + home, "settleMost=0"}, extra)
		output, bashError := bash.CombinedOutput()
		measurement, problem := readPerformance(output, commit, bashError)
		return output, measurement, problem
	}
	read := func(extra ...string) ([]byte, performanceMeasurement, string) {
		test.Helper()
		return readScript(script, extra...)
	}
	measure := func() performanceMeasurement {
		test.Helper()
		output, measurement, problem := read()
		if problem != "" {
			test.Fatalf("the script's measurement didn't read: %s\n%s", problem, output)
		}
		if _, statError := os.Stat(filepath.Join(scratch, macBoxSafeSettings)); !os.IsNotExist(statError) {
			test.Errorf("the script left its configuration file behind: %v", statError)
		}
		return measurement
	}
	measurement := measure()
	if len(measurement.cpuIdle) == 0 || slices.ContainsFunc(measurement.cpuIdle, func(idle float64) bool {
		return idle != 90
	}) || measurement.cpuInterval != 2 {
		test.Errorf("the script's samples read every %v seconds as %v, want 90 each", measurement.cpuInterval,
			measurement.cpuIdle)
	}
	// Her stand-in samples read quiet, so the settle settled at its one look and the record says no give-up.
	if record := performanceFileOf(measurement, commit, reference, time.Now()); record.Machine.Unsampled ||
		record.Machine.OthersCores == nil || record.Machine.Unsettled != nil {
		test.Errorf("a sampled measurement's machine reads unsampled %v, others %v, settle %s",
			record.Machine.Unsampled, record.Machine.OthersCores, settleNamed(record.Machine.Unsettled))
	}
	for tree, want := range map[string]string{"root": commit, "deeafbf4": reference} {
		if at := git(filepath.Join(scratch, tree), "rev-parse", "HEAD"); at != want {
			test.Errorf("%s is laid at %s, want %s", tree, at, want)
		}
		if at := git(filepath.Join(scratch, tree, "TypeScript"), "rev-parse", "HEAD"); at != pin {
			test.Errorf("%s's TypeScript is at %s, want the pin %s", tree, at, pin)
		}
	}
	if built := strings.TrimSpace(string(readMaybeMissing(test, builds))); built != "GOCACHE="+
		filepath.Join(scratch, "gocache")+" CGO_ENABLED=0 build -trimpath -buildvcs=false -ldflags=-s -w -o "+
		filepath.Join(scratch, "cohere")+" ./command/cohere" {
		test.Errorf("the binary was built as %q, want the release's Go build on the cache the scratch keeps", built)
	}
	ran := strings.Split(strings.TrimSpace(string(readMaybeMissing(test, runs))), "\n")
	// Each cold row's fills and rounds, the warm row's one fill and rounds, and the timeline run.
	want := performanceFills + performanceColdRounds + performanceFills + performanceReferenceRounds + 1 +
		performanceWarmRounds + 1
	if len(ran) != want {
		test.Errorf("cohere ran %d times, want %d, fills included:\n%s", len(ran), want, strings.Join(ran, "\n"))
	}
	for _, line := range ran {
		if !strings.Contains(line, " "+filepath.Join(scratch, "system")+" 1 go-language --contract 4 --root ") {
			test.Errorf("a run was not cohere over the binary's own system store: %s", line)
		}
	}
	for _, run := range measurement.runs {
		filesWalked, findings := 2, 0
		if run.tree == performanceReferenceTree {
			filesWalked, findings = 1, 1
		}
		if run.filesWalked != filesWalked || run.findingsPrinted != findings || run.findingsSummarized != findings {
			test.Errorf("the %s run at %s, round %s, said %d files walked and %d findings, %d by its summary, want "+
				"%d and %d", run.mode, run.tree, run.round, run.filesWalked, run.findingsPrinted,
				run.findingsSummarized, filesWalked, findings)
		}
	}
	// Ten phases: mirror, lay, toolchain, modules, build, settle, and the four rows.
	if fmt.Sprintf("%s %d", measurement.timeline.Stamps[0].Label, len(measurement.phases)) != "host.listing.end 10" ||
		measurement.cores <= 0 || measurement.cpu == "" {
		test.Errorf("the measurement read %d phases, cpu %q with %d cores and stamps %+v", len(measurement.phases),
			measurement.cpu, measurement.cores, measurement.timeline.Stamps)
	}
	// The build phase names whose Go cache it built on: the measurement's kept one, or under a runner that declared a
	// cache program the runner's, which the build is left to use (#e94a6r4).
	for _, row := range []struct {
		extra []string
		cache string
	}{
		{cache: "the measurement's kept Go cache"},
		{extra: []string{"GOCACHEPROG=loom-job-runner gocacheprog"}, cache: "the runner's declared Go cache"},
	} {
		phases := measurement.phases
		if len(row.extra) > 0 {
			output, underRunner, problem := read(row.extra...)
			if problem != "" {
				test.Fatalf("the script's measurement under a runner's cache didn't read: %s\n%s", problem, output)
			}
			phases = underRunner.phases
		}
		built := slices.IndexFunc(phases, func(phase string) bool { return strings.HasPrefix(phase, "build ") })
		if built < 0 || !strings.HasSuffix(phases[built], "s on "+row.cache) {
			test.Errorf("with %q the phases read %q, want the build's on %s", row.extra, phases, row.cache)
		}
	}

	for _, tree := range []string{"root", "deeafbf4"} {
		writeFixtureFile(test, filepath.Join(scratch, tree, ".cache", "left"), "a store a run before left\n")
	}
	writeFixtureFile(test, filepath.Join(scratch, "deeafbf4", "kept"), "laid once\n")
	measure()
	for _, tree := range []string{"root", "deeafbf4"} {
		if _, statError := os.Stat(filepath.Join(scratch, tree, ".cache")); !os.IsNotExist(statError) {
			test.Errorf("%s keeps the store the runs before left: %v", tree, statError)
		}
	}
	if _, statError := os.Stat(filepath.Join(scratch, "deeafbf4", "kept")); statError != nil {
		test.Errorf("deeafbf4 was laid again rather than kept: %v", statError)
	}

	// A sampler whose iostat gives no report: the script still says its cpu line, empty, and the record says so.
	_, unsampled, unsampledProblem := readScript(strings.Replace(script,
		`cpuSample() { sleep 0.1; echo "3 7 90 1.0 1.0 1.0"; }`, `cpuSample() { sleep 0.1; return 1; }`, 1))
	if unsampledProblem != "" {
		test.Fatalf("a measurement with no samples didn't read: %s", unsampledProblem)
	}
	// Its settle read nothing either, and gave up at settleMost, 0 here, saying so with no busy cores. Its seconds are
	// the real clock's, which may pass a second under load, so they are left unread.
	if record := performanceFileOf(unsampled, commit, reference, time.Now()); !record.Machine.Unsampled ||
		record.Machine.OthersCores != nil || record.Machine.Unsettled == nil ||
		record.Machine.Unsettled.BusyCores != nil {
		test.Errorf("a measurement whose iostat gave no report reads unsampled %v, others %v, settle %s",
			record.Machine.Unsampled, record.Machine.OthersCores, settleNamed(record.Machine.Unsettled))
	}
	for _, unrecorded := range []struct{ variable, want string }{
		{"PERFORMANCE_COHERE_UNLINTED",
			"no lint record: exit 0; no lint phase record; no finding; its last words: the lint phase never ran"},
		{"PERFORMANCE_COHERE_UNSUMMARIZED",
			"no summary record: exit 0; no lint phase record; no finding; its last words: cohere was killed"},
		// A run whose types bail says why only in its records, and the refusal reads them (#9q210cs).
		{"PERFORMANCE_COHERE_TYPES_BAILED", "no lint record: exit 1; lint notReached: types bailed: 1 type errors; " +
			"first finding a.go:71 not enough arguments in call to CompiledModules; its last words: none"},
	} {
		output, _, problem := read(unrecorded.variable + "=1")
		if want := "Shackler refused to measure it: the cold run at root, round fill, printed " +
			unrecorded.want; problem != want {
			test.Errorf("a run with %s read as %q, want %q:\n%s", unrecorded.variable, problem, want, output)
		}
		// A refusal mid-runs stops the sampler too: its stop file is there once the script has ended.
		if _, statError := os.Stat(filepath.Join(scratch, "cpu.stop")); statError != nil {
			test.Errorf("a run with %s left the sampler without its stop: %v", unrecorded.variable, statError)
		}
	}

	// The modules both trees' runs read: in an integrate job (integrateJobSetting) with a set laid and named in
	// `GOMODCACHE`, as Loom names one, that set with the proxy and the checksum database off, go mod download only
	// confirming each module is there; anywhere else, as on main, a cache of the measurement's own under the scratch,
	// filled from the proxy as Go sets it, an account's `GOMODCACHE` never read, and so in an integrate job with no set
	// named.
	integrateJobScript, integrateJobError := replacedOnce(script, integrateJobLine, integrateJobSetting)
	if integrateJobError != nil {
		test.Fatal(integrateJobError)
	}
	ownCache, laid := filepath.Join(scratch, "gomodcache"), filepath.Join(directory, "laid modules")
	ownSaid := "modules this measurement's own cache at " + ownCache + ", from the proxy"
	for _, modulesCase := range []struct {
		name                                   string
		integrateJob                           bool
		named, cache, proxy, sumDatabase, said string
	}{
		{name: "outside an integrate job with no module cache named, its own cache from the proxy", cache: ownCache,
			said: ownSaid},
		{name: "outside an integrate job, an account's module cache is never read", named: laid, cache: ownCache,
			said: ownSaid},
		{name: "in an integrate job with no module set named, its own cache from the proxy", integrateJob: true,
			cache: ownCache, said: ownSaid},
		{
			name:         "in an integrate job, the module set laid for it read offline",
			integrateJob: true,
			named:        laid,
			cache:        laid,
			proxy:        "off",
			sumDatabase:  "off",
			said:         "modules the box's laid set at " + laid + ", offline",
		},
	} {
		// Not parallel: each case runs the script in the one scratch the cases before it laid, and reads the one
		// record of go mod's calls.
		test.Run(modulesCase.name, func(test *testing.T) {
			if removeError := os.Remove(modules); removeError != nil && !os.IsNotExist(removeError) {
				test.Fatal(removeError)
			}
			extra := []string{"GOPROXY=https://proxy.example.com"}
			if modulesCase.named != "" {
				extra = append(extra, "GOMODCACHE="+modulesCase.named)
			}
			text := script
			if modulesCase.integrateJob {
				text = integrateJobScript
			}
			output, _, problem := readScript(text, extra...)
			if problem != "" {
				test.Fatalf("the script's measurement didn't read: %s\n%s", problem, output)
			}
			want := []string{}
			for _, tree := range []string{"root", "deeafbf4"} {
				for _, asked := range []string{"download", "verify"} {
					want = append(want, asked+" "+tree+" GOMODCACHE="+modulesCase.cache+" GOPROXY="+modulesCase.proxy+
						" GOSUMDB="+modulesCase.sumDatabase)
				}
			}
			if asked := strings.Split(strings.TrimSpace(string(readMaybeMissing(test, modules))), "\n"); !slices.Equal(
				asked, want) {
				test.Errorf("go mod was asked\n%s\nwant\n%s", strings.Join(asked, "\n"), strings.Join(want, "\n"))
			}
			if !strings.Contains(string(output), performanceMarker+modulesCase.said+"\n") {
				test.Errorf("the script didn't say %q:\n%s", modulesCase.said, output)
			}
		})
	}

	// Handed main's binary, which is the one it builds here, the script says so after its build, and the platform it
	// tested on, and stops before any run, as the integrate job reads it (#6ex523f).
	sum := sha256.Sum256([]byte(binaryScript))
	mainBinary := hex.EncodeToString(sum[:])
	ranBefore := len(readMaybeMissing(test, runs))
	same := exec.Command("bash", "-s", "--", commit, reference, "2", "3", "2", fmt.Sprint(performanceWarmRounds),
		mainBinary)
	same.Dir, same.Stdin = test.TempDir(), strings.NewReader(script)
	same.Env = slices.Concat(environment, []string{"HOME=" + home, "settleMost=0"})
	output, sameError := same.CombinedOutput()
	isSame, platform, problem := sameBinaryAsMain(output, commit, mainBinary, sameError)
	if !isSame || platform != "darwin/arm64" || problem != "" || len(readMaybeMissing(test, runs)) != ranBefore {
		test.Errorf("handed main's binary, the script read as the same binary %t on %q (%s), cohere running after "+
			"it %t:\n%s", isSame, platform, problem, len(readMaybeMissing(test, runs)) != ranBefore, output)
	}
}

// toolchainDigestOf is sharedBoxToolchainCheck's digest of the tree at goroot, read here in Go: each regular file's
// sha256 and its path from the root, as sha256sum lists them in byte order, through sha256 again.
func toolchainDigestOf(test *testing.T, goroot string) string {
	test.Helper()
	paths := []string{}
	walkError := filepath.WalkDir(goroot, func(path string, entry fs.DirEntry, pathError error) error {
		if pathError != nil || !entry.Type().IsRegular() {
			return pathError
		}
		relative, relativeError := filepath.Rel(goroot, path)
		paths = append(paths, "./"+filepath.ToSlash(relative))
		return relativeError
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	sort.Strings(paths)
	var listing strings.Builder
	for _, path := range paths {
		contents, readError := os.ReadFile(filepath.Join(goroot, filepath.FromSlash(path)))
		if readError != nil {
			test.Fatal(readError)
		}
		sum := sha256.Sum256(contents)
		listing.WriteString(hex.EncodeToString(sum[:]) + "  " + path + "\n")
	}
	sum := sha256.Sum256([]byte(listing.String()))
	return hex.EncodeToString(sum[:])
}
