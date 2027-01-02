# go-retriever-testkit

Stub servers, an in-memory file tree, a shared source contract suite, synthetic replies, and a behaviour suite runner for
the test suites. Each
stub answers over loopback TLS and records every request, so a test can assert what the client sent. None of them holds
a real key, and the request log never holds a secret value.

It is a test-support library, not a product. Only tests import this module, and no production code does. It ships no
built program of its own: its stub commands are test tools. So it has no end-to-end suite and no `test:e2e` target, and
its integration suite runs those commands as processes on the loopback address. Its own production code imports no module of the repository
but the contract. Read
[architecture.md](./architecture.md) for the dependency rule of each package and the checks that hold it.

- [outlinestub/](outlinestub/README.md): a fake Outline API with replay fixtures, scripted faults, and a request log.
- [kiwistub/](kiwistub/README.md): a fake Kiwi TCMS JSON-RPC server.
- [jirastub/](jirastub/README.md): a fake Jira Cloud REST server.
- [memfs/](memfs/README.md): an in-memory file tree that the unit level runs the file loaders on, with no disk.
- [synthetic/](synthetic/README.md): the embedded synthetic Outline replies that the behaviour harness serves.
- [sourcecontract/](sourcecontract/README.md): one behaviour suite that every source gateway must pass.
- [bddsuite/](bddsuite/README.md): the strict godog run of one level of a library's feature corpus.
- [stubcmd/](stubcmd/README.md): the importable logic of the test-only stub commands, with injected seams.
- [outlinestubcmd/](outlinestubcmd/README.md), [kiwistubcmd/](kiwistubcmd/README.md),
  [jirastubcmd/](jirastubcmd/README.md): the `main` packages that serve one stub as a process.
- [scripts/](scripts/README.md) holds the coverage exclusions that this module's gate reads.
