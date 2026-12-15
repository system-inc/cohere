package native

import (
	"github.com/system-inc/cohere/internal/format/doc"
	"github.com/system-inc/cohere/internal/format/format_options"
	"github.com/system-inc/cohere/internal/format/printing"
	"github.com/system-inc/cohere/internal/format/yaml"
)

// The YAML printer: Prettier's language-yaml printer over yaml-unist-parser and eemeli/yaml, ported in
// internal/format/yaml. Its doc entry is what markdown's fenced yaml and front matter embed, stripped of the
// trailing hardline as upstream's textToDoc strips it.
func init() {
	print := func(fileName string, text string, options format_options.Options) (string, error) {
		return yaml.Format(fileName, text, options, TextToDoc(options, nil))
	}
	// The doc entry is raw: TextToDoc strips its trailing hardline, into the embedding format's slab. Front
	// matter is the only yaml embedded (printing.FrontMatterYamlParser), and keeps every quoted value's quote as
	// written (#ztfxyw0).
	printDoc := func(
		_ string,
		text string,
		options format_options.Options,
		_ string,
		textToDoc printing.TextToDoc,
	) (doc.Doc, error) {
		return yaml.FormatFrontMatterDoc(text, options, textToDoc)
	}
	readIgnores := func(_ string, text string) ([]printing.IgnoreComment, error) {
		return yaml.IgnoreComments(text)
	}
	for _, extension := range []string{".yaml", ".yml"} {
		Register(extension, print)
		RegisterRawDoc(extension, printDoc)
		RegisterIgnoreComments(extension, readIgnores)
	}
}
