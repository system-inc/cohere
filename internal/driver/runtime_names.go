package driver

import (
	"encoding/json"
	"strings"
)

// runtimeNames is the runtimes a type error names, in name order, joined by ", ". Kept as text so a runFinding stays
// comparable, since a run's format-ignore findings are told apart by comparing them whole (formatIgnores.reported),
// and written to `--json` as the list of names. Empty names none, and `--json` leaves it out.
type runtimeNames string

// runtimeNamesOf is names as a runFinding holds them.
func runtimeNamesOf(names []string) runtimeNames {
	return runtimeNames(strings.Join(names, ", "))
}

// MarshalJSON writes the names as a list.
func (names runtimeNames) MarshalJSON() ([]byte, error) {
	return json.Marshal(strings.Split(string(names), ", "))
}
