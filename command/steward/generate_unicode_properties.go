package main

import "github.com/system-inc/steward-go/source/steward"

// unicodePropertiesGenerator writes the ECMAScript Unicode property tables from the Unicode Character Database
// subset vendored in internal/ucd, so it runs offline. It is built by hand rather than with goRunGenerator: its
// program writes tables_generated.go in the directory it runs in, as the module's go:generate runs it, so the tool
// runs in the module's directory instead of the root.
var unicodePropertiesGenerator = steward.Generator{
	Name: "unicode_properties",
	Owns: []string{"modules/unicode_properties/tables_generated.go"},
	InPlace: &steward.Tool{
		Name:      "go",
		Arguments: []string{"run", "./internal/generate"},
		Directory: "modules/unicode_properties",
	},
	Check: &steward.Tool{
		Name:      "go",
		Arguments: []string{"run", "./internal/generate", "-check"},
		Directory: "modules/unicode_properties",
	},
	Rerun: "go run ./command/steward exec -- go -C modules/unicode_properties run ./internal/generate",
}
