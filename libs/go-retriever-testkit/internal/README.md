# internal

The packages that only the testkit module uses. The Go compiler keeps other modules out of them.

- [stubcmd/](stubcmd/README.md): the importable logic of the test-only stub commands, with injected seams.
- [outlinestubcmd/](outlinestubcmd/README.md), [kiwistubcmd/](kiwistubcmd/README.md),
  [jirastubcmd/](jirastubcmd/README.md): the `main` packages that serve one stub as a process.

The architecture test at the module root (`architecture_test.go`) holds the dependency rule of each package, and the
layout test (`layout_test.go`) holds which packages stay outside this folder.
