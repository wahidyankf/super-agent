//go:build integration

package integration_test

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

// postWithContext sends a POST of body with the given content type, as client.Post does, with a request that carries a
// context.
func postWithContext(client *http.Client, url, contentType string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, url, body)
	if err != nil {
		return nil, fmt.Errorf("build the request: %w", err)
	}
	req.Header.Set("Content-Type", contentType)
	return client.Do(req)
}

// getWithContext sends a GET, as client.Get does, with a request that carries a context.
func getWithContext(client *http.Client, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("build the request: %w", err)
	}
	return client.Do(req)
}
