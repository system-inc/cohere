package settings_file

import (
	"os"
	"path/filepath"

	"github.com/system-inc/cohere/internal/settings/settings_file/typescript_literal"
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
	if filepath.Ext(path) == ".ts" {
		return typescript_literal.Read(string(contents))
	}
	return jsonc.Standardize(contents)
}
