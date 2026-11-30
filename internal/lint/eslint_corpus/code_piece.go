package eslint_corpus

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// codePiece is one piece of a row's code: Text as it is, or Repeat written Count times.
type codePiece struct {
	Text   string
	Repeat string
	Count  int
}

// UnmarshalJSON reads a piece written as a string, or as {"repeat": <text>, "count": <how many>}, refusing any
// other shape and a repeat that says nothing.
func (piece *codePiece) UnmarshalJSON(data []byte) error {
	if bytes.HasPrefix(data, []byte(`"`)) {
		return json.Unmarshal(data, &piece.Text)
	}
	var repeated struct {
		Repeat string `json:"repeat"`
		Count  int    `json:"count"`
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if decodeError := decoder.Decode(&repeated); decodeError != nil {
		return fmt.Errorf("reading the code piece %s as text or {repeat, count}: %w", data, decodeError)
	}
	if repeated.Repeat == "" || repeated.Count < 2 {
		return fmt.Errorf("the code piece %s repeats nothing", data)
	}
	piece.Repeat = repeated.Repeat
	piece.Count = repeated.Count
	return nil
}
