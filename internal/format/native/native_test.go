package native

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/format/format_options"
	"github.com/system-inc/cohere/internal/testing/format_testing"
)

// TestUnregisteredTypesAreRefused keeps an absent printer from reading as a perfect one.
func TestUnregisteredTypesAreRefused(test *testing.T) {
	test.Parallel()
	formatter := Formatter{Options: format_testing.StandardForPrinterTests()}
	if formatter.Handles("probe.unregistered") {
		test.Fatal("Handles said yes to a type nothing registered")
	}
	if _, formatError := formatter.Format("probe.unregistered", "x"); formatError == nil {
		test.Fatal("formatting a type nothing registered succeeded")
	}
}

// TestRegisteredPrinterReceivesTheOptions proves routing and that the resolved options reach the printer.
func TestRegisteredPrinterReceivesTheOptions(test *testing.T) {
	test.Parallel()
	Register(".probe", func(fileName string, text string, options format_options.Options) (string, error) {
		return strings.Repeat(" ", options.TabWidth) + text, nil
	})
	defer func() { mutex.Lock(); delete(printers, ".probe"); mutex.Unlock() }()

	options := format_testing.StandardForPrinterTests()
	options.TabWidth = 3
	formatted, formatError := Formatter{Options: options}.Format("A.PROBE", "x")
	if formatError != nil {
		test.Fatal(formatError)
	}
	if formatted != "   x" {
		test.Fatalf("formatted %q, want the options' tab width applied by the registered printer", formatted)
	}
}

// TestRegisteringTwicePanics: two printers for one type would make output depend on init order.
func TestRegisteringTwicePanics(test *testing.T) {
	test.Parallel()
	print := func(string, string, format_options.Options) (string, error) { return "", nil }
	Register(".twice", print)
	defer func() { mutex.Lock(); delete(printers, ".twice"); mutex.Unlock() }()
	defer func() {
		if recover() == nil {
			test.Fatal("registering .twice a second time did not panic")
		}
	}()
	Register(".twice", print)
}
