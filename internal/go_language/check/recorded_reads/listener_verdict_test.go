package recorded_reads

import "go/types"

// verdictOf is the verdict the running goroutine's reads are of, nil when they are of none.
func (heard *listener) verdictOf() *verdictReads {
	if into := heard.armed(); into != nil {
		return into.verdict
	}
	return nil
}

// Entering is entering of the running verdict, and false outside one.
func (heard *listener) Entering() bool {
	verdict := heard.verdictOf()
	return verdict != nil && verdict.entering()
}

// Judging reports whether a verdict is running, and asks nothing of it.
func (heard *listener) Judging() bool { return heard.verdictOf() != nil }

// StartLine starts a line of the running verdict, and FinishLine ends it and returns its mark.
func (heard *listener) StartLine() { heard.verdictOf().start() }

// FinishLine ends the line StartLine started.
func (heard *listener) FinishLine() string { return heard.verdictOf().finish() }

// Mark is the mark of a read of kind of object, or of the type asked, and empty outside a verdict.
func (heard *listener) Mark(kind string, object types.Object, asked types.Type) string {
	verdict := heard.verdictOf()
	if verdict == nil {
		return ""
	}
	return verdict.markOf(readKey{kind: kind, object: object, asked: asked})
}

// Digested tells the running verdict what digest was made of.
func (heard *listener) Digested(digest []byte, parts [][]byte) {
	heard.verdictOf().digested(digest, parts)
}

// Compared tells the running verdict it compared digest.
func (heard *listener) Compared(digest []byte) {
	if verdict := heard.verdictOf(); verdict != nil {
		verdict.compare(string(digest))
	}
}

// ComparedRead tells the running verdict it asked both builds what name is in object.
func (heard *listener) ComparedRead(kind string, object types.Object, name string) {
	if verdict := heard.verdictOf(); verdict != nil {
		verdict.compareRead(readKey{kind: kind, object: object, name: name})
	}
}

// ComparedIn tells the running verdict it asked both builds a package's name, or name of its scope.
func (heard *listener) ComparedIn(kind string, of *types.Scope, name string) {
	if verdict := heard.verdictOf(); verdict != nil {
		verdict.compareRead(readKey{kind: kind, scope: of, name: name})
	}
}

// LineRead tells of a read of kind of object for the line the running verdict is writing.
func (heard *listener) LineRead(kind string, object types.Object) {
	if verdict := heard.verdictOf(); verdict != nil {
		verdict.add(readKey{kind: kind, object: object})
	}
}
