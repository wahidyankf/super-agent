package contract

import (
	"errors"
	"strings"
	"testing"
)

func TestNewAttachmentIDKeepsAValidUUID(t *testing.T) {
	t.Parallel()
	id, err := NewAttachmentID("a7a7a7a7-0000-4000-8000-000000000001")
	if err != nil || id.String() != "a7a7a7a7-0000-4000-8000-000000000001" {
		t.Fatalf("NewAttachmentID = %q, %v; want the same UUID and no error", id.String(), err)
	}
}

func TestNewAttachmentIDRefusesAnythingThatIsNotAUUID(t *testing.T) {
	t.Parallel()
	if _, err := NewAttachmentID("not-a-uuid"); !errors.Is(err, ErrInvalidAttachmentID) {
		t.Fatalf("error = %v; want ErrInvalidAttachmentID", err)
	}
}

func TestValidateContentTypeAcceptsOneTypeAndSubtype(t *testing.T) {
	t.Parallel()
	for _, raw := range []string{"text/plain", "application/octet-stream", "image/svg+xml"} {
		if err := ValidateContentType(raw); err != nil {
			t.Fatalf("ValidateContentType(%q) = %v; want nil", raw, err)
		}
	}
}

func TestValidateContentTypeRefusesParametersAndBadShapes(t *testing.T) {
	t.Parallel()
	long := "a/" + strings.Repeat("a", maxContentTypeLength)
	for _, raw := range []string{"text/plain; charset=utf-8", "plaintext", "", long} {
		if err := ValidateContentType(raw); !errors.Is(err, ErrInvalidContentType) {
			t.Fatalf("ValidateContentType(%q) = %v; want ErrInvalidContentType", raw, err)
		}
	}
}
