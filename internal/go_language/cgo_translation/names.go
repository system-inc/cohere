package cgo_translation

import (
	"regexp"
	"strings"
)

// toolsNamePattern is a name the tool gives one of C's: its prefix, what kind of name it is, as cmd/cgo's nameKinds
// lists them, or `2func` for a call that asks for errno too, and C's name. C's name is any the compiler takes, so it
// may hold letters that are not ASCII.
const toolsNamePattern = `_C(iconst|fconst|sconst|type|fpvar|var|func|2func|macro)_([\pL\pN_]+)`

// toolsName is a name of the tool's in a message, with the package a printed type is qualified by.
var toolsName = regexp.MustCompile(`(?:[\pL\pN_./~-]+\.)?\b` + toolsNamePattern)

// toolsExpressions are all the tool makes of a name of C's where it stands in a file, as a rule prints it, each in
// parentheses: the name alone or dereferenced, as a variable's is; called, as a macro's is; and handed to _Cgo_ptr, as
// a function's used as a value is. Printed syntax never has a parenthesis of an expression's right after a letter, as a
// printed type has in `func(_Ctype_int)`, so what comes before each is matched too.
var toolsExpressions = []*regexp.Regexp{
	regexp.MustCompile(`(^|[^\pL\pN_])\(\*?` + toolsNamePattern + `\)`),
	regexp.MustCompile(`(^|[^\pL\pN_])\(` + toolsNamePattern + `\(\)\)`),
	regexp.MustCompile(`(^|[^\pL\pN_])\(_Cgo_ptr\(` + toolsNamePattern + `\)\)`),
}

// toolsNameAlone is toolsName as an identifier of the translation's spells it.
var toolsNameAlone = regexp.MustCompile(`^` + toolsNamePattern + `$`)

// The two of C's names the tool spells another way after its prefix: malloc's, whose function is its own, and that of a
// function used as a value, which is a variable of a kind no other name has.
const (
	mallocAsNamed       = "_CMalloc"
	functionValueKind   = "fpvar"
	functionValuePrefix = "fp_"
)

// authorsSpelling is a name of C's from the kind of name the tool made it and what follows the kind.
func authorsSpelling(kind string, named string) string {
	switch {
	case named == mallocAsNamed:
		return "malloc"
	case kind == functionValueKind:
		return strings.TrimPrefix(named, functionValuePrefix)
	}
	return named
}

// namesC is whether identifier is the name the tool gives C's name.
func namesC(identifier string, name string) bool {
	matched := toolsNameAlone.FindStringSubmatch(identifier)
	return matched != nil && authorsSpelling(matched[1], matched[2]) == name
}

// AuthorsName is the name declared as its author spells it: C's own, less the `C.`, where declared is the tool's name
// for it, as an object the tool declared has, and declared itself where it is not.
func AuthorsName(declared string) string {
	if matched := toolsNameAlone.FindStringSubmatch(declared); matched != nil {
		return authorsSpelling(matched[1], matched[2])
	}
	return declared
}

// AuthorsNames is message with each name the tool gave one of C's spelled as the author wrote it, `C.int` for
// `_Ctype_int` and `C.total` for `(*_Cvar_total)`, since a rule words its message by the translation's syntax and types
// and their author never sees those.
func AuthorsNames(message string) string {
	if !strings.Contains(message, "_C") {
		return message
	}
	read := message
	for _, toolsExpression := range toolsExpressions {
		read = toolsExpression.ReplaceAllStringFunc(read, func(expression string) string {
			matched := toolsExpression.FindStringSubmatch(expression)
			return matched[1] + "C." + authorsSpelling(matched[2], matched[3])
		})
	}
	return toolsName.ReplaceAllStringFunc(read, func(named string) string {
		matched := toolsName.FindStringSubmatch(named)
		return "C." + authorsSpelling(matched[1], matched[2])
	})
}
