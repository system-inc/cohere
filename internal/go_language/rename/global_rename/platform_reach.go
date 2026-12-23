package global_rename

// platformReach is what reads one field's or type's name as one platform builds the tree.
type platformReach struct {
	set encoder
	// built names the platform, for a reason: " as windows/amd64 builds it".
	built string
	// at is where each family in set is first called, relative to the root. Nil for a type that is no candidate, whose
	// set only its methods' guard reads.
	at map[encoder]string
}
