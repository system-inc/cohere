package nexus

import (
	"maps"
	"sync"
)

// softwareVerbs are verbs software uses that no dictionary has as one, so a write may open with them: `TriageTicket`,
// `CheckpointRun`. nexus/consistency-require-api-key-name alone reads them. In booleanCommandVerbs they would change
// what the boolean rule says, where `favorite` is as often a thing.
//
// The list was thought through once, over what software does to things, and no word is added to it for a name the rule
// got wrong. If more turn out to be missing, the rule stops refusing plain nouns instead.
var softwareVerbs = booleanVerbSet(`
	ack backdoor checkpoint checksum cordon demux downscale favorite firewall heartbeat jailbreak lerp microchip sandbox
	shortcut sinkhole subclass subset sunset thumbnail triage unlike upscale
`)

// apiWriteVerbs are the verbs a write's key may open with beside a dictionary's: softwareVerbs and the ones the boolean
// rule knows. Joined at the first write, since a project with no Api needs neither.
var apiWriteVerbs = sync.OnceValue(func() map[string]bool {
	verbs := maps.Clone(softwareVerbs)
	maps.Copy(verbs, booleanCommandVerbs)
	return verbs
})
