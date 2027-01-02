// This file turns an Atlassian Document Format (ADF) value into Markdown. ADF is a JSON tree that many people write, so it is
// hostile input: RenderADF is a pure function with no I/O. It renders known nodes by an explicit switch, escapes all text, keeps
// only web and mail links, never fetches media, and stops at fixed depth, node, and size limits. The engine serves it as the
// markdown-from-adf converter, a pure function of the reply. The Jira connector keeps its own copy until it retires.

package engine

import (
	"bytes"
	"encoding/json"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

const (
	// MaxTextBytes is the most bytes RenderADF returns, including the truncation marker.
	MaxTextBytes = 1 << 20
	// maxADFDepth is the deepest node that is rendered. The document node is at depth 1.
	maxADFDepth = 32
	// maxADFNodes is the most nodes that are visited in one document.
	maxADFNodes = 200000
	// maxHeadingLevel is the deepest Markdown heading.
	maxHeadingLevel = 6
	// headingShift moves every heading down two levels, because the issue document already has a title and a Description heading.
	headingShift = 2

	truncatedMarker   = "[truncated]"
	unsupportedMarker = "[unsupported content]"
	removedLinkMarker = "[link removed]"
	defaultMention    = "@unknown"
	noNameAttachment  = "file"
)

// languagePattern is the shape of a code block language that is kept. Any other language is dropped.
var languagePattern = regexp.MustCompile(`^[A-Za-z0-9+#_-]{1,32}$`)

// adfNode is one node of an ADF tree. Only the members that the renderer reads are named.
type adfNode struct {
	Type    string         `json:"type"`
	Text    string         `json:"text"`
	Attrs   map[string]any `json:"attrs"`
	Marks   []adfMark      `json:"marks"`
	Content []adfNode      `json:"content"`
}

// adfMark is one mark of a text node.
type adfMark struct {
	Type  string         `json:"type"`
	Attrs map[string]any `json:"attrs"`
}

// sink is a bounded output buffer. A write that does not fit is cut at a whole character, and a unit that does not fit is
// refused whole. Either way the sink is marked full. It also remembers whether the last byte written ends a line.
type sink struct {
	b     strings.Builder
	limit int
	full  bool
	last  byte
	wrote bool
}

// newSink returns an empty sink that holds at most limit bytes.
func newSink(limit int) *sink {
	return &sink{b: strings.Builder{}, limit: limit, full: false, last: 0, wrote: false}
}

// write appends s, cut at a whole character when it does not fit.
func (k *sink) write(text string) {
	if k.full || text == "" {
		return
	}
	if room := k.limit - k.b.Len(); len(text) > room {
		cut := room
		for cut > 0 && !utf8.RuneStart(text[cut]) {
			cut--
		}
		text = text[:cut]
		k.full = true
	}
	k.appendRaw(text)
}

// unit appends s only when all of it fits. Otherwise nothing is written and the sink is marked full.
func (k *sink) unit(text string) {
	if k.full || text == "" {
		return
	}
	if len(text) > k.limit-k.b.Len() {
		k.full = true
		return
	}
	k.appendRaw(text)
}

// appendRaw writes s and records its last byte.
func (k *sink) appendRaw(s string) {
	if s == "" {
		return
	}
	k.b.WriteString(s)
	k.last = s[len(s)-1]
	k.wrote = true
}

// lineStart reports whether the next byte written starts a line.
func (k *sink) lineStart() bool {
	return !k.wrote || k.last == '\n'
}

// renderer walks one ADF tree and writes Markdown into its current sink.
type renderer struct {
	out       *sink
	nodes     int
	truncated bool
}

// RenderADF returns the Markdown of one ADF value. A missing or null value, or a document with no text, returns "", and the
// caller writes its own placeholder. A plain JSON string is one escaped paragraph. Input that is not JSON, or not an object
// or string, returns contract.ErrUnexpectedResponse. Unknown nodes render their children, or the marker "[unsupported
// content]". A tree over the depth or node limit, or an output over MaxTextBytes, renders what fits and ends with
// "[truncated]". The result holds no control or bidirectional character.
func RenderADF(raw json.RawMessage) (string, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return "", nil
	}
	root, err := parseADF(trimmed)
	if err != nil {
		return "", err
	}
	const suffix = "\n\n" + truncatedMarker
	r := &renderer{out: newSink(MaxTextBytes - len(suffix)), nodes: 0, truncated: false}
	r.block(root, 1)
	body := strings.TrimRight(r.out.b.String(), "\n")
	if !r.truncated && !r.out.full {
		return stripControls(body), nil
	}
	if body == "" {
		return truncatedMarker, nil
	}
	return stripControls(body + suffix), nil
}

