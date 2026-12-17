// Command stamped prints the provenance it was built with as JSON, for the stamp test (stamp_test.go): a release's
// `-X` stamps land in this package's variables only if they name its path.
package main

import (
	"encoding/json"
	"os"

	"github.com/system-inc/cohere/internal/release/provenance"
)

func main() {
	if encodeError := json.NewEncoder(os.Stdout).Encode(provenance.Current()); encodeError != nil {
		os.Exit(1)
	}
}
