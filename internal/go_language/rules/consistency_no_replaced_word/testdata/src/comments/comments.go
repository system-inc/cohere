// Package comments says the replaced word in its comments' prose, each reported at the token holding it, and leaves
// alone what is quoted grammar or a word that only holds its letters.
package comments

// Ring opens the door adapter. // want `^The comment's "door" says "door", a word we have replaced\. Say what it is: what callers call is a capability, as Clock or Http is, and what plugs into one is an adapter, as ClockNativeAdapter is\. door is a metaphor we retired\. Another system's own spelling goes in backticks\.$`
func Ring() {}

// Knock tries both doors, front-door first, and a Doorway after. // want `The comment's "doors" says "door"` `The comment's "door" says "door"` `The comment's "Doorway" says "door"`
func Knock() {}

/* Enter walks through doorName, a token read whole. */ // want `The comment's "doorName" says "door"`

func Enter() {}

// Leave keeps an aside (the door stays shut) as prose. // want `The comment's "door" says "door"`
func Leave() {}

// Close says nothing of the word in its quoted grammar: Loom's `loom-door-scan`, "door-scan 1 text", 'door', and
// indoor, outdoors, backdoor, DoorDash, DoorDashClient, doordashLink and DOOR_SCAN are all someone else's or ordinary.
//
// The example below is code shown verbatim:
//
//	door := open()
func Close() {}

//go:generate echo door
func Directive() {}
