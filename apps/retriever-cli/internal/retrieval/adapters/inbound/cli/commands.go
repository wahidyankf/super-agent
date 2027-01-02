package cli

import (
	"context"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/sources"
)

// baseCommandTree returns the retriever command tree as the command table lists it. commandTree adds the generated read
// commands of each source kind to it.
//
//nolint:funlen // the command tree is one declarative literal; a split would scatter the tree it shows.
func baseCommandTree() *command {
	return &command{
		name: toolName,
		children: []*command{
			{
				name:    "sources",
				summary: "list the configured sources",
				children: []*command{
					{
						name:    "list",
						summary: "list the configured sources, filtered by kind and tags.",
						leaf: &leaf{
							usage: "retriever sources list [--kind <kind>] [--tag <tag[,tag...]>]",
							flags: []flag{
								{name: "--kind", meta: "<kind>", help: "only sources of this kind (known: outline, kiwi, jira)"},
								{name: "--tag", meta: "<tag[,tag...]>", help: "only sources that have every tag given"},
							},
							run: sourcesList,
						},
					},
				},
			},
			{
				name:    "document",
				summary: "document commands that work across source kinds",
				children: []*command{
					{
						name:    "get",
						summary: "print one document of a source: its Markdown, or with --output json the document fields",
						leaf: &leaf{
							usage:      "retriever document get <documentId> [--kind <kind>] [--source <id>]",
							positional: []string{"documentId"},
							flags: []flag{
								{name: "--kind", meta: "<kind>", help: "source kind: outline (default), kiwi, or jira"},
								sourceFlag(),
							},
							run: documentGet,
						},
					},
				},
			},
			{
				name:     "outline",
				summary:  "Outline wiki commands",
				children: []*command{exportCommand(contract.KindOutline), attachmentsGroup()},
			},
			{
				name:     "kiwi",
				summary:  "Kiwi TCMS commands",
				children: []*command{exportCommand(contract.KindKiwi)},
			},
			{
				name:     "jira",
				summary:  "Jira Cloud commands",
				children: []*command{exportCommand(contract.KindJira)},
			},
			{
				name:    "serve",
				summary: "serve the GraphQL API for source content on 127.0.0.1 (read only)",
				leaf: &leaf{
					usage: "retriever serve [--port <port>]",
					flags: []flag{
						{name: "--port", meta: "<port>", help: "loopback port to listen on; 0 picks a free port (default: 0)"},
					},
					signals: true,
					run:     serveGraphQL,
				},
			},
			connectorGroup(),
			{
				name:    "mcp",
				summary: "serve the source catalog to an MCP client over stdio",
				leaf: &leaf{
					usage: "retriever mcp [--tools <resource,...>]",
					flags: []flag{
						{name: "--tools", meta: "<resource,...>", help: "only the tools of these resources, comma-separated, such as documents,comments; list_sources is always offered (default: every resource)"},
					},
					protocol: true,
					signals:  true,
					run:      runMCP,
				},
			},
		},
	}
}

// sourceFlag is the --source option of a command that reads one source. It names one configured source by its ID.
func sourceFlag() flag {
	return flag{name: sourceName, meta: idMeta, help: "configured source ID; required when more than one source of the kind exists"}
}

// sourceFlagFor is the --source option of the commands of one kind.
func sourceFlagFor(kind contract.SourceKind) flag {
	return flag{name: sourceName, meta: idMeta, help: "configured source ID; required when more than one " + kind.String() + " source exists"}
}

// documentGet prints one document. Text mode prints its Markdown body. JSON mode prints one document with the fields the
// GraphQL document query returns: schemaVersion, id, title, url, markdown, and collectionId.
func documentGet(inv *invocation) error {
	rtm := inv.rt
	kind, err := kindOf(inv.values["--kind"])
	if err != nil {
		return err
	}
	service, err := rtm.outlineWiring()
	if err != nil {
		return withKind(kind, err)
	}
	doc, err := sources.GetDocument(context.Background(), service, kind, sourceArg(inv), inv.positional[0])
	if err != nil {
		return withKind(kind, err)
	}
	if rtm.format == contract.FormatJSON {
		return writeJSON(rtm.out, documentJSON{
			SchemaVersion: schemaVersion,
			ID:            doc.ID,
			Title:         doc.Title,
			URL:           doc.URL,
			Markdown:      doc.Markdown,
			CollectionID:  doc.CollectionID,
		})
	}
	return writef(rtm.out, "%v", doc.Markdown)
}

// documentJSON is the document of the document get command in JSON mode. Its field order is fixed.
type documentJSON struct {
	SchemaVersion int    `json:"schemaVersion"`
	ID            string `json:"id"`
	Title         string `json:"title"`
	URL           string `json:"url"`
	Markdown      string `json:"markdown"`
	CollectionID  string `json:"collectionId"`
}

// kindOf returns the source kind a --kind value names. An empty value is outline, the default of every command that
// predates the kind option.
func kindOf(raw string) (contract.SourceKind, error) {
	if raw == "" {
		return contract.KindOutline, nil
	}
	return contract.NewSourceKind(raw)
}

// exportCommand returns the export command of one kind's group. It writes local files, so it is hand-written rather than
// generated from the catalog, and it has no MCP tool.
func exportCommand(kind contract.SourceKind) *command {
	return &command{
		name:    "export",
		summary: "export one " + kind.Display() + " document as a Markdown file in the --out folder",
		leaf: &leaf{
			usage:      "retriever " + kind.String() + " export <documentId> --out <dir> [--source <id>]",
			positional: []string{"documentId"},
			flags: []flag{
				{name: flagOut, meta: "<dir>", help: "folder to write the Markdown file into; created when missing"},
				sourceFlagFor(kind),
			},
			required: []string{flagOut},
			run:      func(inv *invocation) error { return exportDocument(inv, kind) },
		},
	}
}
