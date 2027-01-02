package cli

import (
	"context"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/operations"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/sources"
)

// The read commands of the outline group are generated from the operation catalog. A row gives the
// command path, its flags and positional argument, its help, and the shape of its output. attachOperations adds a
// command for every row, and runRead runs any of them the same way. A command here parses nothing by hand.

// commandTree returns the command tree of the built-in kinds: the base table, with the generated commands of each kind's
// group and the tree alias of the outline group.
func commandTree() *command {
	return commandTreeWith(operations.BuiltinCatalog(), nil)
}

// commandTreeWith returns the command tree of the built-in kinds and of the spec kinds of the run. cat is the operation
// catalog of the run, which knows the kind of every row, and specRows holds the CLI rows of the spec kinds. Each spec kind
// gets a group of its own, named by the kind.
func commandTreeWith(cat operations.Catalog, specRows []operations.Row) *command {
	tree := baseCommandTree()
	tree.children = append(tree.children, describeNode())
	// baseCommandTree always holds the three built-in groups; the checks keep a missing one from being written through.
	if outline := tree.child("outline"); outline != nil {
		attachOperations(outline, contract.KindOutline, operations.RowsOf(contract.KindOutline))
		outline.children = append(outline.children, treeAlias())
	}
	if kiwi := tree.child("kiwi"); kiwi != nil {
		attachOperations(kiwi, contract.KindKiwi, operations.RowsOf(contract.KindKiwi))
	}
	if jira := tree.child("jira"); jira != nil {
		attachOperations(jira, contract.KindJira, operations.RowsOf(contract.KindJira))
	}
	attachSpecKinds(tree, cat, specRows)
	return tree
}

// attachSpecKinds adds one group for each spec kind that has a CLI row, in the order the rows name them. A row whose kind
// the catalog does not know is left out.
func attachSpecKinds(tree *command, cat operations.Catalog, specRows []operations.Row) {
	var kinds []contract.SourceKind
	for _, row := range specRows {
		if kind, ok := cat.KindOf(row); ok && !slices.Contains(kinds, kind) {
			kinds = append(kinds, kind)
		}
	}
	for _, kind := range kinds {
		var rows []operations.Row
		for _, row := range specRows {
			if k, ok := cat.KindOf(row); ok && k == kind {
				rows = append(rows, row)
			}
		}
		group := &command{name: kind.String(), summary: kind.Display() + " commands"}
		attachOperations(group, kind, rows)
		tree.children = append(tree.children, group)
	}
}

// treeAlias is "outline tree", the name a collection's document tree had before the catalog. It runs the
// collections.documents row, so its answer and its errors are the same.
func treeAlias() *command {
	row, _ := operations.Lookup(contract.OpCollectionsDocuments)
	return &command{name: "tree", summary: "show the document tree of one Outline collection", leaf: readLeaf(contract.KindOutline, row, "outline tree")}
}

// legacyRunnableGroup is the one group that is also a command: "outline collections" runs its list row, as it did before
// the catalog.
const legacyRunnableGroup = "collections"

// attachOperations adds one command for every catalog row of the kind under its group, the command whose first word is the
// kind's name. A path word that no row has yet is a group, so "outline documents" and "kiwi test-cases" appear with their
// subcommands. The rows of one kind never join another kind's group. rows are the CLI rows of the kind, in order.
func attachOperations(group *command, kind contract.SourceKind, rows []operations.Row) {
	for _, row := range rows {
		words := row.Path()[1:]
		node := group
		for idx, word := range words {
			next := node.child(word)
			if next == nil {
				next = &command{name: word, summary: kind.Display() + " " + word + " commands"}
				node.children = append(node.children, next)
			}
			if idx == len(words)-1 {
				next.summary = row.Summary
				next.leaf = readLeaf(kind, row, row.CLI)
				if word == "list" && node.name == legacyRunnableGroup {
					// "outline collections" is the command of today, and it runs the list. No other group is runnable, so "outline documents" stays a group.
					node.summary = row.Summary
					node.leaf = readLeaf(kind, row, strings.TrimSuffix(row.CLI, " list"))
				}
			}
			node = next
		}
	}
}

