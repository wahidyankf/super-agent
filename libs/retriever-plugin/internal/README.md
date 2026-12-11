# Plugin adapters

The adapters of the plugin host. Each one implements one port of the root package and imports no other adapter.
Only `defaults.go` in the root package wires them, as the production seams.

- `osfiles` implements `Files` over the real disk: the private folder, the copy, the hash, and the removal.
- `process` builds the plugin command as a process-group leader and kills the whole group.

The architecture test at the module root (`architecture_test.go`) checks these rules.
