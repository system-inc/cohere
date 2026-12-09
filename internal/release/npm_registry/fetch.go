package npm_registry

import (
	"io"
	"net/http"
)

// FetchOverHTTP is the Fetch a release waits with, reading each document from the registry through client.
//
// It asks for nothing a consumer's npm does not: no header that would skip the registry's cache, since what the wait
// must see is what an install sees, and a fresher copy than that would pass while installs still resolve nothing.
func FetchOverHTTP(client *http.Client) Fetch {
	return func(url string, accept string) (int, []byte, error) {
		request, newRequestError := http.NewRequest(http.MethodGet, url, nil)
		if newRequestError != nil {
			return 0, nil, newRequestError
		}
		request.Header.Set("Accept", accept)
		response, requestError := client.Do(request)
		if requestError != nil {
			return 0, nil, requestError
		}
		// Ignored: the body is read to its end below or its read fails, and either way a failed close loses nothing.
		defer response.Body.Close()
		body, readError := io.ReadAll(response.Body)
		if readError != nil {
			return 0, nil, readError
		}
		return response.StatusCode, body, nil
	}
}
