package native

import (
	"github.com/system-inc/cohere/internal/format/format_options"
	"github.com/system-inc/cohere/internal/format/javascript"
	"github.com/system-inc/cohere/internal/format/printing"
)

// The JSON printers: Prettier's json, jsonc and json-stringify parsers, chosen by file name inside
// javascript.FormatJson, the way language-json's languages choose them. `.jsonc` is JSON with Comments,
// a settings file's extension (Cohere.jsonc). The json doc entry is what a .prettierrc's yaml embeds.
func init() {
	print := func(fileName string, text string, options format_options.Options) (string, error) {
		return javascript.FormatJson(fileName, text, options)
	}
	readIgnores := func(fileName string, text string) ([]printing.IgnoreComment, error) {
		return javascript.IgnoreComments(fileName, text, javascript.JsonParser(fileName))
	}
	for _, extension := range []string{".json", ".jsonc"} {
		Register(extension, print)
		RegisterIgnoreComments(extension, readIgnores)
	}
	RegisterDoc(".json", javascript.PrintToDoc)
}
