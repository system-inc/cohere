package option_schema

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/system-inc/cohere/internal/json_value"
	"github.com/system-inc/cohere/internal/text"
)

// Extension is a shape cohere accepts on purpose beyond upstream's schema: one key of one option
// element, removed before the element is checked and left for the rule's own decoder to read.
type Extension struct {
	// Rule is the one rule extended, or Plugin, when Rule is empty, every rule of that plugin: one key
	// the plugin's settings hand all of its rules alike.
	Rule   string
	Plugin string
	// Element counts as a config author does: 1 is the first element after the severity.
	Element int
	Key     string
	Reason  string
	// ElementBeyondUpstream is whether upstream's schema takes no element at Element at all, as a rule
	// whose schema is `[]`. An element left empty once the key is removed is then removed too, since
	// upstream would refuse even the empty object; a key besides the extension's keeps the element,
	// and upstream's schema refuses it.
	ElementBeyondUpstream bool
}

// Extensions are every shape cohere accepts that upstream's schema refuses. Each is a decision, so the
// list's length is asserted exactly (TestExtensionsAreExactlyTheDeclaredOnes) and adding one means
// changing that number on purpose (#pd2chkx condition 6).
var Extensions = []Extension{
	{
		Rule:    "boundaries/dependencies",
		Element: 1,
		Key:     "elements",
		Reason: "upstream reads its element descriptors from settings[\"boundaries/elements\"] beside the rule, " +
			"and cohere carries no boundaries settings, so they are written in the rule's own options",
	},
	{
		Rule:    "class-methods-use-this",
		Element: 1,
		Key:     "privateMembersOnly",
		Reason: "upstream judges every instance member and can't be narrowed to private ones, and a private " +
			"helper that never touches `this` is a plain function only its class can reach, so a project " +
			"asks for those alone",
	},
	{
		Rule:    "no-control-regex",
		Element: 1,
		Key:     "allowedEscapes",
		Reason: "upstream takes no options and reports every control character a pattern spells out, and a " +
			"terminal protocol's parser spells out ESC and BEL because matching them is its job, so a project " +
			"names the control characters it allows as escapes",
		ElementBeyondUpstream: true,
	},
	{
		Plugin:  "better-tailwindcss",
		Element: 1,
		Key:     "themes",
		Reason: "upstream finds class strings only by a variable's name, never its type, so a theme object, " +
			"`ButtonTheme: ButtonThemeInterface`, is judged only when wrapped in a call; a project names its " +
			"themes by their declared type, and every rule of the plugin reads them alike (#mxnq3ma)",
	},
}

// extensionCovers is whether the extension is one of this rule's.
func extensionCovers(extension Extension, ruleName string) bool {
	if extension.Rule != "" {
		return extension.Rule == ruleName
	}
	return extension.Plugin != "" && strings.HasPrefix(ruleName, extension.Plugin+"/")
}

// SettingsList is a settings key a plugin's settings may write as an ordered list of candidates where upstream's
// schema takes one value: each candidate is held to upstream's schema for the key, as if written alone. A rule's own
// option element still takes the key as upstream does.
type SettingsList struct {
	Plugin string
	Key    string
	Reason string
}

// SettingsLists are every settings key written as a list beyond upstream's schema. Each is a decision, so the list's
// length is asserted exactly (TestSettingsListsAreExactlyTheDeclaredOnes).
var SettingsLists = []SettingsList{
	{
		Plugin: "better-tailwindcss",
		Key:    "entryPoint",
		Reason: "a set serves every project that extends it, and projects keep their stylesheet in different " +
			"places: cohere:system-inc/structure's projects at source/theme/styles/theme.css once they move it and " +
			"at app/_theme/styles/theme.css until then, so the set names both and the first that exists is read " +
			"(#e9cv52v)",
	},
}

// CheckSettings validates the part of a plugin's settings one rule reads against that rule's upstream schema, a
// declared SettingsLists key written as a list checked once for each of its candidates.
func CheckSettings(plugin string, ruleName string, part json.RawMessage) error {
	candidateParts := []json.RawMessage{part}
	for _, list := range SettingsLists {
		if list.Plugin != plugin {
			continue
		}
		expanded, expandError := expandSettingsList(candidateParts, list.Key)
		if expandError != nil {
			return expandError
		}
		candidateParts = expanded
	}
	for _, candidatePart := range candidateParts {
		if checkError := Check(ruleName, []json.RawMessage{candidatePart}); checkError != nil {
			return checkError
		}
	}
	return nil
}

