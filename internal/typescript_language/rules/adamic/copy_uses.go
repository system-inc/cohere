package adamic

// copyUses is every file's uses joined, by the name (declarationNames) of the function or const used. Its answers
// follow from the files' lists alone, in whatever order they are added, and nothing writes it once the last is.
type copyUses map[string]copyUsed

// add adds one file's list.
func (uses copyUses) add(file []copyUse) {
	for _, use := range file {
		used := uses[use.of]
		used.add(use.way, use.into)
		uses[use.of] = used
	}
}

/*
 * usesOf is how the program uses the function or const of this name, the consts it is handed on to followed: whether
 * none of its uses is of another kind, and whether one renders it. One that no file uses is allowed and not rendered.
 *
 * A const has one value, so a ring of consts, each the next one's value, has no function in it. One is ended all the
 * same, as not allowed, so that no lists can run the process out of stack.
 */
func (uses copyUses) usesOf(name string) (allowed bool, rendering bool) {
	following := map[string]bool{}
	var follow func(name string) (allowed bool, rendering bool)
	follow = func(name string) (allowed bool, rendering bool) {
		used := uses[name]
		if used.other || following[name] {
			return false, false
		}
		following[name] = true
		defer delete(following, name)
		rendering = used.rendered
		for _, into := range used.into {
			intoAllowed, intoRendering := follow(into)
			if !intoAllowed {
				return false, false
			}
			rendering = rendering || intoRendering
		}
		return true, rendering
	}
	return follow(name)
}
