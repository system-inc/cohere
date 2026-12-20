package tailwind_entry_point

import "encoding/json"

// SettingsNamespaces are the two keys upstream reads its settings from, the first preferred:
// `eslintContext.settings["eslint-plugin-better-tailwindcss"] ?? settings["better-tailwindcss"]`.
// registry.CheckSettings refuses a config writing both, so at most one is ever here.
var SettingsNamespaces = []string{"better-tailwindcss", "eslint-plugin-better-tailwindcss"}

// SettingsIn is the project's better-tailwindcss settings, under whichever spelling it wrote.
func SettingsIn(settings map[string]json.RawMessage) json.RawMessage {
	for _, namespace := range SettingsNamespaces {
		if written, isWritten := settings[namespace]; isWritten {
			return written
		}
	}
	return nil
}

// WritesSettings reports whether the project writes settings for better-tailwindcss, under either name.
func WritesSettings(settings map[string]json.RawMessage) bool {
	return SettingsIn(settings) != nil
}

// LocationInSettings is the location the project's settings["better-tailwindcss"] name, anchored at
// the config's directory, and whether they name one at all: entryPoint, tailwindConfig or cwd.
// Only those three keys are read, each as a string and entryPoint as a list of candidates too, from a block that
// carries the rules' other keys too; registry.CheckSettings refuses a malformed value by name.
func LocationInSettings(settings map[string]json.RawMessage, anchor string) (DesignSystemLocation, bool) {
	var written map[string]json.RawMessage
	if decodeError := json.Unmarshal(SettingsIn(settings), &written); decodeError != nil || len(written) == 0 {
		return DesignSystemLocation{}, false
	}
	read := func(key string) string {
		var value string
		// Ignored: an absent key reads as "", naming no location, which is what it means. A value of the
		// wrong type reads as "" too, and registry.CheckSettings refuses it by name for the run.
		_ = json.Unmarshal(written[key], &value)
		return value
	}
	var entryPoint EntryPointPaths
	if raw, isWritten := written["entryPoint"]; isWritten {
		// Ignored: a malformed entryPoint names no location here, and registry.CheckSettings refuses it by
		// name for the run.
		_ = json.Unmarshal(raw, &entryPoint)
	}
	named := LocationOf(anchor, entryPoint, read("tailwindConfig"), read("cwd"), read("tsconfig"))
	return named, !named.IsDefault()
}
