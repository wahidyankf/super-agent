package cli

import (
	"fmt"
	"io"
)

// printf writes formatted text to w and leaves the write error to the stream. Run wraps standard output and standard
// error in a pipeWatch, which records a write that met a closed reader and turns it into exit status 141, so a failed
// write is reported once, by the status, and a render step has nothing more to do with the error.
func printf(w io.Writer, format string, args ...any) {
	_, _ = fmt.Fprintf(w, format, args...) //nolint:errcheck // the pipeWatch that Run wraps w in records a failed write.
}

// writef writes to w and returns a failed write as it is. Run's pipe check and the failure report read that error, so a
// wrapper would add nothing they use.
func writef(w io.Writer, format string, args ...any) error {
	_, err := fmt.Fprintf(w, format, args...)
	return err //nolint:wrapcheck // a failed write goes back as it is; Run's pipe check reads it with errors.Is.
}
