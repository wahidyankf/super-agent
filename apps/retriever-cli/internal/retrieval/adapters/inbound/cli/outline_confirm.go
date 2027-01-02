package cli

import (
	"errors"
	"fmt"

	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/operations"
)

// confirmName is the option that a destructive command takes to name its target again. The command runs only when the
// value equals the target, so a repeated command line or a wrong paste cannot change the wrong item.
const confirmName = "--confirm"

// errConfirmRequired and errConfirmMismatch refuse a destructive change before any request is made. Their texts name
// the rule, never the value that was given.
var (
	errConfirmRequired = errors.New("this command changes the wiki, so it needs --confirm with the target value; see its help")
	errConfirmMismatch = errors.New("--confirm does not match the target value, so the change was refused and nothing was sent")
)

// confirmTargetName names what --confirm must equal: the command's positional argument, or the --source value when the
// command takes no positional argument.
func confirmTargetName(row operations.Row) string {
	if positional := row.Positional(); positional != "" {
		return positional
	}
	return sourceName
}

// confirmFlag is the --confirm option of a destructive command. Its help names the target the value must equal.
func confirmFlag(row operations.Row) flag {
	target := confirmTargetName(row)
	help := "required; must equal the " + target + " argument"
	if target == sourceName {
		help = "required; must equal the --source value"
	}
	return flag{name: confirmName, meta: "<value>", help: help}
}

// checkConfirm refuses a destructive change whose --confirm is missing or does not equal its target. It makes no
// request and reads no value into its text.
func checkConfirm(inv *invocation, row operations.Row) error {
	given, ok := inv.values[confirmName]
	if !ok {
		return errConfirmRequired
	}
	if given != confirmValueOf(inv, row) {
		return errConfirmMismatch
	}
	return nil
}

// confirmValueOf returns the value that --confirm must equal for this invocation: the positional argument, or the
// --source value when the row has none.
func confirmValueOf(inv *invocation, row operations.Row) string {
	if row.Positional() != "" {
		if len(inv.positional) > 0 {
			return inv.positional[0]
		}
		return ""
	}
	if src := sourceArg(inv); src != nil {
		return *src
	}
	return ""
}

// confirmText gives the fixed text of a confirm refusal, so publicMessage shows it and no value.
func confirmText(err error) (string, bool) {
	switch {
	case errors.Is(err, errConfirmRequired):
		return errConfirmRequired.Error(), true
	case errors.Is(err, errConfirmMismatch):
		return errConfirmMismatch.Error(), true
	default:
		return "", false
	}
}

// confirmPhrase describes the confirmation of a plan for a person, such as "the documentId argument" or "the --source
// value". It names the target and never its value.
func confirmPhrase(target string) string {
	if target == sourceName {
		return "the --source value"
	}
	return fmt.Sprintf("the %s argument", target)
}
