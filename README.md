# Axolotl

Axolotl gives Zig and Go command-line tools a common Agent eXperience Interface (AXI). Wrap the process entry point once. Each invocation gets a local log record, a fast version check, structured TOON output helpers and consistent exit codes.

**Never put secrets in command-line arguments.** Axolotl logs the complete argument vector before validation, without redaction. This includes unknown flags, positional text, expanded shell variables, URLs, prompts and arguments after `--`. Quoting a value does nothing to hide it. Use stdin, a protected file, a credential store or an environment variable read by the program. Pass only a file path or variable name on the command line. Audit existing CLIs before adoption.

## Run the examples

The three `here` examples show the current directory. Run from this checkout on Linux with Zig 0.17.1 and Go 1.23 or newer.

```sh
export XDG_STATE_HOME="$(mktemp -d)"
zig build example
./zig-out/bin/here
go run ./examples/flag --base
go run ./examples/cobra --help
cat "$XDG_STATE_HOME/axolotl/invocations.jsonl"
```

| Parser | Integration | Complete example |
| --- | --- | --- |
| Zig, zig-clap 0.13.0 | `axi.run` + `axi.Command` | [here.zig](examples/here.zig) |
| Go, standard `flag` | `axi.Run` + `axiflag.New` | [flag/main.go](examples/flag/main.go) |
| Go, Cobra | `axi.Run` + `axicobra.Commands` | [cobra/main.go](examples/cobra/main.go) |

## Go

One module contains both adapters. The standard flag path has no Cobra imports. Install from GitHub in the consuming module.

```sh
go get github.com/tylergannon/axolotl@latest
```

For a local sibling checkout, use these commands instead.

```sh
go mod edit -replace github.com/tylergannon/axolotl=../axolotl
go get github.com/tylergannon/axolotl@v0.0.0
```

Import the root as `axi "github.com/tylergannon/axolotl"` and the adapter from the corresponding subpackage. Run `go mod tidy` after adding imports.

### Standard flag

```go
func main() {
    os.Exit(axi.Run(os.Args, "1.0.0", os.Stdout, run))
}

func run(out io.Writer, args []string) error {
    cmd := axiflag.New("tasks view [--full] <id>", "Show one task")
    cmd.Examples = []string{"tasks view 42", "tasks view --full 42"}
    cmd.NArgs = 1
    full := cmd.Bool("full", false, "Show the complete body")
    cmd.Run = func(out io.Writer, ids []string) error {
        return view(out, ids[0], *full)
    }
    return cmd.Execute(out, args)
}
```

`Command` embeds a fresh `*flag.FlagSet` with `ContinueOnError`. Set `Required` to a slice of flag names without dashes. `NArgs` defaults to zero. Dispatch subcommands inside `run`, then call the selected command's `Execute`. Put flags before operands. Use `--` before literal dash-prefixed operands.

### Cobra

```go
func main() {
    os.Exit(axi.Run(os.Args, "1.0.0", os.Stdout, axicobra.Commands(newRoot)))
}
```

Return a fresh `*cobra.Command` tree from `newRoot`. Populate `Use`, `Short`, `Example`, flags and `RunE`. Write to `cmd.OutOrStdout()`. Declare `Args` for commands that accept operands. The adapter defaults to `cobra.NoArgs`, validates required flags before pre-run hooks, provides TOON help and suppresses automatic completion commands and usage dumps. Keep validators free of side effects. Use `axi.Usage(message, hint)` for input errors and `axi.Failure(message, hint)` for operational errors. Untranslated handler errors produce a generic failure.

## Zig

Fetch the package from the consuming project's root.

```sh
zig fetch --save=axolotl git+https://github.com/tylergannon/axolotl.git
```

For a local sibling checkout, add `.axolotl = .{ .path = "../axolotl" }` to `.dependencies` in `build.zig.zon`. For either installation, import the public module in `build.zig`.

```zig
const dep = b.dependency("axolotl", .{ .target = target, .optimize = optimize });
exe.root_module.addImport("axolotl", dep.module("axolotl"));
```

