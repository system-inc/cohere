package driver

import (
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/format/format_files"
	"github.com/system-inc/cohere/internal/typescript_language/source_name"
)

// formatScope is which files the format phase considers, and how that set was decided.
//
// The scope began as a necessity: the goja formatter ran 83 to 100ms per file, so a large project's whole tree was
// minutes against a lint phase of 392ms. The native printers format that tree in about 10
// seconds, so the scope is now about relevance rather than survival. Actual churn on this tree is
// one file per commit and 35 across five, so scoping to changed files puts the common case in
// milliseconds and formats only what the caller touched.
//
// The set is named as well as computed, because named paths, the whole tree, and the files not on
// record as formatted are three different answers to "what is formatted" and a reader cannot tell
// which one they got from the file count alone. The last is the default; see format_record.go.
type formatScope struct {
	// FileNames is the absolute paths in scope, sorted. Nil means every file is in scope.
	FileNames []string

	// index is FileNames as a set, so membership is a map lookup rather than a scan.
	//
	// The transform asks about every project file, so a linear scan here would be quadratic across
	// the tree: 3,407 files against a few hundred changed ones is a million comparisons to answer a
	// question a map answers in one.
	index map[string]struct{}

	// Description says how the set was decided, in words that go straight into the coverage line.
	Description string

	// Everything is whether the scope is the whole tree rather than a subset.
	Everything bool

	// DependentCount is how many files were added because they import something named, so the
	// coverage line can say why more was checked than was asked for.
	DependentCount int

	// RequestDescription says what the caller asked for, as opposed to what was found. A named
	// directory enumerates every file under it, most of which the program never contained, so the
	// enumerated count is not a number anybody wants beside the count actually checked.
	RequestDescription string

	// imported is the files the project imports and its tsconfig doesn't name that a run over less than the project
	// type-checks (program.Graph.ImportedFiles), by path. The scope a run formats has none.
	imported map[tspath.PathKey]struct{}

	// recorded, when set, says a file outside the scope is out only because the format record vouches
	// for its bytes, and answers whether a given text is still those bytes. A fix that rewrites such a
	// file hands the transform text the record never saw, so it is formatted after all: the record
	// proves the bytes it hashed, not whatever a fixer makes of them.
	recorded func(fileName string, text string) bool

	// failure is why the scope holds nothing when the walk that should have drawn it failed. A run whose
	// verdict is formatting alone must not read that empty scope as a clean tree.
	failure error

	// walked are the files in FileNames that came from walking a directory the caller named, rather than being
	// named themselves. A directory is a scope to walk, never a reason to enter what the ignore layers keep out, so
	// narrowToEnumeration keeps only those the format walk offers. A file named by itself is the caller's own
	// choice and stays (#wax4mdn).
	walked map[string]struct{}

	// adamic is the walk's held-back Adamic `.a` files (format_files.Enumeration.Adamic): admitted by the
	// ignore layers, and in no scope until the program claims them, since `.a` is also a static library's
	// extension (#6mhafvb). See claimAdamic.
	adamic []string

	// joinsClaimed is whether a file the program claims that the walk held back joins the scope: a `.a` file
	// (claimAdamic) or a file under testdata (takeFixtures). True for a scope drawn from the walk, the default and
	// `--format-all`, and false for named paths, which already hold the files named.
	joinsClaimed bool

	// unrecordedOf, when set, is the default scope's own filter: of the files given, those whose bytes are not on
	// record as formatted.
	unrecordedOf func(files []string) []string

	// fixtures is the enumeration the scope was drawn from, whose skipped testdata directories a program may claim
	// files in (takeFixtures). Nil for a scope no walk drew.
	fixtures *format_files.Enumeration

	// unoffered are the files under a named directory that narrowToEnumeration left out because the format walk
	// does not offer them. A program may claim some under testdata, which takeFixtures gives back.
	unoffered []string

	// fixturesJoined is how many of the program's files under testdata the scope counts, on record as formatted or not.
	fixturesJoined int
}

// importedAmong is which of files, a program's ImportedFiles, the scope's run type-checks: all of them when the whole
// project is in scope.
func (scope formatScope) importedAmong(files []*ast.SourceFile) []*ast.SourceFile {
	if scope.Everything {
		return files
	}
	return slices.DeleteFunc(slices.Clone(files), func(sourceFile *ast.SourceFile) bool {
		_, isInScope := scope.imported[sourceFile.PathKey()]
		return !isInScope
	})
}

