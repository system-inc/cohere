// One class of the signature record's population and this port's answer for it, beside Tailwind's
// (#1mcvp3r, #fje72wc). signature_record.go says what the record holds.
package tailwind

import (
	"maps"
	"regexp"
	"slices"
	"strings"
)

// SignatureRow is one class of the population, with this port's answer under the plugin's default
// features, collapse on, and with collapse off.
type SignatureRow struct {
	ClassName   string
	IsTarget    bool
	Collapsed   SignatureSide
	Uncollapsed SignatureSide
}

// TailwindSignature is Tailwind's answer for one class, as signatures.mjs prints it: its signature with
// collapse on and with collapse off, each empty where the class compiles to nothing. A signature Tailwind
// prints is never empty, since every one opens `.x {`.
type TailwindSignature struct {
	Collapsed   string
	Uncollapsed string
}

// Agrees is whether both of the row's sides answer as Tailwind's do.
func (row SignatureRow) Agrees(tailwind TailwindSignature) bool {
	return row.Collapsed.Agrees(tailwind.Collapsed) && row.Uncollapsed.Agrees(tailwind.Uncollapsed)
}

// IsUnknown is whether the row is bounded rather than compared: its collapsed signature, the one the pass
// compares, is one this port cannot compile.
func (row SignatureRow) IsUnknown() bool {
	return row.Collapsed.State == SignatureUnknown
}

// printedTailwindSignature is one side of Tailwind's answer as a failure prints it, `-` for nothing.
func printedTailwindSignature(signature string) string {
	if signature == "" {
		return "-"
	}
	return signature
}

// tailwindDeclaration is a declaration line of a signature as signatures.mjs reads one: a line ending in a
// semicolon that opens no block, so an at-rule's condition, `@supports (color: red) {`, is not read as a
// property. The property is the first group.
var tailwindDeclaration = regexp.MustCompile(`(?m)^\s*([^\s{}@][^:{}]*?): [^{\n]*;$`)

// TailwindProperties is the properties a signature Tailwind printed declares, sorted and space-joined, or
// `-` for a class that compiles to nothing. It reads Tailwind's text the way signatures.mjs does, which
// tools/generate_signatures checks class by class, and not the way the port reads its own signatures, so
// a bound is held to upstream's properties rather than to this port's reading of them.
func TailwindProperties(signature string) string {
	if signature == "" {
		return "-"
	}
	names := map[string]bool{}
	for _, match := range tailwindDeclaration.FindAllStringSubmatch(signature, -1) {
		names[match[1]] = true
	}
	return strings.Join(slices.Sorted(maps.Keys(names)), " ")
}
