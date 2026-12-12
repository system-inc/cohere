package main

import "github.com/system-inc/cohere/internal/settings/schema/schema_files"

// settingsSchemaGenerator writes the settings reference and the configuration type from internal/settings/schema: the
// two files schema.Build makes, each owned by name, since schema/ also holds CohereOutput.schema.json, which is
// written by hand. The names are schema_files', which the schema's own test holds to what Build makes, so steward
// owns them without linking the builder.
var settingsSchemaGenerator = goRunGenerator(
	"settings_schema",
	"./internal/settings/schema/tools/generate",
	schema_files.Paths,
)