// expandSettingsList is each part with key's list replaced by each of its candidates in turn, and a part whose key
// is absent or no list as it is.
func expandSettingsList(parts []json.RawMessage, key string) ([]json.RawMessage, error) {
	var expanded []json.RawMessage
	for _, part := range parts {
		var object map[string]json.RawMessage
		if json.Unmarshal(part, &object) != nil {
			expanded = append(expanded, part)
			continue
		}
		var candidates []json.RawMessage
		if json.Unmarshal(object[key], &candidates) != nil {
			expanded = append(expanded, part)
			continue
		}
		if len(candidates) == 0 {
			return nil, fmt.Errorf("%s is an empty list, which names nothing: write one value or more", key)
		}
		for _, candidate := range candidates {
			object[key] = candidate
			encoded, encodeError := json.Marshal(object)
			if encodeError != nil {
				return nil, encodeError
			}
			expanded = append(expanded, encoded)
		}
	}
	return expanded, nil
}

// Check validates a rule's option elements, the list after the severity, against upstream's schema. A
// rule with no schema here, either not a port or one whose upstream opts out, passes unchecked.
func Check(ruleName string, elements []json.RawMessage) error {
	schema, found, optionSchemaForError := For(ruleName)
	if optionSchemaForError != nil || !found {
		return optionSchemaForError
	}
	return schema.Validate(withoutExtensions(ruleName, elements))
}

// withoutExtensions removes each declared extension key from its element, leaving the rest to be
// checked as upstream wrote its schema. An element beyond upstream's that holds nothing else goes with
// its key when it is the last one, so the list is the one upstream would have been handed.
func withoutExtensions(ruleName string, elements []json.RawMessage) []json.RawMessage {
	var stripped []json.RawMessage
	for _, extension := range Extensions {
		if !extensionCovers(extension, ruleName) || extension.Element < 1 || extension.Element > len(elements) {
			continue
		}
		var object map[string]json.RawMessage
		if json.Unmarshal(elements[extension.Element-1], &object) != nil {
			continue
		}
		if _, present := object[extension.Key]; !present {
			continue
		}
		delete(object, extension.Key)
		encoded, encodeError := json.Marshal(object)
		if encodeError != nil {
			continue
		}
		if stripped == nil {
			stripped = append([]json.RawMessage(nil), elements...)
		}
		if extension.ElementBeyondUpstream && len(object) == 0 && extension.Element == len(stripped) {
			stripped = stripped[:extension.Element-1]
			continue
		}
		stripped[extension.Element-1] = encoded
	}
	if stripped == nil {
		return elements
	}
	return stripped
}

