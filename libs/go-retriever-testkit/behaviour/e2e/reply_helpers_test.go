//go:build e2e

package e2e_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
)

// readReply reads the body of a reply to its end and closes it.
func readReply(resp *http.Response) ([]byte, error) {
	data, readErr := io.ReadAll(resp.Body)
	if err := errors.Join(readErr, resp.Body.Close()); err != nil {
		return nil, fmt.Errorf("read the reply: %w", err)
	}
	return data, nil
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
