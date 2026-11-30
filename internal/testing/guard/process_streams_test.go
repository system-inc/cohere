package guard

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// processStreams are what every run in the process shares, by the import path that declares them: the process's own
// standard streams, the files os holds and the buffered pair package streams writes through over them; the writes of
// the process's environment; and the ways to start a child outside exec.Cmd, which takes no Env or Dir a guard can
// see.
var processStreams = map[string][]string{
	"os": {"Stdin", "Stdout", "Stderr", "Setenv", "Unsetenv", "Clearenv", "StartProcess"},
	"github.com/system-inc/cohere/internal/command_line/streams": {"Output", "Errors"},
	"syscall": {"Setenv", "Unsetenv", "Clearenv", "Exec", "ForkExec", "StartProcess"},
}

// processEnvironmentReads are the reads of the process's own environment, by the import path that declares them, and
// the answers taken from it: the user's cache and home directories and the temporary directory.
var processEnvironmentReads = map[string][]string{
	"os":      {"Getenv", "LookupEnv", "Environ", "ExpandEnv", "UserCacheDir", "UserHomeDir", "TempDir"},
	"syscall": {"Getenv", "Environ"},
}

// landingFive is why most of processEnvironmentReadsLeft still reads the process's environment: landing 5 of #5e6zvke
// moves them onto the run's environment (cohereInvocation.environment), the COHERE_TEST_* instruments, the project's
// kind and label and the Swift binary the caller names among them.
const landingFive = "landing 5 of #5e6zvke moves it onto the run's environment"

// processEnvironmentReadsLeft is each read of the process's environment command/cohere still makes beneath main, as
// `path: function: what`, once each however many times the function makes it, and why. The guard fails on a read
// not named and on a name no read stands at.
var processEnvironmentReadsLeft = map[string]string{
	"command/cohere/combined_footer.go: handSummaryToRoot: os.Getenv": landingFive,
	"command/cohere/early_format.go: startEarlyFormat: os.Getenv":     landingFive,
	"command/cohere/go_language.go: runGoProject: os.Getenv":          landingFive,
	"command/cohere/human_output.go: styleFor: os.LookupEnv":          landingFive,
	"command/cohere/json_output.go: writeFailedRunSummary: os.Getenv": landingFive,
	"command/cohere/main.go: run: os.Getenv":                          landingFive,
	"command/cohere/main.go: run: os.LookupEnv":                       landingFive,
	"command/cohere/memory.go: package level: os.LookupEnv": "the memory policy is the process's, decided once at " +
		"initialization from the machine, so every run shares it",
	"command/cohere/open.go: finishOpen: os.Getenv":                     landingFive,
	"command/cohere/output_mode.go: writeRunEnd: os.Getenv":             landingFive,
	"command/cohere/projects.go: lintsLocatedProject: os.Getenv":        landingFive,
	"command/cohere/projects.go: namedDirectoryHoldsSeveral: os.Getenv": landingFive,
	"command/cohere/projects.go: runProjects: os.Getenv":                landingFive,
	"command/cohere/run_cache.go: beginRunCacheSession: os.Getenv":      landingFive,
	"command/cohere/run_cache.go: runCacheEligible: os.Getenv":          landingFive,
	"command/cohere/run_cache.go: startRunCacheClock: os.Getenv":        landingFive,
	"command/cohere/swift_binary.go: resolveSwiftBinary: os.Getenv":     landingFive,
	"command/cohere/swift_binary.go: runSwiftProject: os.Getenv":        landingFive,
	"command/cohere/swift_run_cache.go: beginSwiftRunCache: os.Getenv":  landingFive,
	"command/cohere/swift_toolchain.go: resolvedSwiftBinary: os.Getenv": landingFive,
	"command/cohere/type_check.go: startTypeCheck: os.Getenv":           landingFive,
}

// childStarters are the functions of os/exec that make a child, which a run must hand its own environment and
// directory.
var childStarters = []string{"Command", "CommandContext"}

