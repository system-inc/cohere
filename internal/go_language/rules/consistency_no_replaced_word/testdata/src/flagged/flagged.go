package flagged

// `door` opens each word below, whole or as the start of a longer word, so each says `door`.

const DoorLimit = 2 // want `^Identifier "DoorLimit" says "door", a word we have replaced\. Say what it is: what callers call is a capability, as Clock or Http is, and what plugs into one is an adapter, as ClockNativeAdapter is\. door is a metaphor we retired\.$`

var door_count = 1 // want `Identifier "door_count" says "door"`

type DoorOpener struct { // want `Identifier "DoorOpener" says "door"`
	doorCount int // want `Identifier "doorCount" says "door"`
}

type Doorway struct{} // want `Identifier "Doorway" says "door"`

type Opener interface {
	OpenDoors() // want `Identifier "OpenDoors" says "door"`
}

func doorName(frontDoor string) (backDoorName string) { // want `Identifier "doorName" says "door"` `Identifier "frontDoor" says "door"` `Identifier "backDoorName" says "door"`
	backDoorName = frontDoor
	return backDoorName
}

// The method of ours is named by no interface of another package, so its name is ours.
func (opener DoorOpener) OpenDoors() { // want `Identifier "OpenDoors" says "door"`
	_ = opener.doorCount
}

func Count[DoorKind any](values []DoorKind) int { // want `Identifier "DoorKind" says "door"`
	doors := len(values) // want `Identifier "doors" says "door"`
	return doors
}

func Describe(value any) string {
	switch doorValue := value.(type) { // want `Identifier "doorValue" says "door"`
	case string:
		return doorValue
	}
	return ""
}
