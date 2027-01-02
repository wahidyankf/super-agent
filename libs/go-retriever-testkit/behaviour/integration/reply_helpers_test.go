//go:build integration

package integration_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
)

// drain reads the body of a reply to its end and closes it.
func drain(resp *http.Response) error {
	_, readErr := io.Copy(io.Discard, resp.Body)
	if err := errors.Join(readErr, resp.Body.Close()); err != nil {
		return fmt.Errorf("read the reply: %w", err)
	}
	return nil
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
