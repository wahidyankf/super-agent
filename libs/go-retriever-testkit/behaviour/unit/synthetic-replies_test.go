package unit_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/synthetic"
)

// replyState is the embedded replies of the package, the files a scenario read, and the one it looked for.
type replyState struct {
	files fs.FS
	read  map[string][]byte
	found fs.FileInfo
}

// registerReplySteps binds the steps of the synthetic replies.
func (w *world) registerReplySteps(bind *bddsuite.Binder) {
	bind.Given(`^the synthetic replies of the package$`, func() { w.replies.files = synthetic.Replies() })
	bind.When(`^the caller reads the reply file of each method$`, w.readsEveryReply)
	bind.When(`^the caller looks for the reply of the method "([^"]*)"$`, w.looksForTheReply)
	bind.Then(`^every reply file holds one valid JSON value$`, w.everyReplyIsValidJSON)
	bind.Then(`^the reply file "([^"]*)" is found$`, w.theReplyFileIsFound)
}

func (w *world) readsEveryReply() error {
	entries, err := fs.ReadDir(w.replies.files, ".")
	if err != nil {
		return fmt.Errorf("read the reply files: %w", err)
	}
	if len(entries) == 0 {
		return errors.New("the package holds no reply files")
	}
	w.replies.read = map[string][]byte{}
	for _, entry := range entries {
		if path.Ext(entry.Name()) != ".json" {
			continue
		}
		data, err := fs.ReadFile(w.replies.files, entry.Name())
		if err != nil {
			return fmt.Errorf("read %s: %w", entry.Name(), err)
		}
		w.replies.read[entry.Name()] = data
	}
	return nil
}

func (w *world) looksForTheReply(method string) error {
	name := method + ".json"
	info, err := fs.Stat(w.replies.files, name)
	if err != nil {
		return fmt.Errorf("the reply file %s is not found: %w", name, err)
	}
	w.replies.found = info
	return nil
}

func (w *world) everyReplyIsValidJSON() error {
	if len(w.replies.read) == 0 {
		return errors.New("no reply file was read")
	}
	for name, data := range w.replies.read {
		if !json.Valid(data) {
			return fmt.Errorf("%s is not one valid JSON value", name)
		}
	}
	return nil
}

func (w *world) theReplyFileIsFound(name string) error {
	info := w.replies.found
	if info.Name() != name || info.IsDir() || !strings.HasSuffix(info.Name(), ".json") {
		return fmt.Errorf("%s is not the reply file %s", info.Name(), name)
	}
	return nil
}
