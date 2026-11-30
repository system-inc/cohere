// The shape sweep generate_utility measures over a design system's `@utility` roots, written once here so
// the generator asks Tailwind about exactly the classes utility_test.go reads the answers back for
// (#1mcvp3r). The fixture records the answers by place in this population, with its digest, rather than
// a copy of every class name beside them.
//
// The sweep reaches what `getClassList()` does not advertise and the registry therefore cannot test:
// fractions, which drive the ratio splice; decimals, where `1.25` survives and `1.3` drops on the same
// declaration; arbitrary values with and without a typehint; and modifier forms, which are what the four
// post-conditions gate.
package tailwind

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// UtilitySweepClass is one class of the sweep and the root it was written for.
type UtilitySweepClass struct {
	ClassName string
	Root      string
}

// UtilitySweepClasses is the sweep over roots: every shape under every modifier shape, every key of the
// `--percentage` namespaces and of `--translate` bare and under `/50`, and the root itself bare and under
// `/50`. Sorted by class name, which is the order the answers are recorded in. Two roots writing the same
// class would make its root ambiguous, so that is an error.
func UtilitySweepClasses(roots []string, keysByNamespace map[string][]string) ([]UtilitySweepClass, error) {
	shapes := []string{
		// Bare integers, on and off the `--percentage` scale.
		"0", "1", "2", "3", "4", "5", "7", "8", "11", "12", "16", "25", "50", "96", "100", "101",
		// Decimals: `1.25` is a valid spacing multiplier and `1.3` is not, which is the only thing
		// separating a surviving `--value(number)` from a dropped one.
		"0.5", "1.5", "2.5", "1.25", "1.3", "0.25", "0.75",
		// Fractions, which reach the ratio branch and the splice.
		"1/2", "2/3", "3/4", "9/12", "1/1", "0/1", "1/0", "1.5/2", "16/9",
		// Percentages, integer and not.
		"25%", "50%", "12.5%",
		// Arbitrary values, with and without a typehint.
		"[10px]", "[50%]", "[0.5]", "[1.5]", "[var(--a)]", "[length:var(--a)]", "[percentage:var(--a)]",
		"[color:var(--a)]", "[integer:4]", "[*]", "[calc(100%-1rem)]",
		// Keywords that are theme keys on some roots and nothing on others.
		"full", "px", "auto", "none", "translate-full",
	}
	modifierShapes := []string{"", "/50", "/none", "/[0.5]", "/[var(--a)]", "/2", "/3"}

	var keys []string
	for _, namespace := range slices.Sorted(maps.Keys(keysByNamespace)) {
		if strings.HasPrefix(namespace, "--percentage") || namespace == "--translate" {
			keys = append(keys, keysByNamespace[namespace]...)
		}
	}

	rootOf := map[string]string{}
	add := func(className, root string) error {
		if existing, found := rootOf[className]; found && existing != root {
			return fmt.Errorf("%s is written for both %s and %s", className, existing, root)
		}
		rootOf[className] = root
		return nil
	}
	for _, root := range roots {
		var classNames []string
		for _, shape := range shapes {
			for _, modifier := range modifierShapes {
				classNames = append(classNames, root+"-"+shape+modifier)
			}
		}
		for _, key := range keys {
			classNames = append(classNames, root+"-"+key, root+"-"+key+"/50")
		}
		classNames = append(classNames, root, root+"/50")
		for _, className := range classNames {
			if addError := add(className, root); addError != nil {
				return nil, addError
			}
		}
	}

	classes := make([]UtilitySweepClass, 0, len(rootOf))
	for _, className := range slices.Sorted(maps.Keys(rootOf)) {
		classes = append(classes, UtilitySweepClass{ClassName: className, Root: rootOf[className]})
	}
	return classes, nil
}

// UtilityRecordDigest is the first 16 hex digits of the SHA-256 of lines, one to a line: how the utility
// fixture records the population its answers are placed in and the default theme its synthetic cases see.
func UtilityRecordDigest(lines []string) string {
	sum := sha256.Sum256([]byte(strings.Join(lines, "\n") + "\n"))
	return hex.EncodeToString(sum[:8])
}

// UtilitySweepLines is the sweep as UtilityRecordDigest digests it, a class and its root to a line.
func UtilitySweepLines(classes []UtilitySweepClass) []string {
	lines := make([]string, 0, len(classes))
	for _, class := range classes {
		lines = append(lines, class.ClassName+"\t"+class.Root)
	}
	return lines
}
