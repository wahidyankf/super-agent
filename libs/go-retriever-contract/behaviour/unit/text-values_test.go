package unit_test

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/cucumber/godog"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// page is the offset and the limit of one page that a caller asks for.
type page struct{ offset, limit int }

// checkSentinels returns the error of each value rule, by the words the sentences use.
func checkSentinels() map[string]error {
	sentinels := idSentinels()
	sentinels["name"] = contract.ErrInvalidName
	sentinels["e-mail address"] = contract.ErrInvalidEmail
	return sentinels
}

// numbered returns count texts, made by format from the numbers 1 to count.
func numbered(format string, count int) []string {
	texts := make([]string, 0, count)
	for i := 1; i <= count; i++ {
		texts = append(texts, fmt.Sprintf(format, i))
	}
	return texts
}

// registerTextGivens binds the sentences that state one value to check.
func (w *world) registerTextGivens(steps *binder) {
	steps.Given(`^the name "([^"]*)"$`, w.giveText("name"))
	steps.Given(`^a name made of (\d+) letter a characters$`, w.giveLetters("name"))
	steps.Given(`^a name with a tab character between two words$`, w.giveFixed("name", "two\twords"))
	steps.Given(`^a text of exactly (\d+) bytes$`, w.giveLetters("text"))
	steps.Given(`^a text of (\d+) bytes$`, w.giveLetters("text"))
	steps.Given(`^a reason of (\d+) characters with no control character$`, w.giveLetters("reason"))
	steps.Given(`^a reason with a line feed character between two words$`, w.giveFixed("reason", "two\nwords"))
	steps.Given(`^the e-mail address "([^"]*)"$`, w.giveText("e-mail address"))
	steps.Given(`^the time "([^"]*)"$`, w.giveText("time"))
	steps.Given(`^the index "([^"]*)"$`, w.giveText("index"))
	steps.Given(`^an index with a tab character between two letters$`, w.giveFixed("index", "a\tb"))
	steps.Given(`^an index made of (\d+) letter a characters$`, w.giveLetters("index"))
	steps.Given(`^the colour "([^"]*)"$`, w.giveText("colour"))
	steps.Given(`^the icon "([^"]*)"$`, w.giveText("icon"))
	steps.Given(`^an icon made of three space characters$`, w.giveFixed("icon", "   "))
	steps.Given(`^an icon made of (\d+) letter a characters$`, w.giveLetters("icon"))
	steps.Given(`^an icon with a tab character between two words$`, w.giveFixed("icon", "two\twords"))
	steps.Given(`^the score (\S+)$`, func(text string) error {
		score, err := strconv.ParseFloat(text, 64)
		if err != nil {
			return fmt.Errorf("score %q: %w", text, err)
		}
		w.give("score", score)
		return nil
	})
	steps.Given(`^the query "([^"]*)"$`, w.giveText("query"))
	steps.Given(`^the query$`, func(text *godog.DocString) { w.give("query", text.Content) })
	steps.Given(`^the query of three space characters$`, w.giveFixed("query", "   "))
	steps.Given(`^a query made of (\d+) letter a characters$`, w.giveLetters("query"))
	steps.Given(`^a page with offset (-?\d+) and limit (\d+)$`, func(offset, limit int) {
		w.give("page", page{offset: offset, limit: limit})
	})
}

// registerListGivens binds the sentences that state a list to check.
func (w *world) registerListGivens(steps *binder) {
	steps.Given(`^a list of (\d+) IDs named id-01 to id-(\d+)$`, func(count, last int) error {
		w.give("ID list", numbered("id-%02d", count))
		return is("last ID number", last, count)
	})
	steps.Given(`^a list holding the IDs "([^"]*)" and "([^"]*)"$`,
		func(first, second string) { w.give("ID list", []string{first, second}) })
	steps.Given(`^the event names "([^"]*)"$`, func(name string) { w.give("event names", []string{name}) })
	steps.Given(`^a list of (\d+) event names, each one (\S+)$`, func(count int, name string) {
		names := make([]string, count)
		for i := range names {
			names[i] = name
		}
		w.give("event names", names)
	})
	steps.Given(`^a list of (\d+) HTTPS addresses named https://example\.com/r1 to https://example\.com/r(\d+)$`,
		func(count, last int) error {
			w.give("address list", numbered("https://example.com/r%d", count))
			return is("last address number", last, count)
		})
	steps.Given(`^an empty list of addresses$`, func() { w.give("address list", []string(nil)) })
	steps.Given(`^a list holding the address "([^"]*)" and the address "([^"]*)"$`,
		func(first, second string) { w.give("address list", []string{first, second}) })
	steps.Given(`^a list holding an HTTPS address of (\d+) characters$`, func(length int) error {
		const prefix = "https://example.com/"
		address := prefix + strings.Repeat("a", length-len(prefix))
		w.give("address list", []string{address})
		return is("characters of the address", len(address), length)
	})
}