// claimAdamic is the scope once the program is built, and the `.a` files it claims (#6mhafvb). An Adamic file
// is in the scope only when the program holds it and the walk admitted it: a scope drawn from the walk takes
// each such file (the default scope, those not on record as formatted), and a named `.a` the program does not
// hold, or the walk did not admit, leaves the named set, so a libfoo.a is never handed to the TypeScript
// printer or the fix pass's parse guard. claimed is every `.a` file the program holds that the walk
// admitted, for the format record to keep their entries.
func (scope formatScope) claimAdamic(held map[string]struct{}) (formatScope, []string) {
	admitted := make(map[string]struct{}, len(scope.adamic))
	var claimed []string
	for _, fileName := range scope.adamic {
		admitted[fileName] = struct{}{}
		if _, isHeld := held[fileName]; isHeld {
			claimed = append(claimed, fileName)
		}
	}
	if scope.Everything {
		return scope, claimed
	}

	fileNames := make([]string, 0, len(scope.FileNames))
	for _, fileName := range scope.FileNames {
		_, isHeld := held[fileName]
		_, isAdmitted := admitted[fileName]
		if source_name.IsAdamic(fileName) && !(isHeld && isAdmitted) {
			continue
		}
		fileNames = append(fileNames, fileName)
	}
	joining := 0
	if scope.joinsClaimed {
		joiners := claimed
		if scope.unrecordedOf != nil {
			joiners = scope.unrecordedOf(claimed)
		}
		fileNames = append(fileNames, joiners...)
		joining = len(joiners)
		sort.Strings(fileNames)
	}
	if len(fileNames) == len(scope.FileNames) && joining == 0 {
		return scope, claimed
	}

	index := make(map[string]struct{}, len(fileNames))
	for _, fileName := range fileNames {
		index[fileName] = struct{}{}
	}
	scope.FileNames, scope.index = fileNames, index
	if joining > 0 {
		scope.Description = fmt.Sprintf(
			"%s · and %s the program holds",
			scope.Description,
			counted(joining, "Adamic .a file", "Adamic .a files"),
		)
	}
	return scope, claimed
}

// takeFixtures is the scope once the program's files under testdata are joined (format_files.JoinFixtures): a scope
// drawn from the walk takes each one, the default scope those not on record as formatted, as claimAdamic takes `.a`
// files. Named paths are not widened, but a named directory keeps the joined files under it (restoreUnoffered).
// joined is every file the join admitted, and the scope counts all of them, the ones on record as formatted too, so a
// warm run still says how many program files it found under testdata.
func (scope formatScope) takeFixtures(joined []string) formatScope {
	if scope.Everything || len(joined) == 0 {
		return scope
	}
	if !scope.joinsClaimed {
		return scope.restoreUnoffered(joined)
	}
	joiners := joined
	if scope.unrecordedOf != nil {
		joiners = scope.unrecordedOf(joined)
	}
	scope.fixturesJoined = len(joined)
	if len(joiners) > 0 {
		fileNames := slices.Concat(scope.FileNames, joiners)
		sort.Strings(fileNames)
		index := make(map[string]struct{}, len(fileNames))
		for _, fileName := range fileNames {
			index[fileName] = struct{}{}
		}
		scope.FileNames, scope.index = fileNames, index
	}
	clause := counted(len(joined), "program file", "program files")
	if len(joiners) != len(joined) {
		clause = fmt.Sprintf("%d of %s", len(joiners), clause)
	}
	scope.Description = fmt.Sprintf("%s · and %s under testdata", scope.Description, clause)
	return scope
}

// restoreUnoffered gives a named-directory scope the files under its directories that the program claims under
// testdata: narrowToEnumeration left them out, since the format walk does not offer testdata, and the join found the
// program does.
func (scope formatScope) restoreUnoffered(joined []string) formatScope {
	claimed := make(map[string]struct{}, len(joined))
	for _, fileName := range joined {
		claimed[fileName] = struct{}{}
	}
	var restored []string
	for _, fileName := range scope.unoffered {
		if _, isJoined := claimed[fileName]; isJoined {
			restored = append(restored, fileName)
		}
	}
	if len(restored) == 0 {
		return scope
	}
	fileNames := slices.Concat(scope.FileNames, restored)
	sort.Strings(fileNames)
	index := make(map[string]struct{}, len(fileNames))
	for _, fileName := range fileNames {
		index[fileName] = struct{}{}
	}
	scope.FileNames, scope.index = fileNames, index
	scope.fixturesJoined = len(restored)
	scope.Description = fmt.Sprintf(
		"%s · and %s under testdata",
		scope.Description,
		counted(len(restored), "program file", "program files"),
	)
	return scope
}

