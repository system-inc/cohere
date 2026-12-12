// Package settings_file_reader reads a cohere settings file's settings as JSON, the value cohere's own loader decodes
// them from, so another program that checks a project's settings reads them as cohere does and never keeps a second
// reader (#9hmtr5n).
//
// Adamic's guard tests are the callers it was built for: they read a project's ignore entries, with their reasons,
// kinds and checks, to hold every exclusion to a ruling. The package is public, outside internal/, beside rule_runner,
// and cohere's loader reads every settings file through it (internal/settings/settings_file), so the two can't
// disagree. It reads only: it never runs or type-checks a Cohere.ts, resolves no `extends` and checks no key.
package settings_file_reader

import (
	"path/filepath"

	"github.com/system-inc/cohere/internal/settings/settings_file/typescript_literal"
	"github.com/system-inc/cohere/internal/typescript_language/source_name"
	"github.com/system-inc/cohere/modules/jsonc"
)

// Read is the settings contents holds, as JSON, read by fileName's extension. A Cohere.ts, or an Adamic file read as
// one, is TypeScript whose default export is one object literal, read as data: compact JSON with keys in source order.
// Any other file is JSON with comments, its comments and trailing commas made spaces, so every other byte keeps its
// offset and a decode error still points into the file as written.
//
// A refusal reads `line <line>, column <column>: <why>` for a Cohere.ts, the reader's own words for a JSON file. It
// names no file: the caller, which knows it, puts the name in front.
func Read(contents []byte, fileName string) ([]byte, error) {
	if ReadsAsTypeScript(fileName) {
		return typescript_literal.Read(string(contents))
	}
	return jsonc.Standardize(contents)
}

// ReadsAsTypeScript reports whether a file named fileName is read as a Cohere.ts is. It asks the name TypeScript's
// decisions read, so an Adamic file is read as the same file named `.ts` would be.
func ReadsAsTypeScript(fileName string) bool {
	return filepath.Ext(source_name.TreatedAs(fileName)) == ".ts"
}
