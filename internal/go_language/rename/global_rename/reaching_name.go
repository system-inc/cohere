package global_rename

// reachingName is one declaration of the workspace through which a value reaches what reads names.
type reachingName struct {
	// path is its package's.
	path string
	// member is a field or a method, reached through a value of its type.
	member bool
	// field is a member that is a field, which a literal may also key.
	field   bool
	readers encoder
}