// A run's streams are its own (#5e6zvke): command/cohere prints through the run's streams (runStreams), and the run
// cache's tee records a run by pointing the run's own file variables at its pipes, so two runs in one process never
// write into each other's recording. One write to the process's stream from beneath main writes around the run's
// recording, and one swap of os.Stdout or os.Stderr swaps every run's. A run's environment is its own the same way
// (cohereInvocation.environment): it publishes the Swift resolution and takes the verdict descriptor's variable out of
// its own copy, which every child it starts is given, so a write of the process's environment would reach every
// run's, and a child given none, or started where the process stands rather than where the run does, would escape it.
//
// This reads every Go file of command/cohere that is not a test and names, by path and line, each use outside func
// main of what processStreams names, under whatever name the file imports the package by, a reference as much as a
// call. main hands the process's streams and environment to the run it starts, and the process's streams to the
// cohere-go child mode, and nothing else may name them. A dot import of one of those packages is named too. So is
// each child exec.Command or exec.CommandContext makes that the function making it does not hold in a variable and
// give an Env and a Dir.
//
// A read of the process's environment (processEnvironmentReads) is named apart, and each must be one
// processEnvironmentReadsLeft names, until landing 5 of #5e6zvke moves them onto the run's.
func TestCoheresRunUsesNoProcessStream(test *testing.T) {
	test.Parallel()
	root, absolutePathError := filepath.Abs(filepath.Join("..", "..", ".."))
	if absolutePathError != nil {
		test.Fatal(absolutePathError)
	}
	reading, readError := readProcessStreamUses(root, "command/cohere")
	if readError != nil {
		test.Fatal(readError)
	}
	// A walk that read too few files, or missed main, would pass over code nobody read.
	if reading.read < 100 {
		test.Fatalf("read %d Go files in command/cohere, too few to be the command", reading.read)
	}
	if reading.inMain == 0 {
		test.Fatal("command/cohere's func main names no process stream the walk could see, so it did not read main")
	}
	if len(reading.uses) > 0 {
		test.Errorf(
			"%d uses of the process's own streams or environment beneath cohere's func main, which write around the "+
				"run's recording or reach every run's: print through the run's streams (invocation.streams), write "+
				"the run's environment (invocation.setEnvironment), and start a child through exec.Cmd with the run's "+
				"environment and directory (invocation.childEnvironment, invocation.workingDirectory):\n  %s",
			len(reading.uses),
			strings.Join(reading.uses, "\n  "),
		)
	}
	for _, read := range reading.environmentReads {
		if _, isLeft := processEnvironmentReadsLeft[read]; !isLeft {
			test.Errorf("%s reads the process's environment, which a run in process must not: read the run's "+
				"(invocation.environmentValue), or name it in processEnvironmentReadsLeft for landing 5", read)
		}
	}
	for read := range processEnvironmentReadsLeft {
		if !slices.Contains(reading.environmentReads, read) {
			test.Errorf("processEnvironmentReadsLeft names %s, which no longer reads the process's environment", read)
		}
	}
}

