package main

import "github.com/system-inc/steward-go/source/steward"

// noticesGenerator writes `NOTICE` and THIRD_PARTY_NOTICES.md at the root from cohere's build graph, the module
// cache's license files and the curated upstreams in internal/release/notices. It is built here rather than with
// goRunGenerator because its program reads no flags, so a -check would write the files as a plain run does, and it
// has no Check. Its go children read only the module cache: `GOPROXY=off` refuses any download, so a module the
// cache lacks fails the generator by name rather than being fetched, and `GOSUMDB=off` keeps the checksum database
// from being asked about one. It also reads the TypeScript compiler's `NOTICE.txt` from libraries/typescript_go, so
// the submodule must be checked out.
var noticesGenerator = steward.Generator{
	Name: "notices",
	Owns: []string{"NOTICE", "THIRD_PARTY_NOTICES.md"},
	InPlace: &steward.Tool{
		Name:      "go",
		Arguments: []string{"run", "./internal/release/tools/notices"},
		Variables: map[string]string{"GOPROXY": "off", "GOSUMDB": "off"},
	},
	Rerun: "go run ./command/steward exec -- env GOPROXY=off GOSUMDB=off go run ./internal/release/tools/notices",
}
