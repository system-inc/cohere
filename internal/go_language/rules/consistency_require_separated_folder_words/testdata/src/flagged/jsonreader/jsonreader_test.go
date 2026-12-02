// want `^Folder name "jsonreader" runs its words together\. Use "json_reader" instead\.`

// A folder of external tests alone holds no file of the package its tests are named for, so no other package reports
// the folder, and its external test package reports it once, at its first file (#zmryat5).
package jsonreader_test

import (
	"testing"
)

func TestReading(test *testing.T) {}