// The guard names each use of the process's streams and each write of its environment outside main, under any name
// its package is imported by, and each child not given an Env and a Dir, and counts each read of the environment
// apart, and leaves main's own, a method named main, the run's own streams and test files alone.
func TestTheStreamGuardTellsTheProcessStreamsFromARunsOwn(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeFixture(test, root, "command/tool/main.go", `package main

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"

	output "github.com/system-inc/cohere/internal/command_line/streams"
)

type runStreams struct{ errors *os.File }

var active = runStreams{}

func main() {
	active = runStreams{errors: os.Stderr}
	os.Exit(output.Finish(run(os.Stdin, os.Stdout)))
}

func (runStreams) main() {
	fmt.Fprintln(os.Stdout, "a method named main") // want
}

func run(input *os.File, standardOutput *os.File) int {
	fmt.Fprintln(active.errors, "the run's own")
	fmt.Fprintln(output.Errors, "the process's") // want
	writer := output.Output // want
	_, _ = input, standardOutput
	_ = writer
	os.Setenv("NAME", "the process's") // want
	_ = syscall.Setenv("NAME", "the process's") // want
	_ = os.Getenv("NAME")
	_, _ = syscall.Getenv("NAME")
	held := exec.Command("held")
	held.Env, held.Dir = []string{}, "/"
	noDirectory := exec.Command("no directory") // want
	noDirectory.Env = []string{}
	_ = exec.Command("not held").Run() // want
	return 0
}

var home, _ = os.UserHomeDir()
`)
	writeFixture(test, root, "command/tool/other.go", `package main

import . "os"

var _ = Getpid
`)
	writeFixture(test, root, "command/tool/main_test.go", `package main

import "os"

var _ = os.Stdout
`)
	reading, readError := readProcessStreamUses(root, "command/tool")
	if readError != nil {
		test.Fatal(readError)
	}
	want := []string{
		"command/tool/main.go:22: os.Stdout",
		"command/tool/main.go:27: streams.Errors",
		"command/tool/main.go:28: streams.Output",
		"command/tool/main.go:31: os.Setenv",
		"command/tool/main.go:32: syscall.Setenv",
		"command/tool/main.go:37: a child given no Dir",
		"command/tool/main.go:39: a child not held, so given no Env or Dir",
		"command/tool/other.go:3: a dot import of os",
	}
	if strings.Join(reading.uses, "\n") != strings.Join(want, "\n") || reading.read != 2 || reading.inMain != 3 {
		test.Errorf("read %d files, %d uses in main, and found\n  %s\nwant 2 files, 3 in main and\n  %s", reading.read,
			reading.inMain, strings.Join(reading.uses, "\n  "), strings.Join(want, "\n  "))
	}
	wantReads := []string{
		"command/tool/main.go: package level: os.UserHomeDir",
		"command/tool/main.go: run: os.Getenv",
		"command/tool/main.go: run: syscall.Getenv",
	}
	if strings.Join(reading.environmentReads, "\n") != strings.Join(wantReads, "\n") {
		test.Errorf("found the environment reads\n  %s\nwant\n  %s", strings.Join(reading.environmentReads, "\n  "),
			strings.Join(wantReads, "\n  "))
	}
}

// processStreamReading is what readProcessStreamUses found: each use outside main as `path:line: what`, sorted, how
// many stand in main, how many files it read, and each read of the process's environment outside main as
// `path: function: what`, sorted, once each.
type processStreamReading struct {
	uses             []string
	inMain           int
	read             int
	environmentReads []string
}

