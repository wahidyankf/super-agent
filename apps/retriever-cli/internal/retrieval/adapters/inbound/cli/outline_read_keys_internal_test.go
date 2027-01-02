package cli

import (
	"bytes"
	"strings"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/operations"
)

// hostileKey is a field name the server chose, such as an event type of a notification setting. It carries an ESC, a BEL,
// and a C1 control, which a terminal would act on if they were printed as they are.
const hostileKey = "documents.update\x1b]0;pwned\x07\u009b2J"

// TestWriteTextSanitizesFieldNamesLikeValues covers finding M2: the names of the fields are server-controlled in one
// place, the notification settings of a user, whose keys are the event types. Text mode prints each name, so a name
// loses its terminal controls the same way a value does. A nested name is checked too.
func TestWriteTextSanitizesFieldNamesLikeValues(t *testing.T) {
	t.Parallel()
	row, ok := operations.Lookup(contract.OpUsersNotificationsSubscribe)
	if !ok {
		t.Fatal("users.notificationsSubscribe is not in the catalog")
	}
	cases := map[string]contract.Record{
		"a top-level field name": contract.NewRecord(
			contract.Field{Name: "id", Value: "user-1"},
			contract.Field{Name: hostileKey, Value: "yes"},
		),
		"a nested field name": contract.NewRecord(
			contract.Field{Name: "id", Value: "user-1"},
			contract.Field{Name: "notificationSettings", Value: contract.NewRecord(
				contract.Field{Name: hostileKey, Value: true},
			)},
		),
	}
	for name, rec := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var buf bytes.Buffer
			writeText(&buf, row, rec)
			out := buf.String()
			if strings.Contains(out, "\x1b") || hasTerminalControl(out) {
				t.Fatalf("text output holds a terminal control in a field name: %q", out)
			}
			if !strings.Contains(out, "pwned") {
				t.Fatalf("the visible part of the field name was lost: %q", out)
			}
		})
	}
}
