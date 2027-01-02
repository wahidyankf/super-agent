package unit_test

import (
	"bytes"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// commandState is the stub command that a Given prepared, and what its When got back.
type commandState struct {
	args []string
	// run runs the command to its end with the arguments and the streams.
	run func(args []string, stdout, stderr io.Writer) int
	// ports counts the ports the command opened, and written holds the files it wrote.
	ports   func() int
	written map[string][]byte
	// flag is the unknown flag that the Given passes, and failure is what a failing run must print.
	flag, failure string

	status         int
	stdout, stderr string
	// writtenFirst reports whether a file was written before the first byte was printed.
	writtenFirst bool
}

// orderedOutput is the standard output of a run. It notes whether a file was already written when the first byte was
// printed, which is the order the scenarios state.
type orderedOutput struct {
	written map[string][]byte
	printed bytes.Buffer
	first   bool
	seen    bool
}

func (o *orderedOutput) Write(p []byte) (int, error) {
	if !o.seen {
		o.seen = true
		o.first = len(o.written) > 0
	}
	return o.printed.Write(p)
}

// registerCommandSteps binds the steps that the three stub commands share.
func (w *world) registerCommandSteps(bind *bddsuite.Binder) {
	bind.When(`^the command runs$`, w.commandRuns)
	bind.When(`^the command starts$`, w.commandStarts)
	bind.Then(`^the command exits with status (\d+) and prints "(.*)" and listens on no port$`, w.refusesWith)
	bind.Then(`^the command exits with status (\d+) and prints an error that starts with "(.*)"$`, w.refusesStartingWith)
	bind.Then(`^the certificate file is written and the command prints "([^"]*)" followed by its URL$`, w.announcesAfterTheCertificate)
	bind.Then(`^the command writes the certificate file and prints "([^"]*)" followed by its loopback URL$`, w.announcesAfterTheCertificate)
}

// commandRuns runs the prepared command to its end, with both streams in memory.
func (w *world) commandRuns() {
	var out, errOut bytes.Buffer
	w.command.status = w.command.run(w.command.args, &out, &errOut)
	w.command.stdout, w.command.stderr = out.String(), errOut.String()
}

// commandStarts runs the prepared command, whose stop signal has already arrived, and notes the order of its output.
func (w *world) commandStarts() {
	out := &orderedOutput{written: w.command.written, printed: bytes.Buffer{}, first: false, seen: false}
	var errOut bytes.Buffer
	w.command.status = w.command.run(w.command.args, out, &errOut)
	w.command.stdout, w.command.stderr = out.printed.String(), errOut.String()
	w.command.writtenFirst = out.first
}

// exited checks the exit status of the command.
func (w *world) exited(status int) error {
	if w.command.status != status {
		return fmt.Errorf("status %d and stderr %q, want %d", w.command.status, w.command.stderr, status)
	}
	return nil
}

// printedNothingAndOpenedNoPort checks that the command refused before it listened.
func (w *world) printedNothingAndOpenedNoPort() error {
	if opened := w.command.ports(); w.command.stdout != "" || opened != 0 {
		return fmt.Errorf("the command printed %q and listened %d times, want no port", w.command.stdout, opened)
	}
	return nil
}

func (w *world) refusesWith(status int, message string) error {
	if w.command.status != status || !strings.Contains(w.command.stderr, message) {
		return fmt.Errorf("status %d and stderr %q, want %d with %q", w.command.status, w.command.stderr, status, message)
	}
	return w.printedNothingAndOpenedNoPort()
}

func (w *world) refusesStartingWith(status int, message string) error {
	if w.command.status != status || !strings.HasPrefix(w.command.stderr, message) {
		return fmt.Errorf("status %d and stderr %q, want %d with an error that starts with %q",
			w.command.status, w.command.stderr, status, message)
	}
	if opened := w.command.ports(); opened != 0 {
		return fmt.Errorf("the refused run still started the stub %d times", opened)
	}
	return nil
}

// announcesAfterTheCertificate checks a clean run that wrote the PEM certificate and then printed its address.
func (w *world) announcesAfterTheCertificate(prefix string) error {
	if err := w.exited(0); err != nil {
		return err
	}
	if want := prefix + " https://127.0.0.1:9443\n"; w.command.stdout != want {
		return fmt.Errorf("printed %q, want %q", w.command.stdout, want)
	}
	if !w.command.writtenFirst {
		return errors.New("the address was announced before the certificate file was written")
	}
	block, _ := pem.Decode(w.command.written["ca.pem"])
	if block == nil || block.Type != "CERTIFICATE" {
		return fmt.Errorf("the certificate file holds no PEM certificate: %q", w.command.written["ca.pem"])
	}
	return nil
}
