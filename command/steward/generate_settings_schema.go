package main

// settingsSchemaGenerator writes the settings schemas and their reference from internal/settings/schema: the three
// files schema.Build makes, each owned by name, since schema/ also holds CohereOutput.schema.json, which is written by
// hand.
var settingsSchemaGenerator = goRunGenerator(
	"settings_schema",
	"./internal/settings/schema/tools/generate",
	[]string{"schema/Cohere.md", "schema/Cohere.schema.json", "schema/NexusCohere.schema.json"},
)
