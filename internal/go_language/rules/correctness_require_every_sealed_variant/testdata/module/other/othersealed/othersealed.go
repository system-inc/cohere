// Package othersealed is a package of another module nested under the fixture module's path, so a path's prefix would
// take it for one of the fixture module's packages, while the load places it in its own module.
package othersealed

// Value is sealed by its unexported method, in another module than the switches over it.
type Value interface {
	value()
}

// Number implements Value.
type Number struct{}

func (Number) value() {}

// Text implements Value.
type Text struct{}

func (Text) value() {}
