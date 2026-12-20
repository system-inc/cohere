package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/mod/modfile"

	"github.com/system-inc/cohere/internal/command_line/streams"
)

// The unit-isolation step (#h350vqr): a landing that touches a rule's package, its code or its fixtures, runs that
// rule's fixtures under unit isolation, one of the integrate job's checks after the module's tests
// (integrate_job_run.go). A rule that starts reading another declaration's body does it by editing its code while its
// declared inputs stay the same, so the declaration alone cannot say when to look. The tests' script is left alone:
// it takes no variable of the checks', and widening its contract for this is not the checks' to do. A landing that
// touches no rule directory runs only the isolation core the module's tests already hold, the test's own fixture and
// the pin, about a second.
//
// A change to a shared helper isolates every rule that imports it, and a dispatcher every rule imports moves any
// rule's findings, so a landing that changes one isolates nearly every rule's fixtures, about 140 s on the Mac. That
// is the price of the trigger reading code rather than declarations, and it is right: such a change can move any rule.
//
// A rule's declaration can widen too: a line of the inventory's table, ruleInputsFile, every rule's declaration's one
// home (#qr19hvc), new at the head, or flipped to PerUnit or FileSyntax, claims the rule now judges per unit, so the
// landing isolates that rule as well (widenedRules). A flip to Composes claims less, and needs nothing.
//
// A fixture is small, so the step also isolates a sample of cohere's own packages, eight of them under a seed the
// merge's commit names (unitIsolationTreeTest), when the landing changes what a declaration of PerUnit or FileSyntax
// depends on: the isolation itself in unitIsolationPackage, the inventory's table, a rule directory whose rule
// declares one of the two, or a package anywhere in the module such a rule's package imports, which runs the sample
// alone, no rule's fixtures (treeSampleReason). Every other landing skips it, saying why. It ran nightly with the speed
// guard until Kirk retired the guard (#fx2d2ht); about 24 s (#h350vqr).

// rulesDirectory is where cohere-go's rules live, relative to the module's root, each in a directory of its own;
// the directory itself holds the registry, registryFile, and the table of every rule's inputs, ruleInputsFile.
const (
	rulesDirectory = "internal/go_language/rules"
	ruleInputsFile = rulesDirectory + "/rule_inputs.txt"
	registryFile   = rulesDirectory + "/registry.go"
)

// unitIsolationTest is the isolation test, which the step runs by name in unitIsolationPackage. A -run pattern that
// names no test runs none and passes, so TestTheGateRunsTheIsolationTestThatExists holds the file to this name.
const (
	unitIsolationTest    = "TestEveryIsolatedRuleFindsTheSameInTheUnitsAVariantKeeps"
	unitIsolationPackage = "internal/go_language/check"
	unitIsolationFile    = unitIsolationPackage + "/unit_isolation_test.go"
)

// unitIsolationTreeTest is the sampled pass over cohere's own packages, in unitIsolationPackage, which the step runs by
// name with COHERE_UNIT_ISOLATION=tree and the landing's seed in COHERE_UNIT_ISOLATION_SEED.
const unitIsolationTreeTest = "TestASampleOfCoheresTreeFindsTheSameInTheUnitsAVariantKeeps"

// treeSampleLine is the one line the sampled pass logs of what it compared, a format of four numbers: the seed it ran
// under, the packages it isolated, the batches it sampled them in, and the findings in kept units it compared. The
// test's file holds the same format (TestTheGateRunsTheIsolationTestThatExists), and the step reads it back from the
// test's -v output (treeSampleCompared), since a pass that compared nothing is no pass.
const treeSampleLine = "unit isolation tree: seed %d isolated %d packages in %d batches and compared %d findings " +
	"in kept units"

// treeSampleComparedLine is treeSampleLine with each number caught, matched anywhere in a line, since go test writes
// a log's line after the file and line that logged it.
var treeSampleComparedLine = regexp.MustCompile(strings.ReplaceAll(regexp.QuoteMeta(treeSampleLine), "%d", `(\d+)`))

// treeSample is what the sampled pass over cohere's packages said it compared: the packages it isolated, the batches
// it sampled them in, more than one when the first fell short of the floor it samples on to, and the findings in kept
// units it compared.
type treeSample struct {
	packages int
	batches  int
	findings int
}