// parseADF decodes trimmed JSON as one ADF node. A JSON string becomes a document of one paragraph.
func parseADF(trimmed []byte) (adfNode, error) {
	if trimmed[0] == '"' {
		var text string
		if err := json.Unmarshal(trimmed, &text); err != nil {
			return adfNode{}, contract.ErrUnexpectedResponse
		}
		textNode := adfNode{Type: nodeText, Text: text, Attrs: nil, Marks: nil, Content: nil}
		paragraph := adfNode{Type: "paragraph", Text: "", Attrs: nil, Marks: nil, Content: []adfNode{textNode}}
		return adfNode{Type: nodeDoc, Text: "", Attrs: nil, Marks: nil, Content: []adfNode{paragraph}}, nil
	}
	if trimmed[0] != '{' {
		return adfNode{}, contract.ErrUnexpectedResponse
	}
	var root adfNode
	if err := json.Unmarshal(trimmed, &root); err != nil {
		return adfNode{}, contract.ErrUnexpectedResponse
	}
	return root, nil
}

// visit counts one node and reports whether it may be rendered. A node below the depth limit, past the node limit, or after
// the output is full is not rendered, and the result is marked truncated.
func (r *renderer) visit(depth int) bool {
	r.nodes++
	if depth > maxADFDepth || r.nodes > maxADFNodes || r.out.full {
		r.truncated = true
		return false
	}
	return true
}

// capture runs render into a child sink that holds at most the room left in the current sink, and returns its text.
func (r *renderer) capture(render func()) string {
	parent := r.out
	child := newSink(parent.limit - parent.b.Len())
	r.out = child
	render()
	r.out = parent
	if child.full {
		r.truncated = true
	}
	return child.b.String()
}

// blocks renders each node in order as a block.
func (r *renderer) blocks(nodes []adfNode, depth int) {
	for _, n := range nodes {
		r.block(n, depth)
	}
}

// block renders one node that stands on its own lines. Each block ends with a blank line.
func (r *renderer) block(node adfNode, depth int) {
	if !r.visit(depth) {
		return
	}
	if r.structureBlock(node, depth) || r.listBlock(node, depth) || r.leafBlock(node) {
		return
	}
	r.otherBlock(node, depth)
}

// structureBlock writes a node that holds other blocks or a line of text, and reports whether the node was one.
func (r *renderer) structureBlock(node adfNode, depth int) bool {
	switch node.Type {
	case nodeDoc, "panel", "mediaSingle", "mediaGroup", "listItem", "tableCell", "tableHeader":
		r.blocks(node.Content, depth+1)
	case "paragraph":
		r.inlines(node.Content, depth+1)
		r.out.write("\n\n")
	case "heading":
		r.out.write(strings.Repeat("#", headingLevel(node.Attrs)) + " ")
		r.inlines(node.Content, depth+1)
		r.out.write("\n\n")
	case "blockquote":
		body := r.capture(func() { r.blocks(node.Content, depth+1) })
		r.out.write(prefixLines(body, "> ", "> ") + "\n\n")
	case "expand", "nestedExpand":
		if title := attrString(node.Attrs, "title"); title != "" {
			r.out.write("**" + escapeFrom(title, false) + "**\n\n")
		}
		r.blocks(node.Content, depth+1)
	case "table":
		r.table(node.Content, depth+1)
	default:
		return false
	}
	return true
}

// listBlock writes a list node, and reports whether the node was one.
func (r *renderer) listBlock(node adfNode, depth int) bool {
	switch node.Type {
	case "bulletList":
		r.list(node.Content, depth+1, false, 0)
	case "orderedList":
		r.list(node.Content, depth+1, true, attrInt(node.Attrs, "order", 1))
	case "taskList":
		r.markedItems(node.Content, depth+1, taskMark)
	case "decisionList":
		r.markedItems(node.Content, depth+1, func(adfNode) string { return "- " })
	default:
		return false
	}
	return true
}

