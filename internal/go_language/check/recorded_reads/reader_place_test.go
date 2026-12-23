package recorded_reads

import (
	"runtime"
	"strconv"
	"strings"
)

// readerOf is where a rule's read was made, by stack: the innermost line under rules, and after it the innermost lines
// outside go/types and the listener that led there, a helper's, when the first of them is another.
func readerOf(stack []uintptr) string {
	const kept = 3
	frames := runtime.CallersFrames(stack)
	var helpers []string
	for {
		frame, hasMore := frames.Next()
		isReader := !strings.HasPrefix(frame.Function, typesPath+".") &&
			!strings.Contains(frame.Function, "/recorded_reads.(*listener)")
		if isReader && strings.Contains(frame.Function, "/go_language/rules/") {
			if len(helpers) == 0 {
				return placeOf(frame)
			}
			return placeOf(frame) + " by " + strings.Join(helpers, " < ")
		}
		if isReader && len(helpers) < kept {
			helpers = append(helpers, placeOf(frame))
		}
		if !hasMore {
			return strings.Join(helpers, " < ")
		}
	}
}

// placeOf is frame's file and line, the file below internal/go_language, or by the last of its path.
func placeOf(frame runtime.Frame) string {
	const kept = 4
	file := frame.File
	if _, below, isOurs := strings.Cut(file, "/internal/go_language/"); isOurs {
		return below + ":" + strconv.Itoa(frame.Line)
	}
	parts := strings.Split(file, "/")
	return strings.Join(parts[max(0, len(parts)-kept):], "/") + ":" + strconv.Itoa(frame.Line)
}

// checkedAt is where the type checker made a read, by stack: its innermost functions, the reader first.
func checkedAt(stack []uintptr) string {
	const kept = 5
	frames := runtime.CallersFrames(stack)
	var named []string
	for {
		frame, hasMore := frames.Next()
		name, isTypes := strings.CutPrefix(frame.Function, typesPath+".")
		if isTypes && !strings.HasPrefix(name, "heard") && (len(named) == 0 || named[len(named)-1] != name) {
			named = append(named, name)
		}
		if !hasMore || len(named) == kept {
			return strings.Join(named, " < ")
		}
	}
}
