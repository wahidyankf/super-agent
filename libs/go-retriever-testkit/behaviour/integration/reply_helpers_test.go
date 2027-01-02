//go:build integration

package integration_test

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

// drain reads the body of a reply to its end and closes it.
func drain(resp *http.Response) error {
	_, readErr := io.Copy(io.Discard, resp.Body)
	if err := errors.Join(readErr, resp.Body.Close()); err != nil {
		return fmt.Errorf("read the reply: %w", err)
	}
	return nil
}

// callReply is what a scenario reads of a reply after the call has read and closed its body.
type callReply struct {
	status int
	header http.Header
	body   []byte
}

// send makes one request through client with the headers that hold a value, and reads the whole reply.
func send(ctx context.Context, client *http.Client, method, url string, header map[string]string, body io.Reader) (callReply, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return callReply{}, fmt.Errorf("build the request: %w", err)
	}
	for name, value := range header {
		if value != "" {
			req.Header.Set(name, value)
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		return callReply{}, fmt.Errorf("%s %s: %w", method, url, err)
	}
	data, err := readReply(resp)
	return callReply{status: resp.StatusCode, header: resp.Header, body: data}, err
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
