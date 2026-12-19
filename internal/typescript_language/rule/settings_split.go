package rule

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// SplitSettingsByRule is the Split of a plugin whose rules each read some of the keys of its settings: it hands each
// rule the keys of the settings it declares (keysByRule, by rule name, read when Split runs, since the rules fill it
// as they register), and refuses every key none of them declares. An upstream option not ported yet is one of those: it
// is refused here exactly as it is in a rule's own element, until its port lands.
//
// plugin is the plugin's name as a person wrote its settings, for the refusal's words.
func SplitSettingsByRule(
	plugin string,
	keysByRule func() map[string]map[string]bool,
) func(raw []byte) (map[string]json.RawMessage, error) {
	return func(raw []byte) (map[string]json.RawMessage, error) {
		var written map[string]json.RawMessage
		if decodeError := json.Unmarshal(raw, &written); decodeError != nil {
			return nil, fmt.Errorf("expected an object of %s options: %w", plugin, decodeError)
		}
		parts := map[string]map[string]json.RawMessage{}
		read := map[string]bool{}
		for ruleName, keys := range keysByRule() {
			for key, value := range written {
				if keys[key] {
					if parts[ruleName] == nil {
						parts[ruleName] = map[string]json.RawMessage{}
					}
					parts[ruleName][key] = value
					read[key] = true
				}
			}
		}
		var unread []string
		for key := range written {
			if !read[key] {
				unread = append(unread, strconv.Quote(key))
			}
		}
		if len(unread) > 0 {
			sort.Strings(unread)
			return nil, fmt.Errorf("no %s rule cohere runs reads %s, so it would be ignored "+
				"silently. An upstream option cohere has not ported yet is refused until it is, as it is in a "+
				"rule's own options", plugin, strings.Join(unread, ", "))
		}
		encoded := make(map[string]json.RawMessage, len(parts))
		for ruleName, part := range parts {
			bytes, encodeError := json.Marshal(part)
			if encodeError != nil {
				return nil, encodeError
			}
			encoded[ruleName] = bytes
		}
		return encoded, nil
	}
}
