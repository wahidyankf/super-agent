# Kiwi stub command

A test-only command that serves the Kiwi stub over TLS on a loopback port, as a process. Its logic lives in
[stubcmd/kiwi](../stubcmd/kiwi/README.md), and this package only passes the real host to that logic and exits with its
status. The Bearer key that the stub accepts comes from the `KIWISTUB_API_KEY` variable, which the test sets to a
synthetic value. The testkit [integration suite](../../behaviour/integration/README.md) builds and runs it. It is not part
of the retriever binary.
