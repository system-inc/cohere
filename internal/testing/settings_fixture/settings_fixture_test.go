package settings_fixture

import (
	"reflect"
	"testing"

	"github.com/system-inc/cohere/internal/json_value"
	"github.com/system-inc/cohere/internal/settings/settings_file/typescript_literal"
	"github.com/system-inc/cohere/modules/jsonc"
)

// A Cohere.ts written from settings reads back, through the reader every run uses, as the same settings the object
// says as JSON with comments, so a test moved from Cohere.jsonc tests what it tested before.
func TestACohereTypeScriptReadsAsTheSettingsItWasWrittenFrom(test *testing.T) {
	test.Parallel()
	for _, object := range []string{
		`{}`,
		`{"rules": {"no-debugger": "off", "eqeqeq": ["error", "always"]}}`,
		"{\n    // the house's word\n    \"extends\": \"./base.json\",\n    \"go\": {\"targets\": [\"freebsd/arm64\"]},\n}",
		`{"ignorePatterns": [{"pattern": "vendor/**", "reason": "Somebody's code.", "kind": "ThirdParty"}]}`,
		"{\"rules\": {}}\n",
	} {
		test.Run(object, func(test *testing.T) {
			test.Parallel()
			read, readError := typescript_literal.Read(CohereTypeScript(object))
			if readError != nil {
				test.Fatalf("the Cohere.ts written from %s did not read: %v", object, readError)
			}
			standard, standardizeError := jsonc.Standardize([]byte(object))
			if standardizeError != nil {
				test.Fatalf("the object %s is no JSON with comments: %v", object, standardizeError)
			}
			readValue, readParseError := json_value.Parse(read)
			if readParseError != nil {
				test.Fatalf("the reader's JSON %s did not decode: %v", read, readParseError)
			}
			wantValue, wantParseError := json_value.Parse(standard)
			if wantParseError != nil {
				test.Fatalf("the object's JSON %s did not decode: %v", standard, wantParseError)
			}
			if !reflect.DeepEqual(readValue, wantValue) {
				test.Errorf("the Cohere.ts read as %s, not the settings %s", read, standard)
			}
		})
	}
}