// treeSampleCompared is what the sampled pass's output, its -v log, says it compared under seed. Output with no
// treeSampleLine is an error, never a pass that compared nothing, as is a line under another seed, which is another
// run's, or more than one, of which this run's can't be told. Whether the counts are enough is the test's to judge; the
// step only reads them.
func treeSampleCompared(output string, seed uint64) (treeSample, error) {
	lines := treeSampleComparedLine.FindAllStringSubmatch(output, -1)
	if len(lines) == 0 {
		return treeSample{}, errors.New("its output holds no line of what it compared")
	}
	if len(lines) > 1 {
		return treeSample{}, fmt.Errorf("its output says what it compared %d times, and which is this run's can't "+
			"be told", len(lines))
	}
	said, parseError := strconv.ParseUint(lines[0][1], 10, 64)
	if parseError != nil {
		return treeSample{}, fmt.Errorf("reading the seed of %q: %w", lines[0][0], parseError)
	}
	if said != seed {
		return treeSample{}, fmt.Errorf("its line names seed %d, not the seed %d it ran under, so it is another "+
			"run's", said, seed)
	}
	counts := make([]int, 0, 3)
	for _, number := range lines[0][2:] {
		count, countError := strconv.Atoi(number)
		if countError != nil {
			return treeSample{}, fmt.Errorf("reading the counts of %q: %w", lines[0][0], countError)
		}
		counts = append(counts, count)
	}
	return treeSample{packages: counts[0], batches: counts[1], findings: counts[2]}, nil
}

// treeSampleAccount is what the job's account says of sample, a pass under seed: what it compared, and, when it
// sampled past its first batch, that it did, since that is the floor at work.
func treeSampleAccount(sample treeSample, seed uint64) string {
	said := fmt.Sprintf("the tree's sampled isolation, seed %d: %d packages, %d findings compared", seed,
		sample.packages, sample.findings)
	if sample.batches > 1 {
		said += " (sampled on past the first batch to reach the floor)"
	}
	return said
}

// treeSampleReason is why a change, its changed files given relative to worktree, which holds the tree after it, must
// run the sampled pass over cohere's packages, empty when it need not: it changes the isolation itself, in
// unitIsolationPackage; it changes the inventory's table, where every declaration lives; or directories, the rule
// directories the change reaches (changeRuleDirectories), hold one whose rule declares PerUnit or FileSyntax in
// inputsAfter, the table after the change. A declaring rule whose directory can't be found can't be shown to lie
// outside them, so the pass runs, and the reason says which rule. Past those, it changes the code of a package a
// declaring rule's package imports, at any depth, wherever in the module it lives (moduleImports), as the rule package,
// the intermediate representation and the fact resolver are, and the reason names the package and one rule, the first
// by name. A module it can't read the imports of is an error, never no reason, since reading it as none would skip the
// pass without a word.
func treeSampleReason(worktree string, changed []string, directories []string, inputsAfter string) (string, error) {
	for _, file := range changed {
		if strings.HasPrefix(file, unitIsolationPackage+"/") {
			return "the change reaches " + unitIsolationPackage, nil
		}
	}
	if slices.Contains(changed, ruleInputsFile) {
		return "the change edits " + ruleInputsFile, nil
	}
	// A test's file is left out: it builds into no package a rule's package imports, so it can't move what a rule
	// finds. A testdata directory's file is no package of the module either, and moduleImports never holds one.
	var changedPackages []string
	for _, file := range changed {
		if strings.HasSuffix(file, ".go") && !strings.HasSuffix(file, "_test.go") &&
			!slices.Contains(changedPackages, path.Dir(file)) {
			changedPackages = append(changedPackages, path.Dir(file))
		}
	}
	if len(directories) == 0 && len(changedPackages) == 0 {
		return "", nil
	}
	inputs := ruleInputs(inputsAfter)
	names := make([]string, 0, len(inputs))
	for name := range inputs {
		names = append(names, name)
	}
	slices.Sort(names)
	unplaced := ""
	// placed are the declaring rules whose directory was found, sorted by name, and placedDirectories each's directory.
	var placed []string
	placedDirectories := map[string]string{}
	for _, name := range names {
		if inputs[name] != "PerUnit" && inputs[name] != "FileSyntax" {
			continue
		}
		directory, directoryError := ruleDirectoryOf(worktree, name)
		if directoryError != nil {
			if unplaced == "" {
				unplaced = name
			}
			continue
		}
		if slices.Contains(directories, directory) {
			return fmt.Sprintf("the change reaches %s, whose rule %s declares %s", directory, name, inputs[name]), nil
		}
		placed = append(placed, name)
		placedDirectories[name] = directory
	}
	if unplaced != "" && len(directories) != 0 {
		return fmt.Sprintf("the change reaches a rule directory, and %s declares %s in a directory that can't be "+
			"found, so it can't be shown to lie outside the change", unplaced, inputs[unplaced]), nil
	}
	if len(changedPackages) == 0 || len(placed) == 0 {
		return "", nil
	}
	imports, importsError := moduleImports(worktree)
	if importsError != nil {
		return "", importsError
	}
	for _, name := range placed {
		// reached is every package the rule's package imports, at any depth; the rule's own directory is the case
		// above's, reached through directories.
		reached := map[string]bool{}
		var reach func(directory string)
		reach = func(directory string) {
			for _, dependency := range imports[directory] {
				if !reached[dependency] {
					reached[dependency] = true
					reach(dependency)
				}
			}
		}
		reach(placedDirectories[name])
		for _, changedPackage := range changedPackages {
			if reached[changedPackage] {
				return fmt.Sprintf("the change reaches %s, which %s's package imports", changedPackage, name), nil
			}
		}
	}
	return "", nil
}

