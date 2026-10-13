package line

import (
	"net/http"
	"time"
)

// defaultHTTP is the client LINE is called with when the caller gives none.
var defaultHTTP = &http.Client{Timeout: 10 * time.Second}

// httpClient returns c, or the shared default client with its 10-second
// timeout when c is nil.
func httpClient(c *http.Client) *http.Client {
	if c == nil {
		return defaultHTTP
	}
	return c
}
