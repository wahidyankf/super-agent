package cli

import (
	"context"
	"io"

	"github.com/wahidyankf/super-agent/libs/retriever-contract/domain"
	"github.com/wahidyankf/super-agent/libs/retriever-contract/operations"
	"github.com/wahidyankf/super-agent/libs/retriever-runtime/sources"
)

// The write commands of the outline group are generated from the same catalog rows as the reads.
// A write names its source, because a change always says where it goes.

// writeSourceFlag is the --source option of a write command. A change always names its source, so the flag is required.
func writeSourceFlag() flag {
	return flag{name: sourceName, meta: idMeta, help: "configured source ID; required, a change names its source"}
}

// runWrite runs one write row against the named source. It prints the reply of the wiki: the projected record in JSON
// mode, or one line naming the change and the record in text mode.
func runWrite(inv *invocation, row operations.Row, kind domain.SourceKind) error {
	rtm := inv.rt
	service, err := rtm.outlineWiring()
	if err != nil {
		return withKind(kind, err)
	}
	rec, err := sources.Write(context.Background(), service, row.ID, sourceArg(inv), rawArgs(inv, row))
	if err != nil {
		return withKind(kind, err)
	}
	if rtm.format == domain.FormatJSON {
		return writeJSON(rtm.stdout, jsonDocument(row, rec))
	}
	writeChanged(rtm.stdout, row, rec)
	return nil
}

// writeChanged prints the record the wiki answered for a write, after one line that names the change.
func writeChanged(w io.Writer, row operations.Row, rec domain.Record) {
	printf(w, "changed: %s\n", row.CLI)
	writeText(w, row, rec)
}
