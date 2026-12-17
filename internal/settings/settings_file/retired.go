// Package settings_file reads a settings file: each file as JSON (Read), a Cohere.ts read as the data its one object
// literal holds (typescript_literal) and any other file as JSON with comments, through the reader every .jsonc of ours
// shares; each layer's keys checked (CheckTopLevelKeys) and what a layer holds (Layer); and the ignore entries a chain
// writes, with the globs they match by (IgnoreEntriesOfLayers, IgnoreScope, Match). Following the chain a file extends
// is settings_chain's, since the sets cohere carries are links of it and settings_chain holds their bytes: this
// package names a set (SetPrefix, IsSet) and never links one, so a change to a set never rebuilds what only names a
// settings file (#12tv194). One reader of the file for every reader of its settings: the lint configuration builds
// its rules on the layers, and discovery, the format walk and the Go census read the ignores. It imports nothing of
// ours but those readers, project_kind and gitignore, which finds a directory's repository, so a change to a rule
// never reaches what reads the ignores.
//
// It also finds a directory's settings file (PathIn), `Cohere.ts`, the one at its repository's root that governs it
// (GoverningResolver), and refuses one it can't read for settings
// (Refuse): a directory holding `Cohere.ts` and `Cohere.jsonc`, and one holding a name cohere no longer reads and not
// its replacement, `Cohere.jsonc` among them since #znqn563. The Nexus tier's lives in `NexusCohere.jsonc` (Kirk's
// word, Nov 30). The names before them are never read, as their own or as a fallback, so a directory still holding
// one and not its replacement would run on defaults and print green over the settings it meant. Every reader that
// looks for a settings file in a directory asks Refuse first.
package settings_file

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// ErrorRetired is the error a refusal wraps, so a caller can tell it from a settings file that fails to read.
var ErrorRetired = errors.New("is no longer read")

// ErrorBothSettingsFiles is the error a directory holding both of a settings file's names wraps: only the first is
// read, so the second would be settings that look in force and apply to nothing.
var ErrorBothSettingsFiles = errors.New("cohere reads " + FileName + " alone")

// isRegularFile reports whether path is a regular file, following a link as the readers do.
func isRegularFile(path string) bool {
	information, statError := os.Stat(path)
	return statError == nil && information.Mode().IsRegular()
}

// Retired is each name a settings file had before, to the name that replaced it and what moves a file from one to
// the other, in the order Refuse looks for them.
var Retired = []struct {
	OldName string
	NewName string
	Remedy  string
}{
	{OldName: JsoncFileName, NewName: FileName,
		Remedy: "run `cohere --write-cohere-ts`, which writes " + FileName + " from it with the same settings"},
	{OldName: "CohereSettings.json", NewName: FileName,
		Remedy: "rename it " + JsoncFileName + " and run `cohere --write-cohere-ts`, which writes " + FileName +
			" from it with the same settings"},
	{OldName: "NexusCohereSettings.json", NewName: NexusFileName, Remedy: "rename it " + NexusFileName},
}

// Refuse returns why directory can't be read for settings, and nil when it can. It refuses a directory holding both
// Cohere.ts and Cohere.jsonc, since only Cohere.ts is read and the other's settings would look in force while applying
// to nothing, and one holding a retired settings file and not the one that replaced it. A retired file beside its
// replacement is never refused: it is simply not read, as any other file beside the settings isn't. A Stat that fails
// for a reason other than absence is no refusal either: the reader that opens the new name reports it.
func Refuse(directory string) error {
	typeScriptPath := filepath.Join(directory, FileName)
	jsoncPath := filepath.Join(directory, JsoncFileName)
	if isRegularFile(typeScriptPath) && isRegularFile(jsoncPath) {
		return fmt.Errorf("%s holds both %s and %s: %w, so delete %s, whose settings apply to nothing beside it",
			directory, FileName, JsoncFileName, ErrorBothSettingsFiles, JsoncFileName)
	}
	for _, retired := range Retired {
		if _, oldError := os.Stat(filepath.Join(directory, retired.OldName)); oldError != nil {
			continue
		}
		if _, newError := os.Stat(filepath.Join(directory, retired.NewName)); !errors.Is(newError, os.ErrNotExist) {
			continue
		}
		return fmt.Errorf("%s: %s %w; %s", filepath.Join(directory, retired.OldName), retired.OldName,
			ErrorRetired, retired.Remedy)
	}
	return nil
}
