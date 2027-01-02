package engine

import (
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	spec "github.com/wahidyankf/super-agent/libs/go-retriever-spec"
)

// TestRenderRequestRefusesABodyWithNoJSONForm checks that a body which cannot be encoded fails the render, so no request
// is sent with a body that is not JSON. A spec cannot hold such a value, so the test builds the model by hand.
func TestRenderRequestRefusesABodyWithNoJSONForm(t *testing.T) {
	t.Parallel()

	o := spec.Operation{Method: "POST", Path: "/docs", Body: map[string]any{"x": make(chan int)}}
	if _, err := renderRequest("/v1", o, contract.NewArgs(nil), nil); err == nil {
		t.Fatal("a body with no JSON form was rendered")
	}
}
