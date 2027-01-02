//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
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
}

// aPluginThatAnswersWithFields keeps the request it received, and answers with two fields out of name order.
func (w *world) aPluginThatAnswersWithFields() error {
	requestFile := filepath.Join(w.tempDir(), "request.json")
	att, err := w.prepareGatewayScript("fields", "#!/bin/sh\ncat > '"+requestFile+"'\n"+
		"printf '%s\\n' '{\"jsonrpc\":\"2.0\",\"id\":1,\"result\":{\"fields\":{\"zeta\":1,\"alpha\":\"a\"}}}'\n",
		false, &fixedCredentials{})
	if err != nil {
		return err
	}
	att.path = requestFile
	return nil
}

// runsTheReadAndTheWrite keeps the two records and the two requests, the read first.
func (w *world) runsTheReadAndTheWrite(ctx context.Context) error {
	args := contract.NewArgs(map[string]any{"documentId": "doc-1"})
	return w.each(func(att *attempt) error {
		for _, call := range []func(context.Context, contract.OperationID, contract.Args) (contract.Record, error){
			att.gateway.Read, att.gateway.Write,
		} {
			record, err := call(ctx, contract.OpDocumentsGet, args)
			if err != nil {
				return err
			}
			request, err := os.ReadFile(att.path)
			if err != nil {
				return fmt.Errorf("read the request the plugin received: %w", err)
			}
			att.records, att.requests = append(att.records, record), append(att.requests, request)
		}
		return nil
	})
}

func (w *world) eachRequestCarriesItsParams() error {
	return w.each(func(att *attempt) error {
		if len(att.requests) != 2 {
			return fmt.Errorf("requests = %d, want one for the read and one for the write", len(att.requests))
		}
		for index, method := range []string{"read", "write"} {
			var req struct {
				Method string `json:"method"`
				Params struct {
					Operation string         `json:"operation"`
					Args      map[string]any `json:"args"`
				} `json:"params"`
			}
			if err := json.Unmarshal(att.requests[index], &req); err != nil {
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
