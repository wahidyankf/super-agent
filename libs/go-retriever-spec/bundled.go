package spec

import (
	"strconv"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/operations"
)

// The fixed rules of the bundled ID mapping. Each names the broken rule, never a value.
const (
	ruleCatalogIDUserOnly = "is a field that only a bundled spec may name"
	ruleCatalogIDRow      = "names no row of the kind"
	ruleCatalogIDClaimed  = "names a row that another operation already claims"
	ruleCatalogIDHidden   = "serves an operation that no catalog row names"
	ruleCatalogIDParam    = "names no parameter of the catalog row"
	ruleCatalogIDMissing  = "misses a parameter of the catalog row"
	ruleCatalogIDType     = "is not the type of the catalog row"
	ruleCatalogIDRequired = "differs from the catalog row on whether it is required"
)

// checkCatalogIDRefused returns a finding for each catalog_id of a user spec. Only a bundled spec may name one, so
// the user-folder entry refuses the field wherever it appears.
func checkCatalogIDRefused(s *Spec) []Finding {
	var findings []Finding
	for i := range s.Operations {
		if s.Operations[i].CatalogID != "" {
			findings = append(findings, finding("/operations/"+strconv.Itoa(i)+"/catalog_id", ruleCatalogIDUserOnly))
		}
	}
	return findings
}

// CheckBundledMapping returns the findings of the ID mapping of a bundled spec model: each catalog_id names one
// existing row of the same built-in kind, and no two operations claim one row. An operation that no row names takes
// no catalog_id and stays off both surfaces, and the parameters of a claimed operation match the row in names, types,
// and required flags. The validation calls it for every bundled document, so the mapping cannot drift from the
// catalog row that stays the source of the CLI name, the MCP tool name, and the parameters. Each finding names the
// field path and a fixed rule.
func CheckBundledMapping(spec *Spec) []Finding {
	catalog := operations.BuiltinCatalog()
	var findings []Finding
	claimed := make(map[contract.OperationID]bool, len(spec.Operations))
	for i := range spec.Operations {
		operation := &spec.Operations[i]
		base := "/operations/" + strconv.Itoa(i)
		if operation.CatalogID == "" {
			if operation.CLI.Enabled {
				findings = append(findings, finding(base+"/cli", ruleCatalogIDHidden))
			}
			if operation.MCP.Enabled {
				findings = append(findings, finding(base+"/mcp", ruleCatalogIDHidden))
			}
			continue
		}
		row, found := catalog.Lookup(contract.OperationID(operation.CatalogID))
		if !found {
			findings = append(findings, finding(base+"/catalog_id", ruleCatalogIDRow))
			continue
		}
		kind, found := catalog.KindOf(row)
		if !found || kind.String() != spec.Kind {
			findings = append(findings, finding(base+"/catalog_id", ruleCatalogIDRow))
			continue
		}
		if claimed[row.ID] {
			findings = append(findings, finding(base+"/catalog_id", ruleCatalogIDClaimed))
			continue
		}
		claimed[row.ID] = true
		findings = append(findings, checkBundledParams(base, operation, row)...)
	}
	return findings
}

// checkBundledParams returns the findings of one claimed operation against its catalog row: every row parameter has
// a spec parameter of the same name, type, and required flag, and every spec parameter names a parameter of the row.
// The names compare exactly, so a port that needs another spelling extends the language first.
func checkBundledParams(base string, operation *Operation, row operations.Row) []Finding {
	var findings []Finding
	type placed struct {
		param Param
		index int
	}
	byName := make(map[string]placed, len(operation.Params))
	for j, p := range operation.Params {
		if _, repeated := byName[p.Name]; !repeated {
			byName[p.Name] = placed{param: p, index: j}
		}
	}
	for _, want := range row.Params {
		got, ok := byName[want.Name]
		if !ok {
			findings = append(findings, finding(base+"/params", ruleCatalogIDMissing))
			continue
		}
		at := base + "/params/" + strconv.Itoa(got.index)
		if got.param.Type != string(want.Kind) {
			findings = append(findings, finding(at+"/type", ruleCatalogIDType))
		}
		if got.param.Required != want.Required {
			findings = append(findings, finding(at+"/required", ruleCatalogIDRequired))
		}
	}
	rowNames := make(map[string]bool, len(row.Params))
	for _, want := range row.Params {
		rowNames[want.Name] = true
	}
	for j, p := range operation.Params {
		if !rowNames[p.Name] {
			findings = append(findings, finding(base+"/params/"+strconv.Itoa(j)+"/name", ruleCatalogIDParam))
		}
	}
	return findings
}
