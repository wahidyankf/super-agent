package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// maxValuesBytes is the largest values file that --values reads: 1 MiB. A larger file is refused before it is parsed.
const maxValuesBytes = 1 << 20

// argsKey is the values key that holds the positional arguments of a command, as a list of text.
const argsKey = "args"

// isReservedValueKey reports whether a values file may not set key. The global options and the help stay on the command
// line, and so does the confirmation of a destructive command, so a file cannot confirm a change for the person who runs it.
func isReservedValueKey(key string) bool {
	switch key {
	case "dry-run", "output", "env-file", "catalog", "values", "confirm", "help":
		return true
	}
	return false
}

// The refusals of a values file. Each text names the rule, and none names a value the file held.
var (
	errValuesUnreadable = errors.New("the values file cannot be read")
	errValuesTooLarge   = errors.New("the values file is larger than 1 MiB")
	errValuesNotObject  = errors.New("the values file must hold one JSON object")
	errValuesReserved   = errors.New("the values file cannot set a reserved key; give it on the command line")
	errValuesUnknownKey = errors.New("the values file has an unknown key")
	errValuesConflict   = errors.New("a flag is given both on the command line and in the values file")
	errValuesValue      = errors.New("a value in the values file does not fit its flag")
)

// applyValuesFile reads the values file at path and sets the flags and the positional arguments of inv from it. read is
// the injected file reader of the run.
func applyValuesFile(read func(string) ([]byte, error), path string, l *leaf, inv *invocation) error {
	obj, err := readValues(read, path)
	if err != nil {
		return err
	}
	return applyValues(obj, l, inv)
}

// readValues reads one values file and returns its JSON object. The file is read whole, and a file over maxValuesBytes is
// refused before it is parsed. The object holds numbers as their text, so a number reaches its flag as it was written.
func readValues(read func(string) ([]byte, error), path string) (map[string]any, error) {
	if read == nil {
		return nil, fmt.Errorf("%w: no file reader", errValuesUnreadable)
	}
	raw, err := read(path)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errValuesUnreadable, err)
	}
	if len(raw) > maxValuesBytes {
		return nil, errValuesTooLarge
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var doc any
	if err := dec.Decode(&doc); err != nil {
		return nil, errValuesNotObject
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errValuesNotObject
	}
	obj, ok := doc.(map[string]any)
	if !ok {
		return nil, errValuesNotObject
	}
	return obj, nil
}

// applyValues sets the flags and the positional arguments of inv from obj, in key order. A key is a flag name without its
// dashes, such as collection-id, or args for the positional arguments. A key that is reserved, unknown, or given on the
// command line too is refused, and so is a value that the flag cannot take.
func applyValues(obj map[string]any, leafNode *leaf, inv *invocation) error {
	for _, key := range slices.Sorted(maps.Keys(obj)) {
		value := obj[key]
		if isReservedValueKey(key) {
			return fmt.Errorf("%w: %s", errValuesReserved, key)
		}
		if key == argsKey {
			if err := applyArgs(value, inv); err != nil {
				return err
			}
			continue
		}
		flg := leafNode.flagNamed("--" + key)
		if flg == nil {
			return fmt.Errorf("%w: %s", errValuesUnknownKey, key)
		}
		if _, given := inv.values[flg.name]; given || inv.switches[flg.name] {
			return fmt.Errorf("%w: %s", errValuesConflict, flg.name)
		}
		if err := applyFlagValue(flg, value, inv); err != nil {
			return fmt.Errorf("%w: %s", err, flg.name)
		}
	}
	return nil
}

// applyFlagValue sets one flag from its JSON value. A switch takes true only, and a valued flag takes a text, a number, a
// bool, or, for a list flag, a list of those, joined with commas.
func applyFlagValue(flg *flag, value any, inv *invocation) error {
	if flg.meta == "" {
		if on, ok := value.(bool); !ok || !on {
			return errValuesValue
		}
		inv.switches[flg.name] = true
		return nil
	}
	text, err := scalarsText(value, strings.Contains(flg.meta, ",..."))
	if err != nil {
		return err
	}
	inv.values[flg.name] = text
	return nil
}

// applyArgs sets the positional arguments from the args key. The command line may not give any too.
func applyArgs(value any, inv *invocation) error {
	items, ok := value.([]any)
	if !ok {
		return errValuesValue
	}
	if len(inv.positional) > 0 {
		return fmt.Errorf("%w: args", errValuesConflict)
	}
	for _, item := range items {
		text, ok := item.(string)
		if !ok {
			return fmt.Errorf("%w: args", errValuesValue)
		}
		inv.positional = append(inv.positional, text)
	}
	return nil
}

// scalarsText returns the text of a JSON scalar, or of a list of scalars when the flag takes a list.
func scalarsText(value any, list bool) (string, error) {
	switch typed := value.(type) {
	case string:
		return typed, nil
	case json.Number:
		return typed.String(), nil
	case bool:
		return strconv.FormatBool(typed), nil
	case []any:
		if !list {
			return "", errValuesValue
		}
		parts := make([]string, 0, len(typed))
		for _, item := range typed {
			text, err := scalarsText(item, false)
			if err != nil {
				return "", err
			}
			parts = append(parts, text)
		}
		return strings.Join(parts, ","), nil
	}
	return "", errValuesValue
}

// prepareInvocation completes the arguments of inv in order: the values file, then the standard input of the text flags,
// then the arity check, so a file may supply an argument the command line leaves out.
func prepareInvocation(inv *invocation, leafNode *leaf, valuesPath string, read func(string) ([]byte, error)) error {
	if valuesPath != "" {
		if err := applyValuesFile(read, valuesPath, leafNode, inv); err != nil {
			return err
		}
	}
	if err := resolveStdin(inv, leafNode); err != nil {
		return err
	}
	return leafNode.checkArity(inv)
}
