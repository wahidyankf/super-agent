package behaviour

import (
	"errors"
	"fmt"
	"maps"
	"strings"

	"github.com/cucumber/godog"
	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"

	oshost "github.com/wahidyankf/super-agent/apps/retriever-cli/internal/retrieval/adapters/outbound/host"
)

// seamState is what the test seam steps of one scenario share: the variables the scenario sets, the CA reads that the
// startup check makes, and the outcome of each check.
type seamState struct {
	env         map[string]string
	reads       int
	results     []oshost.SeamResult
	kiwi        oshost.SeamResult
	kiwiChecked bool
	// refusal is the text that the checked seam refused with. It is empty when the seam was accepted.
	refusal string
}

// lookup reads one variable of the scenario's environment.
func (s *seamState) lookup(name string) string {
	return s.env[name]
}

// readFile stands in for the CA file read. It counts the reads, and it answers every path with a missing-file fault, which
// names the path, so a step can prove the refusal does not show it.
func (s *seamState) readFile(path string) ([]byte, error) {
	s.reads++
	return nil, fmt.Errorf("open %s: no such file or directory", path)
}

// seamSettingEnv maps each bad setting of the scenario outline to the variables it sets. Every one is a Kiwi setting.
//
//nolint:gochecknoglobals // a read-only fixture table the steps share; nothing assigns it after package load.
var seamSettingEnv = map[string]map[string]string{
	"a CA file without a base address":                              {"RETRIEVER_KIWI_TEST_CA_FILE": "/ca.pem"},
	"a timeout without a base address":                              {"RETRIEVER_KIWI_TEST_TIMEOUT": "1s"},
	"a base address that does not parse":                            {"RETRIEVER_KIWI_TEST_BASE_URL": "https://[::1", "RETRIEVER_KIWI_TEST_CA_FILE": "/ca.pem"},
	"a plain HTTP base address":                                     {"RETRIEVER_KIWI_TEST_BASE_URL": "http://127.0.0.1:9443", "RETRIEVER_KIWI_TEST_CA_FILE": "/ca.pem"},
	"a base address with user information":                          {"RETRIEVER_KIWI_TEST_BASE_URL": "https://user@127.0.0.1:9443", "RETRIEVER_KIWI_TEST_CA_FILE": "/ca.pem"},
	"a base address that is a host name and not a loopback address": {"RETRIEVER_KIWI_TEST_BASE_URL": "https://example.test:9443", "RETRIEVER_KIWI_TEST_CA_FILE": "/ca.pem"},
	"a base address with no CA file":                                {"RETRIEVER_KIWI_TEST_BASE_URL": "https://127.0.0.1:9443"},
	"a timeout that is not a duration":                              {"RETRIEVER_KIWI_TEST_BASE_URL": "https://127.0.0.1:9443", "RETRIEVER_KIWI_TEST_CA_FILE": "/ca.pem", "RETRIEVER_KIWI_TEST_TIMEOUT": "1x"},
	"a timeout of zero":                                             {"RETRIEVER_KIWI_TEST_BASE_URL": "https://127.0.0.1:9443", "RETRIEVER_KIWI_TEST_CA_FILE": "/ca.pem", "RETRIEVER_KIWI_TEST_TIMEOUT": "0s"},
}

// registerSeamSteps binds the test seam steps to the running scenario's world.
func registerSeamSteps(ctx *godog.ScenarioContext, cur func() *world) {
	registerSeamSetupSteps(ctx, cur)
	registerSeamCheckSteps(ctx, cur)
	registerSeamAssertSteps(ctx, cur)
}

// registerSeamSetupSteps sets the environment that a scenario starts from.
func registerSeamSetupSteps(ctx *godog.ScenarioContext, cur func() *world) {
	ctx.Step(`^an environment with no seam variable set$`, func() error {
		cur().seamSteps = seamState{env: map[string]string{}}
		return nil
	})
	ctx.Step(`^an environment that sets the Outline seam variables and no Kiwi seam variable$`, func() error {
		cur().seamSteps = seamState{env: map[string]string{
			"RETRIEVER_OUTLINE_TEST_BASE_URL": "https://127.0.0.1:9443", "RETRIEVER_OUTLINE_TEST_CA_FILE": "/ca.pem",
		}}
		return nil
	})
	ctx.Step(`^a seam setting that is (.+)$`, func(setting string) error {
		env, ok := seamSettingEnv[setting]
		if !ok {
			return fmt.Errorf("the scenario names no seam setting %q", setting)
		}
		cur().seamSteps = seamState{env: env}
		return nil
	})
	ctx.Step(`^a Kiwi seam whose CA file variable names a file that does not exist$`, func() error {
		cur().seamSteps = seamState{env: map[string]string{
			"RETRIEVER_KIWI_TEST_BASE_URL": "https://127.0.0.1:9443", "RETRIEVER_KIWI_TEST_CA_FILE": "/missing/ca.pem",
		}}
		return nil
	})
}

