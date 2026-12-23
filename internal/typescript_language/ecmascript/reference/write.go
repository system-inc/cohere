// Package reference answers what an identifier occurrence does to the binding it names, so every rule
// asking shares one answer.
package reference

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// WritesToBinding reports whether an identifier occurrence assigns to the binding it names.
//
// This is the structural half of every rule that anchors on a declaration and looks for writes to
// it. Symbol identity says which binding an identifier names and says nothing about whether the
// occurrence writes: `A.x = 0` and `foo(A)` both resolve to the anchor and neither reassigns it.
//
// It is type_checking.IsWriteTarget asked of a name, so a write is seen however it is written: an
// assignment of any operator, `++` and `--`, a `for (x of ...)` head, and a target anywhere in a
// destructuring pattern, a rest element among them, inside parentheses or any wrapper TypeScript
// erases (`as`, `<T>`, `satisfies`, `!`). `(count as unknown) = 2` writes count when it runs.
// typescript-eslint's scope manager unwraps one `as`, `<T>` or `!` around the target of an assignment
// or an update, and never `satisfies` or a second wrapper, so a rule that asks here sees writes ESLint
// misses in those two shapes.
//
// These are reads, and answer false:
//
//	({ files = a } = o)      a is a default value
//	({ [a]: b } = o)         a is a computed key, and in `{ a: b }` it is a key's name
//	document.cookie = x      cookie names a member of document, and no binding of that name
//	foo(...a); [...a]        a spread nothing assigns to
//
// # Why this is not `ast.IsWriteAccess`
//
// The compiler's other accessor reads a rest element, `[...a] = xs`, and any name inside a cast as no
// write, and it calls the member's name in `document.cookie = x` a write.
//
// # What this is not
//
// A rule asking whether an occurrence *only* writes, never reads, wants a different predicate.
// `x += 1` and `x++` both write and both read, and `no-unused-private-class-members` enumerates the
// write forms itself for exactly that reason: for it, a missed write becomes a phantom read and a
// member goes unreported, so it cannot inherit either this function's answer or the shelf's.
func WritesToBinding(identifier *ast.Node) bool {
	return identifier != nil && type_checking.IsWriteTarget(identifier)
}

// IsUpdateOperator reports whether an operator writes back to its operand.
//
// Only `++` and `--`. A `-x`, `!x` or `typeof x` reads the binding and leaves it alone, so treating
// every unary as a write would report on code that never assigns.
//
// Lifted because two packages declared it separately under two names, byte-identical in logic, and
// neither could see the other.
func IsUpdateOperator(operator ast.Kind) bool {
	return operator == ast.KindPlusPlusToken || operator == ast.KindMinusMinusToken
}
