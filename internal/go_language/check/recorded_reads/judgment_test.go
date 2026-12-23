package recorded_reads

import (
	"cmp"
	"errors"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"

	"github.com/system-inc/cohere/internal/go_language/build_reads"
	"github.com/system-inc/cohere/internal/go_language/check"
)

// measured is a build whose verdicts measure an unexported field's type as a real build's do, by the method the overlay
// adds (comparedPlacings).
type measured interface{ MeasureReadsBy(sizes types.Sizes) }

// judge holds what actions, owner's, read of other packages to what a verdict on reads, owner's recorded ones,
// compares, and adds what it came to into result.
//
// Mutates: result gains owner's judgment
func judge(
	heard *listener,
	owner *packages.Package,
	reads *build_reads.Reads,
	actions []*collector,
	result *judged,
) error {
	if owner.IllTyped {
		result.Declined = append(result.Declined, decline{Package: owner.PkgPath, Why: declinedForErrors})
		return nil
	}
	closure := map[string]*types.Package{}
	var imports []string
	for reached := range build_reads.ClosurePackages(owner.Types.Imports()) {
		closure[reached.Path()] = reached
	}
	for _, imported := range owner.Types.Imports() {
		imports = append(imports, imported.Path())
	}
	host, build := check.NewReadsBuild(), check.NewReadsBuild()
	for _, side := range []*check.ReadsBuild{host, build} {
		measures, isMeasured := any(side).(measured)
		if !isMeasured {
			return errors.New("this child was built without the lines that say what a verdict compares")
		}
		measures.MeasureReadsBy(owner.TypesSizes)
	}
	holds, why := false, ""
	compared := newComparison(heard.hearCompared(owner.Types, func() {
		holds, why = check.TypesHold(check.Restoring{Path: owner.PkgPath, Name: owner.Name, Imports: imports,
			Reads: reads, Assembly: hasAssembly(owner)}, closure, nil, host, build)
	}))
	if !holds {
		result.Declined = append(result.Declined, decline{Package: owner.PkgPath, Why: why})
		return nil
	}
	result.Packages++
	hold := func(key readKey, by readBy, isAnswered func(readKey) bool) {
		of := nameOf(heard, key, closure)
		switch {
		// unsafe is the type checker's own, the same in every build.
		case key.scope == types.Unsafe.Scope():
		case of == "" && key.scope != nil && by.name != byChecker:
			result.Unheld = append(result.Unheld, gap{Kind: key.kind, Of: "a package it doesn't import", Name: key.name,
				By: by.name, Reader: by.place(), Package: owner.PkgPath})
		case of == "":
			result.Unplaced++
		case key.kind == kindPackage && by.name == byChecker && !bindsPackageName(owner, closure, key):
		case !compared.holds(key) && !isAnswered(key):
			result.Unheld = append(result.Unheld, gap{Kind: key.kind, Of: of, Name: key.name, By: by.name,
				Reader: by.place(), Package: owner.PkgPath})
		case by.name == byChecker:
			result.HeldOfChecker++
		case by.name == askingRule.Analyzer.Name:
			result.HeldOfAsking++
		default:
			result.Held++
			result.Readers[by.name] = true
		}
	}
	for _, action := range actions {
		if action.by != askingRule.Analyzer.Name {
			continue
		}
		for key := range action.reads {
			result.Asked[nameOf(heard, key, closure)] = true
		}
	}
	for key, by := range readsOf(actions) {
		hold(key, by, func(readKey) bool { return false })
	}
	for asks, walks := range walksOf(actions) {
		isAnswered := typesWalked(compared, owner.Types, asks).answers
		for key, by := range readsOf(walks) {
			by.asking = asks.asked
			hold(key, by, isAnswered)
		}
	}
	return nil
}

// walksOf are the questions actions asked of a type and all it holds, with what each action read asking it.
func walksOf(actions []*collector) map[walk][]*collector {
	walks := map[walk][]*collector{}
	for _, action := range actions {
		for asks, walked := range action.walks {
			walks[asks] = append(walks[asks], walked)
		}
	}
	return walks
}

// hasAssembly reports whether owner has assembly files, as the host tells a verdict (check's restoringOf).
func hasAssembly(owner *packages.Package) bool {
	return slices.ContainsFunc(owner.OtherFiles, func(file string) bool { return strings.HasSuffix(file, ".s") })
}

// readBy is who made a read, a rule's analyzer or the type checker, by which stack, and the type it asked a question of
// as a walk, nil for none.
type readBy struct {
	name   string
	stack  []uintptr
	asking types.Type
}

// place is where by read, worked out for a gap alone: a tree's packages make millions of reads.
func (by readBy) place() string {
	place := readerOf(by.stack)
	if by.name == byChecker {
		place = checkedAt(by.stack)
	}
	if by.asking != nil {
		place += ", asking of " + by.asking.String()
	}
	return place
}

// rank orders who a read made by several is told as: a rule's before askingRule's, and either's before the type
// checker's.
func (by readBy) rank() int {
	switch by.name {
	case byChecker:
		return 2
	case askingRule.Analyzer.Name:
		return 1
	default:
		return 0
	}
}

// readsOf are the reads of actions, each once, by who comes first (rank), and of those by name and stack.
func readsOf(actions []*collector) map[readKey]readBy {
	made := map[readKey]readBy{}
	for _, action := range actions {
		for key, stack := range action.reads {
			by := readBy{name: action.by, stack: stack}
			earlier, isKnown := made[key]
			if !isKnown || cmp.Or(cmp.Compare(by.rank(), earlier.rank()), cmp.Compare(by.name, earlier.name),
				slices.Compare(by.stack, earlier.stack)) < 0 {
				made[key] = by
			}
		}
	}
	return made
}

// bindsPackageName reports whether a file of owner imports the package key reads the name of and gives it no name of
// its own, so the name binds there: the type checker reads the name of each import, and uses it of these alone.
func bindsPackageName(owner *packages.Package, closure map[string]*types.Package, key readKey) bool {
	for _, file := range owner.Syntax {
		for _, imported := range file.Imports {
			path := strings.Trim(imported.Path.Value, "\"`")
			if listed := owner.Imports[path]; listed != nil {
				path = listed.PkgPath
			}
			if imported.Name == nil && closure[path] != nil && closure[path].Scope() == key.scope {
				return true
			}
		}
	}
	return false
}

// nameOf is what key is a read of, by its package's path, a dot and its name, and empty when it is of no package of
// closure, by path: an underlying type is another package's only when one there declares a type name with it.
func nameOf(heard *listener, key readKey, closure map[string]*types.Package) string {
	switch {
	case key.of != nil:
		return key.of.Pkg().Path() + "." + key.of.Name()
	case key.scope != nil:
		for path, reached := range closure {
			if reached.Scope() == key.scope && reached != types.Unsafe {
				return path
			}
		}
		return ""
	}
	for _, owner := range heard.ownersOf(key.under) {
		if closure[owner.Pkg().Path()] == owner.Pkg() {
			return owner.Pkg().Path() + "." + owner.Name()
		}
	}
	return ""
}
