package typescript_literal

import (
	"cmp"
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
)

// Position is a one-based line and column of a Cohere.ts.
type Position struct {
	Line   int
	Column int
}

// RuleKeyPositions is each place a Cohere.ts names the rule name, in the order they stand: its own row, or where it has
// none the reason or the departure it gives for one, and then its row in each override.
func RuleKeyPositions(text string, name string) []Position {
	sourceFile := parseText(text)
	var positions []Position
	add := func(property *ast.Node) bool {
		line, column, isWritten := positionOf(sourceFile, property)
		if isWritten {
			positions = append(positions, Position{Line: line, Column: column})
		}
		return isWritten
	}
	for _, key := range []string{"rules", "reasons", "departures"} {
		if add(entryOf(sourceFile, key, name)) {
			break
		}
	}
	for _, override := range overridesOf(sourceFile) {
		add(overrideRule(override, name))
	}
	slices.SortStableFunc(positions, func(one Position, other Position) int {
		return cmp.Or(cmp.Compare(one.Line, other.Line), cmp.Compare(one.Column, other.Column))
	})
	return positions
}

// OverrideRuleRemovals is what taking the rules names out of every override of a Cohere.ts takes with it, as
// EntryRemovals takes an entry out: in the order they stand and none overlapping. An override that says nothing else
// for its files goes whole, and `overrides` with the last of them.
func OverrideRuleRemovals(text string, names []string) []Removal {
	sourceFile := parseText(text)
	overrides := overridesOf(sourceFile)
	var taken []*ast.Node
	emptied := 0
	for _, override := range overrides {
		var rules []*ast.Node
		for _, name := range names {
			if rule := overrideRule(override, name); rule != nil && !slices.Contains(rules, rule) {
				rules = append(rules, rule)
			}
		}
		if len(rules) == 0 {
			continue
		}
		block := propertyOf(override, "rules")
		switch {
		case len(rules) < len(block.AsPropertyAssignment().Initializer.AsObjectLiteralExpression().Properties.Nodes):
			taken = append(taken, rules...)
		case propertyOf(override, "rulesFrom") != nil:
			taken = append(taken, block)
		default:
			taken = append(taken, override)
			emptied++
		}
	}
	if emptied > 0 && emptied == len(overrides) {
		taken = []*ast.Node{topLevelProperty(sourceFile, "overrides")}
	}
	var removals []Removal
	for _, node := range taken {
		removals = append(removals, removalOf(sourceFile, text, node))
	}
	SortRemovals(removals)
	return removals
}

// SortRemovals puts removals in the order they stand.
//
// Mutates: removals they are put in order
func SortRemovals(removals []Removal) {
	slices.SortFunc(removals, func(one Removal, other Removal) int { return cmp.Compare(one.Start, other.Start) })
}

// overridesOf is the elements of a Cohere.ts's `overrides`, none where it writes no list.
func overridesOf(sourceFile *ast.SourceFile) []*ast.Node {
	block := topLevelProperty(sourceFile, "overrides")
	if block == nil || block.AsPropertyAssignment().Initializer.Kind != ast.KindArrayLiteralExpression {
		return nil
	}
	return block.AsPropertyAssignment().Initializer.AsArrayLiteralExpression().Elements.Nodes
}

// overrideRule is the property named name in override's `rules`, or nil.
func overrideRule(override *ast.Node, name string) *ast.Node {
	block := propertyOf(override, "rules")
	if block == nil {
		return nil
	}
	return propertyOf(block.AsPropertyAssignment().Initializer, name)
}
