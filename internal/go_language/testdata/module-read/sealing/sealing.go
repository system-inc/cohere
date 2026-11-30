// Package sealing seals Value, in a module of its own nested under the root module's path until the test deletes its
// go.mod and the package joins the root module under the same import path, its API and facts as they were.
package sealing

// Value is sealed by its unexported method.
type Value interface {
	value()
}

// Number implements Value.
type Number struct{}

func (Number) value() {}

// Text implements Value.
type Text struct{}

func (Text) value() {}

// Describe is the function whose body the test edits, keeping the package's API.
func Describe() string {
	return "sealing"
}