// narrowTo reports how many of the scope's files are in a given population, and re-describes the
// scope to say both numbers.
//
// The scope is the paths a caller named and the population is the files the program actually
// contains, and those differ: a named file can be excluded by the tsconfig or by ignorePatterns and
// never reach the format phase. Reporting only the named number leaves a reader doing arithmetic that
// does not work out, which is what happened when 72 changed files produced 3 formatter candidates and
// the output explained neither.
//
// Both numbers, in one clause, so nobody has to reconstruct the difference.
func (scope formatScope) narrowTo(population map[string]struct{}) formatScope {
	if scope.Everything {
		return scope
	}

	inPopulation := 0
	for _, fileName := range scope.FileNames {
		if _, present := population[fileName]; present {
			inPopulation++
		}
	}

	// An empty scope keeps the description its constructor built, because that one names the
	// directory it looked in and this one cannot: narrowing knows the population but not where the
	// question was posed.
	//
	// Overwriting it unconditionally is the bug this branch exists to prevent, and it shipped. The
	// empty-scope naming was correct in the constructor and discarded here two function calls later,
	// so the guard was present, tested, and dead. Its fixture only ever called the constructor
	// directly and never the composition, which is a check that verifies a fragment read as a check
	// on the behavior.
	if len(scope.FileNames) == 0 {
		return scope
	}

	// The scope says how it was decided; this function only adds how much of it is in the program.
	//
	// Four defects of one shape have now passed through these three lines, each a description that
	// was correct where it was written and wrong once another kind of scope started arriving. The
	// last was inferring `named` from a request description being present, which made `--changed`
	// report `7 named` for files nobody named, one heartbeat after that field was added to fix an
	// empty pair of parentheses.
	//
	// So the wording is no longer decided here. The description a constructor already wrote says how
	// its files were chosen, and this function appends to it rather than choosing between spellings
	// it cannot know the caller meant.
	scope.Description = fmt.Sprintf("%s, %d of them in the program", scope.Description, inPopulation)
	return scope
}

// includes reports whether a file is in a narrow scope.
//
// It deliberately does not consult Everything. That check lives in scopedTransform, which returns
// the unwrapped transform for a whole-tree scope so the filter is never reached at all. Testing it
// in both places looked defensive and was worse than useless: it made the bypass unobservable, so a
// mutant that deleted the fast path survived every fixture because the redundant check produced the
// same answer. Two guards where one is load-bearing means neither can be shown to work.
//
// A whole-tree scope never reaches this method. If one does, it has no index and answers false,
// which is a wrong answer arriving loudly rather than a right answer arriving by accident.
func (scope formatScope) includes(fileName string) bool {
	_, inScope := scope.index[fileName]
	return inScope
}

