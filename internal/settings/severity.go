package settings

// Severity is whether a rule runs, and how loudly.
type Severity int

// String renders a severity the way the config spells it.
//
// Without this, fmt prints the underlying int as a control character, because Severity is an
// iota and SeverityOff is 0. A diagnostic about a config key that rendered its severity as
// '\x00' would be describing the exact problem it exists to report, illegibly.
func (severity Severity) String() string {
	switch severity {
	case SeverityOff:
		return "off"
	case SeverityWarn:
		return "warn"
	case SeverityError:
		return "error"
	default:
		return "unknown"
	}
}

// SeveritySpellings are the severities parseSeverity accepts, lowercase; it compares case-insensitively.
// The schema test proves parseSeverity accepts exactly these.
var SeveritySpellings = []string{"off", "allow", "warn", "warning", "error", "deny"}

// ParseSeverity is parseSeverity, for the test that holds SeveritySpellings to it.
func ParseSeverity(name string) error {
	_, parseSeverityError := parseSeverity(name)
	return parseSeverityError
}
