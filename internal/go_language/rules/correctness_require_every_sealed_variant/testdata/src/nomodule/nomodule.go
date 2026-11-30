// Package nomodule is a package in no module, as GOPATH loads it and as the standard library's packages are, so its
// switches are never judged: a sum type is asked to be covered only by the module that owns it.
package nomodule

// shape is sealed by its unexported method.
type shape interface {
	area() float64
}

// circle implements shape.
type circle struct{ radius float64 }

func (each circle) area() float64 { return 3 * each.radius * each.radius }

// square implements shape.
type square struct{ side float64 }

func (each square) area() float64 { return each.side * each.side }

// isCircle names circle alone and ends in no default, which in a module of its own would be a finding.
func isCircle(value shape) bool {
	switch value.(type) {
	case circle:
		return true
	}
	return false
}
