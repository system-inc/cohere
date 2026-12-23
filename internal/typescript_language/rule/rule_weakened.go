package rule

import "strings"

// RuleWeakened is where the configuration gives a rule its weakest severity below an error: a file the program lints,
// whether the rule is off there or only warns, and the override that does it, when one does, so a rule whose trust that
// withdraws can say why in its finding (#pcdwwnr).
type RuleWeakened struct {
	// Warns is a rule on for File and only a warning there, and on for every other file. Otherwise it's off for File.
	Warns bool

	// File is the linted file, relative to the project root and slash-separated, or empty when no settings were
	// loaded to say any rule is on.
	File string

	// OverrideFiles are the patterns of the override whose setting is in force for File, and OverrideIn the
	// settings file that wrote it, relative to the root. Both are empty when no override decides, so the
	// top-level settings set the rule or never name it.
	OverrideFiles []string
	OverrideIn    string

	// SettingsIn is the nested repository's settings file whose top level sets the rule, relative to the root, when
	// that repository's own settings govern File and no override decides (#r1wsj43). Empty for the run's own.
	SettingsIn string
}

// Said is what the settings do, for a sentence after "the settings", with the rule spoken of as named, its name or
// "it": `turn it off for` or `only warn with it for`, and where.
func (weakened RuleWeakened) Said(named string) string {
	if weakened.Warns {
		return "only warn with " + named + " for " + weakened.Where()
	}
	return "turn " + named + " off for " + weakened.Where()
}

// Where says where the rule is off or only warns, for a sentence after "for": the file, then the override that does it
// or the top-level settings.
func (weakened RuleWeakened) Where() string {
	if weakened.File == "" {
		return "every file, since no settings were loaded to turn it on"
	}
	if len(weakened.OverrideFiles) == 0 && weakened.SettingsIn != "" {
		return "`" + weakened.File + "` by the top-level settings of `" + weakened.SettingsIn + "`"
	}
	if len(weakened.OverrideFiles) == 0 {
		return "`" + weakened.File + "` by the top-level settings"
	}
	return "`" + weakened.File + "` by the override for `" + strings.Join(weakened.OverrideFiles, "`, `") + "` in `" +
		weakened.OverrideIn + "`"
}
