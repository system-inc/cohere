package nexus

import (
	"maps"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// The ways a capability rule's message says what to do instead, each an option of the phrase it says it in: naming the
// capability's members, and naming none, for a program whose capability lacks one of them.
const (
	capabilityMessageMember = "member"
	capabilityMessageNone   = "none"
)

// capabilityMessage is one message of a rule that sends a reach through one of nexus's capabilities: its text, the
// members of the capability that text names, and what each way of saying it reads, by the way.
type capabilityMessage struct {
	text    policy.MessageHandle
	members []string
	ways    map[string]policy.MessageOption
}

// newCapabilityMessage is a rule's message by id, naming members. What it says to do instead is the phrase the rule's
// message file names for it, its id with `Instead`, which holds an option for each way it can be said: the two every
// message has, and any others the rule names.
func newCapabilityMessage(ruleName string, id string, members []string, otherWays ...string) capabilityMessage {
	message := capabilityMessage{
		text:    policy.MessageOf(ruleName, id),
		members: members,
		ways:    map[string]policy.MessageOption{},
	}
	for _, way := range append([]string{capabilityMessageMember, capabilityMessageNone}, otherWays...) {
		message.ways[way] = message.text.Option(id+"Instead", way)
	}
	return message
}

// render is the message said one way, with the capability's module and any values that way reads.
func (message capabilityMessage) render(way string, module string, values map[string]string) rule.Message {
	said := map[string]string{"module": module}
	maps.Copy(said, values)
	return rule.Message{Id: message.text.Id, Description: message.text.Render(said, message.ways[way])}
}

// capabilityFinding is what a capability rule says of one reach: its message, what that says beside the module either
// way, what it says only where it names its members, and the rewrite, replaced rewritten as replacement, where replaced
// is nil for a finding with none. called is the member that rewrite calls, whose return type decides whether it is a
// fix, and texts what it says as a suggestion where it isn't.
type capabilityFinding struct {
	message      capabilityMessage
	values       map[string]string
	memberValues map[string]string
	replaced     *ast.Node
	replacement  string
	called       string
	texts        replacementTexts
}
