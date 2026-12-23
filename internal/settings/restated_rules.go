package settings

import (
	"cmp"
	"slices"

	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// RestatedRule is a rule a project's own settings file names under `departures` and sets to exactly what the file it
// extends already says, so the departure departs from nothing, and it and its row could go and every file would be
// judged alike.
//
// It comes about through nobody's mistake: a set turns on a rule the project had turned on for itself, with a
// departure saying so. Refusing the file would stop every check of a project that was ahead of its set, and leave a
// repository shared by projects on different cohere releases no form that loads under both (#mjh873q). So it loads,
// and the run reports it.
//
// A row with no departure is none. It is a person's own word, which holds whatever the set comes to say, and outside
// our tiers nobody owes a departure, so reporting it would fail a project each time a set caught up with it.
type RestatedRule struct {
	// File is the settings file, and Name the rule's key as the file writes it.
	File string
	Name string
	// SaidBy is the file below that already says it, a path or the name of a set cohere carries.
	SaidBy string
	// HasRow is whether a row under the file's top-level rules goes with the departure. There is none where the
	// departure stood for an override that covers every file, and one over a detected set stays
	// (keepRowsOverDetectedSets).
	HasRow bool
}

// restatedRules gathers one settings file's restated rules as its rows and overrides are read.
type restatedRules struct {
	layer settings_file.Layer
	// rows are the names whose top-level row says what the file below does, and overrides those an override that covers
	// every file sets to it, each with the file below that says it.
	rows      map[string]string
	overrides map[string]string
}

func newRestatedRules(layer settings_file.Layer) *restatedRules {
	return &restatedRules{layer: layer, rows: map[string]string{}, overrides: map[string]string{}}
}

// holds is whether the file sets name, somewhere that a departure answers for, to what the file below says.
func (restated *restatedRules) holds(name string) bool {
	return restated.rows[name] != "" || restated.overrides[name] != ""
}

// found is the file's restated rules by name, where departed holds the names that do differ from the file below.
func (restated *restatedRules) found(departed map[string]bool) []RestatedRule {
	var found []RestatedRule
	for name := range restated.layer.Raw.Departures {
		if departed[name] || !restated.holds(name) {
			continue
		}
		found = append(found, RestatedRule{
			File:   restated.layer.Path,
			Name:   name,
			SaidBy: cmp.Or(restated.rows[name], restated.overrides[name]),
			HasRow: restated.rows[name] != "",
		})
	}
	slices.SortFunc(found, func(one RestatedRule, other RestatedRule) int { return cmp.Compare(one.Name, other.Name) })
	return found
}

// keepRowsOverDetectedSets has each row that says what a detected set does stay when its departure goes. A project
// under zero config extends none of those sets: cohere picks them by what its files show, so the row still holds once a
// file changes and a set no longer fits.
//
// Mutates: restated a row over a detected set is the project's to keep
func keepRowsOverDetectedSets(restated []RestatedRule) {
	for index := range restated {
		if settings_file.IsSet(restated[index].SaidBy) {
			restated[index].HasRow = false
		}
	}
}
