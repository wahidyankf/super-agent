package cli

import (
	"io"
	"strings"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/sources"
)

// sourcesList prints the configured sources that match --kind and --tag. The tag filter is one comma-separated
// value, and every tag given must be on a source. Each row shows the id, kind, and tags, and never an
// endpoint or a credential name. The active profile is named in both modes, so a caller sees which profile answered.
// JSON mode prints the same fields as one document.
func sourcesList(inv *invocation) error {
	rtm := inv.rt
	if rtm.setupErr != nil {
		return setupError{err: rtm.setupErr}
	}
	filter, err := sourceFilter(inv)
	if err != nil {
		return err
	}
	rows := sources.ListSources(rtm.service.Catalog, filter)
	if rtm.format == contract.FormatJSON {
		return writeJSON(rtm.out, sourcesJSON{SchemaVersion: sourcesSchemaVersion, Profile: rtm.service.Profile, Sources: sourceRowsJSON(rows)})
	}
	writeSourceRows(rtm.out, rows, rtm.service.Profile)
	return nil
}

// sourcesSchemaVersion is the version of the sources list document. The access field left it in version 2, because a
// removed field raises the version of its document. The other documents keep schemaVersion.
const sourcesSchemaVersion = 2

// sourcesJSON is the document of sources list in JSON mode. Its field order is fixed. The profile field is present
// only for a run with a profiles folder, so the single-catalog document keeps its shape.
type sourcesJSON struct {
	SchemaVersion int             `json:"schemaVersion"`
	Profile       string          `json:"profile,omitempty"`
	Sources       []sourceRowJSON `json:"sources"`
}

// sourceRowJSON is one source of the sources list in JSON mode. Tags is never null, so an untagged source reads as [].
type sourceRowJSON struct {
	ID   string   `json:"id"`
	Kind string   `json:"kind"`
	Tags []string `json:"tags"`
}

// sourceRowsJSON returns the JSON rows of the sources, in the order the catalog lists them.
func sourceRowsJSON(rows []contract.SourceSummary) []sourceRowJSON {
	out := make([]sourceRowJSON, 0, len(rows))
	for _, r := range rows {
		tags := r.Tags
		if tags == nil {
			tags = []string{}
		}
		out = append(out, sourceRowJSON{ID: r.ID, Kind: r.Kind, Tags: tags})
	}
	return out
}

// sourceFilter reads --kind and --tag into a domain filter. The tag flag is one comma-separated value. A bad kind or
// tag is returned as it is, and the reporter maps it to its user text and its code.
func sourceFilter(inv *invocation) (contract.SourceFilter, error) {
	var kind *string
	if raw, ok := inv.values["--kind"]; ok {
		kind = &raw
	}
	var tags []string
	if text, ok := inv.values["--tag"]; ok {
		tags = strings.Split(text, ",")
	}
	return contract.NewSourceFilter(kind, tags...)
}

// writeSourceRows prints the count line, then one row per source. The first three columns are padded to their
// widest value and separated by two spaces. Tags come last, comma-joined, or "-" when there are none. A non-empty
// profile is named in the count line, so the text names the profile that answered.
func writeSourceRows(out io.Writer, rows []contract.SourceSummary, profile string) {
	suffix := ""
	if profile != "" {
		suffix = " (profile: " + profile + ")"
	}
	switch len(rows) {
	case 1:
		printf(out, "1 source%s\n", suffix)
	default:
		printf(out, "%d sources%s\n", len(rows), suffix)
	}
	idW, kindW := 0, 0
	for _, r := range rows {
		idW = max(idW, len(r.ID))
		kindW = max(kindW, len(r.Kind))
	}
	for _, r := range rows {
		tags := strings.Join(r.Tags, ",")
		if tags == "" {
			tags = "-"
		}
		printf(out, "  %-*s  %-*s  %s\n", idW, r.ID, kindW, r.Kind, tags)
	}
}
