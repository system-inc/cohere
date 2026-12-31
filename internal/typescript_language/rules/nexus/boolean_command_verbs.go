package nexus

import (
	"strings"

	"github.com/system-inc/cohere/internal/text"
	"github.com/system-inc/cohere/internal/text_rules/file_name_words"
)

// The verbs that open a boolean's name saying what to do, for nexus/consistency-require-boolean-name.
//
// They are ordinary English, given to the rule once rather than one by one as a project's names need them (#s2d1p37). A
// name picks a side by its first word, and only a reader can tell whether it is the right one. Left off is a word that
// as often names a thing, `email`, `account`, `vote`, `block` and `track`, or says how something is, `open`, `clear`,
// `clean`, `close`, `empty`, `complete` and `read`, so `emailVerified` and `readOnly` are asked for a question. So are
// the verbs that say what is true rather than what to do, `need`, `want`, `contain` and `support`.
//
// A name that opens with `even if` and goes on, `evenIfShipped`, is an order with no verb: go ahead although it holds.

// booleanVerbSet is a set of the words of verbs.
func booleanVerbSet(verbs string) map[string]bool {
	words := text.WhitespaceFields(verbs)
	set := make(map[string]bool, len(words))
	for _, word := range words {
		set[word] = true
	}
	return set
}

// booleanCommandVerbs open a name that says what to do, `enableSorting`, where another word follows to say what it acts
// on.
var booleanCommandVerbs = booleanVerbSet(`
	abandon abort accept acknowledge acquire activate adapt add adjust adopt advertise agree align allocate
	allow analyze animate announce anonymize append apply approve arrange ask assemble assert assign associate
	assume attach authenticate authorize avoid await begin bind bring browse build bypass calculate cancel
	capitalize capture carry catch categorize celebrate choose clamp classify clone coerce collapse collect
	combine commit compare compile compress compute concatenate condense configure confirm connect consider
	consolidate consume continue convert copy crawl create crop deactivate decline decode decrease decrypt
	deduplicate defer define delegate delete deliver demote deny deploy deprecate derive describe deselect
	destroy detach detect determine disable disallow discard disconnect dismiss dispatch dispose distribute
	divide download drain draw eject eliminate embed emit enable encode encourage encrypt enforce enqueue
	enrich enroll ensure enter erase escape establish evaluate evict exclude execute expand expect expire
	explain expose extend extract fail fetch fill finalize find finish flatten flip flush follow forbid force
	forget format freeze fulfill generate get give go grant guarantee halt hide hoist hold honor hydrate
	identify ignore illustrate import improve include increase increment indent infer inform inherit initialize
	inject insert inspect install integrate interpolate interpret interrupt introduce invalidate invert invoke
	isolate join keep kill let listen load localize locate log lowercase maintain make manage mark match
	maximize memoize merge migrate minify minimize modify monitor mount multiply mute navigate normalize notify
	obey obfuscate observe obtain omit optimize organize overwrite pad parse paste pause pay perform permit
	persist personalize pick populate postpone preconnect prefer prefetch preload prepare prepend preserve
	prettify prevent print prioritize proceed produce prohibit promote propagate protect provide prune publish
	purge randomize rebill rebuild recalculate receive recognize recommend recompute reconcile reconnect
	recover recreate recycle redact redeem reduce refetch refresh refuse regenerate register reject relax
	reload relocate remain remember remind remove rename render reopen reorder repair repeat replace require
	rerun resend reset resize resolve respect respond restart restore restrict resubscribe resume retain
	retrieve retry return reuse reveal revert revoke rewrite rotate run sanitize save schedule select send
	serialize serve set show shrink shuffle simplify simulate skip slugify snap solve sort specify squash start
	stay stop stretch stringify strip submit subscribe substitute suggest summarize suppress suspend swap sync
	synchronize tell terminate throttle throw tokenize transcode transcribe transform translate transpile
	traverse treat trim truncate try turn unarchive unassign unblock undo unfollow uninstall unlink unlock
	unmount unpack unpin unset unsubscribe unwrap update upload uppercase use validate verify visualize wait
	wake warn wipe withhold wrap write yield
`)

// booleanNounVerbs are the command verbs that name a thing that happens as well, and booleanOutcomeWords the words that
// say how one went or stands. The two alone are a state, `loadFailed`, `cancelRequested` and `syncEnabled`. A verb left
// off acts on what its next word picks out, so `skipFailed`, `retryFailed` and `deleteExpired` are orders.
var (
	booleanNounVerbs = booleanVerbSet(`
		build cancel capture commit copy download fetch format grant hold import load log match pause print
		publish refresh reload render reset return run save schedule send start stop submit sync update upload
	`)
	booleanOutcomeWords = booleanVerbSet(`
		accepted allowed approved available cancelled complete completed disabled done enabled ended expired
		failed finished found needed pending ready refused rejected requested required started stopped
		succeeded successful supported
	`)
)

// booleanAfterThings follow a word that names things and never a verb, so `changesOnly` and `changesSinceSave` speak of
// the changes (saysWhatItChanges).
var booleanAfterThings = booleanVerbSet(`
	after are available before exist found from have in left made not of only outstanding per remain since to were
`)

// isBooleanCommand reports a name that says what to do and to what, one of booleanCommandVerbs and at least one more
// word, unless the two together say how something went, `loadFailed`. One that opens with `even if` and at least one
// more word, `evenIfShipped`, is a command too.
func isBooleanCommand(name string) bool {
	words := file_name_words.WordsOf(name)
	if len(words) < 2 {
		return false
	}
	verb := strings.ToLower(words[0])
	if verb == "even" && strings.ToLower(words[1]) == "if" {
		return len(words) > 2
	}
	return booleanCommandVerbs[verb] &&
		!(booleanNounVerbs[verb] && len(words) == 2 && booleanOutcomeWords[strings.ToLower(words[1])])
}
