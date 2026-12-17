package rule

import "strings"

// RuleOff is where the configuration turns a rule off: a file the program lints, and the override that does it,
// when one does, so a rule whose trust that withdraws can say why in its finding (#pcdwwnr).
type RuleOff struct {
	// File is the linted file, relative to the project root and slash-separated, or empty when no settings were
	// loaded to say any rule is on.
	File string

	// OverrideFiles are the patterns of the override whose setting is in force for File, and OverrideIn the
	// settings file that wrote it, relative to the root. Both are empty when no override decides, so the
	// top-level settings turn the rule off or never name it.
	OverrideFiles []string
	OverrideIn    string

	// SettingsIn is the nested repository's settings file whose top level turns the rule off, relative to the root,
	// when that repository's own settings govern File and no override decides (#r1wsj43). Empty for the run's own.
	SettingsIn string
}

// Where says where the rule is off, for a sentence after "off for": the file, then the override that does it or
// the top-level settings.
func (off RuleOff) Where() string {
	if off.File == "" {
		return "every file, since no settings were loaded to turn it on"
	}
	if len(off.OverrideFiles) == 0 && off.SettingsIn != "" {
		return "`" + off.File + "` by the top-level settings of `" + off.SettingsIn + "`"
	}
	if len(off.OverrideFiles) == 0 {
		return "`" + off.File + "` by the top-level settings"
	}
	return "`" + off.File + "` by the override for `" + strings.Join(off.OverrideFiles, "`, `") + "` in `" +
		off.OverrideIn + "`"
}
