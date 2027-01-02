package outline

import (
	"errors"
	"fmt"
	"strings"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/outlinestub"
)

// errCollectionFlag starts the error of a -collection value that is not id=name.
var errCollectionFlag = errors.New("-collection wants id=name")

// collectionFlag collects repeated -collection id=name flags in listing order.
type collectionFlag []outlinestub.Collection

// String implements flag.Value.
func (c *collectionFlag) String() string { return fmt.Sprint(*c) }

// Set implements flag.Value. The value splits at its first "=", so a name may hold "=". Both parts must be non-empty.
func (c *collectionFlag) Set(value string) error {
	id, name, found := strings.Cut(value, "=")
	if !found || id == "" || name == "" {
		return fmt.Errorf("%w, got %q", errCollectionFlag, value)
	}
	*c = append(*c, outlinestub.Collection{ID: id, Name: name})
	return nil
}
