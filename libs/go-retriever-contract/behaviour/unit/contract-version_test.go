package unit_test

import contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"

// registerContractVersionSteps binds the sentences of the contract version.
func (w *world) registerContractVersionSteps(steps *binder) {
	steps.Given(`^the caller imports the contract library$`,
		func() { w.give("contract version", contract.ContractVersion) })
	steps.When(`^the caller reads the contract version$`, func() error {
		version, err := given[string](w, "contract version")
		if err != nil {
			return err
		}
		w.returns("version", version, nil, false)
		return nil
	})
	steps.Then(`^the version is "([^"]*)"$`, func(want string) error {
		version, err := returned[string](w, "version")
		if err != nil {
			return err
		}
		return isText("version", version, want)
	})
}