// readProcessStreamUses reads every Go file in directory, relative to root, that is not a test, for the process
// streams processStreams names.
func readProcessStreamUses(root string, directory string) (processStreamReading, error) {
	reading := processStreamReading{}
	paths, globError := filepath.Glob(filepath.Join(root, filepath.FromSlash(directory), "*.go"))
	if globError != nil {
		return reading, globError
	}
	files := token.NewFileSet()
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		parsed, parseError := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
		if parseError != nil {
			return reading, parseError
		}
		reading.read++
		relative := directory + "/" + filepath.Base(path)
		// The local name each package of processStreams goes by in this file.
		streamPackages := map[string]string{}
		for _, spec := range parsed.Imports {
			importPath, unquoteError := strconv.Unquote(spec.Path.Value)
			if unquoteError != nil {
				return reading, fmt.Errorf("reading an import path in %s: %w", relative, unquoteError)
			}
			_, isStreamPackage := processStreams[importPath]
			_, isReadPackage := processEnvironmentReads[importPath]
			if !isStreamPackage && !isReadPackage && importPath != "os/exec" {
				continue
			}
			name := filepath.Base(importPath)
			if spec.Name != nil {
				name = spec.Name.Name
			}
			if name == "." {
				reading.uses = append(reading.uses, fmt.Sprintf("%s:%d: a dot import of %s", relative,
					files.Position(spec.Pos()).Line, importPath))
				continue
			}
			streamPackages[name] = importPath
		}
		for _, declaration := range parsed.Decls {
			function, isFunction := declaration.(*ast.FuncDecl)
			inMain := isFunction && function.Recv == nil && function.Name.Name == "main"
			where := "package level"
			if isFunction {
				where = function.Name.Name
			}
			ast.Inspect(declaration, func(node ast.Node) bool {
				selector, isSelector := node.(*ast.SelectorExpr)
				if !isSelector {
					return true
				}
				owner, isIdentifier := selector.X.(*ast.Ident)
				if !isIdentifier {
					return true
				}
				importPath, isNamedPackage := streamPackages[owner.Name]
				if !isNamedPackage {
					return true
				}
				what := filepath.Base(importPath) + "." + selector.Sel.Name
				switch {
				case slices.Contains(processEnvironmentReads[importPath], selector.Sel.Name) && !inMain:
					read := fmt.Sprintf("%s: %s: %s", relative, where, what)
					if !slices.Contains(reading.environmentReads, read) {
						reading.environmentReads = append(reading.environmentReads, read)
					}
				case !slices.Contains(processStreams[importPath], selector.Sel.Name):
				case inMain:
					reading.inMain++
				default:
					reading.uses = append(reading.uses, fmt.Sprintf("%s:%d: %s", relative,
						files.Position(selector.Pos()).Line, what))
				}
				return true
			})
			if isFunction && function.Body != nil {
				reading.uses = append(reading.uses, childrenWithoutTheRunsPlace(files, function.Body, streamPackages,
					relative)...)
			}
		}
	}
	sort.Strings(reading.uses)
	sort.SliceStable(reading.uses, func(first int, second int) bool {
		return processExitLess(reading.uses[first], reading.uses[second])
	})
	sort.Strings(reading.environmentReads)
	return reading, nil
}

// childrenWithoutTheRunsPlace is each child body makes with one of childStarters that it does not hold in a variable
// whose Env and Dir it sets, as `relative:line: what`. A child given no Env starts with the process's environment, and
// one given no Dir starts where the process stands, neither of them the run's.
func childrenWithoutTheRunsPlace(
	files *token.FileSet,
	body *ast.BlockStmt,
	packages map[string]string,
	relative string,
) []string {
	isStarter := func(expression ast.Expr) bool {
		call, isCall := expression.(*ast.CallExpr)
		if !isCall {
			return false
		}
		selector, isSelector := call.Fun.(*ast.SelectorExpr)
		if !isSelector {
			return false
		}
		owner, isIdentifier := selector.X.(*ast.Ident)
		return isIdentifier && packages[owner.Name] == "os/exec" && slices.Contains(childStarters, selector.Sel.Name)
	}
	held := map[ast.Expr]string{}
	given := map[string]map[string]bool{}
	ast.Inspect(body, func(node ast.Node) bool {
		assignment, isAssignment := node.(*ast.AssignStmt)
		if !isAssignment {
			return true
		}
		for index, written := range assignment.Lhs {
			if len(assignment.Rhs) == len(assignment.Lhs) && isStarter(assignment.Rhs[index]) {
				if name, isName := written.(*ast.Ident); isName {
					held[assignment.Rhs[index]] = name.Name
				}
			}
			selector, isSelector := written.(*ast.SelectorExpr)
			if !isSelector {
				continue
			}
			if owner, isName := selector.X.(*ast.Ident); isName {
				if given[owner.Name] == nil {
					given[owner.Name] = map[string]bool{}
				}
				given[owner.Name][selector.Sel.Name] = true
			}
		}
		return true
	})
	var missing []string
	ast.Inspect(body, func(node ast.Node) bool {
		expression, isExpression := node.(ast.Expr)
		if !isExpression || !isStarter(expression) {
			return true
		}
		line := files.Position(expression.Pos()).Line
		name, isHeld := held[expression]
		switch {
		case !isHeld:
			missing = append(missing, fmt.Sprintf("%s:%d: a child not held, so given no Env or Dir", relative, line))
		case !given[name]["Env"] && !given[name]["Dir"]:
			missing = append(missing, fmt.Sprintf("%s:%d: a child given no Env or Dir", relative, line))
		case !given[name]["Env"]:
			missing = append(missing, fmt.Sprintf("%s:%d: a child given no Env", relative, line))
		case !given[name]["Dir"]:
			missing = append(missing, fmt.Sprintf("%s:%d: a child given no Dir", relative, line))
		}
		return true
	})
	return missing
}

