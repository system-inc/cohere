package driver

import (
	"encoding/json"
	"strings"
)

// runtimeNames is the runtimes a type error names, in name order, joined by NUL, which no name holds: a nested
// repository's runtime is named by the repository's path too (projectRuntime.label), and a path may hold a comma. Kept
// as text so a runFinding stays comparable, since a run's format-ignore findings are told apart by comparing them whole
// (formatIgnores.reported), and written to `--json` as the list of names. Empty names none, and `--json` leaves it
// out.
type runtimeNames string

// runtimeNamesSeparator is what joins the names.
const runtimeNamesSeparator = "\x00"

// runtimeNamesOf is names as a runFinding holds them.
func runtimeNamesOf(names []string) runtimeNames {
	return runtimeNames(strings.Join(names, runtimeNamesSeparator))
}

// list is the names one by one, none for empty names.
func (names runtimeNames) list() []string {
	if names == "" {
		return nil
	}
	return strings.Split(string(names), runtimeNamesSeparator)
}

// MarshalJSON writes the names as a list.
func (names runtimeNames) MarshalJSON() ([]byte, error) {
	return json.Marshal(names.list())
}
