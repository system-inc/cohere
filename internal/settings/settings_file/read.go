package settings_file

import (
	"os"

	"github.com/system-inc/cohere/internal/settings/settings_file/typescript_literal"
	"github.com/system-inc/cohere/settings_file_reader"
)

// jsonOpening is what stands before the object in a Cohere.ts. JSON with comments is the object one would export, so it
// is read as one, and the opening is taken off the columns of its first line.
const jsonOpening = "export default "

// Read is a settings file's settings as JSON, read by the file's extension through settings_file_reader, the public
// reader another program checks a project's settings with, so cohere and that program read one way (#9hmtr5n). A
// Cohere.ts is TypeScript whose default export is one object literal, read as data and never run (#znqn563); any other
// file is JSON with comments. A file that can't be read returns its read error as is, so a caller still tells a
// missing file by fs.ErrNotExist; one that can't be read as settings returns the reader's message, which names no
// file, for the caller to put its own in front of.
func Read(path string) ([]byte, error) {
	contents, readError := os.ReadFile(path)
	if readError != nil {
		return nil, readError
	}
	return settings_file_reader.Read(contents, path)
}

// EntryPosition is the one-based line and column of the entry named name inside the object the top-level key holds, a
// rule under `rules` say, and whether text writes it, where text is what the settings file at path holds.
func EntryPosition(path string, text string, key string, name string) (int, int, bool) {
	if settings_file_reader.ReadsAsTypeScript(path) {
		return typescript_literal.EntryPosition(text, key, name)
	}
	line, column, isWritten := typescript_literal.EntryPosition(jsonOpening+text, key, name)
	if isWritten && line == 1 {
		column -= len(jsonOpening)
	}
	return line, column, isWritten
}

// RuleKeyPositions is each place text, what the settings file at path holds, names the rule name
// (typescript_literal.RuleKeyPositions), read as EntryPosition reads it.
func RuleKeyPositions(path string, text string, name string) []typescript_literal.Position {
	if settings_file_reader.ReadsAsTypeScript(path) {
		return typescript_literal.RuleKeyPositions(text, name)
	}
	positions := typescript_literal.RuleKeyPositions(jsonOpening+text, name)
	for index := range positions {
		if positions[index].Line == 1 {
			positions[index].Column -= len(jsonOpening)
		}
	}
	return positions
}

// keyPosition is the line and column a top-level key sits at in the settings file at path, when that file is a
// Cohere.ts that can be read again and writes the key. A carried set and any other file give none: a set is ours and
// holds no retired key, and a JSON file's offsets are not the positions a reader of the TypeScript gives. It reads the
// file a second time, so only the refusal of a key asks.
func keyPosition(path string, key string) (int, int, bool) {
	if IsSet(path) || !settings_file_reader.ReadsAsTypeScript(path) {
		return 0, 0, false
	}
	contents, readError := os.ReadFile(path)
	if readError != nil {
		return 0, 0, false
	}
	return typescript_literal.KeyPosition(string(contents), key)
}
