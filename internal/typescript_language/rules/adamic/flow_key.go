package adamic

import "cmp"

/*
 * flowKey names a type as the flow index names types (flowTypeNames): by its declaration's name (declarationNames), and
 * for a generic type by its type arguments beside it, or by what it holds when it has no declaration
 * (flowTypeNames.structureName).
 *
 * open is a generic type one of whose arguments isn't settled, a free type parameter among them, or lies deeper than
 * flowNameDepth. It joins every instantiation of its declaration (flowAdmissions.reach), since `boxed<V>(box: Box<V>)`
 * really does receive a Box<number>. Every open instantiation of one declaration is one key.
 */
type flowKey struct {
	declaration string
	text        string
	open        bool
}

// The keys of the types a value of any class may go into, which say nothing of what they hold: `unknown`, `object` and
// `{}`, and what a `throw` throws, which only a catch variable holds. A narrowing out of one is a road like any other,
// so a class reaches the narrowed type only where the program carries it in.
var (
	unknownKey = flowKey{text: "unknown"}
	objectKey  = flowKey{text: "object"}
	emptyKey   = flowKey{text: "{}"}
	thrownKey  = flowKey{text: "thrown"}
)

// holdsAnyClass is whether key is `unknown`'s, `object`'s or `{}`'s.
func (key flowKey) holdsAnyClass() bool {
	return key == unknownKey || key == objectKey || key == emptyKey
}

// generic is whether key names one instantiation of a generic type, or an open one.
func (key flowKey) generic() bool {
	return key.declaration != "" && (key.open || key.text != "")
}

// compare orders two keys, by declaration, then text, then a settled one before an open one.
func (key flowKey) compare(other flowKey) int {
	if order := cmp.Or(cmp.Compare(key.declaration, other.declaration), cmp.Compare(key.text, other.text)); order != 0 {
		return order
	}
	switch {
	case key.open == other.open:
		return 0
	case other.open:
		return -1
	}
	return 1
}
