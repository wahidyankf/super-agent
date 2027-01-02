package cli

import (
	"context"
	"path/filepath"
	"strconv"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/sources"
)

// The key, the flag, and the plan argument that the attachment commands repeat, named once.
const (
	keySchemaVersion = "schemaVersion"
	flagOut          = "--out"
	planDocumentID   = "documentId"
)

// defaultContentType is the content type of an upload that names none. The CLI never guesses it from the extension, so
// the same command sends the same type on every machine.
const defaultContentType = "application/octet-stream"

// attachmentsGroup returns the attachments group of the outline command. The catalog's attachment commands join it, so one
// group answers every attachment command. The two file commands are hand-written, because they read or write a local file,
// and so they have no MCP tool.
func attachmentsGroup() *command {
	return &command{
		name:     "attachments",
		summary:  "Outline attachments commands",
		children: []*command{attachmentGetCommand(), attachmentUploadCommand()},
	}
}

// attachmentGetCommand returns the download command. It reads the attachment from the source and writes its bytes to the
// --out file. It is not a write, so read-only mode does not stop it, and it refuses a dry run.
func attachmentGetCommand() *command {
	return &command{
		name:    "get",
		summary: "download one Outline attachment to the file named by --out",
		leaf: &leaf{
			usage:      "retriever outline attachments get <attachmentId> --out <path> [--source <id>]",
			positional: []string{"attachmentId"},
			flags: []flag{
				{name: flagOut, meta: "<path>", help: "file on this machine to write the attachment to; its folder is created when missing, and an existing regular file is replaced"},
				sourceFlagFor(contract.KindOutline),
			},
			required: []string{flagOut},
			run:      attachmentGet,
		},
	}
}

// attachmentUploadCommand returns the upload command. It is a write: read-only mode refuses it, and a dry run plans it. It
// names its source, because a change always says where it goes.
func attachmentUploadCommand() *command {
	return &command{
		name:    "upload",
		summary: "upload one local file as an attachment of an Outline document",
		leaf: &leaf{
			usage:      "retriever outline attachments upload <file> --document-id <uuid> --source <id> [--name <name>] [--content-type <type>]",
			positional: []string{"file"},
			flags: []flag{
				{name: "--document-id", meta: "<uuid>", help: "the document the attachment belongs to, by its UUID"},
				{name: "--name", meta: "<name>", help: "the file name the wiki shows; the base name of the file when omitted"},
				{name: "--content-type", meta: "<type>", help: "the content type, such as text/plain; application/octet-stream when omitted"},
				writeSourceFlag(),
			},
			required: []string{"--document-id"},
			write:    true,
			run:      attachmentUpload,
		},
	}
}

// attachmentGet downloads one attachment and prints the location the disk reports. JSON mode prints the schema version and
// that location.
func attachmentGet(inv *invocation) error {
	rtm := inv.rt
	service, err := rtm.outlineWiring()
	if err != nil {
		return err
	}
	if rtm.files == nil {
		return errNotConfigured
	}
	location, err := sources.DownloadAttachment(context.Background(), service, rtm.files, sourceArg(inv), inv.positional[0], inv.values[flagOut])
	if err != nil {
		return err
	}
	if rtm.format == contract.FormatJSON {
		return writeJSON(rtm.out, map[string]any{keySchemaVersion: schemaVersion, "location": location})
	}
	return writef(rtm.out, "Wrote %s\n", location)
}

// attachmentUpload sends one local file as an attachment, or plans it in a dry run. The name and the type take the
// defaults when the flags are omitted.
func attachmentUpload(inv *invocation) error {
	rtm := inv.rt
	service, err := rtm.outlineWiring()
	if err != nil {
		return err
	}
	if rtm.files == nil {
		return errNotConfigured
	}
	upload := sources.UploadInput{
		Path:        inv.positional[0],
		DocumentID:  inv.values["--document-id"],
		Name:        valueOr(inv.values, "--name", attachmentBaseName(inv.positional[0])),
		ContentType: valueOr(inv.values, "--content-type", defaultContentType),
	}
	if inv.dryRun {
		return printUploadPlan(rtm, service, upload, sourceArg(inv))
	}
	ticket, err := sources.UploadFile(context.Background(), service, rtm.files, sourceArg(inv), upload)
	if err != nil {
		return err
	}
	if rtm.format == contract.FormatJSON {
		return writeJSON(rtm.stdout, map[string]any{keySchemaVersion: schemaVersion, "attachmentId": ticket.ID})
	}
	printf(rtm.stdout, "changed: outline attachments upload\nattachment: %s\n", ticket.ID)
	return nil
}

// printUploadPlan prints the plan of an upload without sending it. The plan shows the document, the size, and the source,
// and it never shows the local path, the name, or the content type.
func printUploadPlan(rtm *runtime, service sources.Service, upload sources.UploadInput, source *string) error {
	plan, err := sources.PlanUpload(service, rtm.files, source, upload)
	if err != nil {
		return err
	}
	doc := planDoc{
		SchemaVersion: schemaVersion,
		DryRun:        true,
		Command:       "outline attachments upload",
		Operation:     "attachments.upload",
		Effect:        "write",
		Source:        plan.Source,
		Arguments: []planArg{
			{Name: planDocumentID, Shown: true, Value: upload.DocumentID},
			{Name: "name", Shown: false},
			{Name: "contentType", Shown: false},
			{Name: "size", Shown: true, Value: strconv.FormatInt(plan.Size, 10)},
			{Name: "file", Shown: false},
		},
		ConfirmationRequired: false,
	}
	if rtm.format == contract.FormatJSON {
		return writeJSON(rtm.stdout, doc)
	}
	writePlanText(rtm.stdout, doc)
	return nil
}

// valueOr returns the value of a flag, or fallback when the flag was not given.
func valueOr(values map[string]string, name, fallback string) string {
	if raw, ok := values[name]; ok {
		return raw
	}
	return fallback
}

// attachmentBaseName returns the name an upload takes when --name is omitted: the last element of the file path.
func attachmentBaseName(path string) string {
	return filepath.Base(path)
}
