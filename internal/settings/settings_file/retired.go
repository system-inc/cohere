// Package settings_file reads a settings file and the chain it extends: each file as JSON with comments (Read),
// through the reader every .jsonc of ours shares; each layer's keys checked and decoded (ReadLayers); the sets cohere
// carries (SourceContents); and the ignore entries the chain writes, with the globs they match by (IgnoreEntriesOf,
// IgnoreScope, Match). One reader of the file for every reader of its settings: the lint configuration builds its
// rules on the layers, and discovery, the format walk and the Go census read the ignores. It imports nothing of ours
// but that shared reader, the sets and project_kind, so a change to a rule never reaches what reads the ignores.
//
// It also refuses a settings file cohere no longer reads. Its settings live in `Cohere.jsonc`, and the Nexus tier's
// in `NexusCohere.jsonc` (Kirk's word, Nov 30). The names before them are never read, as their own or as a fallback,
// so a directory still holding one and not its replacement would run on defaults and print green over the settings
// it meant. Every reader that looks for a settings file in a directory asks Refuse first.
package settings_file

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// ErrorRetired is the error a refusal wraps, so a caller can tell it from a settings file that fails to read.
var ErrorRetired = errors.New("is no longer read")

// Retired is each name a settings file had before, to the name that replaced it, in the order Refuse looks for them.
var Retired = []struct {
	OldName string
	NewName string
}{
	{OldName: "CohereSettings.json", NewName: "Cohere.jsonc"},
	{OldName: "NexusCohereSettings.json", NewName: "NexusCohere.jsonc"},
}

// Refuse returns why directory can't be read for settings when it holds a retired settings file and not the one that
// replaced it, and nil otherwise. A directory holding both is never refused: the old file is simply not read, as any
// other file beside the settings isn't. A Stat that fails for a reason other than absence is no refusal either: the
// reader that opens the new name reports it.
func Refuse(directory string) error {
	for _, retired := range Retired {
		if _, oldError := os.Stat(filepath.Join(directory, retired.OldName)); oldError != nil {
			continue
		}
		if _, newError := os.Stat(filepath.Join(directory, retired.NewName)); !errors.Is(newError, os.ErrNotExist) {
			continue
		}
		return fmt.Errorf("%s: %s %w; rename it %s", filepath.Join(directory, retired.OldName), retired.OldName,
			ErrorRetired, retired.NewName)
	}
	return nil
}