// processStreamHolders is each package-level variable of ours, in a package cohere's run reaches, whose initializer
// names one of the process's own standard streams, by `directory.name`, and why a run may reach it, since every run in
// the process would share what it holds.
var processStreamHolders = map[string]string{
	"internal/command_line/streams.Output": "the process's buffered stdout for cohere-dev and cohere-dispatch, which " +
		"TestCoheresRunUsesNoProcessStream keeps command/cohere from naming",
	"internal/command_line/streams.Errors": "the process's buffered stderr for cohere-dev and cohere-dispatch, which " +
		"TestCoheresRunUsesNoProcessStream keeps command/cohere from naming",
	"internal/release/dispatch.Report": "cohere-dispatch's progress on the process's stderr: a cohere run makes its " +
		"own (dispatch.NewProgressOver) and hands it to ResolveSwiftBinary, and reaches no use of this one, which " +
		"TestCoheresRunReachesNoHolderLeftToAnotherCommand checks",
}

// processStreamHoldersLeftToOthers are the holders of processStreamHolders that a cohere run may not reach at all,
// since another command owns them, each as `directory.name`.
var processStreamHoldersLeftToOthers = []string{"internal/release/dispatch.Report"}

// A holder another command owns is one a cohere run must never reach, or the run writes on the process's stderr
// through it (#5e6zvke). For each of processStreamHoldersLeftToOthers this finds what in the holder's package reaches
// it: each function, method and package-level variable that names it, or names one of those, until nothing more does.
// It reads names, not types, so it errs toward reaching: a name shadowed by a local still counts, and a method counts
// under its name on any receiver. Then it reads every package of ours command/cohere imports, as the exit guard
// does, and names each reference from outside the holder's package to the holder or to anything that reaches it,
// a call or a value alike, and each call of a method by a name that reaches it, in a file that imports the package.
// An interface or a function handed into the package from outside could still reach it, which a reading of names
// cannot follow; nothing of command/cohere's hands dispatch either.
func TestCoheresRunReachesNoHolderLeftToAnotherCommand(test *testing.T) {
	test.Parallel()
	root, absolutePathError := filepath.Abs(filepath.Join("..", "..", ".."))
	if absolutePathError != nil {
		test.Fatal(absolutePathError)
	}
	for _, holder := range processStreamHoldersLeftToOthers {
		if _, isHolder := processStreamHolders[holder]; !isHolder {
			test.Errorf("processStreamHoldersLeftToOthers names %s, which processStreamHolders does not", holder)
		}
		reaches, packages, readError := readHolderReaches(root, "command/cohere", childRoot, holder)
		if readError != nil {
			test.Fatal(readError)
		}
		if packages < 90 {
			test.Fatalf("the walk from command/cohere reached %d packages of ours, too few to be what cohere imports",
				packages)
		}
		for _, reach := range reaches {
			test.Errorf("%s, which another command owns, is reached from cohere's run: %s", holder, reach)
		}
	}
}

