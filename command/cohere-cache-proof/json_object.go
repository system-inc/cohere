package main

import "encoding/json"

// jsonObject is one object of cohere's own output, each field as it was written. Fields are read by name where this
// command knows them and otherwise only compared, so one a later release adds is held to the bar with nothing here
// naming it.
type jsonObject map[string]json.RawMessage

// object is the object under name, and false when the field is absent or holds something else, which is then left as it
// is and compared whole.
func (held jsonObject) object(name string) (jsonObject, bool) {
	var inside jsonObject
	unmarshalError := json.Unmarshal(held[name], &inside)
	return inside, unmarshalError == nil && inside != nil
}

// objects is the list of objects under name, and false when the field is absent or holds something else, as object is.
func (held jsonObject) objects(name string) ([]jsonObject, bool) {
	var inside []jsonObject
	unmarshalError := json.Unmarshal(held[name], &inside)
	return inside, unmarshalError == nil && inside != nil
}

// text is the string under name, and empty when the field is absent or holds something else.
func (held jsonObject) text(name string) string {
	var inside string
	if unmarshalError := json.Unmarshal(held[name], &inside); unmarshalError != nil {
		return ""
	}
	return inside
}

// count is the whole number under name, and zero when the field is absent or holds something else.
func (held jsonObject) count(name string) int {
	var inside int
	if unmarshalError := json.Unmarshal(held[name], &inside); unmarshalError != nil {
		return 0
	}
	return inside
}

// encoded is a value read out of an object as it goes back in.
func encoded[Value int | jsonObject | []jsonObject | []string](value Value) json.RawMessage {
	written, marshalError := json.Marshal(value)
	if marshalError != nil {
		// Invariant: every part of value was decoded from JSON, or is a number or a string, so it encodes.
		panic(marshalError)
	}
	return written
}
