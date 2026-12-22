// Package notices writes cohere's third-party notices: `NOTICE`, which carries the TypeScript compiler's
// Apache-2.0 notice, and THIRD_PARTY_NOTICES.md, which credits every other project cohere is built on
// with its license in full.
//
// Both are generated, never edited by hand, because a hand-kept list drifts the moment a dependency
// moves, and a stale notice is a license obligation quietly unmet. The Go modules come from the build
// graph of ./command/cohere on every release target, which is what actually ships, rather than from
// go.mod, which lists modules only tests use and misses ones that arrive through the vendored compiler's
// own go.mod. The projects whose code was ported into cohere's own source can't be read from any graph,
// so they are a curated list (upstreams.go) with each license text kept beside it, taken at the version
// that was ported.
//
// Regenerate with:
//
//	go run ./internal/release/tools/notices
package notices

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/format/native"
	"github.com/system-inc/cohere/internal/release/packaging"
	"github.com/system-inc/cohere/internal/testing/listed_directories"
)

// NoticeFileName and ThirdPartyNoticesFileName are written at the module root and shipped in every
// package beside the two license texts.
const (
	NoticeFileName            = release.NoticeFileName
	ThirdPartyNoticesFileName = release.ThirdPartyNoticesFileName
)

// mainModule is cohere itself, which credits no one by being linked.
const mainModule = "github.com/system-inc/cohere"

// isCohere reports whether a module is cohere's own: the main module, or one beside it in the repository
// under its path, as static_single_assignment is, a module of its own so another repository can import it.
func isCohere(path string) bool {
	return path == mainModule || strings.HasPrefix(path, mainModule+"/")
}

// compilerModulePrefix is the vendored TypeScript compiler and the shim modules over it. The compiler is
// credited in `NOTICE` and its own entry, and the shims are cohere's generated code.
const compilerModulePrefix = "github.com/microsoft/TypeScript/"

// licenseTexts are the curated upstreams' license texts, one file each, named in upstreams.go.
//
//go:embed licenses
var licenseTexts embed.FS

// Module is a Go module compiled into cohere, or required by it for tests and tools only.
type Module struct {
	Path      string
	Version   string
	Directory string

	// Targets are the release targets that link it, empty when that is every one or when nothing does.
	Targets []string
}

// Files are the two generated files, by the name each is written under.
type Files map[string][]byte

// Generate renders both files for the module at moduleDirectory. Its go children run in this process's
// environment, network and all, so a module the cache lacks is downloaded and credited.
func Generate(moduleDirectory string) (Files, error) {
	return generate(moduleDirectory, os.Environ())
}

// generate is Generate with its go children run in environment, which a test sets to keep them off the
// network.
func generate(moduleDirectory string, environment []string) (Files, error) {
	compiled, compiledModulesError := CompiledModules(moduleDirectory, environment)
	if compiledModulesError != nil {
		return nil, compiledModulesError
	}
	repositoryOnly, repositoryOnlyModulesError := repositoryOnlyModules(moduleDirectory, compiled, environment)
	if repositoryOnlyModulesError != nil {
		return nil, repositoryOnlyModulesError
	}
	swiftPins, readSwiftPinsError := readSwiftPins(moduleDirectory)
	if readSwiftPinsError != nil {
		return nil, readSwiftPinsError
	}

	notice, renderNoticeError := renderNotice(moduleDirectory)
	if renderNoticeError != nil {
		return nil, renderNoticeError
	}
	thirdParty, renderThirdPartyNoticesError := renderThirdPartyNotices(
		moduleDirectory,
		compiled,
		repositoryOnly,
		swiftPins,
	)
	if renderThirdPartyNoticesError != nil {
		return nil, renderThirdPartyNoticesError
	}
	// In the standard format, as the format check at cohere's root reads it (#4wjhppw). `NOTICE` is plain text, which
	// the formatter does not read.
	thirdParty, formatStandardError := native.FormatStandard(ThirdPartyNoticesFileName, thirdParty)
	if formatStandardError != nil {
		return nil, formatStandardError
	}
	return Files{NoticeFileName: notice, ThirdPartyNoticesFileName: thirdParty}, nil
}

