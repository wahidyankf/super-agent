package unit_test

import (
	"fmt"
	"strings"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// endpointSettings are the endpoint values that do not fit their form, by "setting = value".
func endpointSettings() map[string]variant {
	return map[string]variant{
		"the base path = v1, with no leading slash": change(exampleWiki, "  base_path: /v1", "  base_path: v1"),
		"the base path = an https address": change(exampleWiki,
			"  base_path: /v1", "  base_path: https://example.test/v1"),
		"the first host suffix = example.test, with no dot": change(exampleWiki,
			"    - .example.test", "    - example.test"),
	}
}

// authDocuments are the auth blocks that the configuration and schema features name. Each changes the bearer auth of the
// bundled example.
func authDocuments() map[string]variant {
	const bearer = "auth:\n  type: bearer\n  credential_env: EXAMPLE_WIKI_API_KEY\n"
	const key = "  credential_env: EXAMPLE_WIKI_API_KEY\n"
	auth := func(block string) variant { return change(exampleWiki, bearer, "auth:\n"+block) }
	return map[string]variant{
		"bearer with the name of the key variable": change(exampleWiki),
		"basic with the names of the key variable and the identity variable": auth(
			"  type: basic\n" + key + "  identity_env: EXAMPLE_WIKI_EMAIL\n"),
		"header with the name of the key variable and a header name": auth(
			"  type: header\n" + key + "  header_name: X-Wiki-Key\n"),
		"basic with no identity variable": auth("  type: basic\n" + key),
		"bearer that also names an identity variable": auth(
			"  type: bearer\n" + key + "  identity_env: EXAMPLE_WIKI_EMAIL\n"),
		"header with no header name": auth("  type: header\n" + key),
	}
}

// limitSettings are the documents that set one limit, by "limit = value".
func limitSettings() map[string]variant {
	const limits = "limits:\n  timeout_seconds: 20\n"
	const pages = limits + "  max_pages: 5\n"
	return map[string]variant{
		"the timeout = 30":          change(exampleWiki, "timeout_seconds: 20", "timeout_seconds: 30"),
		"the reply size = 10485760": change(exampleWiki, limits, limits+"  max_reply_bytes: 10485760\n"),
		"the timeout = 31":          change(exampleWiki, "timeout_seconds: 20", "timeout_seconds: 31"),
		"the reply size = 10485761": change(exampleWiki, limits, limits+"  max_reply_bytes: 10485761\n"),
		"the page cap = 21":         change(exampleWiki, pages, limits+"  max_pages: 21\n"),
	}
}

// withSurfaces returns the bundled example with the keys added to its first operation.
func withSurfaces(keys string) variant {
	return change(exampleWiki, "    path: /docs\n    params:", "    path: /docs\n"+keys+"    params:")
}

// registerConfigurationSteps binds the steps of the settings a user writes.
func (w *world) registerConfigurationSteps(bind *bddsuite.Binder) {
	bind.Given(`^a connector spec whose endpoint sets (the base path|the first host suffix) to (.+)$`,
		w.chooseSetting(endpointSettings()))
	bind.Given(`^a connector spec whose auth is (.+)$`, w.choose(authDocuments()))
	bind.Given(`^a user connector spec that adds a plugin block with a path$`,
		w.given(change(exampleWiki, "operations:\n", "plugin:\n  path: ./example-plugin\noperations:\n")))
	bind.Given(`^a connector spec whose limits set (the timeout|the reply size|the page cap) to (\d+)$`,
		w.chooseSetting(limitSettings()))
	bind.Given(`^a connector spec whose first operation sets its command-line surface to false$`,
		w.given(withSurfaces("    cli: false\n")))
	bind.Given(`^a connector spec whose first operation names the command (\S+) and the MCP tool (\S+)$`,
		w.namedSurfaces)
	bind.Given(`^a connector spec whose first operation names its (command|MCP) surface "([^"]*)"$`, w.namedSurface)
	bind.Given(`^the bundled example connector spec, whose operations name neither surface$`, w.neitherSurface)
}

// chooseSetting returns the step that prepares the document that sets one setting to one value.
func (w *world) chooseSetting(table map[string]variant) func(string, string) error {
	choose := w.choose(table)
	return func(setting, value string) error { return choose(setting + " = " + value) }
}

func (w *world) namedSurfaces(command, tool string) error {
	return w.apply(withSurfaces("    cli: " + command + "\n    mcp: " + tool + "\n"))
}

func (w *world) namedSurface(surface, name string) error {
	key, err := lookup(map[string]string{"command": "cli", "MCP": "mcp"}, surface)
	if err != nil {
		return err
	}
	return w.apply(withSurfaces("    " + key + ": " + name + "\n"))
}

func (w *world) neitherSurface() error {
	for _, key := range []string{" cli:", " mcp:"} {
		if strings.Contains(exampleWiki, key) {
			return fmt.Errorf("the bundled example names a surface with %q", key)
		}
	}
	w.use(exampleWiki)
	return nil
}
