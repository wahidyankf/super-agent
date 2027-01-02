package unit_test

import (
	"fmt"
	"strings"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// registerRedactionSteps binds the steps about a secret in a reply or on the error output.
func (w *world) registerRedactionSteps(bind *bddsuite.Binder) {
	bind.Given(`^a plugin reply and error text that hold a secret several times$`, w.aReplyAndErrorTextHoldASecret)
	bind.Given(`^a plugin reply and an empty secret$`, w.aReplyAndAnEmptySecret)
	bind.When(`^the host redacts the text$`, w.call)
	bind.Then(`^each occurrence of the secret reads as the fixed redaction marker$`, w.eachOccurrenceReadsAsTheMarker)
	bind.Then(`^other text passes through unchanged$`, w.otherTextPassesThrough)
	bind.Then(`^the text is unchanged$`, w.theTextIsUnchanged)
}

func (w *world) aReplyAndErrorTextHoldASecret() error {
	result := `{"note":"` + sentinel + " and " + sentinel + `","other":"keep me"}`
	att, err := w.prepareCall("several occurrences", okFrame(result))
	if err != nil {
		return err
	}
	att.sentReply = result
	att.sentFailure = "error: " + sentinel + " failed twice with " + sentinel + "\n"
	att.cmd.stderr = strings.NewReader(att.sentFailure)
	return nil
}

func (w *world) aReplyAndAnEmptySecret() error {
	const body = `{"note":"unchanged text"}`
	att, err := w.prepareCall("empty secret", okFrame(body))
	if err != nil {
		return err
	}
	att.cfg.CredentialValue = ""
	att.sentReply = body
	return nil
}

func (w *world) eachOccurrenceReadsAsTheMarker() error {
	return w.succeeded(func(att *attempt) error {
		for _, pair := range [][2]string{{att.sentReply, string(att.reply.Result)}, {att.sentFailure, att.reply.Stderr}} {
			sent, got := pair[0], pair[1]
			want := strings.Count(sent, sentinel)
			if strings.Contains(got, sentinel) || want < 2 || strings.Count(got, "[REDACTED]") != want {
				return fmt.Errorf("output = %q, want each of the %d occurrences redacted", got, want)
			}
		}
		return nil
	})
}

// otherTextPassesThrough puts the secret back where each marker stands, which must give the text the plugin wrote.
func (w *world) otherTextPassesThrough() error {
	return w.succeeded(func(att *attempt) error {
		for _, pair := range [][2]string{{att.sentReply, string(att.reply.Result)}, {att.sentFailure, att.reply.Stderr}} {
			if restored := strings.ReplaceAll(pair[1], "[REDACTED]", sentinel); restored != pair[0] {
				return fmt.Errorf("output = %q, want only the secret changed in %q", pair[1], pair[0])
			}
		}
		return nil
	})
}

func (w *world) theTextIsUnchanged() error {
	return w.succeeded(func(att *attempt) error {
		if string(att.reply.Result) != att.sentReply {
			return fmt.Errorf("result = %s, want the text unchanged", att.reply.Result)
		}
		return nil
	})
}
