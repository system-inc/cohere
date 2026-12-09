// Package npm_registry waits until registry.npmjs.org serves packages at a version, so a release publishes the
// package that depends on them only once an install can resolve every one, and says whether npm already holds a
// package at a version, so a publish run again skips what an earlier attempt published (Held).
//
// npm accepts a publish before it serves it, and serves the packages of one release minutes apart and unevenly:
// 0.2.931's dispatcher was served at 01:24:09Z beside its Linux and Windows packages, while its two darwin packages
// still were not at 01:26Z, and an `npm install --global` in that gap installed a dispatcher with no darwin-arm64
// binary. Publishing the platform packages first narrows that window and does not close it; waiting here does.
package npm_registry

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Registry is the registry a consumer's npm installs from, whose documents are what an install reads.
const Registry = "https://registry.npmjs.org"

// FullDocumentAccept and InstallDocumentAccept are the two Accept headers npm sends for a package's document (pacote's
// registry fetcher): the full document `npm view` reads, and the abbreviated one `npm install` reads. The registry
// serves them as separate responses, so one can hold a version the other does not yet, and a package counts as
// served only when both hold it.
const (
	FullDocumentAccept    = "application/json"
	InstallDocumentAccept = "application/vnd.npm.install-v1+json; q=1.0, application/json; q=0.8, */*"
)

// documents are the two documents read for each package, each with the name an unserved package's reason gives it.
var documents = []struct {
	name   string
	accept string
}{
	{name: "full document", accept: FullDocumentAccept},
	{name: "install document", accept: InstallDocumentAccept},
}

// Fetch reads the document at url with the given Accept header and returns its HTTP status and body. An error means
// no answer at all, such as a refused connection or a timeout, which the wait retries like any other unserved read.
type Fetch func(url string, accept string) (status int, body []byte, fetchError error)

// Poll is how a wait reaches the registry and passes time, handed in so a test answers from a fake registry on a fake
// clock and takes no real time.
type Poll struct {
	// Fetch reads one document.
	Fetch Fetch
	// Now reads the clock the bound is measured on.
	Now func() time.Time
	// Sleep waits between polls.
	Sleep func(duration time.Duration)
	// Interval is the time between one poll's start and the next one's.
	Interval time.Duration
	// Bound is how long the wait lasts before it gives up: it polls once more at the bound, then fails.
	Bound time.Duration
	// Waiting, when set, hears every poll before the bound that leaves a package unserved, so a long wait says what it
	// waits on.
	Waiting func(unserved []Unserved)
}

// Unserved is one package the registry did not serve at the version on a poll, and why.
type Unserved struct {
	Package string
	Reason  string
}

// NotServedError is a wait that reached its bound with packages still unserved.
type NotServedError struct {
	Version  string
	Bound    time.Duration
	Unserved []Unserved
}

func (notServedError *NotServedError) Error() string {
	reasons := make([]string, 0, len(notServedError.Unserved))
	for _, unserved := range notServedError.Unserved {
		reasons = append(reasons, unserved.Package+" ("+unserved.Reason+")")
	}
	return fmt.Sprintf(
		"%s did not serve %d of the packages at %s within %s: %s",
		Registry,
		len(notServedError.Unserved),
		notServedError.Version,
		notServedError.Bound,
		strings.Join(reasons, ", "),
	)
}

// DocumentURL is the URL of a package's document. A scoped name's slash is escaped as npm escapes it, so the wait reads
// the same URL, and the same cached response, an install does.
func DocumentURL(packageName string) string {
	return Registry + "/" + strings.Replace(packageName, "/", "%2f", 1)
}

// WaitUntilServed polls the registry until every one of packageNames is served at version, and returns nil then. A
// package is served when both its documents hold the version; one that answers 404, or holds other versions and not
// this one, is not served yet, and any other failure, a 5xx, a body that is not a document, or no answer at all, is
// read again on the next poll. Past poll.Bound it returns a *NotServedError naming each package still unserved, with
// the reason its last poll gave.
func WaitUntilServed(version string, packageNames []string, poll Poll) error {
	if poll.Interval <= 0 {
		return fmt.Errorf("the poll interval is %s, and a wait needs one above zero", poll.Interval)
	}
	if poll.Bound < 0 {
		return fmt.Errorf("the bound is %s, and a wait needs one of zero or more", poll.Bound)
	}
	// No package at all would pass on the first poll having read nothing, and publish the package that depends on them.
	if len(packageNames) == 0 {
		return fmt.Errorf("no package was named to wait for, so nothing could show the registry serves %s", version)
	}
	deadline := poll.Now().Add(poll.Bound)
	for {
		// Every package is read on every poll, the served ones too: a cache in front of the registry can answer one
		// poll from a copy that holds the version and the next from one that does not yet.
		var unserved []Unserved
		for _, packageName := range packageNames {
			if reason := unservedReason(poll.Fetch, packageName, version); reason != "" {
				unserved = append(unserved, Unserved{Package: packageName, Reason: reason})
			}
		}
		if len(unserved) == 0 {
			return nil
		}
		remaining := deadline.Sub(poll.Now())
		if remaining <= 0 {
			return &NotServedError{Version: version, Bound: poll.Bound, Unserved: unserved}
		}
		if poll.Waiting != nil {
			poll.Waiting(unserved)
		}
		// The last sleep ends at the bound, so the final poll reads the registry at the bound and not before it.
		poll.Sleep(min(poll.Interval, remaining))
	}
}

// unservedReason reads both of a package's documents and says why the package is not served at version, or returns ""
// when both hold it.
func unservedReason(fetch Fetch, packageName string, version string) string {
	for _, document := range documents {
		holds, missing, readError := documentHolds(fetch, packageName, document.accept, version)
		if readError != nil {
			return "its " + document.name + " " + readError.Error()
		}
		if !holds {
			return "its " + document.name + " " + missing
		}
	}
	return ""
}

// documentHolds reads one of packageName's documents, the one accept asks for, and reports whether it holds version.
// When it does not, missing says how: the document is not found, or it holds no such version. An answer that says
// nothing about the version, a status other than 200 and 404, a body that is not JSON, or no answer at all, is
// readError, phrased to follow the document's name.
func documentHolds(fetch Fetch, packageName string, accept string, version string) (bool, string, error) {
	status, body, fetchError := fetch(DocumentURL(packageName), accept)
	if fetchError != nil {
		return false, "", fmt.Errorf("gave no answer: %w", fetchError)
	}
	if status == 404 {
		return false, "is not found", nil
	}
	if status != 200 {
		return false, "", fmt.Errorf("answered HTTP %d", status)
	}
	// Only the versions are read, by key: a document names every version it serves under `versions`, and the rest of
	// it, including `dist-tags`, can move ahead of them.
	var parsed struct {
		Versions map[string]json.RawMessage `json:"versions"`
	}
	if unmarshalError := json.Unmarshal(body, &parsed); unmarshalError != nil {
		return false, "", fmt.Errorf("is not JSON a document is read from: %w", unmarshalError)
	}
	if _, holds := parsed.Versions[version]; !holds {
		return false, "holds no " + version, nil
	}
	return true, "", nil
}
