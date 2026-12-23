package adamic

/*
 * flowReached is every type a value can be carried to, and the declaration of each generic one among them. A generic
 * type is reached when that instantiation is, when an open one of its declaration is, whose type parameter may stand
 * for its arguments, or, when it is open itself, when any instantiation is. Each is by its number (copyNumbers).
 */
type flowReached struct {
	keys     numberSet
	generics numberSet
}

// holds is whether key is among the types reached. One no part holds may be, where another instantiation is: a question
// is asked of the types its own file copies, which no road may name.
func (reached *flowReached) holds(numbers *copyNumbers, key flowKey) bool {
	declaration, isDeclarationKnown := numbers.byName[key.declaration]
	if !isDeclarationKnown {
		return false
	}
	if text, isTextKnown := numbers.byName[key.text]; isTextKnown {
		number, known := numbers.find(numberedKey{declaration: declaration, text: text, isOpen: key.open})
		if known && reached.keys.holds(number) {
			return true
		}
	}
	if !key.generic() {
		return false
	}
	if key.open {
		return reached.generics.holds(declaration)
	}
	open, known := numbers.find(numberedKey{declaration: declaration, isOpen: true})
	return known && reached.keys.holds(open)
}
