# Attribution

This package is a derivative work of the XMLA extension for DuckDB, which is licensed under the Apache License, Version 2.0. A copy of that licence is in `LICENSE` in this directory, and it is the licence of this package.

## What it derives from

- **The fork:** [`druarnfield/xmla-extension`](https://github.com/druarnfield/xmla-extension), branch `claude/chunked-execute`, commit `cdef5907bf7f1431d3f51bea01575ccc294a4800`. Copyright 2026 the xmla extension authors.
- **Its upstream:** [`hugr-lab/xmla-extention`](https://github.com/hugr-lab/xmla-extention), which the fork was forked from.

Neither carries a `NOTICE` file, so there is none to reproduce.

## What was changed

The fork's C++ was translated to Go and rewritten to read a response as a stream. Each file that was ported says so in a comment at its top, naming the fork file it came from:

| File here | Ported from |
|---|---|
| `dime.go` | `src/xmla/dime.cpp` |
| `frame.go` | `src/xmla/sealing.cpp` |
| `login.go` | `src/xmla/auth.cpp` |
| `session.go` | `src/xmla/envelopes.cpp` |
| `split_test.go` | `test/cpp/test_client.cpp` |
| `dime_test.go` | `test/cpp/test_transport.cpp` |
| `xmlatest/server.go` | `test/cpp/fake_server.hpp` |

`ntlm.go` and `xmlatest/ntlm.go` are not ported: the seal and the server side of the login are written from [MS-NLMP]. `lookup.go` and `xmlatest/browser.go` are not ported either: the instance lookup is written from [MS-SSAS].

## What is not here

Nothing decompiled from Microsoft's client is in this package: no source, no IL and no long extracts. Where a layout is cited, the citation is to the open specifications [MS-SSAS] and [MS-NLMP].
