package unit_test

import (
	"fmt"
	"reflect"
	"strings"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// registerRealProcessSteps binds, through the doubles, the rules that a real plugin process must meet.
func (w *world) registerRealProcessSteps(bind *bddsuite.Binder) {
	bind.Given(`^a real plugin that prints its environment and a source with a credential and an identity$`,
		w.anEnvironmentPrintingPlugin)
	bind.When(`^the caller makes a call through the real plugin$`, w.call)
	bind.Then(`^the plugin sees only its own credential variable and its identity variable$`, w.receivesBothVariables)
	bind.Given(`^a real plugin that echoes its environment in its reply and on its error output$`, w.aPluginThatEchoes)
	bind.Then(`^the reply and the error output both read with the redaction marker$`, w.bothOutputsAreRedacted)
	bind.Given(`^a real plugin that never answers and a time limit that has run out$`, w.aSilentPlugin)
	bind.Then(`^the host kills the plugin$`, w.processIsKilled)
	bind.Then(`^the run exits with status 124$`, w.failsWithTheTimeoutAndStatus124)
	bind.Given(`^a real plugin whose bytes differ from the pinned digest$`, w.bytesThatDifferFromThePin)
	bind.Given(`^a real plugin that writes a frame over 1 MiB$`, w.aPluginThatFloodsItsOutput)
	bind.Given(`^a real plugin that exits with status 127 before it answers$`, w.aPluginThatExitsAtOnce)
	bind.Then(`^the run exits with status 2$`, w.carriesTheProtocolCode)
	bind.Given(`^a real fixture plugin that serves a source with collections$`, w.aFixturePluginThatServesCollections)
	bind.Then(`^the served collections map onto domain values$`, w.theServedCollectionsMap)
}

func (w *world) anEnvironmentPrintingPlugin() error {
	att, err := w.prepareCall("environment printing", okFrame(`{"env":[]}`))
	if err != nil {
		return err
	}
	att.cfg.IdentityEnv = "EXAMPLE_WIKI_EMAIL"
	att.cfg.IdentityValue = "name@example.test"
	return nil
}

func (w *world) aPluginThatEchoes() error {
	att, err := w.prepareCall("echo", okFrame(`{"env":["EXAMPLE_WIKI_API_KEY=`+sentinel+`"]}`))
	if err != nil {
		return err
	}
	att.cmd.stderr = strings.NewReader("EXAMPLE_WIKI_API_KEY=" + sentinel + "\n")
	return nil
}

func (w *world) bothOutputsAreRedacted() error {
	return w.succeeded(func(att *attempt) error {
		for _, output := range []string{string(att.reply.Result), att.reply.Stderr} {
			if err := redacted(output); err != nil {
				return err
			}
		}
		return nil
	})
}

func (w *world) aFixturePluginThatServesCollections() error {
	reply := `{"collections":[{"id":"c1","name":"One"}]}`
	_, err := w.prepareGateway("served collections", false, answering(okFrame(reply)))
	return err
}

func (w *world) theServedCollectionsMap() error {
	return w.succeeded(func(att *attempt) error {
		want := []contract.Collection{{ID: "c1", Name: "One"}}
		if !reflect.DeepEqual(att.collections, want) {
			return fmt.Errorf("collections = %+v, want %+v", att.collections, want)
		}
		return nil
	})
}
