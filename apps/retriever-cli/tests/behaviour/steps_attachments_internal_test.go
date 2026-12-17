package behaviour

import (
	"fmt"
	"net/netip"
	"strconv"
	"strings"

	"github.com/cucumber/godog"
)

// registerAttachmentSteps registers the steps of the Outline attachment scenarios that no other step file covers.
func registerAttachmentSteps(ctx *godog.ScenarioContext, cur func() *world) {
	registerStorageSteps(ctx, cur)
	ctx.Step(`^the output folder "([^"]*)" already holds a file named "([^"]*)" of (\d+) bytes$`,
		func(folder, file, want string) error {
			n, err := strconv.Atoi(want)
			if err != nil {
				return fmt.Errorf("the byte count %q is not a number: %w", want, err)
			}
			return cur().seedFolder(folder, file, strings.Repeat("a", n))
		})
	ctx.Step(`^the stub Outline server answers "attachments\.create" with an upload address on a private network address$`,
		func() error {
			cur().outlineStub().SetAttachmentUploadHost(privateNetworkHost())
			return nil
		})
}

// privateNetworkHost returns an address of the private range, built at run time so that no address is written into the
// specs.
func privateNetworkHost() string {
	return netip.AddrFrom4([4]byte{10, 0, 0, 5}).String()
}