```zig
const std = @import("std");
const axi = @import("axolotl");

pub fn main(init: std.process.Init) u8 {
    return axi.run(init, "1.0.0", view);
}

const View = axi.Command(.{
    .usage = "view [--full] <id>",
    .description = "Show one task",
    .flags = "--full  Show the complete body (default false)",
    .positionals = 1,
    .examples = &.{ "view 42", "view --full 42" },
});

fn view(ctx: axi.Context) !void {
    const parsed = try View.parse(ctx);
    const id = parsed.positionals[0][0];
    if (id.len == 0) try ctx.usage("Missing ID", "Run view <id>");
    try ctx.write(.{ .id = id, .full = parsed.args.full != 0 });
}
```

`flags` takes zig-clap option declarations. Axolotl adds help and checks the exact positional count. Validate required values and combinations before doing work. Parsed values borrow the process arguments or live in `ctx.arena`. For custom parsers, consume `ctx.args` directly. For subcommands, pass a copy of the context with the command name removed from `args`. The module also exposes `axi.clap`.

## AXI behavior

- Pass the original argv once. Bare `-v`, `-V` and `--version` print the version and skip command construction. Other invocations reach the handler with the executable name removed.
- Use `axi.Home` or `ctx.home` before live top-level data on the no-argument path. `axi.Write` and `ctx.write` encode JSON-shaped values as [TOON](https://toonformat.dev/reference/spec.html). Go accepts `toon` or `json` tags. Zig uses [json.zig](https://github.com/tylergannon/json.zig) and needs typed runtime fields.
- Keep lists small, include total counts and state empty results explicitly. Offer `--fields`. For long text, use `axi.Preview(text, 1000, fullCommand)` or `try axi.preview(ctx.arena, text, 1000, full_command)`. Limit zero returns full text. Include the returned hint only when present.
- Send data, help and actionable errors to stdout. Reserve stderr for diagnostics. Return 0 for success and no-ops, 1 for operational failures and 2 for usage errors. In Zig use `try ctx.failure(message, hint)` or `try ctx.usage(message, hint)`.
- The application supplies live state, suggestions, domain validation, safe input sources and any opt-in session hooks. See the [Axolotl skill](skills/axolotl/SKILL.md) for the implementation checklist. Install with `npx skills add tylergannon/axolotl --skill axolotl`.

## Invocation log

Both implementations append to `$XDG_STATE_HOME/axolotl/invocations.jsonl`. If the state root is absent or relative, they use `$HOME/.local/state/axolotl/invocations.jsonl`. They never fall back to the working directory. Each line is a JSON object.

```json
{"ts_ms":1780000000000,"argv":["tasks","create","--title","a, b\nc",""]}
```

`ts_ms` is Unix time in milliseconds. `argv[0]` is the program as invoked. JSON escaping preserves separators, whitespace, quotes, newlines and empty arguments. The original shell quoting is unavailable. If any argument contains invalid UTF-8, the line has `argv_base64` in place of `argv`, with every argument individually encoded in standard padded Base64. Both forms are recoverable in full.

New directories request mode `0700` and files `0600`. Writers take the same exclusive advisory lock on a local filesystem. Zig uses `std.Io`, Go uses the standard library's `syscall.Flock`. The log includes help, version probes and rejected input. No environment values, stdin contents, command output or exit status are collected separately. There is no network transport or automatic rotation. Treat accumulated logs as private data.

Logging is best effort. Unavailable storage or a non-private log file does not change stdout or the exit code. For custom entry points that need to handle log errors directly, call Go's `axi.Record(os.Args)` or Zig's `axi.record(io, gpa, env, argv)` once before parsing. Do not combine this with the runner.

## Verify

```sh
zig build test
go test ./...
go vet ./...
go test -race -tags=integration -count=1 ./...
```

The integration suite builds all three examples, decodes their stdout, checks argument round trips and races concurrent processes against the same temporary log.

## License

[MIT](LICENSE) © 2026 Tyler Gannon.
