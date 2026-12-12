package settings_file_reader_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/system-inc/cohere/settings_file_reader"
)

// cohereTypeScript is a Cohere.ts as a project writes one: unquoted keys, single quotes, a trailing comma and comments,
// none of which a JSON decoder takes.
const cohereTypeScript = `import type { CohereConfigurationInterface } from '@system-inc/cohere/CohereConfiguration';

// Why the vendored code is left out.
export default {
    ignorePatterns: [
        { pattern: 'vendor/**', reason: 'Copied from upstream, judged there.', kind: 'ThirdParty' },
    ],
    rules: { 'no-debugger': 'error' },
} satisfies CohereConfigurationInterface;
`

// The settings a Cohere.ts holds, as cohere decodes them.
const cohereTypeScriptJson = `{"ignorePatterns":[{"pattern":"vendor/**",` +
	`"reason":"Copied from upstream, judged there.","kind":"ThirdParty"}],"rules":{"no-debugger":"error"}}`

// A Cohere.ts reads as the JSON its object literal means, keys in source order, and an Adamic file named for it reads
// the same, since cohere reads a `.a` as the same file named `.ts`.
func TestACohereTypeScriptReadsAsItsObjectsJson(test *testing.T) {
	test.Parallel()
	for _, fileName := range []string{"Cohere.ts", "project/Cohere.ts", "Cohere.a"} {
		contents, readError := settings_file_reader.Read([]byte(cohereTypeScript), fileName)
		if readError != nil {
			test.Fatalf("%s: %v", fileName, readError)
		}
		if string(contents) != cohereTypeScriptJson {
			test.Errorf("%s read as %s, want %s", fileName, contents, cohereTypeScriptJson)
		}
		if !settings_file_reader.ReadsAsTypeScript(fileName) {
			test.Errorf("%s isn't read as TypeScript", fileName)
		}
	}
}

// A file of any other name is JSON with comments: it reads as the JSON it means, each byte that isn't a comment or a
// trailing comma where it was, so a decode error's offset is still the file's own.
func TestAJsonSettingsFileReadsWithItsOffsetsKept(test *testing.T) {
	test.Parallel()
	written := "{\n  // the house tier\n  \"format\": { /* defaults */ },\n}\n"
	contents, readError := settings_file_reader.Read([]byte(written), "NexusCohere.jsonc")
	if readError != nil {
		test.Fatal(readError)
	}
	if len(contents) != len(written) || !json.Valid(contents) {
		test.Errorf("read %q from %q, want valid JSON with every offset kept", contents, written)
	}
	if settings_file_reader.ReadsAsTypeScript("NexusCohere.jsonc") {
		test.Error("NexusCohere.jsonc is read as TypeScript")
	}
}

// What a Cohere.ts can't say as data is refused with its line and column, and the message names no file, so the
// caller puts its own name in front.
func TestACohereTypeScriptThatIsNotDataIsRefusedWithItsPosition(test *testing.T) {
	test.Parallel()
	written := "import type { CohereConfigurationInterface } from '@system-inc/cohere/CohereConfiguration';\n\n" +
		"export default {\n    rules: process.env.RULES,\n} satisfies CohereConfigurationInterface;\n"
	contents, readError := settings_file_reader.Read([]byte(written), "Cohere.ts")
	if readError == nil {
		test.Fatalf("read %s, want a refusal", contents)
	}
	refusal := readError.Error()
	if !strings.HasPrefix(refusal, "line 4, column 12: ") || strings.Contains(refusal, "Cohere.ts") {
		test.Errorf("refused with %q, want its position first and no file name", refusal)
	}
}