// leafBlock writes a block node that holds no other block, and reports whether the node was one.
func (r *renderer) leafBlock(node adfNode) bool {
	switch node.Type {
	case "codeBlock":
		r.codeBlock(node)
	case "rule":
		r.out.write("---\n\n")
	case "media":
		r.out.write(attachmentText(node.Attrs) + "\n\n")
	case "blockCard", "embedCard":
		r.out.write(cardText(node.Attrs) + "\n\n")
	default:
		return false
	}
	return true
}

// otherBlock writes a node that no block case names: an inline node on its own line, the marker of an unsupported
// node with no content, or the content of any other node.
func (r *renderer) otherBlock(node adfNode, depth int) {
	if isInlineType(node.Type) {
		r.inline(node, depth)
		if node.Type != nodeHardBreak {
			r.out.write("\n\n")
		}
		return
	}
	if len(node.Content) == 0 {
		r.out.write(unsupportedMarker + "\n\n")
		return
	}
	r.blocks(node.Content, depth+1)
}

// list renders the items of a bullet or ordered list. A nested list is indented under its item by prefixLines.
func (r *renderer) list(items []adfNode, depth int, ordered bool, start int) {
	for index, item := range items {
		if !r.visit(depth) {
			return
		}
		body := r.capture(func() { r.itemBody(item, depth+1) })
		first := "- "
		if ordered {
			first = strconv.Itoa(start+index) + ". "
		}
		if index > 0 {
			r.out.write("\n")
		}
		r.out.write(prefixLines(body, first, strings.Repeat(" ", len(first))))
	}
	r.out.write("\n\n")
}

// markedItems renders task or decision items, one line each, with the mark that mark returns for the item.
func (r *renderer) markedItems(items []adfNode, depth int, mark func(adfNode) string) {
	for index, item := range items {
		if !r.visit(depth) {
			return
		}
		body := r.capture(func() { r.inlines(item.Content, depth+1) })
		m := mark(item)
		if index > 0 {
			r.out.write("\n")
		}
		r.out.write(prefixLines(body, m, strings.Repeat(" ", len(m))))
	}
	r.out.write("\n\n")
}

// itemBody renders the content of one list item. A list item holds blocks; any other node renders as a block itself.
func (r *renderer) itemBody(item adfNode, depth int) {
	if item.Type == "listItem" {
		r.blocks(item.Content, depth)
		return
	}
	r.block(item, depth)
}

// taskMark returns the Markdown check box of a task item.
func taskMark(item adfNode) string {
	if attrString(item.Attrs, "state") == "DONE" {
		return "- [x] "
	}
	return "- [ ] "
}

// table renders the rows of a table. The first row is the header, and a separator row follows it.
func (r *renderer) table(rows []adfNode, depth int) {
	for index, row := range rows {
		if !r.visit(depth) {
			return
		}
		var cells []string
		for _, cell := range row.Content {
			text := r.capture(func() { r.blocks(cell.Content, depth+1) })
			cells = append(cells, flattenCell(text))
		}
		if len(cells) == 0 {
			continue
		}
		r.out.write("| " + strings.Join(cells, " | ") + " |\n")
		if index == 0 {
			r.out.write("|" + strings.Repeat(" --- |", len(cells)) + "\n")
		}
	}
	r.out.write("\n")
}

