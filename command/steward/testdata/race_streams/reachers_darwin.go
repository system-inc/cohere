package reachers

// sayOnThisPlatform is the darwin/arm64 build's, which writes only the package's own Output.
func sayOnThisPlatform(line string) { Output.WriteString(line) }
