//go:build integration

package integration_test

import (
	"fmt"
	"reflect"
	"strings"
	"time"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// registerRealProcessSteps binds the rules that only a real child process can show.
func (w *world) registerRealProcessSteps(bind *bddsuite.Binder) {
	bind.Given(`^a real plugin that prints its environment and a source with a credential and an identity$`,
		w.anEnvironmentPrintingPlugin)
	bind.When(`^the caller makes a call through the real plugin$`, w.call)
	bind.Then(`^the plugin sees only its own credential variable and its identity variable$`, w.receivesBothVariables)
	bind.Given(`^a real plugin that echoes its environment in its reply and on its error output$`, w.aPluginThatEchoes)
	bind.Then(`^the reply and the error output both read with the redaction marker$`, w.bothOutputsAreRedacted)
	bind.Given(`^a real plugin that never answers and a time limit that has run out$`, w.aRealSilentPlugin)
	bind.Then(`^the host kills the plugin$`, w.processIsKilled)
	bind.Then(`^the run exits with status 124$`, w.failsWithTheTimeout)
	bind.Given(`^a real plugin whose bytes differ from the pinned digest$`, w.aRealPluginPinnedElsewhere)
	bind.Given(`^a real plugin that writes a frame over 1 MiB$`, w.aPluginThatFloodsItsOutput)
	bind.Given(`^a real plugin that exits with status 127 before it answers$`, w.aPluginThatExitsAtOnce)
	bind.Then(`^the run exits with status 2$`, w.carriesTheProtocolCode)
	bind.Given(`^a real fixture plugin that serves a source with collections$`, w.aFixturePluginThatServesCollections)
	bind.When(`^the caller lists the collections through the gateway$`, w.call)
	bind.Then(`^the served collections map onto domain values$`, w.theServedCollectionsMap)
}

// anEnvironmentPrintingPlugin also gives the caller another variable, which must not reach the plugin.
func (w *world) anEnvironmentPrintingPlugin() error {
	if err := w.setenv("PARENT_SECRET_API_KEY", "parent-secret-3d0f"); err != nil {
		return err
	}
	return w.anIdentityAndACredential()
}

func (w *world) aPluginThatEchoes() error {
	_, err := w.prepareHelper("echo", "env")
	return err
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

// aRealSilentPlugin has a limit of half a second, which must cover the start of a real shell.
func (w *world) aRealSilentPlugin() error {
	att, err := w.sleeper("silent shell")
	if err != nil {
		return err
	}
	att.cfg.Timeout = 500 * time.Millisecond
	pidFile := att.pidFile
	att.killed = func() error {
		if att.elapsed > 30*time.Second {
			return fmt.Errorf("the call took %s: the plugin was not killed at the limit", att.elapsed)
		}
		return isGone(pidFile)
	}
	return nil
}

func (w *world) aRealPluginPinnedElsewhere() error { return w.pinnedElsewhere(strings.Repeat("f", 64)) }

func (w *world) aFixturePluginThatServesCollections() error {
	_, err := w.prepareGatewayAt("served collections", helperPath, false, &fixedCredentials{})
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
