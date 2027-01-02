package unit_test

import (
	"fmt"
	"strings"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// userRecordOp is a single-object read at index four whose user field is a nested record of two scalar sub-fields.
const userRecordOp = `  - id: example-wiki.docs.user
    summary: Read one user record.
    access: read
    method: GET
    path: /user
    response:
      fields:
        title:
          pointer: /title
        user:
          object:
            id:
              pointer: /user/id
            name:
              pointer: /user/name
    examples:
      - request: {}
        response:
          status: 200
          body:
            title: Profile
            user:
              id: u-1
              name: Ada
        expect: {}
`

// settingsOp is a single-object read at index four whose settings field is an open-key map of flags.
const settingsOp = `  - id: example-wiki.docs.settings
    summary: Read the notification settings.
    access: read
    method: GET
    path: /settings
    response:
      fields:
        settings:
          pointer: /settings
          bool_map: true
    examples:
      - request: {}
        response:
          status: 200
          body:
            settings:
              doc.create: true
        expect: {}
`

// indexOp is a list read at index four whose id and slug fields may each name a format.
const indexOp = `  - id: example-wiki.docs.index
    summary: List document slugs.
    access: read
    method: GET
    path: /index
    response:
      items: /items
      fields:
        id:
          pointer: /id
        slug:
          pointer: /slug
    examples:
      - request: {}
        response:
          status: 200
          body:
            items:
              - id: doc-1
                slug: first
        expect: {}
`

// wideRecord returns the user record read with count scalar sub-fields in its record.
func wideRecord(count int) variant {
	var subs strings.Builder
	for i := range count {
		fmt.Fprintf(&subs, "            f%02d:\n              pointer: /user/f%02d\n", i, i)
	}
	return change(withOps(userRecordOp), "          object:\n            id:\n              pointer: /user/id\n"+
		"            name:\n              pointer: /user/name\n", "          object:\n"+subs.String())
}

// recordDocuments are the fixed Given sentences of the nested records and the flag maps.
func recordDocuments() map[string]variant {
	user, settings := withOps(userRecordOp), withOps(settingsOp)
	const flags = "          bool_map: true\n"
	return map[string]variant{
		"a connector spec whose read maps a user record with scalar sub-fields": change(user),
		"a connector spec whose nested record holds a sub-field that is itself a record": change(user,
			"            id:\n              pointer: /user/id\n",
			"            id:\n              object:\n                key:\n                  pointer: /user/id/key\n"),
		"a connector spec whose nested record declares 33 sub-fields": wideRecord(33),
		"a connector spec whose user field declares a record and also a pointer": change(user,
			"        user:\n          object:", "        user:\n          pointer: /user\n          object:"),
		"a connector spec whose read maps the notification settings as an open-key map of flags": change(settings),
		"a connector spec whose open-key map sets its flag keyword to false": change(settings,
			"bool_map: true", "bool_map: false"),
		"a connector spec whose open-key map also sets a format on its field": change(settings,
			flags, flags+"          format: id\n"),
	}
}

// openSpellings are the other ways to spell an open key set, as the Examples name them.
func openSpellings() map[string]variant {
	open := func(repl string) variant {
		return change(withOps(settingsOp), "          pointer: /settings\n          bool_map: true\n", repl)
	}
	return map[string]variant{
		"a star sub-field that matches any key": open(
			"          object:\n            \"*\":\n              pointer: /settings/x\n"),
		"a schema spelling of additional properties": open("          additionalProperties: true\n"),
		"an undeclared value rule for the open keys": open("          values: flag\n"),
	}
}

// registerRecordSteps binds the steps of the record fields.
func (w *world) registerRecordSteps(bind *bddsuite.Binder) {
	w.givenEach(bind, recordDocuments())
	bind.Given(`^a connector spec whose notification settings field is open through (.+)$`, w.choose(openSpellings()))
	bind.Given(`^a connector spec whose list read names the format (\S+) on its id field$`, w.idFormat)
	bind.Given(`^a connector spec whose (id|slug) field names the format (\S+)$`, w.fieldFormat)
}

func (w *world) idFormat(format string) error {
	return w.fieldFormat("id", format)
}

// fieldFormat gives one reply field of the index read a format. The id field of the first operation of the bundled
// example has the same text, so the id change anchors on the slug field that follows it, which only the appended index
// operation holds.
func (w *world) fieldFormat(field, format string) error {
	line := "          format: " + format + "\n"
	if field == "slug" {
		const slug = "        slug:\n          pointer: /slug\n"
		return w.apply(change(withOps(indexOp), slug, slug+line))
	}
	const id = "        id:\n          pointer: /id\n"
	return w.apply(change(withOps(indexOp), id+"        slug:", id+line+"        slug:"))
}