func validate(schema *node, value json_value.Value, path string) *Violation {
	if schema.referenceTarget != nil {
		return validate(schema.referenceTarget, value, path)
	}
	if schema.always {
		return nil
	}
	if schema.never {
		return &Violation{Path: pathOrRoot(path), Expected: "nothing at all here"}
	}

	if len(schema.types) > 0 && !hasAnyType(value, schema.types) {
		return &Violation{
			Path:     pathOrRoot(path),
			Expected: fmt.Sprintf("%s, got %s", typeList(schema.types), describe(value)),
		}
	}
	if schema.hasConst && !equal(value, schema.constant) {
		return &Violation{
			Path:     pathOrRoot(path),
			Expected: fmt.Sprintf("%s, got %s", encode(schema.constant), describe(value)),
		}
	}
	if schema.hasEnum {
		matched := false
		for _, candidate := range schema.enumValues {
			if equal(value, candidate) {
				matched = true
				break
			}
		}
		if !matched {
			listed := make([]string, len(schema.enumValues))
			for index, candidate := range schema.enumValues {
				listed[index] = encode(candidate)
			}
			return &Violation{
				Path:     pathOrRoot(path),
				Expected: fmt.Sprintf("one of %s, got %s", strings.Join(listed, ", "), describe(value)),
			}
		}
	}

	switch typed := value.(type) {
	case json_value.Number:
		// Ignored: the decoder only yields a valid number literal, and one past float64's range comes back
		// as an infinity of its sign with the range error, which still compares truthfully to both bounds.
		number, _ := json.Number(typed).Float64()
		if schema.minimum != nil && number < *schema.minimum {
			return &Violation{
				Path:     pathOrRoot(path),
				Expected: fmt.Sprintf("a number of at least %s, got %s", formatNumber(*schema.minimum), typed),
			}
		}
		if schema.maximum != nil && number > *schema.maximum {
			return &Violation{
				Path:     pathOrRoot(path),
				Expected: fmt.Sprintf("a number of at most %s, got %s", formatNumber(*schema.maximum), typed),
			}
		}
	case json_value.String:
		length := utf8.RuneCountInString(string(typed))
		if schema.minimumLength != nil && length < *schema.minimumLength {
			return &Violation{
				Path: pathOrRoot(path),
				Expected: fmt.Sprintf(
					"a string of at least %d characters, got %s",
					*schema.minimumLength,
					describe(value),
				),
			}
		}
		if schema.maximumLength != nil && length > *schema.maximumLength {
			return &Violation{
				Path: pathOrRoot(path),
				Expected: fmt.Sprintf(
					"a string of at most %d characters, got %s",
					*schema.maximumLength,
					describe(value),
				),
			}
		}
		// A match that runs past esregexp's time bound counts as a match: this check may only refuse
		// what ajv refuses, and a refusal stops the whole run. Nil drops the overrun unnamed: the pattern
		// is an upstream schema's, checked once as the config loads, with no rule or file to name a gap
		// against.
		if schema.pattern != nil && !schema.pattern.TestOrTimeout(string(typed), nil) {
			return &Violation{
				Path:     pathOrRoot(path),
				Expected: fmt.Sprintf("a string matching /%s/, got %s", schema.patternSource, describe(value)),
			}
		}
	case json_value.Array:
		if violation := validateArray(schema, typed, path); violation != nil {
			return violation
		}
	case json_value.Object:
		if violation := validateObject(schema, typed, path); violation != nil {
			return violation
		}
	case json_value.Boolean, json_value.Null:
		// A boolean or null has no keyword of its own, so only the shared checks above and below apply to it.
	}

	for _, branch := range schema.allOf {
		if violation := validate(branch, value, path); violation != nil {
			return violation
		}
	}
	if len(schema.anyOf) > 0 {
		var first *Violation
		matched := false
		for _, branch := range schema.anyOf {
			violation := validate(branch, value, path)
			if violation == nil {
				matched = true
				break
			}
			if first == nil {
				first = violation
			}
		}
		if !matched {
			return &Violation{Path: pathOrRoot(path), Expected: fmt.Sprintf(
				"one of %d shapes, and matches none (the first: %s)",
				len(schema.anyOf),
				first.Error(),
			)}
		}
	}
	if len(schema.oneOf) > 0 {
		matches := 0
		var first *Violation
		for _, branch := range schema.oneOf {
			violation := validate(branch, value, path)
			if violation == nil {
				matches++
			} else if first == nil {
				first = violation
			}
		}
		switch {
		case matches == 0:
			return &Violation{Path: pathOrRoot(path), Expected: fmt.Sprintf(
				"exactly one of %d shapes, and matches none (the first: %s)",
				len(schema.oneOf),
				first.Error(),
			)}
		case matches > 1:
			return &Violation{
				Path:     pathOrRoot(path),
				Expected: fmt.Sprintf("exactly one of %d shapes, and matches %d of them", len(schema.oneOf), matches),
			}
		}
	}
	if schema.not != nil && validate(schema.not, value, path) == nil {
		return &Violation{Path: pathOrRoot(path), Expected: fmt.Sprintf("anything but %s", describe(value))}
	}
	return nil
}

func validateArray(schema *node, list json_value.Array, path string) *Violation {
	if schema.minimumItems != nil && len(list) < *schema.minimumItems {
		return &Violation{
			Path:     pathOrRoot(path),
			Expected: fmt.Sprintf("at least %d items, got %d", *schema.minimumItems, len(list)),
		}
	}
	if schema.maximumItems != nil && len(list) > *schema.maximumItems {
		return &Violation{
			Path:     pathOrRoot(path),
			Expected: fmt.Sprintf("at most %d items, got %d", *schema.maximumItems, len(list)),
		}
	}
	if schema.uniqueItems {
		for later := 1; later < len(list); later++ {
			for earlier := 0; earlier < later; earlier++ {
				if equal(list[earlier], list[later]) {
					return &Violation{Path: pathOrRoot(path), Expected: fmt.Sprintf(
						"unique items, and items %d and %d are both %s",
						earlier,
						later,
						encode(list[later]),
					)}
				}
			}
		}
	}
	for index, item := range list {
		itemPath := path + "[" + strconv.Itoa(index) + "]"
		var itemSchema *node
		switch {
		case schema.tupleItems != nil && index < len(schema.tupleItems):
			itemSchema = schema.tupleItems[index]
		case schema.tupleItems != nil && schema.noAdditionalItems:
			return &Violation{
				Path:     pathOrRoot(path),
				Expected: fmt.Sprintf("at most %d items, got %d", len(schema.tupleItems), len(list)),
			}
		case schema.tupleItems != nil:
			itemSchema = schema.additionalItems
		default:
			itemSchema = schema.items
		}
		if itemSchema == nil {
			continue
		}
		if violation := validate(itemSchema, item, itemPath); violation != nil {
			return violation
		}
	}
	return nil
}

