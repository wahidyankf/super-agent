package kiwi

import (
	"strings"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// The ten Kiwi JSON-RPC methods the adapter may call. The list is closed: a method outside it never
// reaches the network, and no remove, delete, or Auth method is here, because Kiwi's remove with an empty query matches
// every case.
const (
	methodProductFilter        = "Product.filter"
	methodTestPlanFilter       = "TestPlan.filter"
	methodTestCaseFilter       = "TestCase.filter"
	methodTestCaseSortkeys     = "TestCase.sortkeys"
	methodCategoryFilter       = "Category.filter"
	methodPriorityFilter       = "Priority.filter"
	methodTestCaseStatusFilter = "TestCaseStatus.filter"
	methodTestCaseCreate       = "TestCase.create"
	methodTestCaseUpdate       = "TestCase.update"
	methodTestPlanAddCase      = "TestPlan.add_case"
)

// allowedMethods returns the closed list of the methods the adapter may call. A method outside it never reaches the
// network.
func allowedMethods() map[string]bool {
	return map[string]bool{
		methodProductFilter:        true,
		methodTestPlanFilter:       true,
		methodTestCaseFilter:       true,
		methodTestCaseSortkeys:     true,
		methodCategoryFilter:       true,
		methodPriorityFilter:       true,
		methodTestCaseStatusFilter: true,
		methodTestCaseCreate:       true,
		methodTestCaseUpdate:       true,
		methodTestPlanAddCase:      true,
	}
}

// writeMethods returns the allowed methods that change the wiki. A failed exchange with one of them has an unknown
// outcome, so it is never retried.
func writeMethods() map[string]bool {
	return map[string]bool{
		methodTestCaseCreate:  true,
		methodTestCaseUpdate:  true,
		methodTestPlanAddCase: true,
	}
}

// forbiddenKeys returns the argument names that Kiwi refuses. The adapter builds every key from fixed names in the code, and this
// guard stops a key of these names from reaching the network at any depth.
func forbiddenKeys() map[string]bool {
	return map[string]bool{
		"password": true,
		"token":    true,
		"api_key":  true,
		"apikey":   true,
		"secret":   true,
	}
}

// guardArguments returns ErrBadRequest when any map key in params, at any depth, is a forbidden name. A value is never
// checked, so a forbidden word inside a value, such as a case named "token rules", is allowed.
func guardArguments(params any) error {
	switch typed := params.(type) {
	case map[string]any:
		for key, value := range typed {
			if forbiddenKeys()[strings.ToLower(key)] {
				return contract.ErrBadRequest
			}
			if err := guardArguments(value); err != nil {
				return err
			}
		}
	case []any:
		for _, item := range typed {
			if err := guardArguments(item); err != nil {
				return err
			}
		}
	}
	return nil
}
