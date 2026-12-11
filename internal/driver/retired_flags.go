package driver

import (
	"flag"
	"fmt"
	"strings"
)

// retiredFlags is each flag name a run took before, to the name that replaced it. A retired name is refused, with the
// new one named, and never read as the new one: an alias would keep the old spelling working in every script that
// still has it, and a flag that means one thing under two names is one more name for a reader to learn.
var retiredFlags = []struct {
	OldName string
	NewName string
}{
	{OldName: "lint-config", NewName: "lint-configuration"},
	{OldName: "print-config", NewName: "print-configuration"},
}

// retiredFlagRefusal returns the words refusing the first retired flag among arguments, and the empty string when
// none is there. It reads arguments as the flag package does, so every form it accepts is seen: one or two dashes, a
// value after `=` or as the next argument, and a bare flag. It stops where the flag package stops, at `--` and at the
// first argument that isn't a flag, and it steps over the value of a flag commandLine defines that takes one, so a
// retired name given as such a value is a value and not a flag.
func retiredFlagRefusal(commandLine *flag.FlagSet, arguments []string) string {
	for position := 0; position < len(arguments); position++ {
		argument := arguments[position]
		if len(argument) < 2 || argument[0] != '-' {
			return ""
		}
		name := strings.TrimPrefix(strings.TrimPrefix(argument, "-"), "-")
		if name == "" {
			return ""
		}
		name, _, hasValue := strings.Cut(name, "=")
		for _, retired := range retiredFlags {
			if name == retired.OldName {
				return fmt.Sprintf("cohere: --%s is now --%s\n", retired.OldName, retired.NewName)
			}
		}
		if hasValue {
			continue
		}
		defined := commandLine.Lookup(name)
		if defined == nil {
			continue
		}
		if boolean, isBoolean := defined.Value.(interface{ IsBoolFlag() bool }); isBoolean && boolean.IsBoolFlag() {
			continue
		}
		position++
	}
	return ""
}
