package recorded

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// node is one value of a document Split cuts or Join joins: a scalar, or an object or array with its members
// in document order. Text is the value's compact bytes as json.Compact wrote them, so a string keeps the
// escapes it was written with; a container a part or a join builds has none, and is written from its
// members. A member's step is its key as written, quotes and all, in an object, and its position in decimal
// in an array. Opened says Split writes the container a member to a line.
type node struct {
	kind     byte
	text     []byte
	keys     [][]byte
	children []*node
	steps    [][]byte
	opened   bool
	keySet   map[string]bool
}

// piece is a member Split keeps whole on one line of a part: the node, the containers above it from the
// document's own down, and the step into each of them and then into the member.
type piece struct {
	node      *node
	ancestors []*node
	steps     [][]byte
}

// parseNode reads the one value text starts with, text being compact JSON as json.Compact writes it, and
// returns it with the text after it.
func parseNode(text []byte) (*node, []byte, error) {
	if len(text) == 0 {
		return nil, nil, errors.New("the document ends where a value was expected")
	}
	switch text[0] {
	case '{', '[':
		return parseContainer(text)
	case '"':
		scanned, rest, scanError := scanString(text)
		if scanError != nil {
			return nil, nil, scanError
		}
		return &node{text: scanned}, rest, nil
	}
	end := 0
	for end < len(text) && text[end] != ',' && text[end] != ']' && text[end] != '}' {
		end++
	}
	return &node{text: text[:end]}, text[end:], nil
}

// parseContainer is parseNode for the object or array text starts with.
func parseContainer(text []byte) (*node, []byte, error) {
	value := &node{kind: text[0]}
	closing := byte('}')
	if value.kind == '[' {
		closing = ']'
	}
	rest := text[1:]
	if len(rest) > 0 && rest[0] == closing {
		value.text = text[:2]
		return value, rest[1:], nil
	}
	for {
		step := []byte(strconv.Itoa(len(value.children)))
		if value.kind == '{' {
			key, afterKey, keyError := scanString(rest)
			if keyError != nil {
				return nil, nil, keyError
			}
			if len(afterKey) == 0 || afterKey[0] != ':' {
				return nil, nil, errors.New("an object key is not followed by a colon")
			}
			step = key
			rest = afterKey[1:]
		}
		child, afterChild, childError := parseNode(rest)
		if childError != nil {
			return nil, nil, childError
		}
		value.appendMember(step, child)
		if len(afterChild) == 0 {
			return nil, nil, errors.New("the document ends inside a container")
		}
		switch afterChild[0] {
		case ',':
			rest = afterChild[1:]
		case closing:
			value.text = text[:len(text)-len(afterChild)+1]
			return value, afterChild[1:], nil
		default:
			return nil, nil, fmt.Errorf("%q follows a member, where a comma or %q belongs", afterChild[0], closing)
		}
	}
}

// scanString is the string text starts with, quotes and escapes as written, and the text after it.
func scanString(text []byte) ([]byte, []byte, error) {
	if len(text) == 0 || text[0] != '"' {
		return nil, nil, errors.New("a string was expected")
	}
	for index := 1; index < len(text); index++ {
		switch text[index] {
		case '\\':
			index++
		case '"':
			return text[:index+1], text[index+1:], nil
		}
	}
	return nil, nil, errors.New("the document ends inside a string")
}

// keyed says value is an object, whose members are written each with its key.
func (value *node) keyed() bool {
	return value.kind == '{'
}

// open opens value, and every container in it, whose compact text is past lineLimit, so its members each
// take a line of their own; one within the limit stays whole on one line.
func (value *node) open() {
	value.opened = value.kind != 0 && len(value.children) > 0 && len(value.text) > lineLimit
	if !value.opened {
		return
	}
	for _, child := range value.children {
		child.open()
	}
}

// pieces is, in document order, every member under the opened container value that is kept whole: each one
// not opened itself, and the members of each that is. Ancestors and steps are the path to value.
func (value *node) pieces(ancestors []*node, steps [][]byte) []piece {
	var collected []piece
	for index, child := range value.children {
		childSteps := append(append([][]byte{}, steps...), value.steps[index])
		if child.opened {
			collected = append(collected, child.pieces(append(append([]*node{}, ancestors...), child), childSteps)...)
			continue
		}
		collected = append(collected, piece{node: child, ancestors: ancestors, steps: childSteps})
	}
	return collected
}

