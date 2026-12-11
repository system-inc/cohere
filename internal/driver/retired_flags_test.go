package driver

import (
	"flag"
	"io"
	"testing"
)

// Every spelling the flag package reads of a retired flag is refused, before anything runs, with the words naming its
// replacement and the usage exit.
func TestEveryFormOfARetiredFlagIsRefusedNamingItsReplacement(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	// Spelled here, not read from retiredFlags, so a row dropped from the table fails its tests.
	for _, retired := range []struct{ OldName, NewName string }{
		{"lint-config", "lint-configuration"},
		{"print-config", "print-configuration"},
	} {
		want := "cohere: --" + retired.OldName + " is now --" + retired.NewName + "\n"
		forms := map[string][]string{
			"two dashes bare":         {"--" + retired.OldName},
			"one dash bare":           {"-" + retired.OldName},
			"two dashes then a value": {"--" + retired.OldName, "x"},
			"one dash then a value":   {"-" + retired.OldName, "x"},
			"two dashes equals":       {"--" + retired.OldName + "=x"},
			"one dash equals":         {"-" + retired.OldName + "=x"},
			"after other flags":       {"--no-fix", "--directory", root, "--" + retired.OldName, "x"},
		}
		for form, arguments := range forms {
			test.Run(retired.OldName+" "+form, func(test *testing.T) {
				test.Parallel()
				output, code := runInProcess(test, root, nil, arguments...)
				if code != 2 || output != want {
					test.Fatalf("exit %d, output %q, want exit 2 and %q", code, output, want)
				}
			})
		}
	}
}

// A retired name that is a flag's value, or a path after the flags, is not a flag and is never refused as one.
func TestARetiredNameThatIsNotAFlagIsLeftToTheFlagPackage(test *testing.T) {
	test.Parallel()
	commandLine := flag.NewFlagSet("cohere", flag.ContinueOnError)
	commandLine.SetOutput(io.Discard)
	commandLine.String("directory", "", "")
	commandLine.Bool("no-fix", false, "")
	for name, arguments := range map[string][]string{
		"a value":                {"--directory", "--lint-config"},
		"after a path":           {"src/a.ts", "--lint-config"},
		"after the terminator":   {"--", "--print-config"},
		"after a bare dash":      {"-", "--print-config"},
		"the new name":           {"--lint-configuration", "x", "--print-configuration"},
		"a longer name":          {"--lint-config-file"},
		"a bool before the path": {"--no-fix", "a.ts", "--print-config"},
	} {
		if refusal := retiredFlagRefusal(commandLine, arguments); refusal != "" {
			test.Errorf("%s: refused %q", name, refusal)
		}
	}
}
