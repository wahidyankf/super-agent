package contract

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

// identitySentinel is a unique synthetic address. No output of any kind may contain it.
const identitySentinel = "sentinel-mail-4c1e@example.com"

// identityVariable is the variable name used in the identity fixtures.
const identityVariable = "EXAMPLE_JIRA_EMAIL"

type identityHolder struct {
	Mail Identity `json:"mail"`
}

// mustIdentity returns the identity that holds the sentinel address.
func mustIdentity(t *testing.T) Identity {
	t.Helper()
	id, err := NewIdentity(identityVariable, identitySentinel)
	if err != nil {
		t.Fatalf("NewIdentity: %v", err)
	}
	return id
}

func TestIdentityNeverShowsTheAddressThroughStandardFormatting(t *testing.T) {
	t.Parallel()

	identity := mustIdentity(t)
	tests := []struct {
		name   string
		render func() string
	}{
		{name: "String method", render: identity.String},
		{name: "GoString method", render: identity.GoString},
		{name: "%v verb", render: func() string { return fmt.Sprintf("%v", identity) }},
		{name: "%+v verb", render: func() string { return fmt.Sprintf("%+v", identity) }},
		{name: "%#v verb", render: func() string { return fmt.Sprintf("%#v", identity) }},
		{name: "%s verb", render: func() string { return fmt.Sprintf("%s", identity) }},
		{name: "%q verb", render: func() string { return fmt.Sprintf("%q", identity) }},
		{name: "%x verb", render: func() string { return fmt.Sprintf("%x", identity) }},
		{name: "pointer with %v", render: func() string { return fmt.Sprintf("%v", &identity) }},
		{name: "struct field with %+v", render: func() string { return fmt.Sprintf("%+v", identityHolder{Mail: identity}) }},
		{name: "struct field with %#v", render: func() string { return fmt.Sprintf("%#v", identityHolder{Mail: identity}) }},
		{name: "error text built with %v", render: func() string { return fmt.Errorf("auth: %v", identity).Error() }},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			out := testCase.render()
			if strings.Contains(out, identitySentinel) {
				t.Fatalf("address leaked through %s: %q", testCase.name, out)
			}
			if !strings.Contains(out, redactedText) {
				t.Fatalf("want %q through %s, got %q", redactedText, testCase.name, out)
			}
		})
	}
}

func TestIdentityNeverShowsTheAddressThroughJSONAndText(t *testing.T) {
	t.Parallel()

	identity := mustIdentity(t)
	jsonOut, err := json.Marshal(identity)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	holderOut, err := json.Marshal(identityHolder{Mail: identity})
	if err != nil {
		t.Fatalf("json.Marshal holder: %v", err)
	}
	text, err := identity.MarshalText()
	if err != nil {
		t.Fatalf("MarshalText: %v", err)
	}
	for name, out := range map[string]string{
		"json.Marshal":      string(jsonOut),
		"json holder field": string(holderOut),
		"MarshalText":       string(text),
	} {
		if strings.Contains(out, identitySentinel) {
			t.Fatalf("address leaked through %s: %q", name, out)
		}
	}
	if string(jsonOut) != `"`+redactedText+`"` {
		t.Fatalf("want the redacted JSON string, got %s", jsonOut)
	}
	if string(text) != redactedText {
		t.Fatalf("want the redacted text from MarshalText, got %q", text)
	}
}

func TestIdentityNeverShowsTheAddressThroughSlog(t *testing.T) {
	t.Parallel()

	id := mustIdentity(t)
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, nil))
	logger.Info("calling Jira", "mail", id, "holder", identityHolder{Mail: id})
	logger.Info("calling Jira again", slog.Any("mail", id))
	out := buf.String()
	if strings.Contains(out, identitySentinel) {
		t.Fatalf("address leaked through slog: %q", out)
	}
	if !strings.Contains(out, redactedText) {
		t.Fatalf("want the redacted text in the slog output, got %q", out)
	}
}

func TestIdentityRevealReturnsTheAddressOnly(t *testing.T) {
	t.Parallel()

	id := mustIdentity(t)
	if id.Reveal() != identitySentinel {
		t.Fatalf("Reveal = %q, want the stored address", id.Reveal())
	}
}

func TestNewIdentityRefusesEachBadValueWithoutEchoingIt(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		value string
	}{
		{name: "an empty value counts as missing", value: ""},
		{name: "no at sign", value: "ann.example.com"},
		{name: "a space", value: "ann @example.com"},
		{name: "a colon", value: "ann:x@example.com"},
		{name: "two at signs", value: "ann@@example.com"},
		{name: "no dot in the host", value: "ann@example"},
		{name: "a control character", value: "ann\x07@example.com"},
		{name: "longer than the address limit", value: strings.Repeat("a", MaxEmailLength) + "@example.com"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			id, err := NewIdentity(identityVariable, testCase.value)
			if err == nil {
				t.Fatalf("NewIdentity(%q) accepted the value", testCase.value)
			}
			if id.Reveal() != "" {
				t.Fatalf("a refused identity holds a value")
			}
			if strings.Contains(err.Error(), testCase.value) && testCase.value != "" {
				t.Fatalf("refusal text echoes the value: %q", err.Error())
			}
			if testCase.value == "" {
				assertMissingIdentity(t, err)
				return
			}
			assertInvalidIdentity(t, err)
		})
	}
}

// assertMissingIdentity checks that err is the MissingKeyError of the identity variable, with its text.
func assertMissingIdentity(t *testing.T, err error) {
	t.Helper()
	var missing MissingKeyError
	if !errors.As(err, &missing) || missing.Variable != identityVariable {
		t.Fatalf("want a MissingKeyError naming %s, got %v", identityVariable, err)
	}
	if err.Error() != identityVariable+" is not set" {
		t.Fatalf("missing text = %q", err.Error())
	}
}

// assertInvalidIdentity checks that err is the InvalidIdentityError of the identity variable, with its text.
func assertInvalidIdentity(t *testing.T, err error) {
	t.Helper()
	var invalid InvalidIdentityError
	if !errors.As(err, &invalid) || invalid.Variable != identityVariable {
		t.Fatalf("want an InvalidIdentityError naming %s, got %v", identityVariable, err)
	}
	if err.Error() != identityVariable+" is not a valid e-mail address" {
		t.Fatalf("invalid text = %q", err.Error())
	}
}

func TestNewIdentityAcceptsASyntacticallyValidAddress(t *testing.T) {
	t.Parallel()

	for _, ok := range []string{identitySentinel, "a.b+c@sub.example.co.id"} {
		if _, err := NewIdentity(identityVariable, ok); err != nil {
			t.Errorf("NewIdentity(%q) = %v, want nil", ok, err)
		}
	}
}

func TestZeroIdentityHoldsNoAddress(t *testing.T) {
	t.Parallel()

	var zero Identity
	if zero.Reveal() != "" {
		t.Fatalf("zero Identity Reveal = %q, want empty", zero.Reveal())
	}
}
