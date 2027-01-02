package operations

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// resourceWordIndex is the position of the resource word in a command path: the word after the kind.
const resourceWordIndex = 1

// The refusals of ParseResources. Each error adds the valid words.
var (
	errEmptyResources  = errors.New("the value is empty")
	errEmptyResource   = errors.New("an entry is empty")
	errUnknownResource = errors.New("unknown resource")
)

// Resource returns the resource word of the row: the word after outline in its command path, such as documents for
// "outline documents get". It is the word a user names in the --tools flag of retriever mcp", tool count and context cost).
func (r Row) Resource() string {
	path := r.Path()
	if len(path) <= resourceWordIndex {
		return ""
	}
	return path[resourceWordIndex]
}

// Resources returns the distinct resource words of the Outline rows, sorted. Each word is read from a row, never written by
// hand, so a new group of Outline rows adds its word here. A resource with no tool is still listed. The Kiwi rows are left out, so a Kiwi word never joins the --tools flag of retriever mcp.
func Resources() []string {
	seen := map[string]bool{}
	var out []string
	for _, row := range builtinRows() {
		if k, ok := row.Kind(); !ok || k != contract.KindOutline {
			continue
		}
		if word := row.Resource(); word != "" && !seen[word] {
			seen[word] = true
			out = append(out, word)
		}
	}
	slices.Sort(out)
	return out
}

// ParseResources reads the value of the --tools flag: a comma-separated list of resource words, each one a word of
// Resources. An empty value, an empty entry, and a word the catalog does not hold are errors, and each error lists the
// valid words. A repeated word is kept once, in the order it first appears. Matching is exact: case and spaces count.
func ParseResources(raw string) ([]string, error) {
	valid := Resources()
	want := "want a comma-separated list of: " + strings.Join(valid, ", ")
	if raw == "" {
		return nil, fmt.Errorf("%w (%s)", errEmptyResources, want)
	}
	var out []string
	for word := range strings.SplitSeq(raw, ",") {
		if word == "" {
			return nil, fmt.Errorf("%w (%s)", errEmptyResource, want)
		}
		if !slices.Contains(valid, word) {
			return nil, fmt.Errorf("%w %q (%s)", errUnknownResource, word, want)
		}
		if !slices.Contains(out, word) {
			out = append(out, word)
		}
	}
	return out, nil
}
