// Package differences holds the conversions where the port withholds the original's "Format number as decimal
// (changes behavior)", each recorded on its line with its reason above it, and beside them the like conversions where
// the port keeps it. Every finding is the original's, at the same place in the same words, and so is every other fix.
//
// Each value is of a type parameter whose one term is at most 32 bits wide, so both offer the rune fix first, and the
// decimal fix is offered at all: a wider one has no fix that keeps what the conversion yields, so the original offers
// none, and there is nothing to withhold.
package differences

import "fmt"

type (
	Text      string
	Stringer  interface{ String() string }
	Printable interface {
		~int16
		fmt.Formatter
	}
	Counted interface {
		~int16
		Count() int
	}
	Misprinted interface {
		~int16
		String() int
	}
	Failing interface {
		~int16
		Error() string
	}
	Misfailing interface {
		~int16
		Error() int
	}
	Formatting interface {
		~uint16
		Format(fmt.State, rune)
	}
	Misformatting interface {
		~uint16
		Format(string, rune)
	}
	GoStringing interface {
		~int16
		GoString() string
	}
	WideFormatting interface {
		~uint
		Format(fmt.State, rune)
	}
)

func sources[
	AllString ~string,
	Formatter Formatting,
	Embedding Printable,
	Methodical interface {
		~int16
		Stringer
	},
	Plain interface{ ~int16 },
	Counting Counted,
	Misprinting Misprinted,
	Erring Failing,
	Miserring Misfailing,
	Misformatter Misformatting,
	GoStringer GoStringing,
	WideFormatter WideFormatting,
](
	formatter Formatter, embedding Embedding, methodical Methodical, plain Plain, counting Counting,
	misprinting Misprinting, erring Erring, miserring Miserring, misformatter Misformatter, goStringer GoStringer,
	wideFormatter WideFormatter,
) {
	// fmt.Sprintf("%d", formatter) prints whatever Formatting's Format method writes, a fmt.Formatter's, for %d as
	// for every verb, not the number.
	_ = string(formatter) // port withholds: Format number as decimal (changes behavior)
	// Text(fmt.Sprintf("%d", formatter)) keeps the conversion's type, but prints whatever the Format method writes.
	_ = Text(formatter) // port withholds: Format number as decimal (changes behavior)
	// AllString(fmt.Sprintf("%d", formatter)) keeps the conversion's type, but prints whatever Format writes.
	_ = AllString(formatter) // port withholds: Format number as decimal (changes behavior)
	// fmt.Sprintf("%d", embedding) prints whatever the Format method Printable embeds from fmt.Formatter writes.
	_ = string(embedding) // port withholds: Format number as decimal (changes behavior)
	// fmt calls String and Error only for a verb that prints a string, never for %d, so a constraint with either
	// leaves the number printed, and keeps the fix, as do a constraint with no methods, one with a method fmt does
	// not call, one whose String returns an int, which is no fmt.Stringer, one whose Error returns an int, which is
	// no error, one whose Format takes a string first, which is no fmt.Formatter, and one with GoString, which serves
	// only %#v.
	_ = string(methodical)
	_ = Text(methodical)
	_ = AllString(methodical)
	_ = string(erring)
	_ = string(plain)
	_ = string(counting)
	_ = string(misprinting)
	_ = string(miserring)
	_ = string(misformatter)
	_ = string(goStringer)
	// A value of a type parameter wider than 32 bits has no fix that keeps what the conversion yields, so neither
	// offers any, a Format method or not.
	_ = string(wideFormatter)
}