// validates returns the step that checks the value a Given gave as name.
func validates[T any](scene *world, name string, validate func(T) error) func() error {
	return func() error {
		value, err := given[T](scene, name)
		if err != nil {
			return err
		}
		scene.checked(validate(value))
		return nil
	}
}

// registerCheckSteps binds the value checks and the sentences about their verdict.
func (w *world) registerCheckSteps(steps *binder) {
	steps.When(`^the caller validates the name$`, validates(w, "name", contract.ValidateName))
	steps.When(`^the caller validates the text$`, validates(w, "text", contract.ValidateText))
	steps.When(`^the caller validates the reason$`, validates(w, "reason", contract.ValidateReason))
	steps.When(`^the caller validates the e-mail address$`, validates(w, "e-mail address", contract.ValidateEmail))
	steps.When(`^the caller validates the time$`, validates(w, "time", contract.ValidateTime))
	steps.When(`^the caller validates the index$`, validates(w, "index", contract.ValidateIndex))
	steps.When(`^the caller validates the colour$`, validates(w, "colour", contract.ValidateColor))
	steps.When(`^the caller validates the icon$`, validates(w, "icon", contract.ValidateIcon))
	steps.When(`^the caller validates the score$`, validates(w, "score", contract.ValidateScore))
	steps.When(`^the caller validates the ID list$`, validates(w, "ID list", contract.ValidateIDList))
	steps.When(`^the caller validates the event names$`, validates(w, "event names", contract.ValidateEventList))
	steps.When(`^the caller validates the address$`, validates(w, "address", contract.ValidateURL))
	steps.When(`^the caller validates the address list$`, validates(w, "address list", contract.ValidateURLList))
	steps.Then(`^the check passes$`, w.checkPasses)
	steps.Then(`^the check returns the error "(.*)"$`, func(text string) error {
		if err := w.refused("check"); err != nil {
			return err
		}
		return hasText(w.err, text)
	})
	steps.Then(`^the check returns the invalid (ID|UUID|share ID|name|e-mail address) error$`, func(kind string) error {
		if err := w.refused("check"); err != nil {
			return err
		}
		return matchesNamed(w.err, checkSentinels(), kind)
	})
}

func (w *world) checkPasses() error {
	if w.asked != "check" {
		return fmt.Errorf("the scenario asked for %q, not for a check", w.asked)
	}
	if w.err != nil {
		return fmt.Errorf("the check failed: %w", w.err)
	}
	return nil
}

// registerQueryAndPageSteps binds the search query check and the page check.
func (w *world) registerQueryAndPageSteps(steps *binder) {
	steps.When(`^the caller checks the search query$`, func() error {
		raw, err := given[string](w, "query")
		if err != nil {
			return err
		}
		got, err := contract.NewSearchQuery(raw)
		w.returns("check", got, err, got == "")
		return nil
	})
	steps.When(`^the caller checks the page$`, func() error {
		asked, err := given[page](w, "page")
		if err != nil {
			return err
		}
		w.checked(contract.CheckPage(asked.offset, asked.limit))
		return nil
	})
	steps.Then(`^the query is accepted and returned as "([^"]*)"$`, func(want string) error {
		got, err := returned[string](w, "check")
		if err != nil {
			return err
		}
		return isText("query", got, want)
	})
	steps.Then(`^the query is accepted and returned with the spaces$`, w.queryKeepsSpaces)
}

// queryKeepsSpaces checks that the returned query is the given one, with the spaces before the word.
func (w *world) queryKeepsSpaces() error {
	raw, err := given[string](w, "query")
	if err != nil {
		return err
	}
	if !strings.HasPrefix(raw, "  ") {
		return fmt.Errorf("the scenario gave the query %q, which has no spaces around its words", raw)
	}
	got, err := returned[string](w, "check")
	if err != nil {
		return err
	}
	return isText("query", got, raw)
}
