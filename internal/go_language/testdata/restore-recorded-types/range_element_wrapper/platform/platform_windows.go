package platform

import "fmt"

const Name = "windows"

func (Item) Logf(format string, arguments ...any) { fmt.Printf(format, arguments...) }
