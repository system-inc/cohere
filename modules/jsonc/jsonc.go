// Package jsonc reads JSON with comments and trailing commas, the shape of a file a person writes by hand,
// like an Adamic.jsonc. Standardize makes such a file JSON, and ObjectMembers reads a JSON object into its
// members, refusing what encoding/json would quietly accept.
//
// Its messages name no file, since it doesn't know which one it reads; a caller puts its file's name in
// front of them.
//
// It is a module of its own, in cohere's modules/, with nothing beyond the standard library, so every reader
// of a .jsonc file shares the one reader.
package jsonc

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// Standardize is the file's contents with its comments and trailing commas made spaces, which leaves JSON.
// Every other byte stays at its offset, newlines inside a block comment included, so a decode error's offset
// is still the file's own. A string literal is read through its escapes, so a // or /* inside one, or a
// quote after a backslash, stays as it is.
func Standardize(contents []byte) ([]byte, error) {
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
				return nil, errors.New("a /* comment is never closed")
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

// ObjectMembers reads a JSON object into its members, each value left undecoded, refusing a member set
// twice, which encoding/json would otherwise read as its last. The subject names the object in a message,
// "the project" or "compilerOptions". Anything after the object is refused too, and so is an empty file or a
// value that isn't an object. A syntax error is encoding/json's own, unwrapped, so its offset is still there
// for a caller to read.
func ObjectMembers(contents []byte, subject string) (map[string]json.RawMessage, error) {
	decoder := json.NewDecoder(bytes.NewReader(contents))
	opening, tokenError := decoder.Token()
	if errors.Is(tokenError, io.EOF) {
		return nil, fmt.Errorf("%s is empty", subject)
	}
	if tokenError != nil {
		return nil, tokenError
	}
	if opening != json.Delim('{') {
		return nil, fmt.Errorf("%s is not an object", subject)
	}
	members := map[string]json.RawMessage{}
	for decoder.More() {
		keyToken, keyError := decoder.Token()
		if keyError != nil {
			return nil, keyError
		}
		// The decoder reads an object's key as a string or refuses it with a syntax error.
		key, isString := keyToken.(string)
		if !isString {
			return nil, fmt.Errorf("%s has a key that is not a string", subject)
		}
		var value json.RawMessage
		if valueError := decoder.Decode(&value); valueError != nil {
			return nil, valueError
		}
		if _, isSet := members[key]; isSet {
			return nil, fmt.Errorf("%s sets %s twice", subject, key)
		}
		members[key] = value
	}
	if _, closingError := decoder.Token(); closingError != nil {
		return nil, closingError
	}
	if _, afterError := decoder.Token(); !errors.Is(afterError, io.EOF) {
		return nil, fmt.Errorf("%s is followed by more than white space", subject)
	}
	return members, nil
}
