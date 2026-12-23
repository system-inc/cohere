package load

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/build"
	"go/version"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/mod/modfile"
	"golang.org/x/tools/go/packages"

	"github.com/system-inc/cohere/internal/go_language/timing"
)

// goState is what the lister asks the go command: the build list, the build context go list reads files under, and
// the go.work in use, if any.
type goState struct {
	modules       []*packages.Module
	context       build.Context
	workspaceFile string
}

// internallyLinkedPieTargets are the targets whose default binary is position independent and that the linker can
// still link without an external linker, as the toolchain's internal/platform.InternalLinkPIESupported names them
// among the targets whose binaries are position independent by default (DefaultPIE).
var internallyLinkedPieTargets = []string{"android/arm64", "darwin/amd64", "darwin/arm64", "windows/386",
	"windows/amd64", "windows/arm64"}

// listerFlags are the flags in `GOFLAGS` that change nothing go list prints of a package the lister reads: the
// build tags, which the build context it asks go for holds, and those that only a build or a download reads, the
// parallelism steward's pool sets among them. `-mod` is among them only as readonly, its default without a vendor
// directory. Any other flag is go list's to answer.
var listerFlags = []string{"tags", "pgo", "trimpath", "buildvcs", "p", "modcacherw"}

// contextTemplate prints the build context go list reads files under, one field a line, every tag list joined by
// commas, which no tag holds.
const contextTemplate = "{{context.GOOS}}\n{{context.GOARCH}}\n{{context.Compiler}}\n{{context.CgoEnabled}}\n" +
	"{{context.GOROOT}}\n{{join context.BuildTags \",\"}}\n{{join context.ToolTags \",\"}}\n" +
	"{{join context.ReleaseTags \",\"}}"

// readGoState reads what the two go commands the lister needs printed in goEnvironment's workspace under its whole
// environment, running them when nothing has yet (FetchListerState), reads the go environment from goEnvironment, as
// go env reports it under that environment, and says why it cannot list from them when it cannot. What the commands
// spend, when this call runs them, is added to collector.
//
// go env was the third command here, asked beside the two with `PWD` set to the workspace, and goEnvironment asks
// with the process's own (askGoEnvironment): of what the lister reads, only `GOWORK` reads the working directory, and
// it names the same go.work either way, spelled through a symbolic link or not, which the lister only opens and
// names in a doubt (#4rpt1jh).
//
// The versions are its first doubt, before the two commands' failures, so a lister whose go command's version
// differs always declines for that, and list can say so as data (goVersionsDiffer) rather than read it back out of
// these words (#10jd42n).
func readGoState(goEnvironment *GoEnvironment, collector *timing.Collector) (goState, string) {
	if differ := goVersionsDiffer(goEnvironment); differ != nil {
		// go/build is cohere-go's, and go list reads files with the toolchain's own copy of it.
		return goState{}, fmt.Sprintf("the go command is %s and cohere-go was built with %s", differ.GoCommand,
			differ.BuiltWith)
	}
	outputs, failures := goEnvironment.listerState.fetch(goEnvironment, collector)
	if doubt := listerStateDoubt(failures); doubt != "" {
		return goState{}, doubt
	}

	if goEnvironment.value("GODEBUG") != "" {
		return goState{}, "GODEBUG is set, and go list reads some of its settings"
	}
	if fips140 := goEnvironment.value("GOFIPS140"); fips140 != "" && fips140 != "off" {
		// A `GOFIPS140` snapshot of the cryptographic module moves the standard library's crypto/internal/fips140
		// imports to a versioned copy.
		return goState{}, fmt.Sprintf("GOFIPS140 is %s", fips140)
	}
	if doubt := listerFlagsOnly(goEnvironment.value("GOFLAGS")); doubt != "" {
		return goState{}, doubt
	}

	context, doubt := readContext(outputs[1])
	if doubt != "" {
		return goState{}, doubt
	}
	modules, doubt := readModules(outputs[0])
	if doubt != "" {
		return goState{}, doubt
	}
	state := goState{modules: modules, context: context}
	if workspaceFile := goEnvironment.value("GOWORK"); workspaceFile != "off" {
		state.workspaceFile = workspaceFile
	}
	return state, ""
}

