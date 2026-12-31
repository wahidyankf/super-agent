package unit_test

import (
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// @scenario specs/libs/go-retriever-contract/behaviours/contract-version.feature: The contract reports version 0.4.0
func TestContractReportsVersion040(t *testing.T) {
	t.Parallel()

	if got := contract.ContractVersion; got != "0.4.0" {
		t.Errorf("version = %q, want %q", got, "0.4.0")
	}
}
