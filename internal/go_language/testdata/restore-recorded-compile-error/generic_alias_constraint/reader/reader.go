package reader

import "example.com/recordedcompileerror/generic_alias_constraint/platform"

func Count(few platform.Few[int8]) int { return len(few) }
