package cli

import (
	"io"
	"slices"
	"strings"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// describeNode is the describe command, which prints the command tree of the run.
func describeNode() *command {
	return &command{
		name:    "describe",
		summary: "print the command tree: each command's flags, arguments, effect, and whether it writes; writes means it changes the source, so export, which writes local files, reports false",
		leaf:    &leaf{usage: "retriever describe", run: runDescribe},
	}
}

// describeNoEffect is the effect of a command that has no catalog row, such as a local command.
const describeNoEffect = "none"

// describeDocument is the JSON document of the describe command: its schema version, then each command of the tree.
type describeDocument struct {
	SchemaVersion int               `json:"schemaVersion"`
	Commands      []describeCommand `json:"commands"`
}

// describeCommand is one leaf command of the tree: its path, its summary, its catalog effect, whether it writes, its
// positional arguments, and its flags.
type describeCommand struct {
	Path       string         `json:"path"`
	Summary    string         `json:"summary"`
	Effect     string         `json:"effect"`
	Writes     bool           `json:"writes"`
	Positional []string       `json:"positional"`
	Flags      []describeFlag `json:"flags"`
}

// describeFlag is one long option of a command. Required is true when the command cannot run without it.
type describeFlag struct {
	Name     string `json:"name"`
	Meta     string `json:"meta"`
	Help     string `json:"help"`
	Required bool   `json:"required"`
}

// runDescribe prints the command tree: one JSON document with the schema version in JSON mode, or one block of text per
// command. The tree is the one the run dispatched through, so a spec kind's commands are described too.
func runDescribe(inv *invocation) error {
	entries := describeTree(inv.rt.tree)
	if inv.rt.format == contract.FormatJSON {
		return writeJSON(inv.rt.stdout, describeDocument{SchemaVersion: schemaVersion, Commands: entries})
	}
	for _, entry := range entries {
		writeDescribeText(inv.rt.stdout, entry)
	}
	return nil
}

// describeTree returns every leaf command of the tree, in tree order, with the path of its words after the tool name.
func describeTree(root *command) []describeCommand {
	var out []describeCommand
	var visit func(c *command, path []string)
	visit = func(c *command, path []string) {
		if c.leaf != nil {
			out = append(out, describeOf(strings.Join(path, " "), c))
		}
		for _, child := range c.children {
			visit(child, append(slices.Clone(path), child.name))
		}
	}
	if root != nil {
		for _, child := range root.children {
			visit(child, []string{child.name})
		}
	}
	return out
}

// describeOf returns the entry of one leaf command. Its effect is the catalog effect of its row, or none for a command
// with no row.
func describeOf(path string, cmd *command) describeCommand {
	leafNode := cmd.leaf
	effect := leafNode.effect
	if effect == "" {
		effect = describeNoEffect
	}
	entry := describeCommand{
		Path:       path,
		Summary:    cmd.summary,
		Effect:     effect,
		Writes:     leafNode.write,
		Positional: append([]string{}, leafNode.positional...),
		Flags:      []describeFlag{},
	}
	for _, fl := range leafNode.flags {
		entry.Flags = append(entry.Flags, describeFlag{
			Name:     fl.name,
			Meta:     fl.meta,
			Help:     fl.help,
			Required: slices.Contains(leafNode.required, fl.name),
		})
	}
	return entry
}

// writeDescribeText prints one command as text: its path, its summary, its effect, whether it writes, its arguments, and
// its flags, each flag with its placeholder and its help.
func writeDescribeText(out io.Writer, entry describeCommand) {
	printf(out, "%s\n", entry.Path)
	printf(out, "  %s\n", entry.Summary)
	printf(out, "  effect: %s\n", entry.Effect)
	printf(out, "  writes: %t\n", entry.Writes)
	if len(entry.Positional) > 0 {
		printf(out, "  arguments: %s\n", strings.Join(entry.Positional, " "))
	}
	for _, flagEntry := range entry.Flags {
		label := flagEntry.Name
		if flagEntry.Meta != "" {
			label += " " + flagEntry.Meta
		}
		required := ""
		if flagEntry.Required {
			required = " (required)"
		}
		printf(out, "  %s  %s%s\n", label, flagEntry.Help, required)
	}
	printf(out, "\n")
}
