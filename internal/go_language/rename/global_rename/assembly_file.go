package global_rename

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

// assemblyFile is what one assembly file, with the headers it includes, can name of a package's declarations. The
// assembler reads them from the `go_asm.h` the compiler writes, a constant as const_Name, a type's size as Name__size
// and a field's offset as Type_field, and names a function or variable of its own package as ·Name and of another as
// example·com∕path∕of∕it·Name.
type assemblyFile struct {
	relative string
	// names holds each run of letters, digits and underscores outside its comments, and what one holds before and after
	// each underscore, which joins a constant, a type and a field to what is read of it.
	names map[string]bool
	// symbols are the names it reaches in another package, each as "path/of/it.Name".
	symbols []string
}

// isAssembly is whether a file is assembly, by its name.
func isAssembly(filename string) bool {
	return slices.Contains([]string{".s", ".S", ".sx"}, filepath.Ext(filename))
}

// readAssembly reads the assembly file at filename and each header it includes by a path that leads to one. What the
// toolchain gives it, `go_asm.h` and `textflag.h`, is at none.
func readAssembly(filename string, relative string) (*assemblyFile, error) {
	file := &assemblyFile{relative: relative, names: map[string]bool{}}
	read := map[string]bool{}
	pending := []string{filename}
	for len(pending) > 0 {
		current := filepath.Clean(pending[0])
		pending = pending[1:]
		if read[current] {
			continue
		}
		read[current] = true
		contents, readError := os.ReadFile(current)
		if errors.Is(readError, fs.ErrNotExist) {
			continue
		}
		if readError != nil {
			return nil, readError
		}
		for _, included := range file.add(withoutComments(string(contents))) {
			pending = append(pending, filepath.Join(filepath.Dir(current), included))
		}
	}
	return file, nil
}

// add records what text names, and is the path of each header it includes.
func (file *assemblyFile) add(text string) []string {
	for _, word := range identifierWords(text) {
		file.names[word] = true
		for index, character := range word {
			if character == '_' {
				file.names[word[:index]], file.names[word[index+1:]] = true, true
			}
		}
	}
	for _, token := range strings.FieldsFunc(text, func(character rune) bool {
		return unicode.IsSpace(character) || strings.ContainsRune("$,()<>+*", character)
	}) {
		// The last dot is the name's own, and any before it the path's.
		if last := strings.LastIndex(token, "·"); last > 0 {
			path := strings.NewReplacer("·", ".", "∕", "/").Replace(token[:last])
			file.symbols = append(file.symbols, path+"."+leadingIdentifier(token[last+len("·"):]))
		}
	}
	var included []string
	for line := range strings.Lines(text) {
		directive, path, isQuoted := strings.Cut(line, `"`)
		if isQuoted && strings.ReplaceAll(strings.TrimSpace(directive), " ", "") == "#include" {
			header, _, _ := strings.Cut(path, `"`)
			included = append(included, header)
		}
	}
	return included
}

// withoutComments is an assembly file's text with each comment a space, so a name in prose is no use of it.
func withoutComments(contents string) string {
	var kept strings.Builder
	for text := contents; text != ""; {
		before, after, isFound := strings.Cut(text, "/")
		kept.WriteString(before)
		if !isFound {
			break
		}
		switch {
		case strings.HasPrefix(after, "/"):
			_, rest, _ := strings.Cut(after, "\n")
			kept.WriteString("\n")
			text = rest
		case strings.HasPrefix(after, "*"):
			_, rest, _ := strings.Cut(after[1:], "*/")
			kept.WriteString(" ")
			text = rest
		default:
			kept.WriteString("/")
			text = after
		}
	}
	return kept.String()
}
