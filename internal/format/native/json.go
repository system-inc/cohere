package native

import (
	"github.com/system-inc/cohere/internal/format/format_options"
	"github.com/system-inc/cohere/internal/format/javascript"
)

// The JSON printers: Prettier's json, jsonc and json-stringify parsers, chosen by file name inside
// javascript.FormatJson, the way language-json's languages choose them. `.jsonc` is JSON with Comments,
// a settings file's extension (Cohere.jsonc), and a markdown fence's jsonc reaches it through
// embeddedFileNames.
func init() {
	print := func(fileName string, text string, options format_options.Options) (string, error) {
		return javascript.FormatJson(fileName, text, options)
	}
	for _, extension := range []string{".json", ".jsonc"} {
		Register(extension, print)
		RegisterDoc(extension, javascript.PrintToDoc)
	}
}
