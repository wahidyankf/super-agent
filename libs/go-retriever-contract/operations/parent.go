package operations

import (
	"strings"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// TopLevel is the value of a parent parameter that moves a document to the top of its collection. It marshals as JSON
// null, which Outline reads as no parent. It is a value of its own, not nil, so a bound value can be bound again.
type TopLevel struct{}

// MarshalJSON encodes the top of the collection as null.
func (TopLevel) MarshalJSON() ([]byte, error) {
	return []byte("null"), nil
}

// convertParentUUID returns a parent document ID: a canonical UUID, or TopLevel for the empty text.
func convertParentUUID(_ Param, value any) (any, error) {
	if top, ok := value.(TopLevel); ok {
		return top, nil
	}
	text, err := asText(value, contract.ErrInvalidUUID)
	if err != nil {
		return nil, err
	}
	if text == "" {
		return TopLevel{}, nil
	}
	if err := contract.ValidateUUID(text); err != nil {
		return nil, err
	}
	return text, nil
}

// convertDirection returns the sort direction Outline reads: ASC or DESC, from asc or desc in any letter case.
func convertDirection(_ Param, value any) (any, error) {
	text, err := asText(value, contract.ErrInvalidEnum)
	if err != nil {
		return nil, err
	}
	switch strings.ToLower(text) {
	case "asc":
		return "ASC", nil
	case "desc":
		return "DESC", nil
	}
	return nil, contract.ErrInvalidEnum
}