// flattenCell turns the Markdown of one cell into one line, with every run of white space as one space.
func flattenCell(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

// codeBlock writes a fenced code block whose fence is longer than any backtick run in its code. A block that does not fit is
// dropped whole, so no fence is left open.
func (r *renderer) codeBlock(node adfNode) {
	var code strings.Builder
	for _, c := range node.Content {
		if c.Type == nodeText {
			code.WriteString(c.Text)
		}
	}
	text := strings.TrimSuffix(stripControls(code.String()), "\n")
	fence := strings.Repeat("`", max(minFence, longestBacktickRun(text)+1))
	lang := attrString(node.Attrs, "language")
	if !languagePattern.MatchString(lang) {
		lang = ""
	}
	r.out.unit(fence + lang + "\n" + text + "\n" + fence + "\n\n")
}

// inlines renders each node of a line in order.
func (r *renderer) inlines(nodes []adfNode, depth int) {
	for _, n := range nodes {
		r.inline(n, depth)
	}
}

// inline renders one node within a line.
func (r *renderer) inline(node adfNode, depth int) {
	if !r.visit(depth) {
		return
	}
	if r.textInline(node) || r.attrInline(node) {
		return
	}
	if len(node.Content) == 0 {
		r.out.write(unsupportedMarker)
		return
	}
	r.inlines(node.Content, depth+1)
}

// textInline writes an inline node that reads as text, and reports whether the node was one.
func (r *renderer) textInline(node adfNode) bool {
	switch node.Type {
	case nodeText:
		r.text(node)
	case nodeHardBreak:
		r.out.write("\\\n")
	case nodeMention:
		r.out.write(mentionText(node.Attrs))
	case "emoji":
		r.out.write(emojiText(node.Attrs))
	default:
		return false
	}
	return true
}

// attrInline writes an inline node that is drawn from its attributes, and reports whether the node was one.
func (r *renderer) attrInline(node adfNode) bool {
	switch node.Type {
	case "status":
		r.out.write("[" + escapeFrom(attrString(node.Attrs, keyText), false) + "]")
	case "date":
		r.out.write(dateText(node.Attrs))
	case "inlineCard":
		r.out.write(cardText(node.Attrs))
	case "mediaInline":
		r.out.write(attachmentText(node.Attrs))
	default:
		return false
	}
	return true
}

// text writes one text node. A code mark makes the node a code span, and no other mark applies to it. Strong, emphasis,
// strike-through, and the first safe link wrap the escaped text. The wrapper parts are written as units, so a link never
// lacks its target when the output is cut.
func (r *renderer) text(node adfNode) {
	for _, m := range node.Marks {
		if m.Type == "code" {
			r.out.unit(codeSpan(stripControls(node.Text)))
			return
		}
	}
	var prefix, suffix string
	linked := false
	for _, mark := range node.Marks {
		switch mark.Type {
		case "strong":
			prefix += "**"
			suffix = "**" + suffix
		case "em":
			prefix += "*"
			suffix = "*" + suffix
		case "strike":
			prefix += "~~"
			suffix = "~~" + suffix
		case "link":
			href := attrString(mark.Attrs, "href")
			if !linked && safeURL(href) {
				linked = true
				prefix += "["
				suffix = "](<" + href + ">)" + suffix
			}
		}
	}
	r.out.unit(prefix)
	r.out.write(escapeFrom(node.Text, r.out.lineStart()))
	r.out.unit(suffix)
}

// codeSpan returns s as an inline code span. The fence is one backtick longer than any run inside s, and s is padded with a
// space when it starts or ends with a backtick.
func codeSpan(text string) string {
	text = strings.ReplaceAll(text, "\n", " ")
	fence := strings.Repeat("`", longestBacktickRun(text)+1)
	pad := ""
	if strings.HasPrefix(text, "`") || strings.HasSuffix(text, "`") {
		pad = " "
	}
	return fence + pad + text + pad + fence
}

// longestBacktickRun returns the length of the longest run of backticks in s.
func longestBacktickRun(s string) int {
	best, run := 0, 0
	for i := range len(s) {
		if s[i] == '`' {
			run++
			best = max(best, run)
		} else {
			run = 0
		}
	}
	return best
}

// prefixLines puts first before the first line of body and rest before each later line. An empty line gets rest without its
// trailing spaces, so a quote line reads ">" and a list line is empty.
func prefixLines(body, first, rest string) string {
	lines := strings.Split(strings.TrimRight(body, "\n"), "\n")
	var builder strings.Builder
	for i, line := range lines {
		if i > 0 {
			builder.WriteByte('\n')
		}
		prefix := rest
		if i == 0 {
			prefix = first
		}
		if line == "" {
			builder.WriteString(strings.TrimRight(prefix, " "))
		} else {
			builder.WriteString(prefix + line)
		}
	}
	return builder.String()
}

// isInlineType reports whether a node type is written within a line.
func isInlineType(t string) bool {
	switch t {
	case nodeText, nodeHardBreak, nodeMention, "emoji", "status", "date", "inlineCard", "mediaInline":
		return true
	}
	return false
}

// headingLevel returns the Markdown level of a heading after the shift, between 1 and maxHeadingLevel.
func headingLevel(attrs map[string]any) int {
	level := attrInt(attrs, "level", 1) + headingShift
	return min(max(level, 1), maxHeadingLevel)
}

// mentionText returns the escaped "@" text of a mention. The account ID is never read.
func mentionText(attrs map[string]any) string {
	text := attrString(attrs, keyText)
	if text == "" {
		text = defaultMention
	}
	if !strings.HasPrefix(text, "@") {
		text = "@" + text
	}
	return escapeFrom(text, false)
}

// emojiText returns the escaped text of an emoji, or its short name in colons when it has no text.
func emojiText(attrs map[string]any) string {
	if text := attrString(attrs, keyText); text != "" {
		return escapeFrom(text, false)
	}
	short := strings.Trim(attrString(attrs, "shortName"), ":")
	if short == "" {
		return unsupportedMarker
	}
	return escapeFrom(":"+short+":", false)
}

// dateText returns the UTC day of an epoch-millisecond timestamp, as YYYY-MM-DD.
func dateText(attrs map[string]any) string {
	ms, ok := epochMillis(attrs["timestamp"])
	if !ok {
		return unsupportedMarker
	}
	return time.UnixMilli(ms).UTC().Format("2006-01-02")
}

// epochMillis reads a timestamp that Atlassian sends as a string or a number.
func epochMillis(v any) (int64, bool) {
	switch typed := v.(type) {
	case string:
		n, err := strconv.ParseInt(typed, 10, 64)
		return n, err == nil
	case float64:
		if math.IsNaN(typed) || math.IsInf(typed, 0) || typed != math.Trunc(typed) {
			return 0, false
		}
		return int64(typed), true
	}
	return 0, false
}

// cardText returns a card as an autolink of its URL, or the removed-link marker when the URL is not a safe link.
func cardText(attrs map[string]any) string {
	href := attrString(attrs, "url")
	if !safeURL(href) {
		return removedLinkMarker
	}
	return "<" + href + ">"
}

// attachmentText names a media item by its alt text. No URL, ID, or token of the media is written.
func attachmentText(attrs map[string]any) string {
	name := attrString(attrs, "alt")
	if name == "" {
		name = noNameAttachment
	}
	return "[attachment: " + escapeFrom(name, false) + "]"
}

// attrString returns a string attribute, or "" when it is absent or not a string.
func attrString(attrs map[string]any, key string) string {
	text, isText := attrs[key].(string)
	if !isText {
		return ""
	}
	return text
}

// attrInt returns a numeric attribute as an int between 0 and 1<<30, or def when it is absent or not a number.
func attrInt(attrs map[string]any, key string, def int) int {
	f, ok := attrs[key].(float64)
	if !ok || math.IsNaN(f) {
		return def
	}
	return int(math.Min(math.Max(f, 0), maxAttrInt))
}

// adfConvert maps one reply value through the ADF converter: the value is re-encoded to JSON and rendered to Markdown.
// A missing or null value maps to null, like any other missing optional field. A value that is not an ADF document or
// string is an unexpected response. The Markdown is charged to the shared output budget, like any mapped text.
func adfConvert(raw any, budget *int) (any, error) {
	if raw == nil {
		return nil, nil //nolint:nilnil // a missing or null value maps to null, which is not an error
	}
	body, err := json.Marshal(raw)
	if err != nil {
		return nil, contract.ErrUnexpectedResponse
	}
	out, err := RenderADF(json.RawMessage(body))
	if err != nil {
		return nil, err
	}
	if len(out) > *budget {
		return nil, contract.ErrReplyTooLarge
	}
	*budget -= len(out)
	return out, nil
}

// maxLinkBytes is the longest URL that may be written as a link.
const maxLinkBytes = 2048

// The ADF node types and keys that the renderer and the editor text converter both name.
const (
	nodeDoc       = "doc"
	nodeText      = "text"
	nodeHardBreak = "hardBreak"
	nodeMention   = "mention"
	// keyText is the key of the text of a text node and of a status attribute.
	keyText = "text"
)

// minFence is the shortest code fence; a longer one is used when the code holds a run of backticks as long.
const minFence = 3

// maxAttrInt is the largest numeric attribute that attrInt returns.
const maxAttrInt = 1 << 30

// byteOrderMark is the zero-width no-break space, which stripControls drops.
const byteOrderMark = 0xfeff

// markdownPunctuation holds the marks that escapeFrom backslash-escapes wherever they appear. Each one can start Markdown
// structure, a link, an image, an HTML tag, an entity, a code span, a strike-through, or a table cell break.
const markdownPunctuation = "\\\\`*_[]<>#|~!&"

// stripControls removes the characters a reviewer cannot see, or that reorder what is read: C0 controls except newline and
// tab, DEL, C1 controls, zero-width characters, bidirectional controls, and the byte order mark.
func stripControls(text string) string {
	return strings.Map(func(char rune) rune {
		if strippedRune(char) {
			return -1
		}
		return char
	}, text)
}

// strippedRune reports whether stripControls drops a rune: a control character other than a line break or a tab, a
// zero-width or direction mark, or a byte order mark.
func strippedRune(char rune) bool {
	if char == '\n' || char == '\t' {
		return false
	}
	return isControlRune(char) || isFormatRune(char)
}

// isControlRune reports whether a rune is a C0 or C1 control character or DEL.
func isControlRune(char rune) bool {
	return char < 0x20 || char == 0x7f || (char >= 0x80 && char <= 0x9f)
}

// isFormatRune reports whether a rune is a zero-width mark, a direction mark or override, a direction isolate, or a
// byte order mark.
func isFormatRune(char rune) bool {
	return (char >= 0x200b && char <= 0x200f) || (char >= 0x202a && char <= 0x202e) ||
		(char >= 0x2066 && char <= 0x2069) || char == byteOrderMark
}

// escapeFrom returns s as Markdown text that holds no structure. It removes the hidden characters of stripControls, and it
// backslash-escapes the marks of markdownPunctuation. When lineStart is true, the text begins a line, so it escapes a "-",
// "+", or "=" that starts the line and the "." or ")" after a number, and it drops leading spaces and tabs so the line cannot
// open an indented code block. A line break is kept.
func escapeFrom(text string, lineStart bool) string {
	text = stripControls(text)
	var builder strings.Builder
	for index := 0; index < len(text); {
		index, lineStart = escapeAt(&builder, text, index, lineStart)
	}
	return builder.String()
}

// escapeAt writes the escaped form of the text at index. It returns the index after what it wrote, and whether the
// next byte starts a line.
func escapeAt(builder *strings.Builder, text string, index int, lineStart bool) (int, bool) {
	char := text[index]
	if char == '\n' {
		builder.WriteByte(char)
		return index + 1, true
	}
	if lineStart {
		if next, atStart, handled := escapeLineStart(builder, text, index); handled {
			return next, atStart
		}
	}
	if strings.IndexByte(markdownPunctuation, char) >= 0 {
		builder.WriteByte('\\')
		builder.WriteByte(char)
		return index + 1, false
	}
	_, size := utf8.DecodeRuneInString(text[index:])
	builder.WriteString(text[index : index+size])
	return index + size, false
}

// escapeLineStart handles a byte at the start of a line: it drops leading blanks, and escapes a list or heading marker
// and the dot or parenthesis after a leading number. It returns the next index, whether that index still starts a
// line, and whether it handled the byte.
func escapeLineStart(builder *strings.Builder, text string, index int) (int, bool, bool) {
	char := text[index]
	switch {
	case char == ' ' || char == '\t':
		return index + 1, true, true
	case char == '-' || char == '+' || char == '=':
		builder.WriteByte('\\')
		builder.WriteByte(char)
		return index + 1, false, true
	case isDigit(char):
		return escapeNumber(builder, text, index), false, true
	}
	return index, false, false
}

// escapeNumber writes the number that starts at index, escapes a dot or a parenthesis right after it, and returns the
// index after the number.
func escapeNumber(builder *strings.Builder, text string, index int) int {
	end := index
	for end < len(text) && isDigit(text[end]) {
		end++
	}
	builder.WriteString(text[index:end])
	if end < len(text) && (text[end] == '.' || text[end] == ')') {
		builder.WriteByte('\\')
	}
	return end
}

// isDigit reports whether c is an ASCII decimal digit.
func isDigit(c byte) bool {
	return c >= '0' && c <= '9'
}

// safeURL reports whether raw may be written as a link. It must be an http, https, or mailto URL of at most maxLinkBytes
// bytes, with no space, control, bidirectional, or zero-width character, and no "<" or ">". Retriever never fetches a link.
func safeURL(raw string) bool {
	if raw == "" || len(raw) > maxLinkBytes {
		return false
	}
	if !hasLinkScheme(strings.ToLower(raw)) {
		return false
	}
	return stripControls(raw) == raw && !hasUnsafeLinkRune(raw)
}

// hasLinkScheme reports whether a lower-case link starts with a scheme a link may use: http, https, or mailto.
func hasLinkScheme(lower string) bool {
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "mailto:")
}

// hasUnsafeLinkRune reports whether a link holds an angle bracket, a space, or a control character.
func hasUnsafeLinkRune(raw string) bool {
	for _, char := range raw {
		if char == '<' || char == '>' || unicode.IsSpace(char) || unicode.IsControl(char) {
			return true
		}
	}
	return false
}
