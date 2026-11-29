// Package rules_source_repository exists only for its tests, which read the go_language directory's own source to
// guard what check's judgments assume of the rules: that only the rules read for one bit of a Method or Interface
// lookup record one, and that only deprecated_use and standing_facts import the deprecated facts. They parse every
// rule's source, so Go's test cache reruns them on any edit there by design; they live in a package of their own so
// that check's tests do not have to (#sqwjnbt).
package rules_source_repository
