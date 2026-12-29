# Working on Axolotl

Axolotl is a library. Keep the Go module and Zig package consumable independently. The binaries under `examples/` demonstrate the public APIs.

**Never put secrets in command-line arguments.** With logging enabled, every argv is logged before parsing with no redaction, including failed commands, unknown flags and values after `--`. Shell expansion exposes values too. Use stdin, a protected file, a credential store or an environment variable read inside the process. Use synthetic inputs in tests. Keep this rule explicit in the README, this file and [the published skill](skills/axolotl/SKILL.md).

- Read the AXI skill and [TOON specification](https://toonformat.dev/reference/spec.html) before changing CLI output. Use the existing encoders. Keep stdout structured and diagnostics separate.
- Keep logging at the process entry point. Preserve the timestamp, argv boundaries and binary fallback across languages. Use standard library file operations, including `std.Io` locking and Go's `syscall.Flock`. Avoid raw system calls. Keep telemetry local and best effort.
- Use Zig 0.17.1 and the pinned dependencies. Borrow inputs, name allocator lifetimes, pass `std.Io` explicitly and pair temporary resources with `defer`. Test with `std.testing.allocator`. Use the matching Zig token caches when available and verify APIs against the pinned source.
- Keep Go's `flag` and Cobra integrations in separate packages in this module. Keep Cobra imports out of the core. Do not call `os.Exit` inside library code.
- Format with `zig fmt build.zig build.zig.zon zig examples/here.zig` and `go fmt ./...`. Run `zig build test`, `go vet ./...` and `go test -race -tags=integration -count=1 ./...`. Use a temporary absolute `XDG_STATE_HOME` for manual tests.
- Update both implementations, [integration tests](integration_test.go), examples and documentation together when changing shared behavior. Keep this repository's installable skill usable on its own.

## Zig references

These optional token-cache references use paths relative to each cache root. Build with the versions in `build.zig.zon`.

- `agent-harness-token-cache` — `repos/5f5d75deb00d1d8275172533/dd42665b94763d5b50c0e59fd7818a31ee365b7c/clap.zig:L647-L673` shows the argv and arena lifetime around `parseEx`. The cached snapshot targets a newer compiler. This function matches the pinned 0.13.0 version.
- `agent-harness-token-cache` — `repos/04ebca0d38e26b4fb430d808/be248cc1fdc3cc654f9ec8ba68514bcb93b204fe/lib/std/Io/Threaded.zig:L4526-L4544` and `L5123-L5139` show how the standard library handles exclusive locks on open and create.
- `zig-0-17-examples` — `repos/e8560d13cdcf044250bb10d4/e32dd4ed58c75daaa3ba697c1f3ab3fbcd572a87/tests/adversarial.zig:L669-L688` demonstrates a test-owned arena and capacity checks.
