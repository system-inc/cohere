// Package sets carries the house rule sets in the binary, so a repository that installs cohere gets them with no
// checkout of our libraries (#njhfftt). A package of its own beside the sets' files, since a file embeds only what
// sits at or below its own directory, and importing nothing but embed, so the settings file's reader takes them
// without reaching anything else.
package sets

import "embed"

// Files are the sets, each named by its path here: `typescript.json`, `system-inc/structure.json`. The library sets,
// `system-inc/nexus.json`, `system-inc/nexus-project.json`, `system-inc/base-library.json` and
// `system-inc/structure-library.json`, are written by tools/generate_libraries from the sets their consumers stand on,
// never by hand (#c8hbhd2).
//
//go:embed *.json system-inc
var Files embed.FS
