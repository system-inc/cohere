package allowed

import "example.com/sealedswitch/sealed"

// shape is sealed by its unexported method, so only this package can declare a type that implements it.
type shape interface {
	area() float64
}

// pointed is a shape with corners, and a case naming it stands for every shape that has them.
type pointed interface {
	shape
	corners() int
}

// figure is another name for shape.
type figure = shape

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

// everyVariant names each of shape's three.
func everyVariant(value shape) float64 {
	switch typed := value.(type) {
	case circle:
		return typed.radius
	case *square:
		return typed.side
	case triangle:
		return typed.base
	}
	return 0
}

// emptyDefault names one and ends in a default that does nothing, which says the rest are meant to fall through.
func emptyDefault(value shape) bool {
	switch value.(type) {
	case circle:
		return true
	default:
	}
	return false
}

// throughTheSubInterface names triangle by pointed, the interface it implements.
func throughTheSubInterface(value shape) bool {
	switch value.(type) {
	case circle, *square:
		return true
	case pointed:
		return false
	}
	return false
}

// theInterfaceItself names shape, which every variant implements.
func theInterfaceItself(value shape) bool {
	switch value.(type) {
	case nil:
		return false
	case shape:
		return true
	}
	return false
}

// eitherForm names triangle's pointer, and one case naming either form of a variant covers it.
func eitherForm(value shape) bool {
	switch value.(type) {
	case circle, *square, *triangle:
		return true
	}
	return false
}

// throughTheAlias switches over a figure and names every shape.
func throughTheAlias(value figure) bool {
	switch value.(type) {
	case circle, *square, triangle:
		return true
	}
	return false
}

// anotherPackagesNode names both of the sealed package's exported variants, every one it can write: the third, hidden,
// is unexported there.
func anotherPackagesNode(node sealed.Node) bool {
	switch node.(type) {
	case sealed.Leaf:
		return true
	case *sealed.Branch:
		return false
	}
	return false
}

// anotherPackagesDefault names one of the sealed package's variants and ends in a default.
func anotherPackagesDefault(node sealed.Node) bool {
	switch node.(type) {
	case sealed.Leaf:
		return true
	default:
		return false
	}
}