// CompiledModules are the third-party Go modules in cohere's build graph, on any release target.
//
// Every target, because the graph differs by platform: golang.org/x/sys carries different files for
// Windows, and a module only one platform links would otherwise ship there uncredited. go list runs in
// environment, with the target's added.
func CompiledModules(moduleDirectory string, environment []string) ([]Module, error) {
	byPath := map[string]Module{}
	for _, target := range release.Targets {
		// The files, then the ones the constraints leave out, each joined by a zero byte, which no file name holds,
		// since a tab between them would make the fields that follow uncountable.
		//
		// go changes into moduleDirectory itself, by -C, rather than being started there: starting a process in a
		// directory stats it first, and a test's log of that stat keys its cached result on the module root, which
		// moves whenever any entry is added there (#z15hs2d).
		command := exec.Command("go", "-C", moduleDirectory, "list", "-deps", "-f",
			"{{.Dir}}\t{{join .GoFiles \"\\x00\"}}\t{{join .IgnoredGoFiles \"\\x00\"}}\t"+
				"{{with .Module}}{{.Path}}\t{{.Version}}\t{{.Dir}}{{end}}",
			release.ReleasePackage)
		command.Env = append(
			slices.Clip(environment),
			"GOOS="+target.GoOperatingSystem,
			"GOARCH="+target.GoArchitecture,
			"CGO_ENABLED=0",
		)
		var standardError bytes.Buffer
		command.Stderr = &standardError
		output, outputError := command.Output()
		if outputError != nil {
			return nil, fmt.Errorf(
				"listing cohere's build graph for %s: %w\n%s",
				target,
				outputError,
				standardError.String(),
			)
		}
		var listed []listed_directories.Package
		for line := range strings.SplitSeq(strings.TrimSpace(string(output)), "\n") {
			packageFields := strings.Split(line, "\t")
			if len(packageFields) > 2 {
				listed = append(listed, listed_directories.Package{
					Directory: packageFields[0],
					// A package with no Go file names none, and an empty name would open the directory itself.
					Files: strings.FieldsFunc(packageFields[1], func(character rune) bool { return character == 0 }),
					// Its tests' are left out, since no test file is in the build graph whichever way its
					// constraint reads.
					IgnoredFiles: listed_directories.WithoutTestFiles(
						strings.FieldsFunc(packageFields[2], func(character rune) bool { return character == 0 }),
					),
				})
			}
			// The package's own directory, files and ignored files, then its module's path, version and directory.
			if len(packageFields) != 6 {
				continue
			}
			fields := packageFields[3:]
			if isCohere(fields[0]) || strings.HasPrefix(fields[0], compilerModulePrefix) {
				continue
			}
			module := byPath[fields[0]]
			module.Path, module.Version, module.Directory = fields[0], fields[1], fields[2]
			if !slices.Contains(module.Targets, target.String()) {
				module.Targets = append(module.Targets, target.String())
			}
			byPath[fields[0]] = module
		}
		// What go list read, read again in this process, so the test that holds the committed notices current has
		// its result keyed on it (#cmpsz8p): each package's Go files, opened, since the modules it imports are
		// judged from their import lines and nothing here opens them, so a package of ours that starts importing a
		// module moves the key; the files its constraints leave out on this target, opened, so one flipped in place
		// to built moves it too; and each package's directory, stated, so a file added or removed moves it while an
		// edit to a test file there does not (#pp8rm6e).
		listed_directories.Open(moduleDirectory, []string{release.ReleasePackage}, listed)
	}
	for path, module := range byPath {
		if len(module.Targets) == len(release.Targets) {
			module.Targets = nil
			byPath[path] = module
		}
	}
	return sortedModules(byPath), nil
}

// repositoryOnlyModules are the modules go.mod requires that no release target compiles in: the ones
// only tests and tools use. They ship in no package, and are credited because the repository holds code
// that imports them. go runs in environment.
func repositoryOnlyModules(moduleDirectory string, compiled []Module, environment []string) ([]Module, error) {
	// By -C, as CompiledModules runs go, so the module root is never statted in this process.
	command := exec.Command("go", "-C", moduleDirectory, "mod", "edit", "-json")
	command.Env = environment
	output, outputError := command.Output()
	if outputError != nil {
		return nil, fmt.Errorf("reading go.mod: %w", outputError)
	}
	var goMod struct {
		Require []struct{ Path, Version string }
	}
	if decodeError := json.Unmarshal(output, &goMod); decodeError != nil {
		return nil, fmt.Errorf("reading go.mod: %w", decodeError)
	}

	byPath := map[string]Module{}
	for _, requirement := range goMod.Require {
		isCompiled := slices.ContainsFunc(compiled, func(module Module) bool { return module.Path == requirement.Path })
		if isCompiled || isCohere(requirement.Path) || strings.HasPrefix(requirement.Path, compilerModulePrefix) {
			continue
		}
		directory, directoryError := moduleSourceDirectory(
			moduleDirectory, requirement.Path, requirement.Version, environment)
		if directoryError != nil {
			return nil, directoryError
		}
		byPath[requirement.Path] = Module{
			Path:      requirement.Path,
			Version:   requirement.Version,
			Directory: directory,
		}
	}
	return sortedModules(byPath), nil
}