// readLeaf returns the leaf that runs one catalog row. The usage line names path, which is the row's own path except for
// an alias such as "outline tree". A row of a non-read effect is a write: its leaf names its source as required, and
// runs through the write use case.
func readLeaf(kind contract.SourceKind, row operations.Row, path string) *leaf {
	positional := row.Positional()
	var names, required []string
	var textFlags, listFlags []string
	var flags []flag
	var usage strings.Builder
	usage.WriteString("retriever " + path)
	if positional != "" {
		names = []string{positional}
		usage.WriteString(" <" + positional + ">")
	}
	for _, param := range row.Params {
		if param.Name == positional {
			continue
		}
		flg := flag{name: "--" + kebab(param.Name), meta: metaOf(param), help: param.Help}
		if param.Kind == operations.KindText && row.Effect != contract.EffectRead {
			flg.help += stdinHelp
			textFlags = append(textFlags, flg.name)
		}
		if isListKind(param.Kind) {
			listFlags = append(listFlags, flg.name)
		}
		flags = append(flags, flg)
		if param.Required {
			// The first required parameter is the positional one. Any other required parameter is a flag the command
			// cannot run without, so the usage line shows it bare, and parse names it when it is missing.
			required = append(required, flg.name)
			usage.WriteString(" " + flg.name + " " + flg.meta)
			continue
		}
		usage.WriteString(" [" + flg.name + " " + flg.meta + "]")
	}
	source := sourceFlagFor(kind)
	run := func(inv *invocation) error { return runRead(inv, row, kind) }
	if row.Effect != contract.EffectRead {
		source = writeSourceFlag()
		run = func(inv *invocation) error { return runWrite(inv, row, kind) }
	}
	if row.Effect == contract.EffectDestructive {
		flags = append(flags, confirmFlag(row))
		usage.WriteString(" " + confirmName + " <value>")
	}
	flags = append(flags, source)
	usage.WriteString(" [--source <id>]")
	return &leaf{
		write:      row.Effect != contract.EffectRead,
		effect:     string(row.Effect),
		textFlags:  textFlags,
		listFlags:  listFlags,
		usage:      usage.String(),
		positional: names,
		flags:      flags,
		required:   required,
		noMatch:    row.NoMatch,
		run:        run,
	}
}

// kebab turns a camelCase parameter name into its flag name, such as collectionId into collection-id.
func kebab(name string) string {
	var builder strings.Builder
	for i, char := range name {
		if char >= 'A' && char <= 'Z' {
			if i > 0 {
				builder.WriteByte('-')
			}
			builder.WriteRune(char + ('a' - 'A'))
			continue
		}
		builder.WriteRune(char)
	}
	return builder.String()
}

// metaOf returns the placeholder a flag shows for a parameter of the given kind.
func metaOf(param operations.Param) string {
	switch param.Kind { //nolint:exhaustive // every other kind shows the generic placeholder below.
	case operations.KindLimit, operations.KindOffset, operations.KindInt:
		return "<n>"
	case operations.KindScore:
		return "<-1..1>"
	case operations.KindCollectionID, operations.KindDocumentID, operations.KindID, operations.KindCollectionUUID,
		operations.KindShareID:
		return idMeta
	case operations.KindUUID, operations.KindParentUUID:
		return "<uuid>"
	case operations.KindDirection:
		return "<asc|desc>"
	case operations.KindUUIDList:
		return "<uuid,...>"
	case operations.KindEnum:
		return "<" + strings.Join(param.Values, "|") + ">"
	case operations.KindEnumList:
		return "<" + strings.Join(param.Values, "|") + ",...>"
	}
	return "<value>"
}

// rawArgs collects the values the command line gave for one row, under the catalog names. A flag the caller did not
// give is left out, so the binder applies its default.
func rawArgs(inv *invocation, row operations.Row) map[string]any {
	raw := map[string]any{}
	positional := row.Positional()
	for _, param := range row.Params {
		if param.Name == positional {
			if len(inv.positional) > 0 {
				raw[param.Name] = inv.positional[0]
			}
			continue
		}
		flagName := "--" + kebab(param.Name)
		if value, ok := inv.values[flagName]; ok {
			raw[param.Name] = value
		}
	}
	return raw
}

