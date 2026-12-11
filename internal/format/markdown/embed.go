package markdown

import (
	"strings"

	"github.com/system-inc/cohere/internal/format/doc"
	"github.com/system-inc/cohere/internal/format/markdown/mdast"
	"github.com/system-inc/cohere/internal/format/printing"
)

// The core's front-matter embed, src/main/front-matter/embed.js, which the markdown printer opts into
// through features.experimental_frontMatterSupport. src/language-markdown/embed.js, which formats fenced
// code as its language, is left out (#jpejr6y): a fence prints as written.

type embedPrint = func(printing.TextToDoc, printFunction, *astPath, *options) (doc.Doc, error)

// embed formats front matter as its language. A fenced code block is not embedded, where upstream formats
// one whose language has a parser: its code is what the document says, so the code printer keeps it as
// written (#jpejr6y). Front matter is the file's metadata, not something the document quotes, so it is still
// formatted, keeping each quoted value's quote (#ztfxyw0).
func embed(path *astPath, _ *options) embedPrint {
	node := currentNode(path)
	if node.NodeType == "frontMatter" {
		return embedFrontMatter(node)
	}
	return nil
}

// supportedEmbedFrontMatterLanguages is SUPPORTED_EMBED_LANGUAGES.
var supportedEmbedFrontMatterLanguages = map[string]bool{"yaml": true, "toml": true}

func embedFrontMatter(node *Node) embedPrint {
	frontMatter := node.FrontMatter
	if !supportedEmbedFrontMatterLanguages[frontMatter.Language] {
		return nil
	}

	return func(textToDoc printing.TextToDoc, _ printFunction, _ *astPath, _ *options) (doc.Doc, error) {
		value := strings.Trim(frontMatter.Value, javaScriptSpaceText)

		var embedded doc.Doc = doc.Text("")
		if value != "" {
			// No printer formats toml, so toml front matter with content prints as written, as upstream's does
			// when its parser inference finds none.
			if frontMatter.Language != "yaml" {
				return nil, nil
			}
			// Upstream names yaml; ours names front matter's own parser, which keeps each quoted value's quote
			// as written (#ztfxyw0).
			formatted, textToDocError := textToDoc(value, printing.FrontMatterYamlParser)
			if textToDocError != nil {
				return nil, textToDocError
			}
			embedded = formatted
		}

		explicitLanguage := ""
		if frontMatter.ExplicitLanguage != nil {
			explicitLanguage = *frontMatter.ExplicitLanguage
		}
		var afterValue doc.Doc = doc.Text("")
		if value != "" {
			afterValue = doc.Hardline
		}
		return doc.MarkAsRoot(doc.Concat{
			doc.Text(frontMatter.StartDelimiter),
			doc.Text(explicitLanguage),
			doc.Hardline,
			embedded,
			afterValue,
			doc.Text(frontMatter.EndDelimiter),
		}), nil
	}
}

// EmbeddedParsers names the languages the markdown printer hands parts of a text to an embed for: yaml or toml
// front matter with content. Fenced code is kept as written (#jpejr6y), so it names none. A test uses it to leave
// out an input whose output depends on another language's printer, or, for toml, on there being none.
func EmbeddedParsers(text string) []string {
	normalizedText := strings.ReplaceAll(
		strings.ReplaceAll(strings.TrimPrefix(text, "\ufeff"), "\r\n", "\n"), "\r", "\n")
	ast, parseMarkdownError := mdast.ParseMarkdown(normalizedText, nil)
	if parseMarkdownError != nil {
		return nil
	}
	// Front matter is only ever the root's first child.
	if len(ast.Children) == 0 || ast.Children[0].NodeType != "frontMatter" {
		return nil
	}
	frontMatter := ast.Children[0].FrontMatter
	if !supportedEmbedFrontMatterLanguages[frontMatter.Language] ||
		strings.Trim(frontMatter.Value, javaScriptSpaceText) == "" {
		return nil
	}
	return []string{frontMatter.Language}
}
