package typescript_timing_project

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
)

// importWidth is the most columns an import takes on one line, the width cohere formats TypeScript to.
const importWidth = 120

// sourceFile is a file as its template writes it, before its imports, which are read off its body so that no template
// has to say what each choice of the module's index makes it use.
type sourceFile struct {
	path string
	body string
}

// export is a name a file exports, the specifier it is imported by, and its kind as the declaration spells it.
type export struct {
	specifier string
	kind      string
}

var (
	exportDeclaration = regexp.MustCompile(`(?m)^export (interface|type|class|function|const) (\w+)`)
	identifier        = regexp.MustCompile(`\w+`)
	lineComment       = regexp.MustCompile(`(?m)^\s*//.*$`)
)

// exportsOf is every name the project's TypeScript exports, by the name. React's own types are declared for the
// compiler and imported as the package they stand for, so they are none of these.
func exportsOf(sources []sourceFile) map[string]export {
	exports := map[string]export{}
	for _, source := range sources {
		if !source.isTypeScript() {
			continue
		}
		specifier := "@project/" + strings.TrimSuffix(strings.TrimSuffix(source.path, ".tsx"), ".ts")
		for _, declaration := range exportDeclaration.FindAllStringSubmatch(source.body, -1) {
			exports[declaration[2]] = export{specifier: specifier, kind: declaration[1]}
		}
	}
	return exports
}

// isTypeScript reports whether the file is a module of the project's own.
func (source sourceFile) isTypeScript() bool {
	return strings.HasPrefix(source.path, "source/") && !strings.HasSuffix(source.path, ".d.ts") &&
		(strings.HasSuffix(source.path, ".ts") || strings.HasSuffix(source.path, ".tsx"))
}

// withImports is the file with an import for each name its body uses and another file exports, under the headings and
// in the order cohere asks for.
func (source sourceFile) withImports(exports map[string]export) string {
	if !source.isTypeScript() {
		return source.body
	}
	code := lineComment.ReplaceAllString(source.body, "")
	own := map[string]bool{}
	for _, declaration := range exportDeclaration.FindAllStringSubmatch(code, -1) {
		own[declaration[2]] = true
	}
	names := identifier.FindAllString(code, -1)
	slices.Sort(names)
	bySpecifier := map[string][]string{}
	var specifiers []string
	for _, name := range slices.Compact(names) {
		exported, found := exports[name]
		if !found || own[name] {
			continue
		}
		if len(bySpecifier[exported.specifier]) == 0 {
			specifiers = append(specifiers, exported.specifier)
		}
		bySpecifier[exported.specifier] = append(bySpecifier[exported.specifier], name)
	}
	slices.Sort(specifiers)

	var written strings.Builder
	if strings.HasSuffix(source.path, ".tsx") {
		written.WriteString("'use client'; // Uses client-only features\n\n")
	}
	if slices.Contains(names, "React") {
		written.WriteString("// Dependencies - Platform\nimport React from 'react';\n\n")
	}
	if len(specifiers) > 0 {
		written.WriteString("// Dependencies - Project\n")
		for _, specifier := range specifiers {
			written.WriteString(importOf(specifier, bySpecifier[specifier], exports, code))
		}
		written.WriteString("\n")
	}
	written.WriteString(strings.TrimLeft(source.body, "\n"))
	return written.String()
}

// importOf is the import of the names from the specifier, sorted without regard to case, on one line where it fits and
// a line a name where it doesn't, each type marked, or the whole import when they are all types.
func importOf(specifier string, names []string, exports map[string]export, code string) string {
	slices.SortFunc(names, func(left string, right string) int {
		return cmp.Compare(strings.ToLower(left), strings.ToLower(right))
	})
	opening := "import type { "
	isType := func(name string) bool { return isTypeOnly(name, exports[name].kind, code) }
	marked := slices.Clone(names)
	if slices.ContainsFunc(names, func(name string) bool { return !isType(name) }) {
		opening = "import { "
		for index, name := range names {
			if isType(name) {
				marked[index] = "type " + name
			}
		}
	}
	line := opening + strings.Join(marked, ", ") + " } from '" + specifier + "';\n"
	if len(line)-1 <= importWidth {
		return line
	}
	return strings.TrimSuffix(opening, " ") + "\n    " + strings.Join(marked, ",\n    ") + ",\n} from '" + specifier +
		"';\n"
}

// isTypeOnly reports whether the code uses the name as a type alone: an interface or a type always, and a class where
// nothing extends it or makes one.
func isTypeOnly(name string, kind string, code string) bool {
	switch kind {
	case "interface", "type":
		return true
	case "class":
		return !strings.Contains(code, "extends "+name) && !strings.Contains(code, "new "+name)
	}
	return false
}
