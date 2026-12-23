package generated_project

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// typeMark goes before an imported name that is a type.
const typeMark = "type "

// longestLine is the width the standard format breaks a line past.
const longestLine = 120

// imported is the names a file imports, by the path of the file each is from.
type imported map[string][]string

// add imports name from path, once, typeMark before a name that is a type.
func (names imported) add(path string, name string) {
	if !slices.Contains(names[path], name) {
		names[path] = append(names[path], name)
	}
}

// text is the import statements, by path, each with its names sorted by letter, whatever their case.
func (names imported) text() string {
	var written strings.Builder
	for _, path := range slices.Sorted(maps.Keys(names)) {
		sorted := slices.SortedFunc(slices.Values(names[path]), func(one string, other string) int {
			return strings.Compare(strings.ToLower(strings.TrimPrefix(one, typeMark)),
				strings.ToLower(strings.TrimPrefix(other, typeMark)))
		})
		// A statement of types alone says so once, before its names.
		keyword := "import"
		if !slices.ContainsFunc(sorted, func(name string) bool { return !strings.HasPrefix(name, typeMark) }) {
			keyword = "import type"
			for index, name := range sorted {
				sorted[index] = strings.TrimPrefix(name, typeMark)
			}
		}
		line := fmt.Sprintf("%s { %s } from '@project/%s';", keyword, strings.Join(sorted, ", "), path)
		if len(line) > longestLine {
			line = fmt.Sprintf("%s {\n    %s,\n} from '@project/%s';", keyword, strings.Join(sorted, ",\n    "), path)
		}
		written.WriteString(line + "\n")
	}
	return written.String()
}