// moduleImports is, by the directory of each package of the module at worktree, relative to its root with slashes, the
// directories of the packages under the module's path it imports, read from the package's files, its tests left out,
// since a test's imports build into no package another imports. A testdata directory holds fixtures, no package of
// the module; a directory go ignores, hidden or underscored, holds none either, nor does node_modules. A directory
// below the root with a go.mod of its own is read when its module's path lies under the module's, as modules/jsonc's
// does, since the workspace builds it as cohere's own, and never otherwise, as TypeScript's are another's.
func moduleImports(worktree string) (map[string][]string, error) {
	goMod, readError := os.ReadFile(filepath.Join(worktree, "go.mod"))
	if readError != nil {
		return nil, fmt.Errorf("reading the module's go.mod: %w", readError)
	}
	modulePath := modfile.ModulePath(goMod)
	imports := map[string][]string{}
	walkError := filepath.WalkDir(worktree, func(walked string, entry fs.DirEntry, walkError error) error {
		if walkError != nil {
			return walkError
		}
		if entry.IsDir() {
			if walked == worktree {
				return nil
			}
			if name := entry.Name(); name == "testdata" || name == "node_modules" || strings.HasPrefix(name, ".") ||
				strings.HasPrefix(name, "_") {
				return filepath.SkipDir
			}
			nested, nestedError := os.ReadFile(filepath.Join(walked, "go.mod"))
			if errors.Is(nestedError, fs.ErrNotExist) {
				return nil
			}
			if nestedError != nil {
				return nestedError
			}
			// A module of cohere's own nested below the root, as modules/jsonc is, has a path under the module's and is
			// read as its packages are; another, as TypeScript's are, is not cohere's, and is never read.
			if !strings.HasPrefix(modfile.ModulePath(nested), modulePath+"/") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(walked, ".go") || strings.HasSuffix(walked, "_test.go") {
			return nil
		}
		relative, relativeError := filepath.Rel(worktree, filepath.Dir(walked))
		if relativeError != nil {
			return relativeError
		}
		importer := filepath.ToSlash(relative)
		parsed, parseError := parser.ParseFile(token.NewFileSet(), walked, nil, parser.ImportsOnly)
		if parseError != nil {
			return fmt.Errorf("reading the imports of %s: %w", walked, parseError)
		}
		for _, imported := range parsed.Imports {
			importPath, unquoteError := strconv.Unquote(imported.Path.Value)
			if unquoteError != nil {
				continue
			}
			dependency := "."
			if importPath != modulePath {
				within, isWithin := strings.CutPrefix(importPath, modulePath+"/")
				if !isWithin {
					continue
				}
				dependency = within
			}
			if !slices.Contains(imports[importer], dependency) {
				imports[importer] = append(imports[importer], dependency)
			}
		}
		return nil
	})
	if walkError != nil {
		return nil, fmt.Errorf("reading the module's imports: %w", walkError)
	}
	return imports, nil
}

// treeSampleSeed is the seed the sampled pass runs a landing under: commit's first 15 hexadecimal digits as a number,
// so each landing samples its own packages, and a red is run again by handing the test the seed the account names.
func treeSampleSeed(commit string) (uint64, error) {
	seed, parseError := strconv.ParseUint(commit[:min(15, len(commit))], 16, 64)
	if parseError != nil {
		return 0, fmt.Errorf("reading a seed from the commit %s: %w", commit, parseError)
	}
	return seed, nil
}

// holdsFixture reports whether the testdata directory at path holds a fixture as the isolation test reads one
// (isolationFixtures in unitIsolationFile): a `GOPATH` tree under src, or a module, a directory with its own go.mod,
// anywhere below it outside src. A directory it can't read is an error, never no fixture, since reading it as none
// would leave a rule's fixtures out of the isolation without a word.
func holdsFixture(path string) (bool, error) {
	if source, statError := os.Stat(filepath.Join(path, "src")); statError == nil && source.IsDir() {
		return true, nil
	}
	found := false
	walkError := filepath.WalkDir(path, func(walked string, entry fs.DirEntry, walkError error) error {
		if walkError != nil {
			return walkError
		}
		if !entry.IsDir() && entry.Name() == "go.mod" {
			found = true
			return filepath.SkipAll
		}
		return nil
	})
	if walkError != nil {
		return false, fmt.Errorf("reading %s for a fixture: %w", path, walkError)
	}
	return found, nil
}

// isolatedRuleDirectories are the rule directories under rulesDirectory whose fixtures a landing changing changed,
// paths relative to the worktree's root with slashes, must isolate, sorted: each rule directory holding a changed
// file, a fixture's among them, and each rule directory that imports, at any depth under rulesDirectory, a package
// there holding one, as a shared helper several rules import is. A rule directory is one below rulesDirectory with a
// testdata directory, which its fixtures are in; rulesDirectory's own testdata is the registry's. A changed file
// outside rulesDirectory, or in it directly, as the registry is, isolates no rule here: a declaration it widens is
// widenedRules', and a change elsewhere reaches every rule alike.
func isolatedRuleDirectories(worktree string, changed []string) ([]string, error) {
	goMod, readError := os.ReadFile(filepath.Join(worktree, "go.mod"))
	if readError != nil {
		return nil, fmt.Errorf("reading the module's go.mod: %w", readError)
	}
	rulesImport := modfile.ModulePath(goMod) + "/" + rulesDirectory + "/"
	// importers is, by package directory under rulesDirectory, the package directories there that import it.
	importers := map[string][]string{}
	packages := map[string]bool{}
	ruleDirectories := map[string]bool{}
	walkError := filepath.WalkDir(filepath.Join(worktree, filepath.FromSlash(rulesDirectory)),
		func(walked string, entry fs.DirEntry, walkError error) error {
			if walkError != nil {
				return walkError
			}
			if entry.IsDir() {
				if entry.Name() == "testdata" {
					relative, relativeError := filepath.Rel(worktree, filepath.Dir(walked))
					if relativeError != nil {
						return relativeError
					}
					// The registry imports every rule, so a rules directory counted as a rule would have any rule's
					// change isolate every fixture. And a helper's testdata that holds data for its own tests is no
					// fixture the isolation test reads, which refuses a directory named to it that holds none.
					fixture, fixtureError := holdsFixture(walked)
					if fixtureError != nil {
						return fixtureError
					}
					if owner := filepath.ToSlash(relative); owner != rulesDirectory && fixture {
						ruleDirectories[owner] = true
					}
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(walked, ".go") || strings.HasSuffix(walked, "_test.go") {
				return nil
			}
			relative, relativeError := filepath.Rel(worktree, filepath.Dir(walked))
			if relativeError != nil {
				return relativeError
			}
			importer := filepath.ToSlash(relative)
			packages[importer] = true
			parsed, parseError := parser.ParseFile(token.NewFileSet(), walked, nil, parser.ImportsOnly)
			if parseError != nil {
				return fmt.Errorf("reading the imports of %s: %w", walked, parseError)
			}
			for _, imported := range parsed.Imports {
				importPath, unquoteError := strconv.Unquote(imported.Path.Value)
				if unquoteError != nil || !strings.HasPrefix(importPath, rulesImport) {
					continue
				}
				dependency := rulesDirectory + "/" + strings.TrimPrefix(importPath, rulesImport)
				if !slices.Contains(importers[dependency], importer) {
					importers[dependency] = append(importers[dependency], importer)
				}
			}
			return nil
		})
	if walkError != nil {
		return nil, fmt.Errorf("reading the rules' packages: %w", walkError)
	}
	affected := map[string]bool{}
	var reach func(directory string)
	reach = func(directory string) {
		if affected[directory] {
			return
		}
		affected[directory] = true
		for _, importer := range importers[directory] {
			reach(importer)
		}
	}
	for _, file := range changed {
		if !strings.HasPrefix(file, rulesDirectory+"/") {
			continue
		}
		directory := path.Dir(file)
		// A fixture's file belongs to the rule whose testdata holds it, however deep in it.
		if before, _, inFixture := strings.Cut(file, "/testdata/"); inFixture {
			directory = before
		}
		for directory != rulesDirectory && !packages[directory] && !ruleDirectories[directory] {
			directory = path.Dir(directory)
		}
		if directory != rulesDirectory {
			reach(directory)
		}
	}
	var isolated []string
	for directory := range affected {
		if ruleDirectories[directory] {
			isolated = append(isolated, directory)
		}
	}
	slices.Sort(isolated)
	return isolated, nil
}

// changedAgainstMain are the files commit, a landing's merge, changes against its first parent, the main it lands
// on, relative to the worktree's root with slashes. Renames aren't found: a rename is listed as its old path deleted
// and its new path added, so both reach the rule directories, and finding renames would read the blobs of every added
// and deleted pair, which a job's parents, copied as commits and trees alone, don't hold.
func changedAgainstMain(worktree string, commit string) ([]string, error) {
	listing, diffError := gitOutput(worktree, "diff", "--name-only", "--no-renames", commit+"^1", commit)
	if diffError != nil {
		return nil, fmt.Errorf("listing what %s changes: %w", shortCommit(commit), diffError)
	}
	if listing == "" {
		return nil, nil
	}
	return strings.Split(listing, "\n"), nil
}

// landingRuleDirectories are the rule directories the landing commit, a merge onto main, must isolate the fixtures
// of: its diff against main and, when that changes the inventory's table, the table on each side, read from git and
// handed to changeRuleDirectories.
func landingRuleDirectories(worktree string, commit string) ([]string, error) {
	changed, changedError := changedAgainstMain(worktree, commit)
	if changedError != nil {
		return nil, changedError
	}
	if !slices.Contains(changed, ruleInputsFile) {
		return changeRuleDirectories(worktree, changed, "", "")
	}
	// Ignored: main without the table reads as an empty one, every line new, as a tree before the table had none.
	before, _ := gitOutput(worktree, "show", commit+"^1:"+ruleInputsFile)
	after, afterError := gitOutput(worktree, "show", commit+":"+ruleInputsFile)
	if afterError != nil {
		return nil, fmt.Errorf("reading %s at %s: %w", ruleInputsFile, shortCommit(commit), afterError)
	}
	return changeRuleDirectories(worktree, changed, before, after)
}

// changeRuleDirectories are the rule directories a change must isolate the fixtures of, its changed files given as a
// list relative to worktree, which holds the tree after the change: those its changed files reach
// (isolatedRuleDirectories), and, when it changes the inventory's table, those of the rules whose declaration the table
// widens from inputsBefore to inputsAfter (widenedRules), each once, sorted. The tables are read only when changed
// holds the table's file. It reads the tree and starts no process, so its cases need no repository.
func changeRuleDirectories(worktree string, changed []string, inputsBefore string, inputsAfter string) (
	[]string, error,
) {
	directories, directoriesError := isolatedRuleDirectories(worktree, changed)
	if directoriesError != nil {
		return nil, directoriesError
	}
	if !slices.Contains(changed, ruleInputsFile) {
		return directories, nil
	}
	for _, name := range widenedRules(inputsBefore, inputsAfter) {
		directory, directoryError := ruleDirectoryOf(worktree, name)
		if directoryError != nil {
			return nil, directoryError
		}
		if !slices.Contains(directories, directory) {
			directories = append(directories, directory)
		}
	}
	slices.Sort(directories)
	return directories, nil
}

// ruleInputs are the inventory table's lines, each rule's inputs by its name; a line that is a comment, blank or not
// a name and inputs is left out, which the registry's own test refuses.
func ruleInputs(table string) map[string]string {
	inputs := map[string]string{}
	for _, line := range strings.Split(table, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && !strings.HasPrefix(fields[0], "#") {
			inputs[fields[0]] = fields[1]
		}
	}
	return inputs
}

// widenedRules are the rules, by name, whose line of the inventory's table is new in after, or whose inputs became
// PerUnit or FileSyntax there from before's, sorted: each claims now what isolation holds a rule to.
func widenedRules(before string, after string) []string {
	was, now := ruleInputs(before), ruleInputs(after)
	var widened []string
	for name, inputs := range now {
		previous, wasListed := was[name]
		if !wasListed || previous != inputs && (inputs == "PerUnit" || inputs == "FileSyntax") {
			widened = append(widened, name)
		}
	}
	slices.Sort(widened)
	return widened
}

// ruleDirectoryOf is the directory of the rule named name, as the registry runs it: a rule of our own, named for it, as
// cohere-go/consistency-no-else-return is consistency_no_else_return; a port's, the package of the analyzer the
// registry's ports table holds under its upstream name; or the one rule directory whose code spells the upstream name,
// as nilness, unusedwrite and U1000 do outside the table. A rule none of them finds is an error, so a widened rule is
// never let through unisolated.
func ruleDirectoryOf(worktree string, name string) (string, error) {
	upstream := strings.TrimPrefix(name, "cohere-go/")
	ownDirectory := rulesDirectory + "/" + strings.ReplaceAll(upstream, "-", "_")
	if information, statError := os.Stat(
		filepath.Join(worktree, filepath.FromSlash(ownDirectory), "testdata"),
	); statError ==
		nil && information.IsDir() {
		return ownDirectory, nil
	}
	registryPath := filepath.Join(worktree, filepath.FromSlash(registryFile))
	registry, parseError := parser.ParseFile(token.NewFileSet(), registryPath, nil, 0)
	if parseError != nil {
		return "", fmt.Errorf("reading the registry for %s: %w", name, parseError)
	}
	imported := map[string]string{}
	for _, specification := range registry.Imports {
		importPath, unquoteError := strconv.Unquote(specification.Path.Value)
		if unquoteError != nil {
			return "", fmt.Errorf("reading the registry's import %s: %w", specification.Path.Value, unquoteError)
		}
		local := path.Base(importPath)
		if specification.Name != nil {
			local = specification.Name.Name
		}
		imported[local] = importPath
	}
	found := ""
	ast.Inspect(registry, func(node ast.Node) bool {
		entry, isEntry := node.(*ast.KeyValueExpr)
		if !isEntry || found != "" {
			return found == ""
		}
		if key, isKey := entry.Key.(*ast.BasicLit); !isKey || key.Value != strconv.Quote(upstream) {
			return true
		}
		ast.Inspect(entry.Value, func(inner ast.Node) bool {
			if selector, isSelector := inner.(*ast.SelectorExpr); isSelector && found == "" {
				if owner, isOwner := selector.X.(*ast.Ident); isOwner && imported[owner.Name] != "" {
					found = imported[owner.Name]
				}
			}
			return found == ""
		})
		return false
	})
	if _, within, isRule := strings.Cut(found, "/"+rulesDirectory+"/"); isRule {
		return rulesDirectory + "/" + within, nil
	}
	spelled, spelledError := directoriesSpelling(worktree, upstream)
	if spelledError != nil {
		return "", spelledError
	}
	if len(spelled) == 1 {
		return spelled[0], nil
	}
	return "", fmt.Errorf("the landing widens %s's inputs, and no one rule directory is its (%d spell its name), "+
		"so it cannot be isolated", name, len(spelled))
}

// directoriesSpelling are the rule directories whose code, its tests left out, holds upstream as a string literal.
func directoriesSpelling(worktree string, upstream string) ([]string, error) {
	quoted := []byte(strconv.Quote(upstream))
	var spelled []string
	walkError := filepath.WalkDir(filepath.Join(worktree, filepath.FromSlash(rulesDirectory)),
		func(walked string, entry fs.DirEntry, walkError error) error {
			if walkError != nil {
				return walkError
			}
			if entry.IsDir() {
				if entry.Name() == "testdata" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(walked, ".go") || strings.HasSuffix(walked, "_test.go") ||
				filepath.Dir(walked) == filepath.Join(worktree, filepath.FromSlash(rulesDirectory)) {
				return nil
			}
			contents, readError := os.ReadFile(walked)
			if readError != nil {
				return readError
			}
			relative, relativeError := filepath.Rel(worktree, filepath.Dir(walked))
			if relativeError != nil {
				return relativeError
			}
			if directory := filepath.ToSlash(relative); bytes.Contains(contents, quoted) &&
				!slices.Contains(spelled, directory) {
				spelled = append(spelled, directory)
			}
			return nil
		})
	return spelled, walkError
}

// checkUnitIsolation runs the isolation test over the fixtures of the rule directories commit changes against its
// first parent, the main it lands on, through COHERE_UNIT_ISOLATION=rules and COHERE_UNIT_ISOLATION_RULES, and then,
// when the change reaches what a per-unit declaration depends on (treeSampleReason), the sampled pass over cohere's
// packages under the commit's seed (treeSampleSeed). Each test's failures name the rule and the unit, and the tree
// pass's the seed too. A part it skips, it says why. It runs nothing when the tree has no isolation test, as a
// repository other than cohere has none. The boolean reports whether anything ran, and the string what the job's
// account says of it. What each pass's go test printed is kept in kept as well, when it is not nil, so the report can
// name the failures of either (readCheckFailures).
func checkUnitIsolation(worktree string, commit string, environment func() []string, kept *checkOutput) (int, bool,
	string,
) {
	if _, statError := os.Stat(filepath.Join(worktree, filepath.FromSlash(unitIsolationFile))); statError != nil {
		return 0, false, ""
	}
	directories, directoriesError := landingRuleDirectories(worktree, commit)
	if directoriesError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", directoriesError)
		return 1, false, ""
	}
	changed, changedError := changedAgainstMain(worktree, commit)
	if changedError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", changedError)
		return 1, false, ""
	}
	// Ignored: a tree without the table declares nothing per unit, and the reason then rests on the files changed.
	inputsAfter, _ := os.ReadFile(filepath.Join(worktree, filepath.FromSlash(ruleInputsFile)))
	reason, reasonError := treeSampleReason(worktree, changed, directories, string(inputsAfter))
	if reasonError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", reasonError)
		return 1, false, ""
	}
	if len(directories) == 0 && reason == "" {
		fmt.Fprintf(streams.Errors, "steward: no rule directory changed, so no rule's fixtures to isolate, "+
			"and the tree's sampled isolation is skipped: nothing a per-unit declaration depends on changed\n")
		return 0, false, ""
	}
	said := []string{}
	if len(directories) == 0 {
		fmt.Fprintf(streams.Errors, "steward: no rule directory changed, so no rule's fixtures to isolate\n")
	} else {
		started := time.Now()
		fmt.Fprintf(streams.Errors, "steward: isolating the fixtures of %d rule directories: %s\n",
			len(directories), strings.Join(directories, ", "))
		// Cached as any test is, which is sound: the test reads both variables through os.Getenv and every fixture
		// through the os package, which go test's cache keys on, so another set of directories, or a changed fixture,
		// misses it.
		code, _ := runIsolationTest(worktree, unitIsolationTest, append(environment(), "COHERE_UNIT_ISOLATION=rules",
			"COHERE_UNIT_ISOLATION_RULES="+strings.Join(directories, ",")), kept)
		if code != 0 {
			fmt.Fprintf(streams.Errors, "steward: a changed rule finds otherwise in a unit a variant keeps, so "+
				"nothing landed; the failures above name the rule and the unit\n")
			return code, true, ""
		}
		fmt.Fprintf(streams.Errors, "steward: unit isolation passed (%s)\n",
			time.Since(started).Round(time.Second))
		said = append(said, fmt.Sprintf("unit isolation of %d rule directories", len(directories)))
	}
	if reason == "" {
		fmt.Fprintf(streams.Errors, "steward: the tree's sampled isolation is skipped: nothing a per-unit "+
			"declaration depends on changed\n")
		return 0, true, strings.Join(said, ", ")
	}
	seed, seedError := treeSampleSeed(commit)
	if seedError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", seedError)
		return 1, true, ""
	}
	started := time.Now()
	fmt.Fprintf(streams.Errors, "steward: isolating a sample of cohere's packages under seed %d: %s\n", seed, reason)
	// Run with -v so the test's log, its line of what it compared among it, reaches the output. -v is a flag go test's
	// cache keys on and replays, so a cached pass prints that line again, as a fresh one does.
	code, output := runIsolationTest(worktree, unitIsolationTreeTest,
		append(environment(), "COHERE_UNIT_ISOLATION=tree", fmt.Sprintf("COHERE_UNIT_ISOLATION_SEED=%d", seed)), kept,
		"-v")
	if code != 0 {
		fmt.Fprintf(streams.Errors, "steward: a rule finds otherwise in a unit a variant keeps in cohere's own "+
			"packages, so nothing landed; the failures above name the rule and the unit, and "+
			"COHERE_UNIT_ISOLATION=tree COHERE_UNIT_ISOLATION_SEED=%d runs it again\n", seed)
		return code, true, ""
	}
	passed, account := treeSamplePassed(output, seed, time.Since(started), streams.Errors)
	if passed != 0 {
		return passed, true, ""
	}
	said = append(said, account)
	return 0, true, strings.Join(said, ", ")
}