// runRead runs one catalog row against the selected source and prints its Record in the requested format. A search
// that matches nothing exits 1, after it has printed the empty result (CLI contract 001).
func runRead(inv *invocation, row operations.Row, kind contract.SourceKind) error {
	rtm := inv.rt
	service, err := rtm.outlineWiring()
	if err != nil {
		return withKind(kind, err)
	}
	rec, err := sources.Read(context.Background(), service, row.ID, sourceArg(inv), rawArgs(inv, row))
	if err != nil {
		return withKind(kind, err)
	}
	if rtm.format == contract.FormatJSON {
		if err := writeJSON(rtm.stdout, jsonDocument(row, rec)); err != nil {
			return err
		}
	} else {
		writeText(rtm.stdout, row, rec)
	}
	if row.NoMatch && len(rec.Items()) == 0 {
		return exitStatusError{code: exitNegative, err: nil}
	}
	return nil
}

// jsonDocument returns the JSON document of a Record: the schema version, then either the object's fields or, for a
// list, the count and the list under the row's key.
func jsonDocument(row operations.Row, rec contract.Record) map[string]any {
	doc := map[string]any{"schemaVersion": schemaVersion}
	if !rec.IsList() {
		maps.Copy(doc, recordMap(rec))
		return doc
	}
	items := make([]any, 0, len(rec.Items()))
	for _, item := range rec.Items() {
		items = append(items, recordMap(item))
	}
	doc["count"] = len(items)
	doc[row.ListKey] = items
	if page, ok := rec.Page(); ok {
		if row.Notice != "" {
			doc["truncated"] = page.HasMore
		} else {
			doc["has_more"] = page.HasMore
			if page.HasMore {
				doc["next_offset"] = page.NextOffset
			}
		}
	}
	return doc
}

// writeContinuation names the offset of the next page of a paged list that may hold more rows. A short page names none. A
// row with a notice prints the notice instead, because its list has no offset to go on to.
func writeContinuation(out io.Writer, row operations.Row, rec contract.Record) {
	page, ok := rec.Page()
	if !ok || !page.HasMore {
		return
	}
	if row.Notice != "" {
		printf(out, "%s\n", row.Notice)
		return
	}
	printf(out, "More rows may follow. Next page: --offset %d\n", page.NextOffset)
}

// recordMap returns the fields of a Record as a map, with nested records as maps too.
func recordMap(rec contract.Record) map[string]any {
	out := map[string]any{}
	for _, f := range rec.Fields() {
		if nested, ok := f.Value.(contract.Record); ok {
			out[f.Name] = recordMap(nested)
			continue
		}
		out[f.Name] = f.Value
	}
	return out
}

// writeText prints a Record as text. A row with a body prints only that field, so a document is its Markdown. A list
// prints its count line and one row per item, or, for a tree, one indented line per item. An object prints one
// "name: value" line per field, with nested fields named by their path, such as user.name.
func writeText(out io.Writer, row operations.Row, rec contract.Record) {
	switch {
	case row.Body != "":
		text, _ := rec.Get(row.Body)
		s := scalarText(text)
		if !strings.HasSuffix(s, "\n") {
			s += "\n"
		}
		printf(out, "%s", s)
	case row.IsList() && row.Indent != "":
		writeTree(out, row, rec.Items())
	case row.IsList():
		writeRows(out, row, rec.Items())
		writeContinuation(out, row, rec)
	default:
		writeFields(out, "", rec)
	}
}

// maxIndentDepth is the deepest level a tree line is indented to. A deeper node is printed at this level, so a hostile
// depth never makes a line of unbounded width.
const maxIndentDepth = 16

// writeTree prints a tree as one line per item, indented by its depth. An empty tree says so.
func writeTree(out io.Writer, row operations.Row, items []contract.Record) {
	if len(items) == 0 {
		printf(out, "No %s\n", row.Noun)
		return
	}
	for _, item := range items {
		depth, _ := item.Get(row.Indent)
		level := 0
		if value, isInt := depth.(int); isInt {
			level = min(max(value, 0), maxIndentDepth)
		}
		printf(out, "%s%s\n", strings.Repeat("  ", level), joinColumns(item, row.Columns, "  "))
	}
}