// The reach guard follows what reaches a holder through its package, a function, a method and a variable holding a
// function, and names a reference to any of them from the command, and leaves what reaches it not alone.
func TestTheReachGuardFollowsAHolderThroughItsPackage(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeFixture(test, root, "command/tool/main.go", `package main

import loud "github.com/system-inc/cohere/internal/progress"

var held = loud.Wrapped

func main() {
	loud.Quiet()
	loud.Wraps() // want
	var speaker loud.Speaker
	speaker.Shout() // want
	_ = held // want, at its declaration
}
`)
	writeFixture(test, root, "internal/progress/progress.go", `package progress

import "os"

var Report = os.Stderr

func Loud() { _, _ = Report.WriteString("") }

func Wraps() { Loud() }

var Wrapped = Wraps

func quiet() {}

func Quiet() { quiet() }

type Speaker struct{}

func (Speaker) Shout() { Wraps() }
`)
	reaches, packages, readError := readHolderReaches(
		root,
		"command/tool",
		"internal/child",
		"internal/progress.Report",
	)
	if readError != nil {
		test.Fatal(readError)
	}
	want := []string{
		"command/tool/main.go:5: progress.Wrapped",
		"command/tool/main.go:9: progress.Wraps",
		"command/tool/main.go:11: a method named Shout",
	}
	if strings.Join(reaches, "\n") != strings.Join(want, "\n") || packages != 2 {
		test.Errorf("read %d packages and found\n  %s\nwant 2 packages and\n  %s", packages,
			strings.Join(reaches, "\n  "), strings.Join(want, "\n  "))
	}
}

// readHolderReaches is each reference, as `path:line: what`, sorted, from a package of ours mainDirectory imports,
// never descending into child, outside holder's own package, to holder (`directory.name`) or to anything in that
// package that reaches it (holderReachersOf), and how many packages it read.
func readHolderReaches(root string, mainDirectory string, child string, holder string) ([]string, int, error) {
	directory, name, _ := strings.Cut(holder, ".")
	reachers, methods, reachersError := holderReachersOf(root, directory, name)
	if reachersError != nil {
		return nil, 0, reachersError
	}
	importPath := cohereModule + "/" + directory
	var reaches []string
	packages, walkError := walkOurPackages(root, mainDirectory, child, func(found ourFile) ([]string, error) {
		var imported []string
		localNames := map[string]bool{}
		for _, spec := range found.file.Imports {
			path, unquoteError := strconv.Unquote(spec.Path.Value)
			if unquoteError != nil {
				return nil, fmt.Errorf("reading an import path in %s: %w", found.relative, unquoteError)
			}
			imported = append(imported, path)
			if path != importPath {
				continue
			}
			local := filepath.Base(path)
			if spec.Name != nil {
				local = spec.Name.Name
			}
			localNames[local] = true
		}
		if found.directory == directory || len(localNames) == 0 {
			return imported, nil
		}
		ast.Inspect(found.file, func(node ast.Node) bool {
			selector, isSelector := node.(*ast.SelectorExpr)
			if !isSelector {
				return true
			}
			line := found.files.Position(selector.Pos()).Line
			if owner, isIdentifier := selector.X.(*ast.Ident); isIdentifier && localNames[owner.Name] {
				if reachers[selector.Sel.Name] {
					reaches = append(reaches, fmt.Sprintf("%s:%d: %s.%s", found.relative, line,
						filepath.Base(directory), selector.Sel.Name))
				}
				return true
			}
			if methods[selector.Sel.Name] {
				reaches = append(reaches, fmt.Sprintf("%s:%d: a method named %s", found.relative, line,
					selector.Sel.Name))
			}
			return true
		})
		return imported, nil
	})
	sort.Strings(reaches)
	sort.SliceStable(reaches, func(first int, second int) bool {
		return processExitLess(reaches[first], reaches[second])
	})
	return reaches, packages, walkError
}

