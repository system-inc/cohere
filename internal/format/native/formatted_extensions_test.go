package native

import (
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/format/formatted_extensions"
)

// Every printer's extension is in formatted_extensions, and it names no other: steward asks that list what submit has
// cohere check, so a printer missing from it lets a file through that the integrate job then refuses, as a README once
// was (#715).
//
// Not parallel: other tests register a printer of their own for a while, and each of those waits for the serial ones.
func TestEveryPrintersExtensionIsListed(test *testing.T) {
	listed, registered := formatted_extensions.All(), Extensions()
	if !slices.Equal(listed, registered) {
		test.Errorf("formatted_extensions lists %q, and the printers are registered for %q", listed, registered)
	}
}
