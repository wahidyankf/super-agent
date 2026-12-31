//go:build integration

package jira

import (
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
