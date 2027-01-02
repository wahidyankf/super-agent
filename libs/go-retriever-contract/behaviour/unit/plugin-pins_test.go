package unit_test

import (
	"fmt"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// registerPluginPinSteps binds the sentences of the plugin references.
func (w *world) registerPluginPinSteps(steps *binder) {
	steps.Given(`^the plugin path "([^"]*)" and the pin of 64 lower-case hex characters$`, func(path string) {
		w.give("plugin path", path)
		w.give("pin", validPluginPin)
	})
	steps.Given(`^the plugin path "([^"]*)" and the pin "([^"]*)"$`, func(path, pin string) {
		w.give("plugin path", path)
		w.give("pin", pin)
	})
	steps.When(`^the caller builds a plugin reference from the path and the pin$`, func() error {
		path, err := given[string](w, "plugin path")
		if err != nil {
			return err
		}
		pin, err := given[string](w, "pin")
		if err != nil {
			return err
		}
		ref, err := contract.NewPluginRef(path, pin)
		w.returns("plugin reference", ref, err, ref == (contract.PluginRef{}))
		return nil
	})
	steps.Then(`^the plugin reference is built, its path is "([^"]*)", and its pin is the same pin$`,
		func(path string) error {
			ref, err := returned[contract.PluginRef](w, "plugin reference")
			if err != nil {
				return err
			}
			pin, err := given[string](w, "pin")
			if err != nil {
				return err
			}
			if err := isText("path", ref.Path(), path); err != nil {
				return err
			}
			if got := ref.SHA256(); got != pin {
				return fmt.Errorf("pin = %q, want the same pin", got)
			}
			return nil
		})
}
