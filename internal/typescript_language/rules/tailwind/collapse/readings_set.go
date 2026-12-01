package tailwind

// readingsSet is an ordered set of classes, JavaScript's Set: insertion order, each class once.
type readingsSet struct {
	classes []string
	seen    map[string]bool
}

func newReadingsSet() *readingsSet {
	return &readingsSet{seen: map[string]bool{}}
}

func (set *readingsSet) add(className string) {
	if set.seen[className] {
		return
	}
	set.seen[className] = true
	set.classes = append(set.classes, className)
}

func (set *readingsSet) addAll(classNames []string) {
	for _, className := range classNames {
		set.add(className)
	}
}