// holderReachersOf is, in the package in directory below root, each top-level name that reaches the package-level
// variable name: name itself, and each function, package-level variable and method whose declaration names one that
// does, until nothing more does, with the methods apart, since a method is called by a name any receiver may hold.
// A name shadowed by a local counts as the top-level one, so the reading errs toward reaching.
func holderReachersOf(root string, directory string, name string) (map[string]bool, map[string]bool, error) {
	paths, globError := filepath.Glob(filepath.Join(root, filepath.FromSlash(directory), "*.go"))
	if globError != nil {
		return nil, nil, globError
	}
	type declared struct {
		name     string
		isMethod bool
		node     ast.Node
	}
	var declarations []declared
	files := token.NewFileSet()
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		parsed, parseError := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
		if parseError != nil {
			return nil, nil, parseError
		}
		for _, declaration := range parsed.Decls {
			switch typed := declaration.(type) {
			case *ast.FuncDecl:
				declarations = append(declarations, declared{typed.Name.Name, typed.Recv != nil, typed})
			case *ast.GenDecl:
				for _, spec := range typed.Specs {
					if value, isValue := spec.(*ast.ValueSpec); isValue {
						for _, variable := range value.Names {
							declarations = append(declarations, declared{variable.Name, false, value})
						}
					}
				}
			}
		}
	}
	if len(declarations) == 0 {
		return nil, nil, fmt.Errorf("%s declares nothing the reach guard could read", directory)
	}
	reachers, methods := map[string]bool{name: true}, map[string]bool{}
	for changed := true; changed; {
		changed = false
		for _, current := range declarations {
			if (current.isMethod && methods[current.name]) || (!current.isMethod && reachers[current.name]) {
				continue
			}
			reaches := false
			ast.Inspect(current.node, func(node ast.Node) bool {
				switch typed := node.(type) {
				case *ast.Ident:
					reaches = reaches || reachers[typed.Name]
				case *ast.SelectorExpr:
					reaches = reaches || methods[typed.Sel.Name]
				}
				return !reaches
			})
			if !reaches {
				continue
			}
			changed = true
			if current.isMethod {
				methods[current.name] = true
			} else {
				reachers[current.name] = true
			}
		}
	}
	return reachers, methods, nil
}

// A package-level variable that holds a process stream is the process's stream under another name, so a run that
// reaches it writes around its own streams as surely as one that names os.Stderr (#5e6zvke): dispatch.Report did,
// as `NewProgress(os.Stderr, ...)`, and TestCoheresRunUsesNoProcessStream, which reads command/cohere alone, never saw
// it. This reads every package of ours command/cohere imports, directly or not, as TestOnlyCoheresMainExitsTheProcess
// does, stopping at the child's root, and names each package-level variable whose initializer names os.Stdin,
// os.Stdout or os.Stderr, and each init function that does. Each must be one processStreamHolders names with why a
// run may reach it, and each it names must still hold one.
func TestNoPackageBeneathCoheresRunHoldsAProcessStream(test *testing.T) {
	test.Parallel()
	root, absolutePathError := filepath.Abs(filepath.Join("..", "..", ".."))
	if absolutePathError != nil {
		test.Fatal(absolutePathError)
	}
	holders, packages, readError := readProcessStreamHolders(root, "command/cohere", childRoot)
	if readError != nil {
		test.Fatal(readError)
	}
	// As the exit guard's floor: a walk that lost its imports reads a handful of packages.
	if packages < 90 {
		test.Fatalf("the walk from command/cohere reached %d packages of ours, too few to be what cohere imports",
			packages)
	}
	for holder, positions := range holders {
		if _, isNamed := processStreamHolders[holder]; !isNamed {
			test.Errorf("%s, at %v, holds a process stream at package level, which every run that reaches it "+
				"shares: hand the run's own stream down instead, or name it in processStreamHolders with why a run "+
				"may reach it", holder, positions)
		}
	}
	for holder := range processStreamHolders {
		if len(holders[holder]) == 0 {
			test.Errorf("processStreamHolders names %s, which holds no process stream at package level", holder)
		}
	}
}

