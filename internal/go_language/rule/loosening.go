package rule

// Loosening is an option's flag value that knows, by its own type, whether it sets its rule looser than its standard
// value. A project may loosen one of our own rules only by stating a departure with a reason in its settings, so
// cohere-go asks each option it sets whether it loosens, rather than keeping a list of which options and values do,
// which would drift from the rules it describes. An option whose value implements nothing here never loosens.
type Loosening interface {
	// Loosens is whether the value set is looser than its standard value.
	Loosens() bool

	// StandardValue is the standard value as an option would spell it, so a refusal can name what a setting loosens.
	StandardValue() string
}
