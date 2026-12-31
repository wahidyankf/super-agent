package outline

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"testing"
)

// closeReply closes the body of a reply, and fails the test when the close fails.
func closeReply(t *testing.T, resp *http.Response) {
	t.Helper()
	if err := resp.Body.Close(); err != nil {
		t.Errorf("close the reply body: %v", err)
	}
}

// sendJSON sends a POST of the JSON body, as client.Post does, with a request that carries a context.
func sendJSON(client *http.Client, url string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, url, body)
	if err != nil {
		return nil, fmt.Errorf("build the request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	return client.Do(req)
}
