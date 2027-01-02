# go-retriever-contract

The contract that the app, the runtime, the testkit, and the connectors build against. It holds the plain types, the
ports that the core depends on, and the operation catalog. It imports no other library of this repository, and its
production code imports none of the packages that reach outside the process, such as `os` and `net/http`.

- Module path: `github.com/wahidyankf/super-agent/libs/go-retriever-contract`.
- Version: the `ContractVersion` constant in [contract.go](./contract.go), which is `0.4.0`.
- Nx project `go-retriever-contract`, with the tags `type:contract`, `lang:go`, and `domain:retriever`.

The module is the pure shared kernel of the retrieval context; see [architecture](./architecture.md).

## Folders

- [ports/](./ports/README.md) declares the interfaces that the core depends on, such as `SourceGateway` and
  `Credentials`.
- [operations/](./operations/README.md) holds the operation catalog, with one row for each operation.
- [scripts/](./scripts/README.md) holds the coverage exclusions that this module's gate reads.
- [behaviour/](./behaviour/README.md) holds the godog suite of the behaviour scenarios in
  `specs/libs/go-retriever-contract/behaviours`.

## Files

The module root is the package `contract`, the library's public model. It imports no other package of the module and
no package that reaches outside the process.

- [contract.go](./contract.go) holds the package doc and `ContractVersion`. The libraries release in lockstep, so the
  value matches their tags, `libs/<name>/v0.4.0`.
- `apikey.go` defines `ApiKey`, a key type that never prints its value, and the error for a missing key.
- `args.go` defines the argument, field, record, and page types that carry a command's inputs and a result.
- `catalog.go` defines the catalog and the errors for a missing, unknown, or ambiguous source.
- `credentialref.go` defines `CredentialRef`, the name of the variable that holds a key.
- `document.go` defines the collection, document, and tree-node types.
- `endpoint.go` defines `Endpoint`, an HTTPS host that a source calls.
- `errors.go` defines the shared error values.
- `events.go` validates an event list.
- `identifiers.go` defines the collection and document IDs.
- `identity.go` defines `Identity`, the account e-mail type. Like `ApiKey`, it never prints its value.
- `identityref.go` defines `IdentityRef`, the name of the variable that holds an account e-mail.
- `kinderror.go` defines the error that tells a kind which operation failed.
- `kindset_internal_test.go` tests the kind set: registration, the slug grammar, the alphabetical listing, and the
  unknown-kind error.
- `kindrules.go` defines the rules that a kind imposes: identity required or not used.
- `operation.go` defines the operation ID, its effect, and the error for an operation the server does not offer.
- `output.go` defines the output format type.
- `params.go` validates the ID, UUID, name, e-mail, text, time, index, colour, and icon parameters.
- `public_errors.go` lists the errors whose text may be shown to a caller.
- `reason.go` validates an error reason.
- `source.go` defines `Source` and its summary.
- `sourceid.go` defines `SourceID`.
- `sourcekind.go` defines `SourceKind`, `KindDefinition`, and `KindSet`. A composition root registers its kinds at
  start-up with `NewKindSet`, and `BuiltinKinds` holds the three built-in kinds. `UnknownKindError` lists the registered
  kinds.
- `tag.go` defines a tag and a set of tags.
- `urls.go` validates a list of URLs.
- `*_internal_test.go` files hold the unit tests of the types above. `accessors_internal_test.go` covers the
  accessor methods.
- `architecture_internal_test.go` and `layout_internal_test.go` hold the module's dependency rule and layout.
- `go.mod` names the module. It requires no other module of this repository.
- `project.json` declares the Nx project and its targets.

Read [library layering](../../docs/explanation/library-layering.md) for the rules that this module must keep, and
[Go modules and tags](../../docs/reference/go-modules-and-tags.md) for its version and tag.
