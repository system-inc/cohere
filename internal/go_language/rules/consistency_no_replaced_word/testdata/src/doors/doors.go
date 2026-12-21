package doors

// door opens each word below, whole or as the start of a longer word, and none says anything, since door is an
// ordinary word of ours, in a name as in this comment: the door adapter, its doors and a doorway.

const DoorLimit = 2

var door_count = 1

type DoorOpener struct {
	doorCount int
}

type Doorway struct{}

type Opener interface {
	OpenDoors()
}

func doorName(frontDoor string) (backDoorName string) {
	backDoorName = frontDoor
	return backDoorName
}

// OpenDoors opens the door, a comment's prose saying door as a name does.
func (opener DoorOpener) OpenDoors() {
	_ = opener.doorCount
}

/* Count walks through doorName, then the doors. */
func Count[DoorKind any](values []DoorKind) int {
	doors := len(values)
	return doors
}

func Describe(value any) string {
	switch doorValue := value.(type) {
	case string:
		return doorValue
	}
	return ""
}