// moduleSourceDirectory is the module cache's directory of the module at path and version, one go.mod requires. The
// cache is asked for the directory first, which go answers from an unpacked module alone. `go mod download` wants the
// module's zip as well, and takes a lock to fetch it, so on a cache that is read-only and keeps no zips, as a Loom
// box's is, it fails for a module that is right there. It runs only for a module the cache doesn't hold.
func moduleSourceDirectory(moduleDirectory string, path string, version string, environment []string) (string, error) {
	// Outside the workspace, whose other modules can raise the version, so go.mod alone picks it.
	list := exec.Command("go", "-C", moduleDirectory, "list", "-m", "-f", "{{.Version}} {{.Dir}}", path)
	list.Env = append(slices.Clone(environment), "GOWORK=off")
	// A failure here is no answer rather than an error: the download below says what is wrong, naming the module.
	if held, listError := list.Output(); listError == nil {
		if directory, isVersion := strings.CutPrefix(strings.TrimSpace(string(held)), version+" "); isVersion {
			return directory, nil
		}
	}

	download := exec.Command("go", "-C", moduleDirectory, "mod", "download", "-json", path+"@"+version)
	download.Env = environment
	var standardError bytes.Buffer
	download.Stderr = &standardError
	output, outputError := download.Output()
	// A module go could not find exits 1 and says why in its record's Error, on standard output, as
	// "module lookup disabled by GOPROXY=off" for one the cache lacks while the network is refused.
	var downloaded struct {
		Directory string `json:"Dir"`
		Error     string
	}
	decodeError := json.Unmarshal(output, &downloaded)
	if outputError != nil {
		return "", fmt.Errorf("finding %s@%s to read its license: %w\n%s", path, version, outputError,
			strings.TrimSpace(downloaded.Error+"\n"+standardError.String()))
	}
	return downloaded.Directory, decodeError
}

func sortedModules(byPath map[string]Module) []Module {
	modules := make([]Module, 0, len(byPath))
	for _, module := range byPath {
		modules = append(modules, module)
	}
	slices.SortFunc(modules, func(left Module, right Module) int { return strings.Compare(left.Path, right.Path) })
	return modules
}

// moduleLicenseFileNames are the names a Go module's license is found under, in the order they are tried. The last
// is for a module licensed as cohere is, MIT or Apache-2.0 at the user's option, which ships each text in a file of
// its own, as github.com/system-inc/steward-go does: its MIT text is the one credited.
var moduleLicenseFileNames = []string{"LICENSE", "LICENSE.md", "LICENSE.txt", "LICENCE", "COPYING", "LICENSE-MIT"}

// readModuleLicense reads a module's license from its directory, refusing one that has none: a module
// with no license file can't be credited, and that is a question for a person, not something to skip.
func readModuleLicense(module Module) (string, error) {
	for _, name := range moduleLicenseFileNames {
		contents, readError := os.ReadFile(filepath.Join(module.Directory, name))
		if readError == nil {
			return string(contents), nil
		}
	}
	return "", fmt.Errorf(
		"%s@%s has no license file in %s (looked for %s)",
		module.Path,
		module.Version,
		module.Directory,
		strings.Join(moduleLicenseFileNames, ", "),
	)
}

// moduleThirdPartyFileNames are the names a Go module ships its own credit for code it includes under,
// beside its license: the spellings the module cache holds at a module's root, honnef.co/go/tools'
// `LICENSE-THIRD-PARTY` and github.com/mholt/acmez's `THIRD-PARTY`.
var moduleThirdPartyFileNames = []string{"LICENSE-THIRD-PARTY", "THIRD-PARTY"}

// readModuleThirdPartyCredit reads a module's own credit for the code it includes, and the name it was
// found under. A module that ships none returns an empty name, since most don't.
func readModuleThirdPartyCredit(module Module) (name string, contents string, readError error) {
	for _, fileName := range moduleThirdPartyFileNames {
		fileContents, fileError := os.ReadFile(filepath.Join(module.Directory, fileName))
		if errors.Is(fileError, fs.ErrNotExist) {
			continue
		}
		if fileError != nil {
			return "", "", fmt.Errorf("reading %s@%s's %s: %w", module.Path, module.Version, fileName, fileError)
		}
		return fileName, string(fileContents), nil
	}
	return "", "", nil
}

// swiftPin is one package cohere-swift resolves, from swift_language/Package.resolved.
type swiftPin struct {
	Identity string
	Location string
	Version  string
}

func readSwiftPins(moduleDirectory string) ([]swiftPin, error) {
	contents, readError := os.ReadFile(filepath.Join(moduleDirectory, "swift_language", "Package.resolved"))
	if readError != nil {
		return nil, fmt.Errorf("reading cohere-swift's resolved packages: %w", readError)
	}
	var resolved struct {
		Pins []struct {
			Identity string
			Location string
			State    struct{ Version, Revision string }
		}
	}
	if decodeError := json.Unmarshal(contents, &resolved); decodeError != nil {
		return nil, fmt.Errorf("reading swift_language/Package.resolved: %w", decodeError)
	}
	pins := make([]swiftPin, 0, len(resolved.Pins))
	for _, pin := range resolved.Pins {
		version := pin.State.Version
		if version == "" {
			version = pin.State.Revision
		}
		pins = append(
			pins,
			swiftPin{Identity: pin.Identity, Location: strings.TrimSuffix(pin.Location, ".git"), Version: version},
		)
	}
	slices.SortFunc(
		pins,
		func(left swiftPin, right swiftPin) int { return strings.Compare(left.Identity, right.Identity) },
	)
	return pins, nil
}
