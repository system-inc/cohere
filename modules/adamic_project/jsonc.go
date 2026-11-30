package adamic_project

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// withoutJsoncSyntax is the file's contents with its comments and trailing commas made spaces, which leaves
// JSON. Every other byte stays at its offset, newlines inside a block comment included, so a decode error's
// offset is still the file's own. A string literal is read through its escapes, so a // or /* inside one,
// or a quote after a backslash, stays as it is.
func withoutJsoncSyntax(contents []byte) ([]byte, error) {
	stripped := bytes.Clone(contents)
	inString := false
	for index := 0; index < len(stripped); index++ {
		character := stripped[index]
		switch {
		case inString:
			if character == '\\' {
				index++
			} else if character == '"' {
				inString = false
			}
		case character == '"':
			inString = true
		case character == '/' && index+1 < len(stripped) && stripped[index+1] == '/':
			for index < len(stripped) && stripped[index] != '\n' {
				stripped[index] = ' '
				index++
			}
		case character == '/' && index+1 < len(stripped) && stripped[index+1] == '*':
			length := bytes.Index(stripped[index+2:], []byte("*/"))
			if length < 0 {
				return nil, fmt.Errorf("%s: a /* comment is never closed", FileName)
			}
			end := index + 2 + length + 2
			for ; index < end; index++ {
				if stripped[index] != '\n' && stripped[index] != '\r' {
					stripped[index] = ' '
				}
			}
			// The loop's own step would skip the byte after the comment.
			index--
		}
	}
	// A second pass, over bytes with no comments left, so the next byte that isn't white space is found by
	// skipping white space alone. A comma is trailing when a ] or } follows it and a value comes before it,
	// so [,] stays for the decoder to refuse.
	inString = false
	var previous byte
	for index := 0; index < len(stripped); index++ {
		character := stripped[index]
		switch {
		case inString:
			if character == '\\' {
				index++
			} else if character == '"' {
				inString = false
				previous = character
			}
		case character == '"':
			inString = true
		case isWhiteSpace(character):
		case character == ',' && previous != '[' && previous != '{' && previous != ',':
			next := index + 1
			for next < len(stripped) && isWhiteSpace(stripped[next]) {
				next++
			}
			if next < len(stripped) && (stripped[next] == ']' || stripped[next] == '}') {
				stripped[index] = ' '
				continue
			}
			previous = character
		default:
			previous = character
		}
	}
	return stripped, nil
}

// isWhiteSpace is whether a byte is white space between JSON's tokens.
func isWhiteSpace(character byte) bool {
	return character == ' ' || character == '\t' || character == '\r' || character == '\n'
}

// decodeObject reads a JSON object into its members, each value left undecoded, refusing a member set
// twice, which encoding/json would otherwise read as its last. The subject names the object in an error.
// Anything after the object is refused too.
func decodeObject(contents []byte, subject string) (map[string]json.RawMessage, error) {
	decoder := json.NewDecoder(bytes.NewReader(contents))
	opening, tokenError := decoder.Token()
	if errors.Is(tokenError, io.EOF) {
		return nil, fmt.Errorf("%s: %s is empty", FileName, subject)
	}
	if tokenError != nil {
		return nil, fmt.Errorf("%s: %w", FileName, tokenError)
	}
	if opening != json.Delim('{') {
		return nil, fmt.Errorf("%s: %s is not an object", FileName, subject)
	}
	members := map[string]json.RawMessage{}
	for decoder.More() {
		keyToken, keyError := decoder.Token()
		if keyError != nil {
			return nil, fmt.Errorf("%s: %w", FileName, keyError)
		}
		// The decoder reads an object's key as a string or refuses it with a syntax error.
		key, isString := keyToken.(string)
		if !isString {
			return nil, fmt.Errorf("%s: %s has a key that is not a string", FileName, subject)
		}
		var value json.RawMessage
		if valueError := decoder.Decode(&value); valueError != nil {
			return nil, fmt.Errorf("%s: %w", FileName, valueError)
		}
		if _, isSet := members[key]; isSet {
			return nil, fmt.Errorf("%s: %s sets %s twice", FileName, subject, key)
		}
		members[key] = value
	}
	if _, closingError := decoder.Token(); closingError != nil {
		return nil, fmt.Errorf("%s: %w", FileName, closingError)
	}
	if _, afterError := decoder.Token(); !errors.Is(afterError, io.EOF) {
		return nil, fmt.Errorf("%s: %s is followed by more than white space", FileName, subject)
	}
	return members, nil
}