// goOutput runs go with arguments in workspace, as list runs go list, beside guard's copy of the go.work, with a Go
// cache of the lister's own and no cache program, and returns what it printed.
//
// The cache is the run's kept one when the children guard records name it (Children.ListerGoCache), a folder beside
// the system cache, made when missing and never removed, so go's index of what the build context reads is made once
// across runs and the commands pay nothing to make or remove a cache. It holds that index alone, one entry for each
// toolchain, so it stays small. go's cache is safe for many go commands at once, so every run's lister on the
// machine shares it. A run that keeps no system cache, under `--no-system-cache` or with no root, or whose folder
// cannot be made, runs each command with a temporary cache made for it alone and removed once it ends.
//
// Either way a cache program the environment names never runs: go hands a program its standard error, and anything it
// says there, as Loom's runner's verdict cache says a line on every go command, would read as go list's own doubt and
// turn the lister off for the whole run (#any8xxx). Neither command reads a build go makes: the build list reads no
// cache, and the build context's go list reads only go's index of the unsafe package's directory, made from the files
// alone, so either answers the same under any cache (TestTheListerStateIsTheSameUnderAnyGoCache). A cache program a
// go env file names still runs, since go reads an empty variable as unset and falls back to the file, which the lister
// leaves to go as it leaves every other setting there.
func goOutput(guard *workspaceSumGuard, workspace string, environment []string, arguments []string) ([]byte, error) {
	cache, done, cacheError := listerGoCache(guard.listerGoCache())
	if cacheError != nil {
		return nil, fmt.Errorf("making the go cache go %s runs with: %w", strings.Join(arguments, " "), cacheError)
	}
	defer done()
	command := exec.Command("go", arguments...)
	command.Dir = workspace
	// PWD as in runList, so the directories go prints are spelled as the load spells the workspace. exec keeps the
	// last of a name, so these are the cache go reads.
	command.Env = append(slices.Clone(environment), "GOCACHE="+cache, "GOCACHEPROG=", "PWD="+workspace)
	output, standardError, runError := guard.output(command)
	if runError != nil {
		return nil, fmt.Errorf("%w: %s", runError, strings.TrimSpace(string(standardError)))
	}
	if said := strings.TrimSpace(string(standardError)); said != "" {
		// go list -e says what is wrong on standard error and still exits cleanly, and anything it says is a doubt.
		return nil, errors.New(said)
	}
	return output, nil
}

// listerGoCache is the Go cache a lister's go command runs with, and what to call once it ends: kept, a run's kept
// folder (Children.ListerGoCache), made when missing and left in place; or, when it is empty or cannot be made, a
// temporary one made for the command alone and removed then.
func listerGoCache(kept string) (string, func(), error) {
	if kept != "" && os.MkdirAll(kept, 0o755) == nil {
		return kept, func() { /* The kept cache stays for the next run. */ }, nil
	}
	temporary, makeError := os.MkdirTemp(os.TempDir(), "cohere-lister-go-cache-")
	if makeError != nil {
		return "", nil, makeError
	}
	// Ignored: a cache left behind holds only go's index of a standard package, and the temporary directory is the
	// system's to clear.
	return temporary, func() { _ = os.RemoveAll(temporary) }, nil
}

// listerFlagsOnly is a doubt when `GOFLAGS` holds a flag beyond listerFlags, or a `-mod` other than readonly.
func listerFlagsOnly(goFlags string) string {
	for _, flag := range strings.Fields(goFlags) {
		name, value, _ := strings.Cut(strings.TrimLeft(flag, "-"), "=")
		if slices.Contains(listerFlags, name) || name == "mod" && value == "readonly" {
			continue
		}
		return fmt.Sprintf("GOFLAGS holds %s", flag)
	}
	return ""
}

// readContext is the build context contextTemplate printed, on a target the lister answers for.
func readContext(output []byte) (build.Context, string) {
	lines := strings.Split(strings.TrimSuffix(string(output), "\n"), "\n")
	if len(lines) != 8 {
		return build.Context{}, fmt.Sprintf("go list printed a build context of %d lines", len(lines))
	}
	context := build.Default
	context.GOOS = lines[0]
	context.GOARCH = lines[1]
	context.Compiler = lines[2]
	context.CgoEnabled = lines[3] == "true"
	context.GOROOT = lines[4]
	context.GOPATH = ""
	context.Dir = ""
	context.BuildTags = tagList(lines[5])
	context.ToolTags = tagList(lines[6])
	context.ReleaseTags = tagList(lines[7])
	if context.Compiler != "gc" {
		return build.Context{}, fmt.Sprintf("the compiler is %s", context.Compiler)
	}
	if linksExternally(context.GOOS, context.GOARCH) {
		// The linker needs runtime/cgo there, and with cgo off go list reports every command as an error.
		return build.Context{}, fmt.Sprintf("every command for %s/%s links externally", context.GOOS,
			context.GOARCH)
	}
	if context.GOROOT == "" {
		return build.Context{}, "go list printed no GOROOT"
	}
	return context, ""
}

// linksExternally reports whether every command for the target is linked by an external linker, whatever the flags,
// as the go command's externalLinkingReason decides it for a build whose flags name no build mode, no linking mode
// and no shared linking, the only builds the lister answers (see listerFlags): the targets internal/platform's
// MustLinkExternal names for a program without cgo, and those whose binaries are position independent by default and
// cannot be linked so internally.
func linksExternally(operatingSystem string, architecture string) bool {
	switch operatingSystem {
	case "android":
		if architecture != "arm64" {
			return true
		}
	case "ios":
		if architecture == "arm64" {
			return true
		}
	}
	defaultPie := slices.Contains([]string{"android", "ios", "windows", "darwin"}, operatingSystem)
	return defaultPie && !slices.Contains(internallyLinkedPieTargets, operatingSystem+"/"+architecture)
}

