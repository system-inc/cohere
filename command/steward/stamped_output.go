package main

import (
	"bytes"
	"strings"
	"time"
)

// stampedOutput is a command's output as it arrives, written whole to buffer, with the time each of its lines began,
// the moment the write holding the line's first byte arrived. Only this writer writes to buffer, so its lines and the
// starts line up one for one. The Swift tests stamp swift test's output with it, so a run stopped at its bound can say
// how long each test still running had run (swiftTestsAfterLines).
type stampedOutput struct {
	buffer  *bytes.Buffer
	starts  []time.Time
	midLine bool
}

// Write stamps each line written beginning in written, then writes it all to the buffer.
func (output *stampedOutput) Write(written []byte) (int, error) {
	now := time.Now()
	for rest := written; len(rest) > 0; {
		if !output.midLine {
			output.starts = append(output.starts, now)
		}
		end := bytes.IndexByte(rest, '\n')
		if end < 0 {
			output.midLine = true
			break
		}
		output.midLine = false
		rest = rest[end+1:]
	}
	return output.buffer.Write(written)
}

// stampedLine is a line of a command's output, its newline taken off, with the time it began.
type stampedLine struct {
	text    string
	started time.Time
}

// lines is the output's lines, each with its stamp, the last one among them though it has no newline yet.
func (output *stampedOutput) lines() []stampedLine {
	texts := strings.Split(output.buffer.String(), "\n")
	lines := make([]stampedLine, 0, len(output.starts))
	for index, started := range output.starts {
		lines = append(lines, stampedLine{text: strings.TrimSuffix(texts[index], "\r"), started: started})
	}
	return lines
}
