package unit_test

import (
	_ "embed"
	"fmt"
	"strings"
)

// exampleWiki is the bundled example connector spec: four operations, a cursor-paged list, a read of one document, a
// create, and a delete. It is embedded, because a behaviour test reads no file.
//
//go:embed testdata/example-wiki.yml
var exampleWiki string

// bundledJiraStub is a bundled spec of the built-in kind jira with three operations. Each operation claims one catalog
// row with its catalog_id, and its parameters match the row exactly.
const bundledJiraStub = `version: 1
kind: jira
summary: Reads issues of an example Jira source.
endpoint:
  host_suffix:
    - .example.test
auth:
  type: bearer
  credential_env: EXAMPLE_JIRA_API_KEY
operations:
  - id: jira.auth.whoami
    summary: Show the account that signs in.
    access: read
    method: GET
    path: /whoami
    catalog_id: jira.whoami
    response:
      fields:
        name:
          pointer: /displayName
    examples:
      - request: {}
        response:
          status: 200
          body:
            displayName: Ada
        expect:
          name: Ada
  - id: jira.projects.list
    summary: List the projects of the source.
    access: read
    method: GET
    path: /projects
    catalog_id: jira.projects.list
    params:
      - name: query
        type: Query
        in: query
        required: false
      - name: limit
        type: Int
        in: query
        required: false
        default: 25
      - name: offset
        type: Offset
        in: query
        required: false
        default: 0
    response:
      fields:
        key:
          pointer: /key
    examples:
      - request:
          query: example
        response:
          status: 200
          body:
            key: EX
        expect:
          key: EX
  - id: jira.issues.search
    summary: Search the issues that match a query.
    access: read
    method: GET
    path: /search
    catalog_id: jira.issues.search
    params:
      - name: jql
        type: Query
        in: query
        required: true
      - name: limit
        type: Limit
        in: query
        required: false
        default: 50
    response:
      fields:
        key:
          pointer: /key
    examples:
      - request:
          jql: project = EX
        response:
          status: 200
          body:
            key: EX-1
        expect:
          key: EX-1
`

// bundledHiddenStub is a bundled spec of one operation that no catalog row names. It stays off both surfaces.
const bundledHiddenStub = `version: 1
kind: jira
summary: Reads issues of an example Jira source.
endpoint:
  host_suffix:
    - .example.test
auth:
  type: bearer
  credential_env: EXAMPLE_JIRA_API_KEY
operations:
  - id: jira.issues.export
    summary: Export the issues of a search.
    access: read
    method: GET
    path: /export
    cli: false
    mcp: false
    params:
      - name: jql
        type: Query
        in: query
        required: true
    response:
      fields:
        key:
          pointer: /key
    examples:
      - request:
          jql: project = EX
        response:
          status: 200
          body:
            key: EX-1
        expect:
          key: EX-1
`

// mutate returns base with each (old, new) pair replaced once, in order. It fails when a pair's old text is absent, so
// a change that names text the base lacks cannot pass silently.
func mutate(base string, pairs ...string) (string, error) {
	for i := 0; i+1 < len(pairs); i += 2 {
		if !strings.Contains(base, pairs[i]) {
			return "", fmt.Errorf("fixture has no text %q", pairs[i])
		}
		base = strings.Replace(base, pairs[i], pairs[i+1], 1)
	}
	return base, nil
}

// header returns the bundled example up to and including its operations key, so that a test can write its own list.
func header() string {
	const key = "operations:\n"
	return exampleWiki[:strings.Index(exampleWiki, key)+len(key)]
}

// withOps returns the bundled example with the given operations appended after its own four, so the first appended
// operation takes index 4.
func withOps(ops ...string) string {
	return exampleWiki + strings.Join(ops, "")
}

// oneOp returns a document with the header of the bundled example and one operation.
func oneOp(op string) string {
	return header() + op
}
