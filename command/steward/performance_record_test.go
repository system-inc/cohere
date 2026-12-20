//go:build unix

package main

import (
	"encoding/base64"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// A measurement's record renders as its JSON, four spaces to a level and a newline at its end, and reads back field for
// field, both as a plain decode, which is how Loom reads it, and through readPerformanceBaseline, as the next job reads
// the record Loom hands it. Its bytes are the record's alone, never the standard format's, whose options are a rule set
// steward never installs (#fhsb5ay).
func TestAMeasurementsRecordReadsBackFieldForField(test *testing.T) {
	test.Parallel()
	record := previousPerformance(test, performancePreviousCommit, performanceBox,
		performanceSpreadOf(9850, 9600, 10000), performanceSpreadOf(39000, 38000, 40000))
	contents, renderError := renderPerformance(record)
	if renderError != nil {
		test.Fatal(renderError)
	}
	if !strings.HasPrefix(string(contents), "{\n    \"") || !strings.HasSuffix(string(contents), "}\n") {
		test.Errorf("the record renders as %q, want its JSON indented four spaces and ending in a newline",
			contents)
	}
	var decoded performanceFile
	if decodeError := json.Unmarshal(contents, &decoded); decodeError != nil {
		test.Fatalf("the rendered record doesn't decode: %v\n%s", decodeError, contents)
	}
	if !reflect.DeepEqual(decoded, record) {
		test.Errorf("the rendered record decodes as\n%+v\nwant\n%+v", decoded, record)
	}
	baseline := readPerformanceBaseline(base64.StdEncoding.EncodeToString(contents))
	if !baseline.found || baseline.unread != "" || !reflect.DeepEqual(baseline.record, record) {
		test.Errorf("the rendered record, handed back as a baseline, reads as found %t, unread %q, record\n%+v\n"+
			"want it read whole as\n%+v", baseline.found, baseline.unread, baseline.record, record)
	}
}
