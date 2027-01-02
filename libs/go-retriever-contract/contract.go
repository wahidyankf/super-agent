// Package contract is the root of the retriever contract library. It holds the plain types that the retriever use
// cases share, their validators and shared error values, and the version of the contract that the connectors and the
// app build against. The ports package declares the interfaces, and the operations package the operation catalog. The
// root depends on the standard library only, so no adapter detail leaks into the model.
package contract

// ContractVersion is the version of the contract. The libraries are released in lockstep, so the value matches the
// release tag of the libraries (libs/<name>/v0.4.0 and the binary tag). Version 0.4.0 opens the kind set: a composition
// root registers kinds and rows at start-up.
const ContractVersion = "0.4.0"