func validateObject(schema *node, object json_value.Object, path string) *Violation {
	for _, name := range schema.required {
		if _, present := object[name]; !present {
			return &Violation{Path: pathOrRoot(path), Expected: fmt.Sprintf("the key %q, which is required", name)}
		}
	}
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		keyPath := path + "." + key
		declared := false
		if property, found := schema.properties[key]; found {
			declared = true
			if violation := validate(property, object[key], keyPath); violation != nil {
				return violation
			}
		}
		for _, patterned := range schema.patternProperties {
			// Counted as a match on an overrun, unnamed, for the reason the string pattern above gives.
			if patterned.pattern.TestOrTimeout(key, nil) {
				declared = true
				if violation := validate(patterned.schema, object[key], keyPath); violation != nil {
					return violation
				}
			}
		}
		if declared {
			continue
		}
		if schema.noAdditional {
			return &Violation{
				Path:     pathOrRoot(path),
				Expected: fmt.Sprintf("only its declared keys, and %q is not one", key),
			}
		}
		if schema.additionalProperties != nil {
			if violation := validate(schema.additionalProperties, object[key], keyPath); violation != nil {
				return violation
			}
		}
	}
	return nil
}

// hasAnyType is ajv's type check: "integer" is a number with no fractional part.
func hasAnyType(value json_value.Value, types []string) bool {
	for _, name := range types {
		switch name {
		case "null":
			if _, is := value.(json_value.Null); is {
				return true
			}
		case "boolean":
			if _, is := value.(json_value.Boolean); is {
				return true
			}
		case "string":
			if _, is := value.(json_value.String); is {
				return true
			}
		case "number":
			if _, is := value.(json_value.Number); is {
				return true
			}
		case "integer":
			if number, is := value.(json_value.Number); is {
				parsed, float64Error := json.Number(number).Float64()
				if float64Error == nil && !math.IsInf(parsed, 0) && parsed == math.Trunc(parsed) {
					return true
				}
			}
		case "array":
			if _, is := value.(json_value.Array); is {
				return true
			}
		case "object":
			if _, is := value.(json_value.Object); is {
				return true
			}
		}
	}
	return false
}

// equal is ajv's deep equality (fast-deep-equal): numbers by value, objects by key set and values.
func equal(left json_value.Value, right json_value.Value) bool {
	switch typedLeft := left.(type) {
	case json_value.Null:
		_, is := right.(json_value.Null)
		return is
	case json_value.Boolean:
		typedRight, is := right.(json_value.Boolean)
		return is && typedLeft == typedRight
	case json_value.String:
		typedRight, is := right.(json_value.String)
		return is && typedLeft == typedRight
	case json_value.Number:
		typedRight, is := right.(json_value.Number)
		if !is {
			return false
		}
		leftValue, leftError := json.Number(typedLeft).Float64()
		rightValue, rightError := json.Number(typedRight).Float64()
		return leftError == nil && rightError == nil && leftValue == rightValue
	case json_value.Array:
		typedRight, is := right.(json_value.Array)
		if !is || len(typedLeft) != len(typedRight) {
			return false
		}
		for index := range typedLeft {
			if !equal(typedLeft[index], typedRight[index]) {
				return false
			}
		}
		return true
	case json_value.Object:
		typedRight, is := right.(json_value.Object)
		if !is || len(typedLeft) != len(typedRight) {
			return false
		}
		for key, value := range typedLeft {
			other, present := typedRight[key]
			if !present || !equal(value, other) {
				return false
			}
		}
		return true
	}
	return false
}

