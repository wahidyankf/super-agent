//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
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
	bind.Given(`^a plugin whose reply holds a null result$`, w.aNullResult)
	bind.When(`^the caller reads a document through the gateway$`, w.readsADocument)
	bind.Then(`^the gateway refuses the reply as a missing object$`, w.failsWithAProtocolError)
	bind.Given(`^a plugin that floods its output with a frame over 1 MiB$`, w.aPluginThatFloodsItsOutput)
	bind.Given(`^a plugin whose error output is longer than 64 KiB$`, w.aLongErrorOutput)
	bind.Then(`^the kept error output holds exactly the first 64 KiB$`, w.theFirst64KiBAreKept)
}

// The two calls of the one-request scenario, each named after its method. The fixture plugin answers collections only
// to list_collections, so that reply shows which method the request carried, and it writes its environment to its error
// output only for env.
const (
	listCollections = "list_collections"
	printEnv        = "env"
)

func (w *world) aPluginThatAnswersOneRequest() error {
	files := &realFiles{}
	for _, method := range []string{listCollections, printEnv} {
		att, err := w.prepareHelper(method, method)
		if err != nil {
			return err
		}
		att.files, att.seams = files, plugin.Seams{Files: files}
	}
	return nil
}

func (w *world) theRequestCarriesTheMethod() error {
	return w.succeededNamed(listCollections, func(att *attempt) error {
		if !strings.Contains(string(att.reply.Result), `"c1"`) {
			return fmt.Errorf("result = %s, want the collections of the method that was asked", att.reply.Result)
		}
		return nil
	})
}

func (w *world) theResultDecodes() error {
	return w.succeededNamed(listCollections, func(att *attempt) error {
		var decoded struct {
			Collections []struct {
				ID string `json:"id"`
			} `json:"collections"`
		}
		if err := json.Unmarshal(att.reply.Result, &decoded); err != nil {
			return fmt.Errorf("decode the result: %w", err)
		}
		if len(decoded.Collections) != 1 || decoded.Collections[0].ID != "c1" {
			return fmt.Errorf("result = %s, want the one collection c1", att.reply.Result)
		}
		return nil
	})
}

func (w *world) theErrorOutputPassesThrough() error {
	return w.succeededNamed(printEnv, func(att *attempt) error {
		if !strings.Contains(att.reply.Stderr, "EXAMPLE_WIKI_API_KEY=[REDACTED]") {
			return fmt.Errorf("stderr = %q, want the plugin's error output passed through", att.reply.Stderr)
		}
		return nil
	})
}

func (w *world) thePrivateFolderIsRemoved() error {
	return w.succeededNamed(printEnv, func(att *attempt) error {
		if len(att.files.made) != 2 {
			return fmt.Errorf("private folders = %d, want one per call", len(att.files.made))
		}
		for _, dir := range att.files.made {
			if _, err := os.Stat(dir); !errors.Is(err, fs.ErrNotExist) {
				return fmt.Errorf("private folder %s still exists after the call", dir)
			}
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

// aReplyThatBreaksTheRule writes each reply of the row to a file that a script plugin prints.
func (w *world) aReplyThatBreaksTheRule(row string) error {
	replies := brokenReplies(row)
	if len(replies) == 0 {
		return fmt.Errorf("no reply is prepared for the row %q", row)
	}
	for name, reply := range replies {
		replyFile := filepath.Join(w.tempDir(), "reply.txt")
		if err := os.WriteFile(replyFile, []byte(reply), 0o600); err != nil {
			return fmt.Errorf("write the reply: %w", err)
		}
		if _, err := w.prepareScript(name, "#!/bin/sh\ncat '"+replyFile+"'\n"); err != nil {
			return err
		}
	}
	return nil
}

func (w *world) aReplyWithAnObjectResult() error {
	_, err := w.prepareHelper("object result", listCollections)
	return err
}

func (w *world) theResultPassesThrough() error {
	return w.succeeded(func(att *attempt) error {
		var got, want map[string]any
		if err := json.Unmarshal(att.reply.Result, &got); err != nil {
			return fmt.Errorf("result is not an object: %w", err)
		}
		if err := json.Unmarshal([]byte(`{"collections":[{"id":"c1","name":"One"}]}`), &want); err != nil {
			return fmt.Errorf("expected object: %w", err)
		}
		if !reflect.DeepEqual(got, want) {
			return fmt.Errorf("result = %s, want the object the plugin wrote", att.reply.Result)
		}
		return nil
	})
}

func (w *world) aNullResult() error {
	body := "#!/bin/sh\nread line\nprintf '%s\\n' '{\"jsonrpc\":\"2.0\",\"id\":1,\"result\":null}'\n"
	_, err := w.prepareGatewayScript("null result", body, false, &fixedCredentials{})
	return err
}

func (w *world) readsADocument(ctx context.Context) error {
	document, err := contract.NewDocumentID("doc-1")
	if err != nil {
		return err
	}
	return w.each(func(att *attempt) error {
		_, att.err = att.gateway.Document(ctx, document)
		return nil
	})
}

func (w *world) aPluginThatFloodsItsOutput() error {
	att, err := w.prepareHelper("flood", "flood")
	if err != nil {
		return err
	}
	att.rule = frameTooLarge
	return nil
}

func (w *world) aLongErrorOutput() error {
	long := filepath.Join(w.tempDir(), "long.txt")
	if err := os.WriteFile(long, []byte(strings.Repeat("e", 100<<10)), 0o600); err != nil {
		return fmt.Errorf("write the long output: %w", err)
	}
	_, err := w.prepareScript("long error output", "#!/bin/sh\nread line\ncat '"+long+"' >&2\n"+
		"printf '%s\\n' '{\"jsonrpc\":\"2.0\",\"id\":1,\"result\":{\"ok\":true}}'\n")
	return err
}

func (w *world) theFirst64KiBAreKept() error {
	return w.succeeded(func(att *attempt) error {
		if att.reply.Stderr != strings.Repeat("e", 64<<10) {
			return fmt.Errorf("kept error output holds %d bytes, want exactly the first 64 KiB", len(att.reply.Stderr))
		}
		return nil
	})
}
