package settings_file

import (
	"os"

	"github.com/system-inc/cohere/modules/jsonc"
)

// Read is a settings file's contents as JSON, its comments and trailing commas made spaces by the one reader every
// .jsonc of ours shares (modules/jsonc), so `Cohere.jsonc` and `NexusCohere.jsonc` may say why beside what they set
// (#jxjbf8z). Every other byte keeps its offset, so a decode error still points into the file as written. A file that
// can't be read returns its read error as is, so a caller still tells a missing file by fs.ErrNotExist; one that
// can't be read as JSON with comments returns jsonc's message, which names no file, for the caller to put its own in
// front of.
func Read(path string) ([]byte, error) {
	contents, readError := os.ReadFile(path)
	if readError != nil {
		return nil, readError
	}
	return jsonc.Standardize(contents)
}
