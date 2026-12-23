package settings

import (
	"cmp"
	"slices"

	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// RestatedRule is a rule a project's own settings file sets to exactly what the file it extends already says, so its
// row, and the departure beside it when it has one, could go and every file would be judged alike.
//
// It comes about through nobody's mistake: a set turns on a rule the project had turned on for itself, with a departure
// saying so. Refusing the file then stopped every check of a project that was ahead of its set, and a repository
// shared by projects on different cohere releases had no form that loaded under both (#mjh873q). So it loads, and the
// run reports it.
type RestatedRule struct {
	// File is the settings file, and Name the rule's key as the file writes it.
	File string
	Name string
	// HasRow is whether the file's top-level rules write it. A departure can stand for an override that covers every
	// file instead, and then only the departure is without use at this name.
	HasRow bool
	// HasDeparture is whether the file names it under `departures` and departs from nothing.
	HasDeparture bool
}

// restatedRules gathers one settings file's restated rules as its rows and overrides are read.
type restatedRules struct {
	layer settings_file.Layer
	// rows are the names whose top-level row says what the file below does, and overrides those an override that covers
	// every file sets to it.
	rows      map[string]bool
	overrides map[string]bool
}

func newRestatedRules(layer settings_file.Layer) *restatedRules {
	return &restatedRules{layer: layer, rows: map[string]bool{}, overrides: map[string]bool{}}
}

// holds is whether the file sets name, somewhere that a departure answers for, to what the file below says.
func (restated *restatedRules) holds(name string) bool {
	return restated.rows[name] || restated.overrides[name]
}

// found is the file's restated rules by name, where departed holds the names that do differ from the file below. A row
// that turns a rule off and says why under `reasons` is none, since its reason is something the file below doesn't say.
func (restated *restatedRules) found(departed map[string]bool) []RestatedRule {
	var found []RestatedRule
	names := map[string]bool{}
	for name := range restated.rows {
		names[name] = true
	}
	for name := range restated.overrides {
		names[name] = true
	}
	for name := range names {
		_, isNamed := restated.layer.Raw.Departures[name]
		_, isReasoned := restated.layer.Raw.Reasons[name]
		one := RestatedRule{
			File:         restated.layer.Path,
			Name:         name,
			HasRow:       restated.rows[name] && !isReasoned,
			HasDeparture: isNamed && !departed[name],
		}
		if one.HasRow || one.HasDeparture {
			found = append(found, one)
		}
	}
	slices.SortFunc(found, func(one RestatedRule, other RestatedRule) int { return cmp.Compare(one.Name, other.Name) })
	return found
}