func count(value json_value.Value) (*int, error) {
	number, isNumber := value.(json_value.Number)
	if !isNumber {
		return nil, fmt.Errorf("must be a number")
	}
	parsed, parseError := strconv.Atoi(string(number))
	if parseError != nil || parsed < 0 {
		return nil, fmt.Errorf("must be a non-negative integer")
	}
	return &parsed, nil
}

func number(value json_value.Value) (*float64, error) {
	typed, isNumber := value.(json_value.Number)
	if !isNumber {
		return nil, fmt.Errorf("must be a number")
	}
	parsed, float64Error := json.Number(typed).Float64()
	if float64Error != nil {
		return nil, float64Error
	}
	return &parsed, nil
}

func escapePointer(name string) string {
	return strings.ReplaceAll(strings.ReplaceAll(name, "~", "~0"), "/", "~1")
}

// pointerTarget follows a JSON pointer reference (`#/items/0/$defs/name`) through the document.
func pointerTarget(document json_value.Value, reference string) (json_value.Value, error) {
	if reference == "#" {
		return document, nil
	}
	rest, found := strings.CutPrefix(reference, "#/")
	if !found {
		return nil, fmt.Errorf("$ref %q is not a pointer into this schema", reference)
	}
	current := document
	for _, part := range strings.Split(rest, "/") {
		part = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
		switch typed := current.(type) {
		case json_value.Object:
			next, present := typed[part]
			if !present {
				return nil, fmt.Errorf("$ref %q names %q, which is not there", reference, part)
			}
			current = next
		case json_value.Array:
			index, parseError := strconv.Atoi(part)
			if parseError != nil || index < 0 || index >= len(typed) {
				return nil, fmt.Errorf("$ref %q names item %q, which is not there", reference, part)
			}
			current = typed[index]
		default:
			return nil, fmt.Errorf("$ref %q runs past a value at %q", reference, part)
		}
	}
	return current, nil
}

func pathOrRoot(path string) string {
	if path == "" {
		return "the option list"
	}
	return path
}

func typeList(types []string) string {
	if len(types) == 1 {
		return "a value of type " + types[0]
	}
	return "a value of type " + strings.Join(types[:len(types)-1], ", ") + " or " + types[len(types)-1]
}

func formatNumber(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}

func encode(value json_value.Value) string {
	var encoded bytes.Buffer
	if encodeError := writeJson(&encoded, value); encodeError != nil {
		return fmt.Sprint(value)
	}
	return encoded.String()
}

// writeJson writes a value as json.Marshal wrote the untyped value it was once decoded into: compact, an
// object's keys sorted, a number in its own spelling, and every string and key escaped by json.Marshal itself.
//
// Mutates: encoded the buffer each value is appended to, in order
func writeJson(encoded *bytes.Buffer, value json_value.Value) error {
	switch typed := value.(type) {
	case json_value.Null:
		encoded.WriteString("null")
	case json_value.Boolean:
		encoded.WriteString(strconv.FormatBool(bool(typed)))
	case json_value.Number:
		return writeMarshaled(encoded, json.Number(typed))
	case json_value.String:
		return writeMarshaled(encoded, string(typed))
	case json_value.Array:
		encoded.WriteByte('[')
		for index, element := range typed {
			if index > 0 {
				encoded.WriteByte(',')
			}
			if writeError := writeJson(encoded, element); writeError != nil {
				return writeError
			}
		}
		encoded.WriteByte(']')
	case json_value.Object:
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		encoded.WriteByte('{')
		for index, key := range keys {
			if index > 0 {
				encoded.WriteByte(',')
			}
			if writeError := writeMarshaled(encoded, key); writeError != nil {
				return writeError
			}
			encoded.WriteByte(':')
			if writeError := writeJson(encoded, typed[key]); writeError != nil {
				return writeError
			}
		}
		encoded.WriteByte('}')
	default:
		return fmt.Errorf("writing JSON: %T is not a JSON value", value)
	}
	return nil
}

// writeMarshaled writes one number or string as json.Marshal writes it, so its escaping is exactly that.
//
// Mutates: encoded the buffer the marshaled text is appended to
func writeMarshaled[T json.Number | string](encoded *bytes.Buffer, value T) error {
	marshaled, marshalError := json.Marshal(value)
	if marshalError != nil {
		return fmt.Errorf("writing JSON: %w", marshalError)
	}
	encoded.Write(marshaled)
	return nil
}

func describe(value json_value.Value) string {
	encoded := encode(value)
	if len(encoded) > 60 {
		encoded = text.Shorten(encoded, 57) + "..."
	}
	return encoded
}
