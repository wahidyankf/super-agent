package unit_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing/iotest"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	plugin "github.com/wahidyankf/super-agent/libs/go-retriever-plugin"
)

// frameTooLarge is the rule the host states for a frame over the cap.
const frameTooLarge = "the plugin frame is larger than 1 MiB"

// registerExchangeSteps binds the steps about the one request, the one reply, and the limits on both outputs.
func (w *world) registerExchangeSteps(bind *bddsuite.Binder) {
	bind.Given(`^a plugin that answers one request with a result$`, w.aPluginThatAnswersOneRequest)
	bind.Then(`^the request carries the method of the call$`, w.theRequestCarriesTheMethod)
	bind.Then(`^the result decodes$`, w.theResultDecodes)
	bind.Then(`^the error output passes through$`, w.theErrorOutputPassesThrough)
	bind.Then(`^the private folder is removed$`, w.thePrivateFolderIsRemoved)
	bind.Given(`^a plugin whose reply is (.+)$`, w.aReplyThatBreaksTheRule)
	bind.Given(`^a plugin whose reply holds an object result$`, w.aReplyWithAnObjectResult)
	bind.Then(`^the result passes through unchanged$`, w.theResultPassesThrough)
	bind.Given(`^a plugin that floods its output with a frame over 1 MiB$`, w.aPluginThatFloodsItsOutput)
	bind.Given(`^a plugin whose error output is longer than 64 KiB$`, w.aLongErrorOutput)
	bind.Then(`^the kept error output holds exactly the first 64 KiB$`, w.theFirst64KiBAreKept)
}

func (w *world) aPluginThatAnswersOneRequest() error {
	att, err := w.prepareCall("one request", okFrame(`{"collections":[]}`))
	if err != nil {
		return err
	}
	att.method = "list_collections"
	att.cmd.stderr = strings.NewReader("warn: slow\n")
	return nil
}

func (w *world) theRequestCarriesTheMethod() error {
	return w.succeeded(func(att *attempt) error {
		frames := att.cmd.sentFrames()
		if len(frames) != 1 {
			return fmt.Errorf("the host wrote %d request frames, want one", len(frames))
		}
		var req struct {
			JSONRPC string `json:"jsonrpc"`
			ID      int    `json:"id"`
			Method  string `json:"method"`
		}
		if err := json.Unmarshal(frames[0], &req); err != nil {
			return fmt.Errorf("request frame is not JSON: %w", err)
		}
		if req.Method != att.method || req.ID != 1 || req.JSONRPC != "2.0" {
			return fmt.Errorf("request = %+v, want the method of the call with id 1", req)
		}
		return nil
	})
}

func (w *world) theResultDecodes() error {
	return w.succeeded(func(att *attempt) error {
		if string(att.reply.Result) != `{"collections":[]}` {
			return fmt.Errorf("result = %s, want the decoded result", att.reply.Result)
		}
		return nil
	})
}

func (w *world) theErrorOutputPassesThrough() error {
	return w.succeeded(func(att *attempt) error {
		if att.reply.Stderr != "warn: slow\n" {
			return fmt.Errorf("stderr = %q, want the error output passed through", att.reply.Stderr)
		}
		return nil
	})
}

func (w *world) thePrivateFolderIsRemoved() error {
	return w.succeeded(func(att *attempt) error {
		if !reflect.DeepEqual(att.files.removed, []string{"/private/1"}) {
			return fmt.Errorf("removed folders = %q, want the private folder removed", att.files.removed)
		}
		return nil
	})
}

// brokenReplies returns the replies that one row of the Examples table stands for.
func brokenReplies(row string) map[string]string {
	rows := map[string]map[string]string{
		"an empty frame or a blank frame":    {"an empty frame": "\n", "a blank frame": "   \n"},
		"a batch of replies":                 {row: `[{"jsonrpc":"2.0","id":1,"result":{}}]` + "\n"},
		"text that is not JSON":              {row: "not json\n"},
		"a JSON value that is not an object": {row: `"text"` + "\n"},
		"a reply followed by extra data":     {row: `{"jsonrpc":"2.0","id":1,"result":{}} {}` + "\n"},
		"a reply with the version 1.0":       {row: `{"jsonrpc":"1.0","id":1,"result":{}}` + "\n"},
		"a reply with no version":            {row: `{"id":1,"result":{}}` + "\n"},
		"a notification with no id":          {row: `{"jsonrpc":"2.0","result":{}}` + "\n"},
		`a reply whose id is null, 2, or the text "1"`: {
			"a reply whose id is null":       `{"jsonrpc":"2.0","id":null,"result":{}}` + "\n",
			"a reply whose id is 2":          `{"jsonrpc":"2.0","id":2,"result":{}}` + "\n",
			"a reply whose id is the text 1": `{"jsonrpc":"2.0","id":"1","result":{}}` + "\n",
		},
		"a reply that holds an error object":            {row: `{"jsonrpc":"2.0","id":1,"error":{"code":-1,"message":"x"}}` + "\n"},
		"a reply that holds both a result and an error": {row: `{"jsonrpc":"2.0","id":1,"result":{},"error":{"code":-1}}` + "\n"},
		"a reply that holds no result":                  {row: `{"jsonrpc":"2.0","id":1}` + "\n"},
	}
	return rows[row]
}

func (w *world) aReplyThatBreaksTheRule(row string) error {
	replies := brokenReplies(row)
	if len(replies) == 0 {
		return fmt.Errorf("no reply is prepared for the row %q", row)
	}
	for name, reply := range replies {
		if _, err := w.prepareCall(name, reply); err != nil {
			return err
		}
	}
	return nil
}

func (w *world) aReplyWithAnObjectResult() error {
	_, err := w.prepareCall("object result", okFrame(`{"a":1}`))
	return err
}

func (w *world) theResultPassesThrough() error {
	return w.succeeded(func(att *attempt) error {
		if string(att.reply.Result) != `{"a":1}` {
			return fmt.Errorf("result = %s, want the object unchanged", att.reply.Result)
		}
		return nil
	})
}

func (w *world) aPluginThatFloodsItsOutput() error {
	att, err := w.prepareCall("flood", strings.Repeat("x", plugin.MaxFrameBytes+1))
	if err != nil {
		return err
	}
	att.rule = frameTooLarge
	return nil
}

// aLongErrorOutput writes the error output one byte at a time, the hardest chunking for the cap.
func (w *world) aLongErrorOutput() error {
	att, err := w.prepareCall("long error output", okFrame(`{"ok":true}`))
	if err != nil {
		return err
	}
	att.sentFailure = strings.Repeat("e", 100<<10)
	att.cmd.stderr = iotest.OneByteReader(strings.NewReader(att.sentFailure))
	return nil
}

func (w *world) theFirst64KiBAreKept() error {
	return w.succeeded(func(att *attempt) error {
		if att.reply.Stderr != att.sentFailure[:64<<10] {
			return fmt.Errorf("kept error output holds %d bytes, want exactly the first 64 KiB", len(att.reply.Stderr))
		}
		return nil
	})
}