// treeSamplePassed is the exit code, and what the job's account says, of a tree pass under seed whose test passed in
// took, its -v output output: 0 and what it compared when its line says that (treeSampleCompared), and otherwise 1,
// since a pass that can't say what it compared may have compared nothing, which is no pass. Either is said on
// errorStream.
func treeSamplePassed(output string, seed uint64, took time.Duration, errorStream *bufio.Writer) (int, string) {
	sample, sampleError := treeSampleCompared(output, seed)
	if sampleError != nil {
		fmt.Fprintf(errorStream, "steward: the tree's sampled isolation passed without saying what it "+
			"compared under seed %d, so nothing landed: %v\n", seed, sampleError)
		return 1, ""
	}
	fmt.Fprintf(errorStream, "steward: the tree's sampled isolation passed (%s): %d packages in %d batches, "+
		"%d findings compared\n", took.Round(time.Second), sample.packages, sample.batches, sample.findings)
	return 0, treeSampleAccount(sample, seed)
}

// runIsolationTest runs the test named name in unitIsolationPackage in environment, its output to the terminal and to
// kept as well, when it is not nil (checkStreams), waited on as kept says (checkOutputDelay), and returns its exit code
// and its standard output, where go test writes a test's log, which the tree pass reads its comparison from
// (treeSamplePassed); flags are go test's own.
func runIsolationTest(worktree string, name string, environment []string, kept *checkOutput,
	flags ...string,
) (int, string) {
	arguments := append(append([]string{"test"}, flags...), "-run=^"+name+"$", "./"+unitIsolationPackage)
	check := exec.Command("go", goShareArguments(environment, arguments)...)
	check.Dir = worktree
	check.Env = environment
	var output bytes.Buffer
	// The standard output goes to output as well as to the terminal and kept, since the tree pass reads its line of
	// what it compared from it.
	terminal, errorsTo := checkStreams(kept)
	check.Stdout, check.Stderr = io.MultiWriter(terminal, &output), errorsTo
	check.WaitDelay = checkOutputDelay(kept)
	// The command writes to the terminal itself, so what this run said first is delivered first.
	streams.Show(streams.Output)
	streams.Show(streams.Errors)
	if runError := kept.run(check, "isolation", streams.Errors); runError != nil {
		return exitCodeOf(runError), output.String()
	}
	return 0, output.String()
}
