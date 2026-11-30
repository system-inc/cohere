package flagged

import "example.com/sealedswitch/sealed"

// shape is sealed by its unexported method, so only this package can declare a type that implements it.
type shape interface {
	area() float64
}

// pointed is a shape with corners, itself sealed, and a case naming it stands for every shape that has them.
type pointed interface {
	shape
	corners() int
}

// figure is another name for shape, and a switch over a figure is a switch over a shape.
type figure = shape

// described is a Node of the sealed package that describes itself. It is declared here, and sealed by Node's method,
// so its variants are the sealed package's types: Leaf alone has Describe.
type described interface {
	sealed.Node
	Describe() string
}

// circle implements shape on its value.
type circle struct{ radius float64 }

func (each circle) area() float64 { return 3 * each.radius * each.radius }

// square implements shape on its pointer alone.
type square struct{ side float64 }

func (each *square) area() float64 { return each.side * each.side }

// triangle implements pointed, and so shape, on its value.
type triangle struct{ base, height float64 }

func (each triangle) area() float64 { return each.base * each.height / 2 }

func (triangle) corners() int { return 3 }

// missesThePointerVariant names circle and every pointed shape, and a square falls through.
func missesThePointerVariant(value shape) float64 {
	switch typed := value.(type) { // want "over the sealed .shape. has no case for .\\*square. and no .default:."
	case circle:
		return typed.radius
	case pointed:
		return float64(typed.corners())
	}
	return 0
}

// missesTwo names circle alone, and both others are listed in their name's order.
func missesTwo(value shape) bool {
	switch value.(type) { // want "has no case for .\\*square., .triangle. and no .default:."
	case circle:
		return true
	}
	return false
}

// listsTwoInOneCase names circle and square in one case, and a triangle falls through.
func listsTwoInOneCase(value shape) bool {
	switch typed := (value).(type) { // want "has no case for .triangle. and no"
	case circle, *square:
		return typed != nil
	}
	return false
}

// throughTheAlias switches over a figure, which is a shape, and a triangle falls through.
func throughTheAlias(value figure) bool {
	switch value.(type) { // want "over the sealed .shape. has no case for .triangle. and no"
	case circle, *square:
		return true
	}
	return false
}

// nilIsNoVariant handles nil, which a sealed interface's value can be but no variant is, and a square falls through.
func nilIsNoVariant(value shape) bool {
	switch value.(type) { // want "has no case for .\\*square. and no"
	case nil:
		return false
	case circle, pointed:
		return true
	}
	return false
}

// emptySwitch has no clause at all, so every pointed shape falls through.
func emptySwitch(value pointed) {
	switch value.(type) { // want "over the sealed .pointed. has no case for .triangle. and no"
	}
}

// nestedInACase ends in a default, and the switch in its case does not.
func nestedInACase(value shape, other shape) bool {
	switch value.(type) {
	case circle:
		switch other.(type) { // want "has no case for .\\*square., .triangle. and no"
		case circle:
			return true
		}
	default:
		return false
	}
	return false
}

// nestedInALiteral switches inside a function literal, which is judged as any switch is.
func nestedInALiteral() func(shape) bool {
	return func(value shape) bool {
		switch value.(type) { // want "has no case for .circle. and no"
		case *square, triangle:
			return true
		}
		return false
	}
}

// anotherPackagesNode switches over the sealed package's Node, whose variants that package declares, written as it
// writes them. Its unexported hidden is one this package cannot name, so the message names *Branch alone.
func anotherPackagesNode(node sealed.Node) bool {
	switch node.(type) { // want "over the sealed .example.com/sealedswitch/sealed.Node. has no case for .\\*Branch. and no"
	case sealed.Leaf:
		return true
	}
	return false
}

// sealedFromThere switches over described, declared here and sealed by the sealed package, whose Leaf is its one
// variant.
func sealedFromThere(value described) string {
	switch value.(type) { // want "over the sealed .described. has no case for .Leaf. and no"
	case nil:
		return ""
	}
	return value.Describe()
}
