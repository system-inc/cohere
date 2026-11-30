// Package sealed declares a sealed interface the other fixture packages switch over, so the rule finds the variants
// in the package that declares the interface rather than in the one that switches.
package sealed

// Node is sealed by its unexported method: only a type of this package can implement it.
type Node interface {
	node()
}

// Leaf implements Node on its value.
type Leaf struct{}

func (Leaf) node() {}

// Describe gives Leaf an exported method an interface of another package can ask for beside Node's.
func (Leaf) Describe() string {
	return "leaf"
}

// Branch implements Node on its pointer alone.
type Branch struct {
	Children []Node
}

func (*Branch) node() {}

// hidden implements Node and is unexported, so no other package can name it in a case, and a switch there is never
// asked for it.
type hidden struct{}

func (hidden) node() {}

// Open has only exported methods, so a type of any package can implement it, and it is not sealed.
type Open interface {
	Name() string
}

// Named implements Open.
type Named struct{}

// Name is Open's method.
func (Named) Name() string {
	return "named"
}