// narrowToEnumeration replaces the type-graph narrowing for the format phase.
//
// The two narrowings answer different questions and the ruling split them. A proposed fix comes from
// a rule that ran over the program, so its candidate must be in the program: `narrowTo` is correct
// for that and stays. A format candidate comes from the disk, and intersecting it with the type
// graph is what made css, markdown, json and yaml invisible, because a tsconfig enumerates
// TypeScript by construction.
//
// The formatter could only speak TypeScript until goja landed, so the type graph was an
// adequate universe by accident. That constraint was incidental and the pipeline mistook it for the
// architecture.
//
// The description states what the walk enumerated rather than what it intended: the root, the count
// before and after the child's filter, and every declined extension by name. A file the child
// cannot handle has to be a named zero rather than an absence, which is the one place in this
// pipeline where a file could previously be silently missing.
func (scope formatScope) narrowToEnumeration(enumeration format_files.Enumeration) formatScope {
	if scope.Everything {
		// A whole-tree scope becomes the enumeration itself: every file the walk found and the child
		// handles, rather than every file in the type graph.
		index := make(map[string]struct{}, len(enumeration.Files))
		for _, fileName := range enumeration.Files {
			index[fileName] = struct{}{}
		}
		drawnFrom := enumeration
		return formatScope{
			FileNames:    enumeration.Files,
			index:        index,
			Description:  describeEnumeration(enumeration, len(enumeration.Files)),
			adamic:       enumeration.Adamic,
			joinsClaimed: true,
			fixtures:     &drawnFrom,
		}
	}

	// A narrow scope keeps its own file set, which is the named set, and reports how much of it the
	// formatter will actually see. A named `.a` file stays in it only if the walk admitted it and the
	// program holds it (claimAdamic).
	scope.adamic = enumeration.Adamic
	drawnFrom := enumeration
	scope.fixtures = &drawnFrom
	handled := make(map[string]struct{}, len(enumeration.Files))
	for _, fileName := range enumeration.Files {
		handled[fileName] = struct{}{}
	}

	for _, fileName := range enumeration.Adamic {
		handled[fileName] = struct{}{}
	}

	// A file found under a named directory is formatted only if the format walk offers it: never one .gitignore,
	// the format ignore list, the ignorePatterns or testdata keep out. One inside a nested repository stays, since the
	// walk never enters those and a named directory there is the caller asking for it, as it was before.
	offered := scope.FileNames[:0:0]
	leftOut := 0
	for _, fileName := range scope.FileNames {
		_, isWalked := scope.walked[fileName]
		_, isHandled := handled[fileName]
		if isWalked && !isHandled && !insideNestedRepository(enumeration, fileName) {
			leftOut++
			scope.unoffered = append(scope.unoffered, fileName)
			continue
		}
		offered = append(offered, fileName)
	}
	if leftOut > 0 {
		index := make(map[string]struct{}, len(offered))
		for _, fileName := range offered {
			index[fileName] = struct{}{}
		}
		scope.FileNames, scope.index = offered, index
		scope.Description = fmt.Sprintf(
			"%s, less %s under the named directories the format walk does not offer",
			scope.Description,
			counted(leftOut, "file", "files"),
		)
	}

	formattable := 0
	for _, fileName := range scope.FileNames {
		if _, present := handled[fileName]; present && !source_name.IsAdamic(fileName) {
			formattable++
		}
	}

	// An empty scope keeps the description that names where it looked, for the same reason narrowTo
	// keeps it: this function knows the population but not where the question was posed.
	//
	// The Everything guard is not redundant with the branch above. A whole-tree scope also has zero
	// FileNames, so without it a whole-tree scope that reached here would take this early return and
	// come back with Everything still set, and scopedTransform would then bypass filtering entirely
	// and offer the child files the walk never found. That is a real hole rather than a hypothetical:
	// it is what a mutation deleting the branch above produced, and no fixture could see it because
	// includes is never consulted for a scope that claims to be everything.
	if !scope.Everything && len(scope.FileNames) == 0 {
		return scope
	}
	if scope.Everything {
		// Unreachable through the branch above, and stated rather than assumed. A whole-tree scope that
		// arrives here has lost its enumeration, and answering with an empty narrow scope is a loud
		// wrong answer rather than a silent permissive one.
		return formatScope{
			index: map[string]struct{}{},
			Description: fmt.Sprintf(
				"nothing (a whole-tree scope reached narrowing without its enumeration, walked %s)",
				enumeration.Root,
			),
		}
	}

	scope.Description = fmt.Sprintf(
		"%s, %d the formatter handles · %s",
		scope.Description, formattable, describeEnumeration(enumeration, formattable),
	)
	return scope
}

// insideNestedRepository reports whether a file lies in a repository of its own below the walk's root, which the
// walk names and never enters.
func insideNestedRepository(enumeration format_files.Enumeration, fileName string) bool {
	for _, repository := range enumeration.NestedRepositories {
		directory := filepath.Join(enumeration.Root, filepath.FromSlash(repository))
		if strings.HasPrefix(fileName, directory+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// formatCandidates is the files the format phase should visit.
//
// A whole-tree scope hands back everything the enumeration found; a narrow scope hands back its own
// set, the named paths or the files not on record as formatted. Either way these are candidates rather than a promise:
// a file here still passes through the transform's own Handles check and can still come back declined, which is what
// keeps a skip visible instead of turning it into an absence.
//
// A scope with no formatter configured yields nothing, so a fix-only run visits exactly the files
// that had proposals and costs what it did before the format phase existed.
func (scope formatScope) formatCandidates() []string {
	return scope.FileNames
}
