// Package reexported is ours, and declares the names reexports hands on. A re-export spells the name it hands on, so
// each is judged here, where it is declared, once.
package reexported

type SrcFile struct{} // want `Identifier "SrcFile" abbreviates "Src"\. Use "SourceFile"\.`

const MaxLen = 3 // want `Identifier "MaxLen" abbreviates "Len"\. Use "MaxLength"\.`

var DefaultCfg = "default" // want `Identifier "DefaultCfg" abbreviates "Cfg"\. Use "DefaultConfiguration"\.`

const MinLen, MaxBuf = 1, 2 // want `Identifier "MinLen" abbreviates "Len"` `Identifier "MaxBuf" abbreviates "Buf"`

// Names spelled in full words, which reexports hands on under another spelling.
type SourceFile struct{}

const MaximumLength = 4

var DefaultConfiguration = "default"

// Names reexports reads through a conversion and a call.
const BufLen = 5 // want `Identifier "BufLen" abbreviates "Len"`

var CfgPath = "path" // want `Identifier "CfgPath" abbreviates "Cfg"\. Use "ConfigurationPath"\.`

// Identity hands back what it is given, a call that computes a value of its own.
func Identity(value string) string { return value }

// A function, which reexports hands on as a variable, and one spelled in full words, which it hands on under another
// spelling.
func ParseCfg() {} // want `Identifier "ParseCfg" abbreviates "Cfg"`

func LoadConfiguration() {}

// Generic types, which reexports hands on through an alias passing its parameters straight through, and through
// aliases that swap, fix or drop an argument.
type BoxSrc[Item any] struct{ item Item } // want `Identifier "BoxSrc" abbreviates "Src"`

type PairBuf[Key comparable, Value comparable] struct { // want `Identifier "PairBuf" abbreviates "Buf"`
	key   Key
	value Value
}

type SwappedBuf[Key comparable, Value comparable] struct { // want `Identifier "SwappedBuf" abbreviates "Buf"`
	key   Key
	value Value
}

type FixedSrc[Item any] struct{ item Item } // want `Identifier "FixedSrc" abbreviates "Src"`

type PartialBuf[Key comparable, Value comparable] struct { // want `Identifier "PartialBuf" abbreviates "Buf"`
	key   Key
	value Value
}
