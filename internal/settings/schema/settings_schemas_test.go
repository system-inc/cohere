package schema

import "testing"

// settingsSchemas are the two JSON schemas the loader's keys describe, the project's and the Nexus tier's, made here
// from the same nodes that render the type declarations. Nothing ships them: the tests read them as the loader's own
// account of its keys, so a key the loader gains or loses moves them with it.
type settingsSchemas struct {
	Project []byte
	Nexus   []byte
}

func builtSettingsSchemas(test *testing.T) settingsSchemas {
	test.Helper()
	var schemas settingsSchemas
	for nexusTier, target := range map[bool]*[]byte{false: &schemas.Project, true: &schemas.Nexus} {
		node, documentError := document(catalogs(test).TypeScript, nexusTier)
		if documentError != nil {
			test.Fatal(documentError)
		}
		encoded, encodeError := encode(node)
		if encodeError != nil {
			test.Fatal(encodeError)
		}
		*target = encoded
	}
	return schemas
}
