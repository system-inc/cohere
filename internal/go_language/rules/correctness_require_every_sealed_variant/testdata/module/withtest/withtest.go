// Package withtest seals Shape, and its test file declares one more variant, which exists only in the package's test
// build, where its ordinary files are checked as well.
package withtest

// Shape is sealed by its unexported method.
type Shape interface {
	shape()
}

// Circle implements Shape.
type Circle struct{}

func (Circle) shape() {}

// Square implements Shape.
type Square struct{}

func (Square) shape() {}

// name names every variant an ordinary file can, so it is clean in the plain build and in the test build alike, where
// the test file's planted is a variant this file can never name.
func name(value Shape) string {
	switch value.(type) {
	case Circle:
		return "circle"
	case Square:
		return "square"
	}
	return ""
}