// registerSeamCheckSteps runs the startup read, or one seam's check, against the scenario's environment.
func registerSeamCheckSteps(ctx *godog.ScenarioContext, cur func() *world) {
	ctx.Step(`^the startup read checks the test seams$`, func() error {
		s := &cur().seamSteps
		s.results = oshost.EnvironmentWith(s.lookup, s.readFile).Seams()
		return nil
	})
	ctx.Step(`^the startup read checks the Kiwi seam$`, func() error {
		if w := cur(); w.level == levelE2E {
			return w.startBinaryWithSeam()
		}
		s := &cur().seamSteps
		s.kiwi = oshost.CheckSeam(contract.KindKiwi, s.lookup, s.readFile)
		s.kiwiChecked = true
		if s.kiwi.Err != nil {
			s.refusal = s.kiwi.Err.Error()
		}
		return nil
	})
}

// registerSeamAssertSteps checks the outcome that a scenario states.
func registerSeamAssertSteps(ctx *godog.ScenarioContext, cur func() *world) {
	registerSeamOffSteps(ctx, cur)
	registerSeamErrorSteps(ctx, cur)
}

// registerSeamOffSteps checks that seams are off and that no CA file is read.
func registerSeamOffSteps(ctx *godog.ScenarioContext, cur func() *world) {
	ctx.Step(`^every test seam is off$`, func() error {
		s := &cur().seamSteps
		if len(s.results) != 3 {
			return fmt.Errorf("the startup read checked %d seams, want all 3", len(s.results))
		}
		for _, res := range s.results {
			if res.Err != nil || res.Settings.Enabled {
				return fmt.Errorf("the %s seam is on or refused: %w", res.Kind, res.Err)
			}
		}
		return nil
	})
	ctx.Step(`^the Kiwi seam is off$`, func() error {
		s := &cur().seamSteps
		if !s.kiwiChecked || s.kiwi.Err != nil || s.kiwi.Settings.Enabled {
			return fmt.Errorf("the Kiwi seam is on, refused, or unchecked: %w", s.kiwi.Err)
		}
		return nil
	})
	ctx.Step(`^no CA file is read$`, func() error {
		if s := cur().seamSteps; s.reads != 0 {
			return fmt.Errorf("%d CA files were read, want none", s.reads)
		}
		return nil
	})
}

// registerSeamErrorSteps checks which refusals a startup read gives, and that a message names no path.
func registerSeamErrorSteps(ctx *godog.ScenarioContext, cur func() *world) {
	ctx.Step(`^no error is returned$`, func() error {
		for _, res := range cur().seamSteps.results {
			if res.Err != nil {
				return fmt.Errorf("the %s seam was refused: %w", res.Kind, res.Err)
			}
		}
		return nil
	})
	ctx.Step(`^the startup read refuses with an error that names a seam variable$`, func() error {
		results := cur().seamSteps.results
		if len(results) == 0 || results[len(results)-1].Err == nil {
			return errors.New("the startup read accepted the setting")
		}
		if msg := results[len(results)-1].Err.Error(); !strings.Contains(msg, "RETRIEVER_KIWI_TEST_") {
			return fmt.Errorf("the refusal %q names no seam variable", msg)
		}
		return nil
	})
	ctx.Step(`^the message names the CA file variable$`, func() error {
		message, err := cur().refusalMessage()
		if err != nil {
			return err
		}
		if !strings.Contains(message, "RETRIEVER_KIWI_TEST_CA_FILE") {
			return fmt.Errorf("the message %q does not name the CA file variable", message)
		}
		return nil
	})
	ctx.Step(`^the message does not show the path of the file$`, func() error {
		message, err := cur().refusalMessage()
		if err != nil {
			return err
		}
		if path := cur().seamSteps.env["RETRIEVER_KIWI_TEST_CA_FILE"]; strings.Contains(message, path) {
			return fmt.Errorf("the message %q shows the CA file path", message)
		}
		return nil
	})
}

// refusalMessage returns the text of the refusal. At the end-to-end level it is what the built binary printed on its
// standard error, so the step fails when no command ran.
func (w *world) refusalMessage() (string, error) {
	if w.level != levelE2E {
		return w.seamSteps.refusal, nil
	}
	last, err := w.lastRun()
	if err != nil {
		return "", err
	}
	return last.stderr, nil
}

// startBinaryWithSeam starts the built binary with the seam variables of the scenario, on the real disk. The binary makes
// its startup read before it runs any command, so the command fails with the refusal of the read.
func (w *world) startBinaryWithSeam() error {
	maps.Copy(w.env, w.seamSteps.env)
	if err := w.execute([]string{"sources", "list"}); err != nil {
		return err
	}
	if w.last.exit != 2 {
		return fmt.Errorf("the binary exited %d with %q on its standard error, want 2 from the startup read", w.last.exit, w.last.stderr)
	}
	return nil
}
