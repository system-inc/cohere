// Package workerd is what a Cloudflare Worker's wrangler config says runs on workerd: an entry, whether workerd
// defines Node's globals for it, and what wrangler's bundle replaces in its code. A package of its own, importing
// nothing, so the settings file's reader that finds the workers (settings_file.FindWorkers), the options every rule
// is handed and the rule that judges their files all name the one type, and a rule's change never reaches the reader.
package workerd

// Worker is one entry a wrangler config runs on workerd, whether workerd defines Node's globals for it, and the
// expressions wrangler's bundle replaces in it.
type Worker struct {
	// Configuration is the wrangler config that names Entry, absolute and slash separated.
	Configuration string

	// Entry is the config's `main`, resolved against the config's directory, absolute and slash separated as the
	// program names its files.
	Entry string

	// NodeGlobals is whether workerd defines Node's globals for Entry (`Buffer`, `process`, `global`,
	// `setImmediate`, `clearImmediate`): `nodejs_compat` in its v2 mode, by the config's flags and date.
	NodeGlobals bool

	// Defines are the keys of the `define` the config gives this entry's environment, sorted, each an expression
	// as wrangler writes it (`process.env.API_URL`, `__VERSION__`): wrangler's bundle replaces every expression a
	// key names with the key's value, so what the key names is never read at run time. Nil when it defines none.
	Defines []string
}

// Equal says whether two workers are the same entry from the same config, in the same mode, with the same
// defines.
func (worker Worker) Equal(other Worker) bool {
	return worker.Configuration == other.Configuration && worker.SameRun(other)
}

// SameRun says whether two workers run their entry alike, whichever config names them: the same entry, in the same
// mode, with the same defines.
func (worker Worker) SameRun(other Worker) bool {
	if worker.Entry != other.Entry || worker.NodeGlobals != other.NodeGlobals ||
		len(worker.Defines) != len(other.Defines) {
		return false
	}
	for index, key := range worker.Defines {
		if other.Defines[index] != key {
			return false
		}
	}
	return true
}
