package main

import "github.com/system-inc/steward-go/steward"

// documentationDataGenerator runs documentationGenerator, which writes the website's data into
// documentation/generated, a directory the program alone writes, and every language's rule names into
// internal/rule_names/rule_names.generated.go, owned by name since the tests beside it are written by hand. Every run
// builds ./command/cohere into a temporary directory for cli.json.
//
// It is built by hand rather than by goRunGenerator because its program's -check recaptures the examples from the
// lint tests, which takes minutes. Its Check is -check-rendering, which reads the committed examples back as the plain
// write does, so it judges exactly the files the write would change or remove, and takes seconds.
var documentationDataGenerator = steward.Generator{
	Name:    "documentation",
	Owns:    []string{"documentation/generated", "internal/rule_names/rule_names.generated.go"},
	InPlace: &steward.Tool{Name: "go", Arguments: []string{"run", documentationGenerator}},
	Check:   &steward.Tool{Name: "go", Arguments: []string{"run", documentationGenerator, "-check-rendering"}},
	Rerun:   "go run ./command/steward exec -- go run " + documentationGenerator,
}
