package plugin

import (
	"time"

	"github.com/wahidyankf/super-agent/libs/go-retriever-plugin/internal/osfiles"
	"github.com/wahidyankf/super-agent/libs/go-retriever-plugin/internal/process"
)

// withDefaults returns the seams with production in every unset slot: the real disk, the real process start, and
// time.After. This file is the only one of the package that names an adapter or the real clock.
func (s Seams) withDefaults() Seams {
	if s.Files == nil {
		s.Files = osfiles.New()
	}
	if s.NewCommand == nil {
		s.NewCommand = func(path, dir string, env []string) Command { return process.New(path, dir, env) }
	}
	if s.Start == nil {
		newCommand := s.NewCommand
		s.Start = func(path, dir string, env []string) (Proc, error) {
			return startCommand(newCommand(path, dir, env))
		}
	}
	if s.After == nil {
		s.After = time.After
	}
	return s
}