// appendMember appends child to value under step, its key too when value is an object.
func (value *node) appendMember(step []byte, child *node) {
	if value.keyed() {
		value.keys = append(value.keys, step)
	}
	value.steps = append(value.steps, step)
	value.children = append(value.children, child)
}

// writeOpened writes value at depth: a container Split opened with a member to a line, indented a space a
// level, and anything else as its compact text.
func (value *node) writeOpened(buffer *bytes.Buffer, depth int) {
	if !value.opened {
		buffer.Write(value.text)
		return
	}
	opening, closing := byte('['), byte(']')
	if value.keyed() {
		opening, closing = '{', '}'
	}
	buffer.WriteByte(opening)
	buffer.WriteByte('\n')
	for index, child := range value.children {
		buffer.WriteString(strings.Repeat(" ", depth+1))
		if value.keyed() {
			buffer.Write(value.keys[index])
			buffer.WriteString(": ")
		}
		child.writeOpened(buffer, depth+1)
		if index < len(value.children)-1 {
			buffer.WriteByte(',')
		}
		buffer.WriteByte('\n')
	}
	buffer.WriteString(strings.Repeat(" ", depth))
	buffer.WriteByte(closing)
}

// writeCompact writes value as compact JSON, a container a join built from its members.
func (value *node) writeCompact(buffer *bytes.Buffer) {
	if value.kind == 0 {
		buffer.Write(value.text)
		return
	}
	opening, closing := byte('['), byte(']')
	if value.keyed() {
		opening, closing = '{', '}'
	}
	buffer.WriteByte(opening)
	for index, child := range value.children {
		if index > 0 {
			buffer.WriteByte(',')
		}
		if value.keyed() {
			buffer.Write(value.keys[index])
			buffer.WriteByte(':')
		}
		child.writeCompact(buffer)
	}
	buffer.WriteByte(closing)
}

// merge appends next's members to value, both the same container: down continues first, into the last
// member of each, which is the one member the two parts share, and then the rest beside it. Walked is the
// path already followed, for the error.
func (value *node) merge(next *node, continues []json.RawMessage, walked [][]byte) error {
	if value.kind == 0 || value.kind != next.kind {
		return fmt.Errorf("%s is not the same container in both parts", stepsJson(walked))
	}
	from := 0
	if len(continues) > 0 {
		step := []byte(continues[0])
		last := len(value.children) - 1
		if last < 0 || len(next.children) == 0 {
			return fmt.Errorf("%s continues into %s, and one of the parts holds nothing there", stepsJson(walked), step)
		}
		if value.keyed() {
			if !bytes.Equal(value.keys[last], step) || !bytes.Equal(next.keys[0], step) {
				return fmt.Errorf(
					"%s continues into %s, and the parts meet at %s and %s",
					stepsJson(walked),
					step,
					value.keys[last],
					next.keys[0],
				)
			}
		} else if string(step) != strconv.Itoa(last) {
			return fmt.Errorf("%s continues into %s, and the part before ends at %d", stepsJson(walked), step, last)
		}
		walkedFurther := append(append([][]byte{}, walked...), step)
		if mergeError := value.children[last].merge(next.children[0], continues[1:], walkedFurther); mergeError != nil {
			return mergeError
		}
		from = 1
	}
	if value.keyed() && value.keySet == nil {
		value.keySet = make(map[string]bool, len(value.keys))
		for _, key := range value.keys {
			value.keySet[string(key)] = true
		}
	}
	for index := from; index < len(next.children); index++ {
		if value.keyed() && value.keySet[string(next.keys[index])] {
			return fmt.Errorf("%s holds %s in both parts", stepsJson(walked), next.keys[index])
		}
		if value.keyed() {
			value.keySet[string(next.keys[index])] = true
		}
		value.appendMember(next.steps[index], next.children[index])
	}
	return nil
}
