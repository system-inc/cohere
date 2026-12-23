package driver

import (
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// guardedFile is a file whose rules' fixes the guard judges: its place in the results, what every fix made of it, and
// what is left of that once some are held.
type guardedFile struct {
	index int
	fixed edit.SettledFile
	// made is the file as the run would leave it: settled without the fixes of the rules holds names.
	made  edit.SettledFile
	holds []*typeHold
	// whole is whether every fix is held, so made is the file formatted alone.
	whole bool
	// variants is the file settled without some rules' fixes, by variantKey. The empty key is without any rule's.
	variants map[string]edit.SettledFile
}

// landing is the rules whose fixes made has, in the order they first landed. The removal of a dead directive is left
// out: it takes out a comment, which changes no type.
func (file *guardedFile) landing() []string {
	var names []string
	for _, applied := range file.made.Result.Applied {
		if applied.RuleName != settings.UnusedDisable && !slices.Contains(names, applied.RuleName) {
			names = append(names, applied.RuleName)
		}
	}
	return names
}

// without is the variant of file with the fixes of rules left out beside those held already. With rules every one that
// lands, it is the plain file, so that what a rule would first propose once they are gone isn't in it. With none, it is
// what the holds leave, where a dead directive's removal still lands though no rule's fix does.
func (file *guardedFile) without(rules []string) fileVariant {
	if file.whole || len(rules) > 0 && !slices.ContainsFunc(file.landing(), func(name string) bool {
		return !slices.Contains(rules, name)
	}) {
		return fileVariant{file: file, plain: true}
	}
	return fileVariant{file: file, leftOut: file.heldAnd(rules)}
}

// heldAnd is the rules held in file and rules, sorted.
func (file *guardedFile) heldAnd(rules []string) []string {
	names := slices.Clone(rules)
	for _, hold := range file.holds {
		names = append(names, hold.rules...)
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// holdWhole holds every fix of file for hold, whose rules it fills in: each that landed and isn't held already.
func (file *guardedFile) holdWhole(hold typeHold) {
	held, whole := file.heldAnd(nil), hold
	for _, applied := range slices.Concat(file.fixed.Result.Applied, file.made.Result.Applied) {
		if !slices.Contains(held, applied.RuleName) && !slices.Contains(whole.rules, applied.RuleName) {
			whole.rules = append(whole.rules, applied.RuleName)
		}
	}
	file.whole = true
	if len(whole.rules) > 0 {
		file.holds = append(file.holds, &whole)
	}
}

// holdNaming is the one of holds that is for ruleName's fixes, or nil.
func holdNaming(holds []*typeHold, ruleName string) *typeHold {
	for _, hold := range holds {
		if slices.Contains(hold.rules, ruleName) {
			return hold
		}
	}
	return nil
}

// heldByTypes is each of proposed, the findings whose repairs the fix pass was handed by file, whose rule's fixes in
// its file holds holds.
func heldByTypes(holds map[string][]*typeHold, proposed map[string][]rule.Diagnostic) []heldRepair {
	fileNames := make([]string, 0, len(holds))
	for fileName := range holds {
		fileNames = append(fileNames, fileName)
	}
	slices.Sort(fileNames)
	var held []heldRepair
	for _, fileName := range fileNames {
		for _, diagnostic := range proposed[fileName] {
			if hold := holdNaming(holds[fileName], diagnostic.RuleName); hold != nil {
				held = append(held, heldRepairOf(
					repairCandidate{fileName: fileName, diagnostic: diagnostic},
					fixHeld{Reason: hold.reason()},
				))
			}
		}
	}
	return held
}

// unnamedHold is a hold with rules that found nothing in its file before this run's other fixes and its formatting, so
// no finding says their fixes were held.
type unnamedHold struct {
	fileName string
	rules    []string
	reason   string
}

// holdsNoFindingNames is each of holds, by file, with a rule none of proposed, its file's findings, is of, in name
// order.
func holdsNoFindingNames(holds map[string][]*typeHold, proposed map[string][]rule.Diagnostic) []unnamedHold {
	var unnamed []unnamedHold
	for fileName, inFile := range holds {
		for _, hold := range inFile {
			var rules []string
			for _, ruleName := range hold.rules {
				if !slices.ContainsFunc(proposed[fileName], func(diagnostic rule.Diagnostic) bool {
					return diagnostic.RuleName == ruleName
				}) {
					rules = append(rules, ruleName)
				}
			}
			if len(rules) > 0 {
				unnamed = append(unnamed, unnamedHold{fileName: fileName, rules: rules, reason: hold.reason()})
			}
		}
	}
	slices.SortStableFunc(unnamed, func(left unnamedHold, right unnamedHold) int {
		return strings.Compare(left.fileName, right.fileName)
	})
	return unnamed
}
