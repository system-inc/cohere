package typescript_literal

import (
	"bytes"
	"encoding/json"
)

// quote is text as a JSON string. The characters `<`, `>` and `&` stay as written, since the output is data and not
// HTML.
func quote(text string) string {
	var output bytes.Buffer
	encoder := json.NewEncoder(&output)
	encoder.SetEscapeHTML(false)
	// Ignored: a string always encodes, so the encoder has no error to report.
	_ = encoder.Encode(text)
	return string(bytes.TrimSuffix(output.Bytes(), []byte("\n")))
}
