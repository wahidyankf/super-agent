# internal/osfiles

The file adapter of the plugin host. `Disk` implements the `Files` port of the root package over the real disk:

- `MakePrivateDir` makes a fresh folder for one call, with no group or other access;
- `CopyFile` copies the plugin file into that folder with owner-only access;
- `HashFile` returns the SHA-256 of a file in lower-case hexadecimal; and
- `RemoveAll` removes the folder and everything in it.

`New` returns the `Disk` over the real `os` calls, and only `defaults.go` in the root package builds it. The calls are
fields, so `osfiles_internal_test.go` drives every path with fakes and touches no real file.
