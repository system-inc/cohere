package json_value

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// ObjectKeysInOrder is a JSON object's keys in the order its text writes them, which Object, a Go map, does not
// keep. A reader whose answer depends on that order asks this beside Parse: package.json's `exports` conditions,
// where the first key that matches wins. A key written twice appears twice, at each place it was written.
func ObjectKeysInOrder(raw []byte) ([]string, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	opening, openingError := decoder.Token()
	if openingError != nil {
		return nil, fmt.Errorf("reading a JSON object's keys: %w", openingError)
	}
	if delimiter, isDelimiter := opening.(json.Delim); !isDelimiter || delimiter != '{' {
		return nil, fmt.Errorf("reading a JSON object's keys: the value is not an object")
	}
	var keys []string
	for decoder.More() {
		keyToken, keyError := decoder.Token()
		if keyError != nil {
			return nil, fmt.Errorf("reading a JSON object's keys: %w", keyError)
		}
		key, isKey := keyToken.(string)
		if !isKey {
			return nil, fmt.Errorf("reading a JSON object's keys: %v is not a key", keyToken)
		}
		keys = append(keys, key)
		// Decoded only to step past it: the caller reads the values on its own terms.
		var member json.RawMessage
		if memberError := decoder.Decode(&member); memberError != nil {
			return nil, fmt.Errorf("reading the member %q of a JSON object: %w", key, memberError)
		}
	}
	return keys, nil
}
