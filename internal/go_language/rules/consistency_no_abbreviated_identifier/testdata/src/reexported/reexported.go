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
