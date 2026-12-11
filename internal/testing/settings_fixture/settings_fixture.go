// Package settings_fixture writes a test project's settings file as the Cohere.ts a project keeps (#znqn563).
package settings_fixture

import "github.com/system-inc/cohere/internal/settings/settings_file/typescript_literal"

// CohereTypeScript is the text of a Cohere.ts whose settings are object, the source of one object literal. JSON, and
// JSON with comments, is one already, so a test goes on writing the settings it means and gets the file a project
// holds: the one import, then the object as the default export that satisfies cohere's type. The text is not
// formatted: a test whose run formats the file and counts what would change writes the formatted text itself.
func CohereTypeScript(object string) string {
	return "import type { " + typescript_literal.InterfaceName + " } from '" + typescript_literal.ModuleSpecifier +
		"';\n\nexport default " + object + " satisfies " + typescript_literal.InterfaceName + ";\n"
}
