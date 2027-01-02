package unit_test

import (
	"fmt"
	"strconv"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/operations"
)

// rowByCLI returns the built-in catalog row whose command path is cli, such as "outline documents get".
func rowByCLI(cli string) (operations.Row, error) {
	for _, row := range operations.Rows() {
		if row.CLI == cli {
			return row, nil
		}
	}
	return operations.Row{}, fmt.Errorf("no catalog row has the command path %q", cli)
}

// call keeps the operation and the raw arguments of one call.
func (w *world) call(cli string, raw map[string]any) {
	w.give("operation", cli)
	w.give("raw arguments", raw)
}

// registerBindingGivens binds the sentences that state an operation and the arguments of one call.
func (w *world) registerBindingGivens(steps *binder) {
	steps.Given(`^the operation "([^"]*)" and the argument "([^"]*)" set to "([^"]*)"$`,
		func(cli, name, value string) { w.call(cli, map[string]any{name: value}) })
	steps.Given(`^the operation "([^"]*)" with the document "([^"]*)" and the argument "([^"]*)" set to "([^"]*)"$`,
		func(cli, document, name, value string) {
			w.call(cli, map[string]any{"documentId": document, name: value})
		})
	empty := func(cli string) { w.call(cli, map[string]any{}) }
	steps.Given(`^the operation "([^"]*)" with no document$`, empty)
	steps.Given(`^the operation "([^"]*)" with no arguments$`, empty)
	steps.Given(`^the operation "([^"]*)" with no document and no collection$`, empty)
	document := func(cli, id string) { w.call(cli, map[string]any{"documentId": id}) }
	steps.Given(`^the operation "([^"]*)" with the document "([^"]*)"$`, document)
	steps.Given(`^the operation "([^"]*)" with the document "([^"]*)" and no change$`, document)
	steps.Given(`^the operation "([^"]*)" with the document "([^"]*)" and the collection "([^"]*)"$`,
		func(cli, id, collection string) {
			w.call(cli, map[string]any{"documentId": id, "collectionId": collection})
		})
	steps.Given(`^the operation "([^"]*)" with the document "([^"]*)", the collection "([^"]*)", `+
		`and the index "([^"]*)"$`, func(cli, id, collection, index string) {
		w.call(cli, map[string]any{"documentId": id, "collectionId": collection, "index": index})
	})
	steps.Given(`^the operation "([^"]*)" with the document "([^"]*)" and the summary "([^"]*)"$`,
		func(cli, id, summary string) { w.call(cli, map[string]any{"documentId": id, "summary": summary}) })
	steps.Given(`^the operation "([^"]*)" with the document "([^"]*)" and the status filter "([^"]*)"$`,
		func(cli, id, filter string) { w.call(cli, map[string]any{"documentId": id, "statusFilter": filter}) })
	steps.Given(`^the operation "([^"]*)" with the notification "([^"]*)" and the viewed time "([^"]*)"$`,
		func(cli, id, viewed string) { w.call(cli, map[string]any{"notificationId": id, "viewedAt": viewed}) })
	w.registerSearchAndCreateGivens(steps)
}

// registerSearchAndCreateGivens binds the sentences that give a search its limit and a creation its text.
func (w *world) registerSearchAndCreateGivens(steps *binder) {
	limit := func(cli, jql string, value any) { w.call(cli, map[string]any{"jql": jql, "limit": value}) }
	asText := func(cli, jql, value string) { limit(cli, jql, value) }
	steps.Given(`^the operation "([^"]*)" with the jql "([^"]*)" and the limit "([^"]*)"$`, asText)
	steps.Given(`^the operation "([^"]*)" with the jql "([^"]*)" and the limit given as the text "([^"]*)"$`, asText)
	steps.Given(`^the operation "([^"]*)" with the jql "([^"]*)" and the limit (\d+)$`,
		func(cli, jql string, value int) { limit(cli, jql, value) })
	steps.Given(`^the operation "([^"]*)" with the jql "([^"]*)" and the limit (\d+\.\d+)$`,
		func(cli, jql string, value float64) { limit(cli, jql, value) })
	create := func(cli, title, collection, text string) {
		w.call(cli, map[string]any{"title": title, "collectionId": collection, "text": text})
	}
	steps.Given(`^the operation "([^"]*)" with the title "([^"]*)", the collection "([^"]*)", `+
		`and the text "([^"]*)"$`, create)
	steps.Given(`^the operation "([^"]*)" with the title "([^"]*)", the collection "([^"]*)", the text "([^"]*)", `+
		`and publish "([^"]*)"$`, func(cli, title, collection, text, publish string) {
		w.call(cli, map[string]any{"title": title, "collectionId": collection, "text": text, "publish": publish})
	})
}

// registerBindingOutcomes binds the binding of the arguments and the sentences about what it returned.
func (w *world) registerBindingOutcomes(steps *binder) {
	steps.When(`^the caller binds the arguments$`, w.bind)
	steps.Then(`^the arguments are bound$`, w.argumentsAreBound)
	steps.Then(`^the arguments are bound and the document is "([^"]*)"$`, w.documentIsBound)
	steps.Then(`^the bound limit is (\d+)$`, w.boundLimitIs)
	steps.Then(`^the bound limit is (\d+) and the bound offset is (\d+)$`, w.boundLimitAndOffsetAre)
	steps.Then(`^the bound status filter is "([^"]*)"$`, w.boundStatusFilterIs)
	steps.Then(`^the result is "bound, with the limit (\d+)"$`, w.boundLimitIs)
	steps.Then(`^the result is "bound, with publish (true|false)"$`, w.boundPublishIs)
	steps.Then(`^the result is "the error "(.*)""$`,
		func(text string) error { return w.callReturnsTheError(text, "arguments") })
}

func (w *world) bind() error {
	cli, err := given[string](w, "operation")
	if err != nil {
		return err
	}
	raw, err := given[map[string]any](w, "raw arguments")
	if err != nil {
		return err
	}
	row, err := rowByCLI(cli)
	if err != nil {
		return err
	}
	args, err := operations.Bind(row, raw)
	w.returns("arguments", args, err, len(args.Values()) == 0)
	return nil
}

func (w *world) argumentsAreBound() error {
	_, err := returned[contract.Args](w, "arguments")
	return err
}

func (w *world) documentIsBound(want string) error {
	args, err := returned[contract.Args](w, "arguments")
	if err != nil {
		return err
	}
	return isText("document", args.String("documentId"), want)
}

func (w *world) boundLimitIs(want int) error {
	args, err := returned[contract.Args](w, "arguments")
	if err != nil {
		return err
	}
	return is("limit", args.Int("limit"), want)
}

func (w *world) boundLimitAndOffsetAre(limit, offset int) error {
	if err := w.boundLimitIs(limit); err != nil {
		return err
	}
	args, err := returned[contract.Args](w, "arguments")
	if err != nil {
		return err
	}
	return is("offset", args.Int("offset"), offset)
}

func (w *world) boundStatusFilterIs(want string) error {
	args, err := returned[contract.Args](w, "arguments")
	if err != nil {
		return err
	}
	return sameList("status filter", args.Strings("statusFilter"), listOf(want))
}

func (w *world) boundPublishIs(want string) error {
	args, err := returned[contract.Args](w, "arguments")
	if err != nil {
		return err
	}
	return is("publish", strconv.FormatBool(args.Bool("publish")), want)
}
