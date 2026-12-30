package outlinestub_test

import (
	"encoding/json"
	"testing"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/outlinestub"
)

func TestHostileReplyPutsTheKeyInEveryObjectAndEveryList(t *testing.T) {
	t.Parallel()

	body := []byte(`{"ok":true,"data":{"items":[{"id":"a"},{"id":"b","nested":{"id":"c"}}]}}`)

	out, err := outlinestub.HostileReply(body, "leakedField", "injected-value")
	if err != nil {
		t.Fatalf("HostileReply: %v", err)
	}

	var root map[string]any
	if err := json.Unmarshal(out, &root); err != nil {
		t.Fatalf("hostile reply is not JSON: %v", err)
	}
	data := as[map[string]any](t, root["data"])
	items := as[[]any](t, data["items"])
	first := as[map[string]any](t, items[0])
	second := as[map[string]any](t, items[1])
	nested := as[map[string]any](t, second["nested"])
	for name, obj := range map[string]map[string]any{
		"the envelope": root, "data": data, "the first item": first, "the second item": second, "the nested object": nested,
	} {
		if obj["leakedField"] != "injected-value" {
			t.Errorf("%s lacks the injected key: %v", name, obj)
		}
	}
	if first["id"] != "a" || nested["id"] != "c" {
		t.Fatalf("the original keys changed: first %v, nested %v", first, nested)
	}
}

func TestHostileReplyLeavesAScalarReplyAsItIs(t *testing.T) {
	t.Parallel()

	out, err := outlinestub.HostileReply([]byte(`"just text"`), "leakedField", "injected-value")
	if err != nil {
		t.Fatalf("HostileReply: %v", err)
	}
	if string(out) != `"just text"` {
		t.Fatalf("a scalar reply became %s, want it unchanged", out)
	}
}

func TestHostileReplyRefusesAReplyThatIsNotJSON(t *testing.T) {
	t.Parallel()

	out, err := outlinestub.HostileReply([]byte(`{"ok":`), "leakedField", "injected-value")
	if err == nil {
		t.Fatalf("HostileReply returned %s for a body that is not JSON, want an error", out)
	}
	if out != nil {
		t.Fatalf("HostileReply returned bytes with its error: %s", out)
	}
}
