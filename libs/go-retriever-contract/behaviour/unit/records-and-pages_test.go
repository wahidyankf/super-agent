package unit_test

import (
	"errors"
	"fmt"
	"strconv"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// fieldResult is what a read of one record field returned.
type fieldResult struct {
	value any
	found bool
}

// registerRecordSteps binds the sentences of the bound arguments and the record fields.
func (w *world) registerRecordSteps(steps *binder) {
	w.registerArgumentReads(steps)
	w.registerArgumentCopies(steps)
	steps.Given(`^a record with the field "([^"]*)" set to "([^"]*)"$`, func(name, value string) {
		w.give("record", contract.NewRecord(contract.Field{Name: name, Value: value}))
	})
	steps.Given(`^a record with the field "([^"]*)" set to "([^"]*)" and the field "([^"]*)" set to (\d+)$`,
		func(first, value, second string, number int) {
			w.give("record", contract.NewRecord(
				contract.Field{Name: first, Value: value},
				contract.Field{Name: second, Value: number},
			))
		})
	steps.When(`^the caller reads the field "([^"]*)"$`, func(name string) error {
		record, err := given[contract.Record](w, "record")
		if err != nil {
			return err
		}
		value, found := record.Get(name)
		w.returns("field", fieldResult{value: value, found: found}, nil, !found)
		return nil
	})
	steps.Then(`^the field is "([^"]*)"$`, func(want string) error { return w.fieldIs(want) })
	steps.Then(`^the field is (\d+)$`, func(want int) error { return w.fieldIs(want) })
	steps.Then(`^the field is absent$`, func() error {
		result, err := returned[fieldResult](w, "field")
		if err != nil {
			return err
		}
		if result.found {
			return fmt.Errorf("the field is present with %v, want absent", result.value)
		}
		return nil
	})
}

func (w *world) fieldIs(want any) error {
	result, err := returned[fieldResult](w, "field")
	if err != nil {
		return err
	}
	if !result.found || result.value != want {
		return fmt.Errorf("field = %v (present %v), want %v", result.value, result.found, want)
	}
	return nil
}

// registerArgumentReads binds the reads of bound arguments by name.
func (w *world) registerArgumentReads(steps *binder) {
	steps.Given(`^arguments with the values "([^"]*)" set to (\d+) and "([^"]*)" set to "([^"]*)"$`,
		func(number string, value int, text, word string) {
			w.give("arguments", contract.NewArgs(map[string]any{number: value, text: word}))
		})
	steps.When(`^the caller reads the argument "([^"]*)" as (number|text)$`, func(name, kind string) error {
		args, err := given[contract.Args](w, "arguments")
		if err != nil {
			return err
		}
		var got any
		if kind == "number" {
			got = args.Int(name)
		} else {
			got = args.String(name)
		}
		w.returns("value", got, nil, false)
		return nil
	})
	steps.Then(`^the value is (\d+)$`, func(want int) error { return w.valueIs(want) })
	steps.Then(`^the value is "([^"]*)"$`, func(want string) error { return w.valueIs(want) })
}

func (w *world) valueIs(want any) error {
	got, err := returned[any](w, "value")
	if err != nil {
		return err
	}
	return is("argument", got, want)
}

// registerArgumentCopies binds the scenarios that change what the arguments were built from or returned.
func (w *world) registerArgumentCopies(steps *binder) {
	steps.Given(`^arguments built from a map with the value "([^"]*)" for "([^"]*)"$`, func(value, name string) {
		input := map[string]any{name: value}
		w.give("input map", input)
		w.give("arguments", contract.NewArgs(input))
	})
	steps.Given(`^arguments that hold the list "([^"]*)", "([^"]*)"$`, func(first, second string) {
		w.give("arguments", contract.NewArgs(map[string]any{"tags": []string{first, second}}))
	})
	steps.When(`^the caller changes the map to hold "([^"]*)" for "([^"]*)"$`, func(value, name string) error {
		input, err := given[map[string]any](w, "input map")
		if err != nil {
			return err
		}
		input[name] = value
		return nil
	})
	steps.When(`^the caller changes the list it read back to hold "([^"]*)"$`, func(value string) error {
		args, err := given[contract.Args](w, "arguments")
		if err != nil {
			return err
		}
		readBack := args.Strings("tags")
		if len(readBack) != 2 {
			return fmt.Errorf("tags = %v, want two items", readBack)
		}
		readBack[0] = value
		return nil
	})
	steps.Then(`^the arguments still hold "([^"]*)" for "([^"]*)"$`, func(value, name string) error {
		args, err := given[contract.Args](w, "arguments")
		if err != nil {
			return err
		}
		return isText(name, args.String(name), value)
	})
	steps.Then(`^the arguments still hold the list "([^"]*)", "([^"]*)"$`, func(first, second string) error {
		args, err := given[contract.Args](w, "arguments")
		if err != nil {
			return err
		}
		return sameList("tags", args.Strings("tags"), []string{first, second})
	})
}

// registerPageSteps binds the sentences of the pages.
func (w *world) registerPageSteps(steps *binder) {
	steps.Given(`^a page that starts at offset (\d+), asks for at most (\d+) rows, and receives (\d+) rows$`,
		func(offset, limit, count int) {
			w.give("record", contract.NewList(nil).WithPage(contract.NewPage(offset, limit, count)))
		})
	steps.Given(`^a list record of two items with the page starting at offset (\d+) for a limit of (\d+)$`,
		func(offset, limit int) {
			items := []contract.Record{
				contract.NewRecord(contract.Field{Name: "name", Value: "Engineering"}),
				contract.NewRecord(contract.Field{Name: "name", Value: "Support"}),
			}
			w.give("record", contract.NewList(items).WithPage(contract.NewPage(offset, limit, len(items))))
		})
	read := func() error {
		record, err := given[contract.Record](w, "record")
		if err != nil {
			return err
		}
		page, ok := record.Page()
		w.returns("page", pageResult{page: page, present: ok}, nil, !ok)
		return nil
	}
	steps.When(`^the caller reads the page$`, read)
	steps.When(`^the caller reads the page of the record$`, read)
	steps.Then(`^more rows may follow is (true|false) and the next offset is (\d+)$`, w.pageContinues)
	steps.Then(`^the page is present and its offset is (\d+)$`, func(offset int) error {
		page, err := w.presentPage()
		if err != nil {
			return err
		}
		return is("page offset", page.Offset, offset)
	})
	steps.Then(`^no page is present$`, func() error {
		result, err := returned[pageResult](w, "page")
		if err != nil {
			return err
		}
		if result.present {
			return errors.New("a page is present, want none")
		}
		return nil
	})
}

// pageResult is what a read of the page of a record returned.
type pageResult struct {
	page    contract.Page
	present bool
}

func (w *world) presentPage() (contract.Page, error) {
	var none contract.Page
	result, err := returned[pageResult](w, "page")
	if err != nil {
		return none, err
	}
	if !result.present {
		return none, errors.New("the record holds no page")
	}
	return result.page, nil
}

func (w *world) pageContinues(more string, next int) error {
	page, err := w.presentPage()
	if err != nil {
		return err
	}
	if err := is("more rows may follow", strconv.FormatBool(page.HasMore), more); err != nil {
		return err
	}
	return is("next offset", page.NextOffset, next)
}
