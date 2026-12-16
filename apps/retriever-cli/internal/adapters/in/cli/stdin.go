package cli

import (
	"bytes"
	"errors"
	"io"
	"unicode/utf8"
)

// stdinHelp is the note a text flag's help adds, so the help says that "-" reads the standard input. readLeaf adds it to
// the text flags of a write row only.
const stdinHelp = " (- reads standard input)"

// stdinMarker is the value of a text flag that reads the standard input of the run instead of a text.
const stdinMarker = "-"

// maxStdinBytes is the most standard input one text flag takes: 1 MiB. A larger input is refused.
const maxStdinBytes = 1 << 20

// The refusals of standard input. Each text names the rule only, and none names the text the input held.
var (
	errStdinTwice      = errors.New("only one text flag may read the standard input")
	errStdinTooLarge   = errors.New("the standard input is larger than 1 MiB")
	errStdinUnreadable = errors.New("the standard input cannot be read")
	errStdinNotText    = errors.New("the standard input is not UTF-8 text without NUL bytes")
)

// resolveStdin replaces the value "-" of the text flag of a write command with the standard input of the run. Only a text
// flag of a write row is in the list, so a read command never reads the input. The input is read once, up to
// maxStdinBytes, so only one text flag may name it. The input must be UTF-8 text with no NUL byte, and it is sent as it
// is: an input that is exactly "-" is refused by the catalog like any "-". A text flag with any other value reads nothing.
func resolveStdin(inv *invocation, leafNode *leaf) error {
	var readers []string
	for _, name := range leafNode.textFlags {
		if inv.values[name] == stdinMarker {
			readers = append(readers, name)
		}
	}
	if len(readers) == 0 {
		return nil
	}
	if len(readers) > 1 {
		return errStdinTwice
	}
	raw, err := io.ReadAll(io.LimitReader(inv.rt.stdin, maxStdinBytes+1))
	if err != nil {
		return errStdinUnreadable
	}
	if len(raw) > maxStdinBytes {
		return errStdinTooLarge
	}
	if bytes.IndexByte(raw, 0) >= 0 || !utf8.Valid(raw) {
		return errStdinNotText
	}
	inv.values[readers[0]] = string(raw)
	return nil
}
