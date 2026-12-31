package spec

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
	"strconv"

	"go.yaml.in/yaml/v3"
)

// tagRule is the rule of a node whose YAML tag the spec does not allow.
const tagRule = "uses a YAML tag that the spec does not allow"

// parseDocument reads the bytes of one spec as one YAML document of at most MaxBytes. It refuses an alias, an anchor, a
// repeated field name, a tag other than the plain forms of text, number, boolean, null, map, and list, a number that is
// not finite, a field name that is not text, and a root that is not a mapping. It returns the value as JSON-shaped Go
// values: maps, lists, strings, booleans, nil, and json.Number for each number. The findings name paths, never values.
func parseDocument(data []byte) (any, []Finding) {
	if len(data) > MaxBytes {
		return nil, []Finding{finding("", "is larger than 256 KiB")}
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, []Finding{finding("", "is empty")}
		}
		return nil, []Finding{finding("", "is not readable YAML")}
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, []Finding{finding("", "holds more than one YAML document")}
	}
	if len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, []Finding{finding("", "is not a mapping of fields")}
	}
	w := &walker{}
	value := w.node(doc.Content[0], "")
	return value, w.findings
}

// walker reads a YAML tree into Go values and records a finding for each node the spec does not allow.
type walker struct {
	findings []Finding
}

// refuse records a finding at a path.
func (w *walker) refuse(path, rule string) {
	w.findings = append(w.findings, finding(path, rule))
}

// node reads one node at a path. An alias is not followed, so a value is never copied from another place.
func (w *walker) node(node *yaml.Node, path string) any {
	if node.Anchor != "" {
		w.refuse(path, "uses an anchor, which the spec does not allow")
	}
	switch node.Kind {
	case yaml.AliasNode:
		w.refuse(path, "uses an alias, which the spec does not allow")
		return nil
	case yaml.DocumentNode:
		// A document node never sits inside a value, so it is refused below as no plain value.
	case yaml.MappingNode:
		return w.mapping(node, path)
	case yaml.SequenceNode:
		return w.sequence(node, path)
	case yaml.ScalarNode:
		return w.scalar(node, path)
	}
	w.refuse(path, "is not a plain value")
	return nil
}

// mappingPair is how many content nodes one field of a mapping takes: its name, then its value.
const mappingPair = 2

// mapping reads a mapping. A field name must be plain text, and it may appear only once.
func (w *walker) mapping(node *yaml.Node, path string) any {
	if node.Tag != "!!map" {
		w.refuse(path, tagRule)
	}
	fields := make(map[string]any, len(node.Content)/mappingPair)
	seen := make(map[string]bool, len(node.Content)/mappingPair)
	for i := 0; i+1 < len(node.Content); i += mappingPair {
		key, val := node.Content[i], node.Content[i+1]
		if key.Kind != yaml.ScalarNode || key.Tag != "!!str" || key.Anchor != "" {
			w.refuse(path, "has a field name that is not plain text")
			continue
		}
		child := path + "/" + safeName(key.Value)
		if seen[key.Value] {
			w.refuse(child, "repeats a field name")
		}
		seen[key.Value] = true
		fields[key.Value] = w.node(val, child)
	}
	return fields
}

// sequence reads a list, and each item takes its index in the path.
func (w *walker) sequence(n *yaml.Node, path string) any {
	if n.Tag != "!!seq" {
		w.refuse(path, tagRule)
	}
	list := make([]any, 0, len(n.Content))
	for i, item := range n.Content {
		list = append(list, w.node(item, path+"/"+strconv.Itoa(i)))
	}
	return list
}

// scalar reads a plain scalar. A number must parse and be finite, and it is kept as the json.Number of its value.
func (w *walker) scalar(node *yaml.Node, path string) any {
	switch node.Tag {
	case "!!str":
		return node.Value
	case "!!null":
		return nil
	case "!!bool":
		b, err := strconv.ParseBool(node.Value)
		if err != nil {
			w.refuse(path, "is not a plain boolean")
			return nil
		}
		return b
	case "!!int", "!!float":
		return w.number(node, path)
	}
	w.refuse(path, tagRule)
	return nil
}

// number reads a plain integer or float scalar, which scalar hands it by tag. It must parse and be finite, and it is
// kept as the json.Number of its value.
func (w *walker) number(node *yaml.Node, path string) any {
	if node.Tag == "!!int" {
		i, err := strconv.ParseInt(node.Value, 0, 64)
		if err != nil {
			w.refuse(path, "is not a plain integer")
			return nil
		}
		return json.Number(strconv.FormatInt(i, 10))
	}
	f, err := strconv.ParseFloat(node.Value, 64)
	if err != nil || math.IsInf(f, 0) || math.IsNaN(f) {
		w.refuse(path, "is not a finite number")
		return nil
	}
	return json.Number(strconv.FormatFloat(f, 'g', -1, 64))
}
