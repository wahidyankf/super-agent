package unit_test

import contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"

// registerEndpointSteps binds the sentences of the source endpoints.
func (w *world) registerEndpointSteps(steps *binder) {
	steps.When(`^the caller builds an endpoint from the address$`, func() error {
		address, err := given[string](w, "address")
		if err != nil {
			return err
		}
		endpoint, err := contract.NewEndpoint(address)
		w.returns("endpoint", endpoint, err, endpoint == (contract.Endpoint{}))
		return nil
	})
	steps.Then(`^the endpoint is accepted, its host is "([^"]*)", and its text is "([^"]*)"$`,
		func(host, text string) error {
			endpoint, err := returned[contract.Endpoint](w, "endpoint")
			if err != nil {
				return err
			}
			if err := isText("host", endpoint.Host(), host); err != nil {
				return err
			}
			return isText("endpoint text", endpoint.String(), text)
		})
}
