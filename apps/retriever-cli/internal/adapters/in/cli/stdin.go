package cli

import (
	"errors"
	"fmt"
	"io"
)

// stdinHelp is the note a text flag's help adds, so the help says that "-" reads the standard input.
const stdinHelp = " (- reads standard input)"

// stdinMarker is the value of a text flag that reads the standard input of the run instead of a text.
const stdinMarker = "-"

// maxStdinBytes is the most standard input one text flag takes: 1 MiB. A larger input is refused.
const maxStdinBytes = 1 << 20

// The refusals of standard input. Each text names the rule only.
var (
	errStdinTwice      = errors.New("only one text flag may read the standard input")
	errStdinTooLarge   = errors.New("the standard input is larger than 1 MiB")
	errStdinUnreadable = errors.New("the standard input cannot be read")
)

// resolveStdin replaces the value "-" of the text flag of a write command with the standard input of the run. The input
// is read once, up to maxStdinBytes, so only one text flag may name it. A text flag with any other value reads nothing. The
// text the input holds is sent as it is, so an input that is exactly "-" is refused by the catalog like any "-".
func resolveStdin(inv *invocation, l *leaf) error {
	var readers []string
	for _, name := range l.textFlags {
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
		return fmt.Errorf("%w: %w", errStdinUnreadable, err)
	}
	if len(raw) > maxStdinBytes {
		return errStdinTooLarge
	}
	inv.values[readers[0]] = string(raw)
	return nil
}
