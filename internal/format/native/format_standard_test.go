package native

import (
	"reflect"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/format_testing"
)

// The printers' tests format with format_testing.StandardForPrinterTests, the standard format spelled out so they
// link no set, and it is the block cohere:typescript carries, every field of it: the fields are walked by reflection,
// so a field Options gains is compared without anyone listing it here. This package installs the sets already, so
// reading the block here reruns no test that didn't read a set before.
func TestStandardForPrinterTestsIsTheStandardFormat(test *testing.T) {
	test.Parallel()
	standard, standardOptionsError := standardOptions()
	if standardOptionsError != nil {
		test.Fatal(standardOptionsError)
	}
	standardValue := reflect.ValueOf(standard)
	copyValue := reflect.ValueOf(format_testing.StandardForPrinterTests())
	// The control: Options has fields, so the walk below compares something.
	if standardValue.NumField() == 0 {
		test.Fatal("format_options.Options has no fields, so nothing was compared")
	}
	for index := range standardValue.NumField() {
		standardField := standardValue.Field(index).Interface()
		copyField := copyValue.Field(index).Interface()
		if !reflect.DeepEqual(standardField, copyField) {
			test.Errorf("StandardForPrinterTests' %s is %v, but the standard format's is %v",
				standardValue.Type().Field(index).Name, copyField, standardField)
		}
	}
}

// FormatStandard is the standard format whatever directory it runs in: a generator's JSON comes out with the standard
// format's four-space indentation and a short array on one line, a second pass changes nothing, which is what lets a
// regeneration leave the tree as it was, and a file type no printer reads is refused rather than written unformatted
// (#4wjhppw).
func TestFormatStandardIsTheStandardFormatAndAFixedPoint(test *testing.T) {
	test.Parallel()
	generated := "{\n  \"rules\": {\n    \"a\": [\n      \"x\",\n      \"y\"\n    ]\n  }\n}\n"
	formatted, formatStandardError := FormatStandard("documentation/generated/rules.json", []byte(generated))
	if formatStandardError != nil {
		test.Fatal(formatStandardError)
	}
	if want := "{\n    \"rules\": {\n        \"a\": [\"x\", \"y\"]\n    }\n}\n"; string(formatted) != want {
		test.Fatalf("formatted %q, want %q", formatted, want)
	}
	again, formatStandardError := FormatStandard("documentation/generated/rules.json", formatted)
	if formatStandardError != nil {
		test.Fatal(formatStandardError)
	}
	if string(again) != string(formatted) {
		test.Errorf("a second pass changed %q to %q", formatted, again)
	}

	if _, formatStandardError := FormatStandard("NOTICE", []byte("text\n")); formatStandardError == nil ||
		!strings.Contains(formatStandardError.Error(), "NOTICE") {
		test.Errorf("a file no printer reads was not refused by name: %v", formatStandardError)
	}
}
