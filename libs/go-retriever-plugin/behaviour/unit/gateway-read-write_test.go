package unit_test

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// registerReadWriteSteps binds the steps that run a read and a write through the gateway.
func (w *world) registerReadWriteSteps(bind *bddsuite.Binder) {
	bind.Given(`^a source whose plugin answers a read or a write with its fields$`, w.aPluginThatAnswersWithFields)
	bind.When(`^the caller runs the read and the write through the gateway$`, w.runsTheReadAndTheWrite)
	bind.Then(`^each request carries the operation and the bound arguments in its params$`, w.eachRequestCarriesItsParams)
	bind.Then(`^each reply maps onto a record with its fields in name order$`, w.eachRecordIsInNameOrder)
	bind.Given(`^a plugin whose read reply holds a list of items$`, w.aReplyWithAListOfItems)
	bind.Given(`^a plugin whose read or write reply has (.+)$`, w.aReadOrWriteReplyOfTheWrongShape)
	bind.When(`^the caller runs the read through the gateway$`, w.runsTheRead)
	bind.When(`^the caller runs the read or the write through the gateway$`, w.runsTheRead)
	bind.Then(`^each item maps onto an object record and the records keep their order$`, w.eachItemMapsInOrder)
}

func (w *world) aPluginThatAnswersWithFields() error {
	_, err := w.prepareGateway("fields", false, answering(okFrame(`{"fields":{"zeta":1,"alpha":"a"}}`)))
	return err
}

// runsTheReadAndTheWrite keeps the two records, the read first.
func (w *world) runsTheReadAndTheWrite(ctx context.Context) error {
	args := contract.NewArgs(map[string]any{"documentId": "doc-1"})
	return w.each(func(att *attempt) error {
		read, err := att.gateway.Read(ctx, contract.OpDocumentsGet, args)
		if err != nil {
			return fmt.Errorf("read error = %w", err)
		}
		written, err := att.gateway.Write(ctx, contract.OpDocumentsGet, args)
		if err != nil {
			return fmt.Errorf("write error = %w", err)
		}
		att.records = []contract.Record{read, written}
		return nil
	})
}

func (w *world) eachRequestCarriesItsParams() error {
	return w.each(func(att *attempt) error {
		if len(*att.started) != 2 {
			return fmt.Errorf("processes = %d, want one for the read and one for the write", len(*att.started))
		}
		for index, method := range []string{"read", "write"} {
			var req struct {
				Method string `json:"method"`
				Params struct {
					Source    string         `json:"source"`
					Operation string         `json:"operation"`
					Args      map[string]any `json:"args"`
				} `json:"params"`
			}
			if err := json.Unmarshal((*att.started)[index].sentFrames()[0], &req); err != nil {
				return fmt.Errorf("%s request is not JSON: %w", method, err)
			}
			if req.Method != method || req.Params.Operation != "documents.get" || req.Params.Args["documentId"] != "doc-1" {
				return fmt.Errorf("%s request = %+v, want the operation and the bound arguments", method, req)
			}
		}
		return nil
	})
}

func (w *world) eachRecordIsInNameOrder() error {
	return w.each(func(att *attempt) error {
		if len(att.records) != 2 {
			return fmt.Errorf("records = %d, want one for the read and one for the write", len(att.records))
		}
		for _, record := range att.records {
			if names := fieldNames(record); !reflect.DeepEqual(names, []string{"alpha", "zeta"}) {
				return fmt.Errorf("fields = %q, want name order", names)
			}
		}
		return nil
	})
}

// fieldNames returns the names of the record's fields, in their order.
func fieldNames(rec contract.Record) []string {
	fields := rec.Fields()
	names := make([]string, 0, len(fields))
	for _, field := range fields {
		names = append(names, field.Name)
	}
	return names
}

func (w *world) aReplyWithAListOfItems() error {
	att, err := w.prepareGateway("items", false, answering(okFrame(`{"items":[{"name":"a"},{"name":"b"}]}`)))
	if err != nil {
		return err
	}
	att.operation = contract.OpDocumentsList
	return nil
}

func (w *world) aReadOrWriteReplyOfTheWrongShape(shape string) error {
	return w.prepareReplies(map[string]string{
		"no fields object":                  `{}`,
		"a fields object of the wrong type": `{"fields":"x"}`,
		"no items list":                     `{"items":null}`,
		"an items value that is not a list": `{"items":"x"}`,
	}, shape)
}

// runsTheRead runs the read operation of each attempt.
func (w *world) runsTheRead(ctx context.Context) error {
	return w.each(func(att *attempt) error {
		record, err := att.gateway.Read(ctx, att.operation, contract.NewArgs(nil))
		att.records, att.err = []contract.Record{record}, err
		return nil
	})
}

func (w *world) eachItemMapsInOrder() error {
	return w.succeeded(func(att *attempt) error {
		if len(att.records) != 1 || !att.records[0].IsList() || len(att.records[0].Items()) != 2 {
			return fmt.Errorf("records = %+v, want one list of two items", att.records)
		}
		first, _ := att.records[0].Items()[0].Get("name")
		second, _ := att.records[0].Items()[1].Get("name")
		if first != "a" || second != "b" {
			return fmt.Errorf("items = %v and %v, want a then b", first, second)
		}
		return nil
	})
}
