package tailwind_entry_point

import (
	"encoding/json"
	"errors"
	"fmt"
)

// EntryPointPaths is upstream's `entryPoint`: the stylesheet a project names, as one path or, in settings, as an
// ordered list of candidates of which the first that exists is read (option_schema.SettingsLists). A list lets one
// set serve projects that keep their stylesheet in different places, as cohere:system-inc/structure does for a
// project that has moved its theme to source/theme/styles/theme.css and one that still keeps it at
// app/_theme/styles/theme.css (#e9cv52v). An empty string names nothing, as it always has.
type EntryPointPaths []string

// UnmarshalJSON reads a string or a list of strings. A list holding nothing, or holding anything but a non-empty
// string, is refused by name: it names no stylesheet, and reading it as unset would pass it over silently.
func (paths *EntryPointPaths) UnmarshalJSON(raw []byte) error {
	var single string
	if json.Unmarshal(raw, &single) == nil {
		*paths = nil
		if single != "" {
			*paths = EntryPointPaths{single}
		}
		return nil
	}
	var list []string
	if decodeError := json.Unmarshal(raw, &list); decodeError != nil {
		return fmt.Errorf("entryPoint is a path or a list of paths: %w", decodeError)
	}
	if len(list) == 0 {
		return errors.New("entryPoint's list names no path, so it names no stylesheet: write one path or more")
	}
	for index, path := range list {
		if path == "" {
			return fmt.Errorf("entryPoint's list names an empty path at %d: every candidate is a path", index)
		}
	}
	*paths = list
	return nil
}

// MarshalJSON writes the paths as they read: one as a string, more as a list.
func (paths EntryPointPaths) MarshalJSON() ([]byte, error) {
	if len(paths) == 1 {
		return json.Marshal(paths[0])
	}
	return json.Marshal([]string(paths))
}
