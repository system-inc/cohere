package lookalike

import (
	"go/ast"

	"example.com/sealedswitch/other/othersealed"
	"example.com/sealedswitch/sealed"
)

// shape is sealed by its unexported method.
type shape interface {
	area() float64
}

// circle implements shape on its value.
type circle struct{ radius float64 }

func (each circle) area() float64 { return 3 * each.radius * each.radius }

// square implements shape on its pointer alone.
type square struct{ side float64 }

func (each *square) area() float64 { return each.side * each.side }

// overAny switches over any, which names no interface whose variants a package declares, with shape's cases.
func overAny(value any) bool {
	switch value.(type) {
	case circle:
		return true
	}
	return false
}

// overAnUnnamedInterface switches over an interface written in place, which no package declares by a name.
func overAnUnnamedInterface(value interface{ area() float64 }) bool {
	switch value.(type) {
	case circle:
		return true
	}
	return false
}

// measured has only exported methods, so any package can implement it and its implementations are never all known.
type measured interface {
	Area() float64
}

// rectangle implements measured.
type rectangle struct{ width, height float64 }

func (each rectangle) Area() float64 { return each.width * each.height }

// ellipse implements measured.
type ellipse struct{ width, height float64 }

func (each ellipse) Area() float64 { return each.width * each.height }

// overAnOpenInterface switches over measured, which is not sealed.
func overAnOpenInterface(value measured) bool {
	switch value.(type) {
	case rectangle:
		return true
	}
	return false
}

// overAnotherPackagesOpenInterface switches over the sealed package's Open, which is not sealed.
func overAnotherPackagesOpenInterface(value sealed.Open) bool {
	switch value.(type) {
	case sealed.Named:
		return true
	}
	return false
}

// boxed is sealed and generic, and the rule leaves a switch over any of its instances alone.
type boxed[Content any] interface {
	unbox() Content
}

// numberBox implements boxed[int].
type numberBox struct{ number int }

func (each numberBox) unbox() int { return each.number }

// otherNumberBox implements boxed[int] too.
type otherNumberBox struct{ number int }

func (each otherNumberBox) unbox() int { return each.number }

// overAGenericInterface switches over boxed[int] and names one of its two.
func overAGenericInterface(value boxed[int]) bool {
	switch value.(type) {
	case numberBox:
		return true
	}
	return false
}

// entry is sealed, and a generic type of its package has its method, so whether that type's instances implement it
// cannot be read off the type, and the rule leaves a switch over entry alone.
type entry interface {
	entry()
}

// plainEntry implements entry.
type plainEntry struct{}

func (plainEntry) entry() {}

// wrappedEntry implements entry in every instance.
type wrappedEntry[Content any] struct{ content Content }

func (wrappedEntry[Content]) entry() {}

// withAGenericVariant switches over entry and names its plain variant alone.
func withAGenericVariant(value entry) bool {
	switch value.(type) {
	case plainEntry:
		return true
	}
	return false
}

// twiceSealed is sealed by the sealed package's method and by its own, so no one package's types implement it alone,
// only a type that embeds a variant of the one and declares the other's method, which the rule cannot see.
type twiceSealed interface {
	sealed.Node
	local()
}

// both implements twiceSealed by embedding sealed.Leaf.
type both struct{ sealed.Leaf }

func (both) local() {}

// overATwiceSealedInterface switches over twiceSealed and names nothing.
func overATwiceSealedInterface(value twiceSealed) bool {
	switch value.(type) {
	case nil:
		return true
	}
	return false
}

// expressionSwitch is no type switch, though it compares values of a sealed interface.
func expressionSwitch(value shape, first shape) bool {
	switch value {
	case first:
		return true
	}
	return false
}

// overAnotherModulesSealedInterface switches over othersealed's Value and names one of its two variants. othersealed's
// path is below this module's, but its own go.mod places it in another module, whose sum types the rule leaves to it.
func overAnotherModulesSealedInterface(value othersealed.Value) bool {
	switch value.(type) {
	case othersealed.Number:
		return true
	}
	return false
}

// overTheStandardLibrarysSealedInterface switches over go/ast's Expr, sealed by its unexported method, in the standard
// library, which is no module of this one's.
func overTheStandardLibrarysSealedInterface(expression ast.Expr) bool {
	switch expression.(type) {
	case *ast.Ident:
		return true
	}
	return false
}
