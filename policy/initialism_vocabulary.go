package policy

// InitialismVocabulary is Initialisms.json, read and checked.
type InitialismVocabulary struct {
	About     string            `json:"about"`
	Groups    []InitialismGroup `json:"groups"`
	Spellings []SpellingGroup   `json:"spellings"`

	// listed is every group's initialisms, built when the file is read.
	listed map[string]bool
	// spellingsLongestFirst is every spelling group's words, the longest written form first, built when the file is
	// read, so a reader trying each in turn finds the longest that fits.
	spellingsLongestFirst []Spelling
}

// InitialismGroup is one group of initialisms, with the reason the group earns its place.
type InitialismGroup struct {
	Reason      string   `json:"reason"`
	Initialisms []string `json:"initialisms"`
}

// SpellingGroup is one group of words a name spells as listed, with the reason the group earns its place.
type SpellingGroup struct {
	Reason string     `json:"reason"`
	Words  []Spelling `json:"words"`
}

// Spelling is one word as a name may write it and as the house spells it there: SQLite written, Sqlite spelled. The
// two differ only in case, so the house spelling replaces the written one letter for letter.
type Spelling struct {
	Written string `json:"written"`
	Spelled string `json:"spelled"`
}

// Has reports whether a group lists initialism, spelled in capitals.
func (vocabulary InitialismVocabulary) Has(initialism string) bool {
	return vocabulary.listed[initialism]
}

// SpellingsLongestFirst is every listed spelling, the longest written form first. The slice is the vocabulary's own,
// read and never written by its callers.
func (vocabulary InitialismVocabulary) SpellingsLongestFirst() []Spelling {
	return vocabulary.spellingsLongestFirst
}
