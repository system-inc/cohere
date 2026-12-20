package tailwind_entry_point

import "strings"

// ConfigurationPaths are the stylesheet paths a location names, in the order they are looked for, held as one
// string so a location stays comparable and keys the design system's cache: the paths joined by a zero byte, which
// no path holds.
type ConfigurationPaths string

// configurationPathSeparator joins ConfigurationPaths.
const configurationPathSeparator = "\x00"

// ConfigurationPathsOf holds the paths, in order.
func ConfigurationPathsOf(paths ...string) ConfigurationPaths {
	return ConfigurationPaths(strings.Join(paths, configurationPathSeparator))
}

// List is the paths, in order, and none when the location names none.
func (paths ConfigurationPaths) List() []string {
	if paths == "" {
		return nil
	}
	return strings.Split(string(paths), configurationPathSeparator)
}
