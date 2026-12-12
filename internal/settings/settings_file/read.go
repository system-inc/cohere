package settings_file

import (
	"os"
	"path/filepath"

	"github.com/system-inc/cohere/internal/settings/settings_file/typescript_literal"
	"github.com/system-inc/cohere/internal/typescript_language/source_name"
	"github.com/system-inc/cohere/modules/jsonc"
)

// Read is a settings file's settings as JSON, read by the file's extension. A Cohere.ts is TypeScript whose default
// export is one object literal, read as data and never run (typescript_literal, #znqn563). Any other file is JSON with
// comments, its comments and trailing commas made spaces by the one reader every .jsonc of ours shares
// (modules/jsonc), so every other byte keeps its offset and a decode error still points into the file as written. A
// file that can't be read returns its read error as is, so a caller still tells a missing file by fs.ErrNotExist; one
// that can't be read as settings returns the reader's message, which names no file, for the caller to put its own in
// front of.
func Read(path string) ([]byte, error) {
	contents, readError := os.ReadFile(path)
	if readError != nil {
		return nil, readError
	}
	if isTypeScript(path) {
		return typescript_literal.Read(string(contents))
	}
	return jsonc.Standardize(contents)
}

// isTypeScript reports whether path is read as a Cohere.ts is. Asked of the name TypeScript's decisions read, so an
// Adamic file is read as the same file named `.ts` would be.
func isTypeScript(path string) bool {
	return filepath.Ext(source_name.TreatedAs(path)) == ".ts"
}

// keyPosition is the line and column a top-level key sits at in the settings file at path, when that file is a
// Cohere.ts that can be read again and writes the key. A carried set and any other file give none: a set is ours and
// holds no retired key, and a JSON file's offsets are not the positions a reader of the TypeScript gives. It reads the
// file a second time, so only the refusal of a key asks.
func keyPosition(path string, key string) (int, int, bool) {
	if IsSet(path) || !isTypeScript(path) {
		return 0, 0, false
	}
	contents, readError := os.ReadFile(path)
	if readError != nil {
		return 0, 0, false
	}
	return typescript_literal.KeyPosition(string(contents), key)
}
