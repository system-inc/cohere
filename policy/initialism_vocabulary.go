package policy

// InitialismVocabulary is Initialisms.json, read and checked.
type InitialismVocabulary struct {
	About  string            `json:"about"`
	Groups []InitialismGroup `json:"groups"`

	// listed is every group's initialisms, built when the file is read.
	listed map[string]bool
}

// InitialismGroup is one group of initialisms, with the reason the group earns its place.
type InitialismGroup struct {
	Reason      string   `json:"reason"`
	Initialisms []string `json:"initialisms"`
}

// Has reports whether a group lists initialism, spelled in capitals.
func (vocabulary InitialismVocabulary) Has(initialism string) bool {
	return vocabulary.listed[initialism]
}