// The holder guard names a package-level variable and an init function holding a process stream, in a package the
// command imports, under any name os is imported by, and leaves a function's use, a package the command does not
// import, and the child's root alone.
func TestTheHolderGuardFindsAStreamHeldAtPackageLevel(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeFixture(test, root, "command/tool/main.go", `package main

import (
	"os"

	"github.com/system-inc/cohere/internal/child"
	"github.com/system-inc/cohere/internal/progress"
)

func main() { progress.Say(os.Stderr); child.Main() }
`)
	writeFixture(test, root, "internal/progress/progress.go", `package progress

import (
	"io"
	standard "os"
)

var Report, Quiet = writerOver(standard.Stderr), io.Discard

var logged io.Writer

func init() { logged = standard.Stdout }

func writerOver(out io.Writer) io.Writer { return out }

func Say(out io.Writer) { _, _ = out.Write(nil); _ = standard.Stdin }
`)
	writeFixture(test, root, "internal/child/child.go", `package child

import "os"

var Out = os.Stdout

func Main() {}
`)
	writeFixture(test, root, "internal/unimported/unimported.go", `package unimported

import "os"

var Out = os.Stdout
`)
	holders, packages, readError := readProcessStreamHolders(root, "command/tool", "internal/child")
	if readError != nil {
		test.Fatal(readError)
	}
	var found []string
	for holder := range holders {
		found = append(found, holder)
	}
	sort.Strings(found)
	want := []string{"internal/progress.Report", "internal/progress.init"}
	if strings.Join(found, "\n") != strings.Join(want, "\n") || packages != 2 {
		test.Errorf("read %d packages and found\n  %s\nwant 2 packages and\n  %s", packages,
			strings.Join(found, "\n  "), strings.Join(want, "\n  "))
	}
}

// processStandardStreams are os's three standard streams, which a package-level variable must not hold.
var processStandardStreams = []string{"Stdin", "Stdout", "Stderr"}

// readProcessStreamHolders reads the package in mainDirectory, relative to root, and every package of ours it
// imports, never descending into child, and returns each package-level variable and init function that names one of
// processStandardStreams, as `directory.name`, with where it does, and how many packages it read.
func readProcessStreamHolders(root string, mainDirectory string, child string) (map[string][]string, int, error) {
	holders := map[string][]string{}
	packages, walkError := walkOurPackages(root, mainDirectory, child, func(found ourFile) ([]string, error) {
		var imported []string
		osNames := map[string]bool{}
		for _, spec := range found.file.Imports {
			importPath, unquoteError := strconv.Unquote(spec.Path.Value)
			if unquoteError != nil {
				return nil, fmt.Errorf("reading an import path in %s: %w", found.relative, unquoteError)
			}
			imported = append(imported, importPath)
			if importPath != "os" {
				continue
			}
			name := "os"
			if spec.Name != nil {
				name = spec.Name.Name
			}
			osNames[name] = true
		}
		// note records each process stream node names, as held by holder.
		note := func(holder string, node ast.Node) {
			ast.Inspect(node, func(current ast.Node) bool {
				selector, isSelector := current.(*ast.SelectorExpr)
				if !isSelector || !slices.Contains(processStandardStreams, selector.Sel.Name) {
					return true
				}
				if owner, isIdentifier := selector.X.(*ast.Ident); isIdentifier && osNames[owner.Name] {
					key := found.directory + "." + holder
					holders[key] = append(holders[key], fmt.Sprintf("%s:%d", found.relative,
						found.files.Position(selector.Pos()).Line))
				}
				return true
			})
		}
		for _, declaration := range found.file.Decls {
			switch typed := declaration.(type) {
			case *ast.FuncDecl:
				if typed.Recv == nil && typed.Name.Name == "init" && typed.Body != nil {
					note("init", typed.Body)
				}
			case *ast.GenDecl:
				if typed.Tok != token.VAR {
					continue
				}
				for _, spec := range typed.Specs {
					value, isValue := spec.(*ast.ValueSpec)
					if !isValue {
						continue
					}
					for index, name := range value.Names {
						switch {
						case len(value.Values) == len(value.Names):
							note(name.Name, value.Values[index])
						default:
							// One call answers every name, so each holds what it names.
							for _, initializer := range value.Values {
								note(name.Name, initializer)
							}
						}
					}
				}
			}
		}
		return imported, nil
	})
	return holders, packages, walkError
}
