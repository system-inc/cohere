// Package reexports hands on names other packages declare. A re-export of another package's object under that
// object's own name spells a name chosen where the object is declared, so it is judged there: reexported's in its
// own run, and the standard library's never, since it is upstream's.
package reexports

import (
	"encoding/binary"
	"os"
	"os/exec"

	"reexported"
)

type SrcFile = reexported.SrcFile

const MaxLen = reexported.MaxLen

var DefaultCfg = reexported.DefaultCfg

type Cmd = exec.Cmd

const MaxVarintLen64 = binary.MaxVarintLen64

var ErrNotExist = os.ErrNotExist

// Each name of a spec is judged against its own value: the first names another, and the second re-exports its own.
const OtherLen, MaxBuf = reexported.MinLen, reexported.MaxBuf // want `Identifier "OtherLen" abbreviates "Len"`

// Under another spelling than the object's, the name is ours.
type SrcFileCopy = reexported.SourceFile // want `Identifier "SrcFileCopy" abbreviates "Src"`

const MaxLenCopy = reexported.MaximumLength // want `Identifier "MaxLenCopy" abbreviates "Len"`

var DefaultCfgCopy = reexported.DefaultConfiguration // want `Identifier "DefaultCfgCopy" abbreviates "Cfg"`

// A conversion or a call computes a value of its own, which the name here names.
const BufLen = int(reexported.BufLen) // want `Identifier "BufLen" abbreviates "Len"`

var CfgPath = reexported.Identity(reexported.CfgPath) // want `Identifier "CfgPath" abbreviates "Cfg"`

// A name declared inside a function is local to it and re-exports nothing.
func local() int {
	const MaxLen = reexported.MaxLen // want `Identifier "MaxLen" abbreviates "Len"`
	return MaxLen
}
