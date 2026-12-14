// Package workerd is what a Cloudflare Worker's wrangler config says runs on workerd: an entry, and whether workerd
// defines Node's globals for it. A package of its own, importing nothing, so the settings file's reader that finds
// the workers (settings_file.FindWorkers), the options every rule is handed and the rule that judges their files all
// name the one type, and a rule's change never reaches the reader.
package workerd

// Worker is one entry a wrangler config runs on workerd, and whether workerd defines Node's globals for it.
type Worker struct {
	// Configuration is the wrangler config that names Entry, absolute and slash separated.
	Configuration string

	// Entry is the config's `main`, resolved against the config's directory, absolute and slash separated as the
	// program names its files.
	Entry string

	// NodeGlobals is whether workerd defines Node's globals for Entry (`Buffer`, `process`, `global`,
	// `setImmediate`, `clearImmediate`): `nodejs_compat` in its v2 mode, by the config's flags and date.
	NodeGlobals bool
}