// writeRows prints the count line of a list, then one row per item. The first column is padded to the widest value,
// so the other columns line up. A quiet row prints nothing for an empty list, and a row with a detail field prints that
// field's text under its line.
func writeRows(out io.Writer, row operations.Row, items []contract.Record) {
	if row.Quiet && len(items) == 0 {
		return
	}
	printf(out, "%s\n", countLine(row.Noun, len(items)))
	width := 0
	for _, item := range items {
		width = max(width, len(columnValue(item, row.Columns[0])))
	}
	for _, item := range items {
		first := columnValue(item, row.Columns[0])
		printf(out, "  %-*s  %s\n", width, first, joinColumns(item, row.Columns[1:], "  "))
		if row.Detail != "" {
			writeDetail(out, item, row.Detail)
		}
	}
}

// writeDetail prints the text of one field under a row, each line indented by four spaces, so a comment's Markdown follows
// the line that names it. A field with no text prints nothing.
func writeDetail(out io.Writer, item contract.Record, field string) {
	value, _ := item.Get(field)
	text := strings.TrimRight(scalarText(value), "\n")
	if text == "" {
		return
	}
	for line := range strings.SplitSeq(text, "\n") {
		printf(out, "%s\n", strings.TrimRight("    "+line, " "))
	}
}

// countLine returns "1 collection" or "2 collections", in the noun's singular or plural.
func countLine(noun string, n int) string {
	if n == 1 {
		return "1 " + strings.TrimSuffix(noun, "s")
	}
	return strconv.Itoa(n) + " " + noun
}

// joinColumns returns the values of the named columns of one item, joined by sep.
func joinColumns(item contract.Record, columns []string, sep string) string {
	parts := make([]string, 0, len(columns))
	for _, c := range columns {
		parts = append(parts, columnValue(item, c))
	}
	return strings.Join(parts, sep)
}

// columnValue returns one field of an item as text. A missing or null field is empty.
func columnValue(item contract.Record, name string) string {
	v, _ := item.Get(name)
	return scalarText(v)
}

// writeFields prints the fields of an object, one "name: value" line each. A nested object is printed with its own
// field names after a dot. A field name is sanitized as a value is: some names are the server's own, such as the event
// types of a user's notification settings (finding M2). JSON output keeps the names as they are.
func writeFields(out io.Writer, prefix string, rec contract.Record) {
	for _, field := range rec.Fields() {
		name := sanitizeTerminal(field.Name)
		if nested, ok := field.Value.(contract.Record); ok {
			writeFields(out, prefix+name+".", nested)
			continue
		}
		printf(out, "%s%s: %s\n", prefix, name, scalarText(field.Value))
	}
}

// scalarText returns a scalar field value as text, with its terminal controls removed. nil is the empty text.
func scalarText(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return sanitizeTerminal(typed)
	case int:
		return strconv.Itoa(typed)
	case bool:
		return strconv.FormatBool(typed)
	}
	return sanitizeTerminal(fmt.Sprint(value))
}

// sanitizeTerminal replaces each terminal control in wiki text with U+FFFD, so a title or a body cannot set the
// terminal title, clear the screen, or move the cursor. A control is a C0 control, DEL, or a C1 control. A line feed and a
// tab stay, because a body keeps its lines and its indentation. JSON output does not use it: a JSON string escapes its
// controls already.
func sanitizeTerminal(str string) string {
	clean := true
	for _, r := range str {
		if isTerminalControl(r) {
			clean = false
			break
		}
	}
	if clean {
		return str
	}
	var builder strings.Builder
	builder.Grow(len(str))
	for _, r := range str {
		if isTerminalControl(r) {
			builder.WriteRune(utf8.RuneError)
			continue
		}
		builder.WriteRune(r)
	}
	return builder.String()
}

// isTerminalControl reports whether a rune would be acted on by a terminal and is not a line feed or a tab.
func isTerminalControl(r rune) bool {
	return r != '\n' && r != '\t' && unicode.IsControl(r)
}
