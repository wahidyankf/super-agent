# internal/retrieval/adapters/outbound/host

The outbound host adapters of the app: the only production code that calls the operating system for the disk, the
clock, the environment, and the network. The [composition root](../../../../wiring/README.md) passes them to the
libraries as functions and values, so the libraries receive those calls and do not reach the operating system on their
own.

- `disk.go` holds the real openers: `OpenEnvFile`, `OpenCatalog`, `OpenConnectorsFolder`, and `ExportFolder`. They
  pass `os.DirFS`, `os.CreateTemp`, and the other `os` calls to the libraries as functions.
- `environment.go` holds `ReadEnvironment`, which reads each name the program reads by name once, at startup. It has
  one literal `os.Getenv` call per name, and `EnvironmentOf` reads the same names through a lookup for tests. The unit
  test pins the list of names.
- `seams.go` holds the rule of each test seam. It checks the seam's variables in order, reads its CA file last, and
  returns plain settings. The seam packages build the clients, from the CA bytes and, for Kiwi, the checked base
  address, because only they may name the certificate and transport packages. `CheckSeam` runs one seam's check alone,
  for the behaviour tests.
- `paths.go` holds the path checks `RegularFileExists`, `RealDirExists`, and `RealSymlinkExists`. They read the disk
  through the `statPath` and `lstatPath` seams, so the unit tests replace the disk with an in-memory tree.
- `specnet.go` holds the real `Clock` and the real `Network` of the engine: the system resolver and the standard
  dialer.

`disk_open_internal_test.go` and `specnet_clock_unit_internal_test.go` are hermetic: they replace the seams and read no
file and start no timer. `disk_open_integration_internal_test.go`, `paths_integration_internal_test.go`, and
`specnet_integration_internal_test.go` carry the `integration` build tag and check the real calls.
