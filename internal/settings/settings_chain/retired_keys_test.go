package settings_chain

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A `$schema` in a Cohere.ts is refused naming the file, the key, its line and column, and what to do instead: the key
// names a schema nothing ships, so a file keeping it would read as checked by one.
func TestASchemaKeyInACohereTypeScriptIsRefusedWithItsLine(test *testing.T) {
	test.Parallel()
	path := filepath.Join(test.TempDir(), "Cohere.ts")
	written := "import type { CohereConfigurationInterface } from '@system-inc/cohere/CohereConfiguration';\n\n" +
		"export default {\n    rules: {},\n    '$schema': './schema/Cohere.schema.json',\n} satisfies CohereConfigurationInterface;\n"
	if writeError := os.WriteFile(path, []byte(written), 0o644); writeError != nil {
		test.Fatal(writeError)
	}

	_, readLayersError := ReadLayers(path, "", "", nil)
	if readLayersError == nil {
		test.Fatal("a Cohere.ts holding `$schema` was read")
	}
	for _, want := range []string{
		path,
		`"$schema"`,
		"line 5, column 5",
		"delete it: the satisfies on CohereConfigurationInterface checks this file now",
	} {
		if !strings.Contains(readLayersError.Error(), want) {
			test.Errorf("the refusal does not say %q: %v", want, readLayersError)
		}
	}
}

// A `$schema` in a JSON settings file, one an `extends` names, is refused with the same remedy and no line, since the
// JSON reader's offsets are not positions in the text a person wrote.
func TestASchemaKeyInAJsonSettingsFileIsRefusedWithoutALine(test *testing.T) {
	test.Parallel()
	path := filepath.Join(test.TempDir(), "Base.json")
	if writeError := os.WriteFile(path, []byte(`{"$schema": "./x.json", "rules": {}}`), 0o644); writeError != nil {
		test.Fatal(writeError)
	}

	_, readLayersError := ReadLayers(path, "", "", nil)
	if readLayersError == nil {
		test.Fatal("a JSON settings file holding `$schema` was read")
	}
	for _, want := range []string{path, `"$schema"`, "delete it: the satisfies on CohereConfigurationInterface"} {
		if !strings.Contains(readLayersError.Error(), want) {
			test.Errorf("the refusal does not say %q: %v", want, readLayersError)
		}
	}
	if strings.Contains(readLayersError.Error(), "line ") {
		test.Errorf("a JSON file's refusal names a line: %v", readLayersError)
	}
}
