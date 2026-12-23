package global_rename

import (
	"os"
	"strings"
	"unicode"
)

// assemblyFile is what one assembly file, or a header one includes, can name of a package's declarations. The assembler
// reads them from the `go_asm.h` the compiler writes, a constant as const_Name, a type's size as Name__size and a
// field's offset as Type_field, and names a function or variable of its own package as ·Name and of another as
// path∕of∕it·Name.
type assemblyFile struct {
	relative string
	// words are the runs of letters, digits and underscores outside its comments.
	words []string
	// symbols are the names it reaches in another package, each as "path/of/it.Name".
	symbols map[string]bool
}

// isAssembly reports whether a file is assembly, or a header assembly may include.
func isAssembly(filename string) bool {
	for _, extension := range []string{".s", ".S", ".sx", ".h"} {
		if strings.HasSuffix(filename, extension) {
			return true
		}
	}
	return false
}

func readAssembly(filename string, relative string) (*assemblyFile, error) {
	contents, readError := os.ReadFile(filename)
	if readError != nil {
		return nil, readError
	}
	file := &assemblyFile{relative: relative, symbols: map[string]bool{}}
	text := withoutComments(string(contents))
	file.words = strings.FieldsFunc(text, func(character rune) bool {
		return character != '_' && !unicode.IsLetter(character) && !unicode.IsDigit(character)
	})
	for _, token := range strings.FieldsFunc(text, func(character rune) bool {
		return unicode.IsSpace(character) || strings.ContainsRune("$,()<>+*", character)
	}) {
		path, name, isSymbol := strings.Cut(token, "·")
		if isSymbol && path != "" {
			file.symbols[strings.ReplaceAll(path, "∕", "/")+"."+leadingIdentifier(name)] = true
		}
	}
	return file, nil
}

// names reports whether the file, in a declaration's own package, spells name as the assembler can: alone, or as one
// side of an underscore, which joins a constant, a type and a field to what is read of it.
func (file *assemblyFile) names(name string) bool {
	for _, word := range file.words {
		if word == name || strings.HasSuffix(word, "_"+name) || strings.HasPrefix(word, name+"_") {
			return true
		}
	}
	return false
}

// withoutComments is an assembly file's text with each comment a space, so a name in prose is no use of it.
func withoutComments(contents string) string {
	var kept strings.Builder
	text := contents
	for text != "" {
		start := strings.IndexByte(text, '/')
		if start < 0 || start+1 == len(text) {
			break
		}
		end := ""
		switch text[start+1] {
		case '/':
			end = "\n"
		case '*':
			end = "*/"
		default:
			kept.WriteString(text[:start+1])
			text = text[start+1:]
			continue
		}
		kept.WriteString(text[:start] + " ")
		_, after, closed := strings.Cut(text[start+2:], end)
		if !closed {
			return kept.String()
		}
		if end == "\n" {
			kept.WriteByte('\n')
		}
		text = after
	}
	kept.WriteString(text)
	return kept.String()
}
