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
	// names holds each run of letters, digits and underscores outside its comments, and what one holds between any two
	// underscores, which join a constant, a type and a field to what is read of it.
	names map[string]bool
	// symbols are the names it reaches in another package, each as "path/of/it.Name".
	symbols []string
	// isUnclosed is whether a comment in it never closes, so what follows is not read.
	isUnclosed bool
}

// isAssembly is whether a file is assembly, by its name.
func isAssembly(filename string) bool {
	return slices.Contains([]string{".s", ".S", ".sx"}, filepath.Ext(filename))
}

// readAssembly reads the assembly file at filename and each header it includes, headers' own among them, by a path from
// the file's folder, where the assembler looks, or from the header's, where a C compiler does. What the toolchain gives
// it, `go_asm.h` and `textflag.h`, is at neither.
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
		text, isClosed := withoutComments(string(contents))
		file.isUnclosed = file.isUnclosed || !isClosed
		for _, included := range file.add(text) {
			pending = append(pending, filepath.Join(filepath.Dir(filename), included),
				filepath.Join(filepath.Dir(current), included))
		}
	}
	return file, nil
}

// add records what text names, and is the path of each header it includes.
func (file *assemblyFile) add(text string) []string {
	for _, word := range identifierWords(text) {
		parts := strings.Split(word, "_")
		for first := range parts {
			for last := first; last < len(parts); last++ {
				file.names[strings.Join(parts[first:last+1], "_")] = true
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

// withoutComments is an assembly file's text with each comment a space, so a name in prose is no use of it, and whether
// every comment closes. What a quoted string holds opens none.
func withoutComments(contents string) (string, bool) {
	var kept strings.Builder
	for text := contents; text != ""; {
		start := strings.IndexAny(text, "/\"'`")
		if start < 0 {
			kept.WriteString(text)
			break
		}
		kept.WriteString(text[:start])
		text = text[start:]
		switch {
		case strings.HasPrefix(text, "//"):
			_, rest, _ := strings.Cut(text, "\n")
			kept.WriteString("\n")
			text = rest
		case strings.HasPrefix(text, "/*"):
			_, rest, isClosed := strings.Cut(text[2:], "*/")
			if !isClosed {
				return kept.String(), false
			}
			kept.WriteString(" ")
			text = rest
		default:
			end := quotedEnd(text)
			kept.WriteString(text[:end])
			text = text[end:]
		}
	}
	return kept.String(), true
}

// quotedEnd is the length of the quoted string text starts with, or 1 where it starts with none: a slash, or a quote
// that nothing on its line closes.
func quotedEnd(text string) int {
	for index := 1; index < len(text) && text[0] != '/' && text[index] != '\n'; index++ {
		if text[index] == '\\' && text[0] != '`' {
			index++
		} else if text[index] == text[0] {
			return index + 1
		}
	}
	return 1
}
