package kiwi

import (
	"errors"
	"net/http"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// TestRPCErrorMapsEachCodeAndMessage is the table of error codes, read by code and by message text. The message is
// matched and never shown, so each row names the sentinel the presenter prints.
func TestRPCErrorMapsEachCodeAndMessage(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		method  string
		code    int
		message string
		write   bool
		want    error
	}{
		{"invalid request", methodProductFilter, -32600, "Invalid Request", false, contract.ErrBadRequest},
		{"method not found", methodProductFilter, -32601, "Method not found", false, contract.ErrBadRequest},
		{"invalid params", methodProductFilter, -32602, "Invalid params", false, contract.ErrBadRequest},
		{"request code on a write", methodTestCaseUpdate, -32602, "Something is wrong.", true, contract.ErrBadRequest},
		{"authentication", methodProductFilter, -32603, "Authentication credentials were not provided", false, contract.ErrKeyRejected},
		{"login required", methodProductFilter, -32603, "login required for this call", false, contract.ErrKeyRejected},
		{"permission", methodProductFilter, -32603, "You do not have permission to read products", false, contract.ErrAccessDenied},
		{"not allowed", methodProductFilter, -32603, "This action is not allowed", false, contract.ErrAccessDenied},
		{"forbidden", methodProductFilter, -32603, "Access is forbidden for this user", false, contract.ErrAccessDenied},
		{"permission in upper case", methodProductFilter, -32603, "PERMISSION denied", false, contract.ErrAccessDenied},
		{"product not found", methodProductFilter, -32603, "Product not found", false, contract.ErrCollectionNotFound},
		{"case not found", methodTestCaseFilter, -32603, "TestCase matching query does not exist", false, contract.ErrDocumentNotFound},
		{"plan not found", methodTestPlanFilter, -32603, "Plan does not exist", false, contract.ErrDocumentNotFound},
		{"other not found", methodCategoryFilter, -32603, "Category not found", false, contract.ErrNotFound},
		{"plan missing on add-case", methodTestPlanAddCase, -32603, "Plan does not exist", true, contract.ErrDocumentNotFound},
		{"case missing on update", methodTestCaseUpdate, -32603, "TestCase matching query does not exist", true, contract.ErrDocumentNotFound},
		{"validation", methodTestCaseCreate, -32603, "This field is required: summary.", true, contract.ErrBadRequest},
		{"unique", methodTestCaseCreate, -32603, "Name must be unique.", true, contract.ErrBadRequest},
		{"unmatched read", methodProductFilter, -32603, "Something unexpected happened", false, contract.ErrUpstreamFailure},
		{"other code on a read", methodProductFilter, -32000, "Custom server error", false, contract.ErrUpstreamFailure},
		{"unmatched write", methodTestCaseCreate, -32603, "Something unexpected happened", true, contract.ErrWriteOutcomeUnknown},
		{"other code on a write", methodTestPlanAddCase, -32000, "Custom server error", true, contract.ErrWriteOutcomeUnknown},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			err := rpcError(testCase.method, testCase.code, testCase.message, testCase.write)
			if !errors.Is(err, testCase.want) {
				t.Fatalf("rpcError(%s, %d, %q) = %v, want %v", testCase.method, testCase.code, testCase.message, err, testCase.want)
			}
		})
	}
}

// TestStatusErrorMapsEachHTTPStatus checks the HTTP status rules that come before the JSON-RPC envelope is read.
func TestStatusErrorMapsEachHTTPStatus(t *testing.T) {
	t.Parallel()

	cases := []struct {
		status int
		write  bool
		want   error
	}{
		{http.StatusFound, false, contract.ErrRedirected},
		{http.StatusMovedPermanently, true, contract.ErrRedirected},
		{http.StatusBadRequest, false, contract.ErrBadRequest},
		{http.StatusUnauthorized, false, contract.ErrKeyRejected},
		{http.StatusForbidden, false, contract.ErrAccessDenied},
		{http.StatusNotFound, false, contract.ErrUnexpectedResponse},
		{http.StatusMethodNotAllowed, false, contract.ErrUnexpectedResponse},
		{http.StatusTeapot, false, contract.ErrUnexpectedResponse},
		{http.StatusInternalServerError, false, contract.ErrUpstreamFailure},
		{http.StatusServiceUnavailable, false, contract.ErrUpstreamFailure},
		{http.StatusInternalServerError, true, contract.ErrWriteOutcomeUnknown},
		{http.StatusServiceUnavailable, true, contract.ErrWriteOutcomeUnknown},
		{http.StatusUnauthorized, true, contract.ErrKeyRejected},
		{http.StatusForbidden, true, contract.ErrAccessDenied},
	}
	for _, tc := range cases {
		err := statusError(tc.status, tc.write)
		if !errors.Is(err, tc.want) {
			t.Errorf("statusError(%d, write=%v) = %v, want %v", tc.status, tc.write, err, tc.want)
		}
	}
}

// TestKindOfEveryFailureIsKiwi checks that the boundary wraps each failure in the Kiwi kind, so the presenters name Kiwi.
func TestKindOfEveryFailureIsKiwi(t *testing.T) {
	t.Parallel()

	wrapped := kindErr(contract.ErrKeyRejected)
	var kindError contract.KindError
	if !errors.As(wrapped, &kindError) || kindError.Kind != contract.KindKiwi {
		t.Fatalf("kindErr = %#v, want a KindError of kiwi", wrapped)
	}
	if !errors.Is(wrapped, contract.ErrKeyRejected) {
		t.Fatalf("kindErr does not match ErrKeyRejected")
	}
	if kindErr(nil) != nil {
		t.Fatalf("kindErr(nil) is not nil")
	}
}
