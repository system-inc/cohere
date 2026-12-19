package next_js

import (
	"path"
	"strings"

	"github.com/system-inc/cohere/internal/typescript_language/source_name"
)

// TestsRoutes are the folders named `tests` that Next serves as routes in the project at projectRoot, each by its path
// from projectRoot (source_name.TestsRoutes): a `tests` folder that holds a `page` or a `route` among fileNames
// (IsPageOrRouteFile), below the project's app directory (AppDirectoryOf) and outside every private folder. A folder
// of the app directory is only a segment of a route until it holds one of the two, so a `tests` folder holding tests
// and no page, `app/(app-layout)/chat/tests/`, stays a tests folder, and so does one in a private folder,
// `app/_components/media/tests/`, which Next never routes. fileNames are absolute and slash-separated, as the program
// or the walk names them, and hasFileUnder says whether any file of the project lies under a directory, as
// AppDirectoryOf asks to choose `app` or `src/app`. The set is read from the path from projectRoot, never the
// absolute name, so it is the same wherever the checkout sits (#cqzwpnc).
func TestsRoutes(
	projectRoot string,
	fileNames []string,
	hasFileUnder func(directory string) bool,
) source_name.TestsRoutes {
	root := strings.TrimSuffix(projectRoot, "/")
	appDirectory := AppDirectoryOf(root, hasFileUnder)
	var routes source_name.TestsRoutes
	for _, fileName := range fileNames {
		fromRoot, under := strings.CutPrefix(fileName, root+"/")
		if !under || !IsPageOrRouteFile(appDirectory, fileName, DefaultPageExtensions) {
			continue
		}
		folder := path.Dir("/" + fromRoot)
		if path.Base(folder) != source_name.TestsFolder {
			continue
		}
		if routes == nil {
			routes = source_name.TestsRoutes{}
		}
		routes[folder] = true
	}
	return routes
}
