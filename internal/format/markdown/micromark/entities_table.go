// The character-entities table, cut out of the Prettier fork's markdown bundle and evaluated in-process. The
// bundle and the generator have left cohere (#mjecaaw), so the table is no longer regenerated.

package micromark

import "maps"

// characterEntities maps a reference name, without `&` and `;`, to what it decodes to. Its names are
// written in two parts, each a file the house's limit on lines can hold, sorted, and joined here.
var characterEntities = joinedCharacterEntities(characterEntitiesPart1, characterEntitiesPart2)

// joinedCharacterEntities is every part's names in one map. No name is in two parts.
func joinedCharacterEntities(parts ...map[string]string) map[string]string {
	joined := map[string]string{}
	for _, part := range parts {
		maps.Copy(joined, part)
	}
	return joined
}