// linkerDependencies are the imports go's linker adds to every command on the target, which go list walks from a
// package main as it walks its imports (the go command's LinkerDeps): runtime everywhere, and math on arm for its
// soft floating point. The rest it adds come from flags the lister does not carry (see listerFlags), or from external
// linking, where readContext doubts.
func linkerDependencies(architecture string) []string {
	if architecture == "arm" {
		return []string{"runtime", "math"}
	}
	return []string{"runtime"}
}

// tagList is the tags a comma-joined line names.
func tagList(line string) []string {
	if line == "" {
		return nil
	}
	return strings.Split(line, ",")
}

// readModules is the build list `go list -m -json all` printed.
func readModules(output []byte) ([]*packages.Module, string) {
	var modules []*packages.Module
	decoder := json.NewDecoder(bytes.NewReader(output))
	for {
		each := &packages.Module{}
		decodeError := decoder.Decode(each)
		if errors.Is(decodeError, io.EOF) {
			return modules, ""
		}
		if decodeError != nil {
			return nil, fmt.Sprintf("reading go list -m's output: %v", decodeError)
		}
		modules = append(modules, each)
	}
}

// readMainModules reads each main module's go.mod and the go.work in use, for what go list would read in them that
// the lister does not carry, and collects every requirement they name.
func (lister *inProcessLister) readMainModules(workspaceFile string) string {
	for _, main := range lister.mainModules {
		if slices.Contains(strings.Split(main.Path, "/"), "vendor") {
			// go's patterns treat a vendor element of a path as a vendored package's.
			return fmt.Sprintf("the main module %s has a vendor element in its path", main.Path)
		}
		if !standardImportPathFree(main.Path) {
			return fmt.Sprintf("the main module %s has a path the standard library could hold", main.Path)
		}
		if main.GoMod == "" || main.Dir == "" {
			return fmt.Sprintf("the main module %s has no go.mod", main.Path)
		}
		contents, readError := os.ReadFile(main.GoMod)
		if readError != nil {
			return fmt.Sprintf("reading %s: %v", main.GoMod, readError)
		}
		parsed, parseError := modfile.Parse(main.GoMod, contents, nil)
		if parseError != nil {
			return fmt.Sprintf("parsing %s: %v", main.GoMod, parseError)
		}
		if parsed.Go == nil || version.Compare("go"+parsed.Go.Version, "go1.17") < 0 {
			// Before go 1.17 a module's graph is not pruned, and the lister checks imports as a pruned graph has them.
			return fmt.Sprintf("%s is for a go before 1.17", main.GoMod)
		}
		if len(parsed.Ignore) > 0 || len(parsed.Godebug) > 0 {
			return fmt.Sprintf("%s has an ignore or a godebug directive", main.GoMod)
		}
		lister.vendorBeside = append(lister.vendorBeside, main.Dir)
		for _, required := range parsed.Require {
			lister.required[required.Mod.Path+"@"+required.Mod.Version] = true
		}
	}
	if workspaceFile == "" {
		return ""
	}
	contents, readError := os.ReadFile(workspaceFile)
	if readError != nil {
		return fmt.Sprintf("reading %s: %v", workspaceFile, readError)
	}
	parsed, parseError := modfile.ParseWork(workspaceFile, contents, nil)
	if parseError != nil {
		return fmt.Sprintf("parsing %s: %v", workspaceFile, parseError)
	}
	if len(parsed.Godebug) > 0 {
		return fmt.Sprintf("%s has a godebug directive", workspaceFile)
	}
	lister.vendorBeside = append(lister.vendorBeside, filepath.Dir(workspaceFile))
	return ""
}

// holdsVendorDirectory reports whether directory holds a vendor directory, through a link too. go lists from one alone
// and passes over a file of the name (go1.27.4's cmd/go/internal/modload/init.go:1623).
func holdsVendorDirectory(directory string) bool {
	information, statError := os.Stat(filepath.Join(directory, "vendor"))
	return statError == nil && information.IsDir()
}

// vendorDoubt is a doubt when a vendor directory is in one of vendorBeside, asked as the listing starts, once what it
// may be kept under is read (listBehind): one made between the two would be in the fingerprint and not in the listing
// (#ybe1md5).
func (lister *inProcessLister) vendorDoubt() string {
	for _, directory := range lister.vendorBeside {
		if holdsVendorDirectory(directory) {
			return fmt.Sprintf("%s has a vendor directory", directory)
		}
	}
	return ""
}

// standardImportPathFree reports whether no package of the module at modulePath could be taken for a standard one,
// as one whose path's first element has no dot could.
func standardImportPathFree(modulePath string) bool {
	return !standardImportPath(modulePath)
}
