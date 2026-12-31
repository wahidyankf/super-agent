package behaviour

import (
	"fmt"
	"strconv"

	"github.com/cucumber/godog"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/outlinestub"
)

// registerStorageSteps registers the steps of the storage host of a download: the redirect to it, its answers, and what it received.
func registerStorageSteps(ctx *godog.ScenarioContext, cur func() *world) {
	ctx.Step(`^the stub Outline server redirects "attachments\.redirect" to a private network address with a signed query$`,
		func() error {
			cur().outlineStub().SetFault(outlinestub.Fault{
				Method: "attachments.redirect", Status: 302,
				Location: "https://" + privateNetworkHost() + "/files/synthetic.txt?signature=" + storageSignature,
			})
			return nil
		})
	ctx.Step(`^the storage server answers its file with the synthetic bytes$`, func() error {
		cur().storageServer()
		return nil
	})
	ctx.Step(`^the storage server answers its file with status (\d+)$`, func(code string) error {
		n, err := strconv.Atoi(code)
		if err != nil {
			return err
		}
		cur().storageServer().status = n
		return nil
	})
	ctx.Step(`^the storage server answers its file with (\d+) MiB$`, func(mib string) error {
		n, err := strconv.Atoi(mib)
		if err != nil {
			return err
		}
		cur().storageServer().size = int64(n) << 20
		return nil
	})
	ctx.Step(`^the storage server redirects its file to "([^"]*)"$`, func(location string) error {
		cur().storageServer().location = location
		return nil
	})
	ctx.Step(`^the storage server received (no|\d+) requests?$`, func(want string) error {
		expected := 0
		if want != "no" {
			n, err := strconv.Atoi(want)
			if err != nil {
				return err
			}
			expected = n
		}
		if got := len(cur().storageCalls()); got != expected {
			return fmt.Errorf("the storage server received %d requests; want %d", got, expected)
		}
		return nil
	})
	ctx.Step(`^no storage request carried a credential$`, func() error {
		for _, call := range cur().storageCalls() {
			if call.auth != "" || call.cookie != "" || call.headers != 0 {
				return fmt.Errorf("a storage request carried %d headers and a credential; want none", call.headers)
			}
		}
		return nil
	})
}
