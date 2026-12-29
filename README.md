# Axolotl

Axolotl gives Zig and Go command-line tools a common Agent eXperience Interface (AXI). Wrap the process entry point once. Each invocation gets a local log record, a fast version check, structured TOON output helpers and consistent exit codes.

**Never put secrets in command-line arguments.** Axolotl logs the complete argument vector before validation, without redaction. This includes unknown flags, positional text, expanded shell variables, URLs, prompts and arguments after `--`. Quoting a value does nothing to hide it. Use stdin, a protected file, a credential store or an environment variable read by the program. Pass only a file path or variable name on the command line. Audit existing CLIs before adoption.

## Run the examples

The three `here` examples show the active directory and its basename together. Build from this checkout with Zig 0.17.1 and Go 1.23 or newer. The examples and mixed Go/Zig ledger have been exercised on macOS arm64.

```sh
export XDG_STATE_HOME="$(mktemp -d)"
zig build example
./zig-out/bin/here
./zig-out/bin/here --help
./zig-out/bin/here --manual
go run ./examples/flag --base
go run ./examples/cobra --format json
cat "$XDG_STATE_HOME/axolotl/invocations.log"
```

The example's root help shows the live view and a copyable manual command. The manual lists flags and examples. The `--base` response retains its single `directory` field. `--format json` and `--format toon` select result encoding. Help, manuals, and diagnostics use TOON, and version probes print a bare version.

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

Use `cmd.Reference()` to render the same declarations in an app-owned manual. For a contextual root help view, route root help in your handler before calling the leaf parser.

### Cobra

```go
func main() {
    os.Exit(axi.Run(os.Args, "1.0.0", os.Stdout, axicobra.Commands(newRoot)))
}
```

Return a fresh `*cobra.Command` tree from `newRoot`. Populate `Use`, `Short`, `Example`, flags and `RunE`. Write to `cmd.OutOrStdout()`. Declare `Args` for commands that accept operands. The adapter defaults to `cobra.NoArgs`, validates required flags before pre-run hooks, provides TOON help and suppresses automatic completion commands and usage dumps. Keep validators free of side effects. Use `axi.Usage(message, hint)` for input errors and `axi.Failure(message, hint)` for operational errors. Untranslated handler errors produce a generic failure.

Use `axicobra.CommandsWithHelp(newRoot, renderHelp)` when the application owns the help response. The renderer receives the resolved command and returns an error. It can show live context at the root and use `axicobra.Reference(cmd)` for leaves or an app-owned manual. The adapter owns Cobra's default help command and error rendering.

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

Use `try View.writeReference(ctx)` for a command-local manual driven by the same declarations. Route contextual root help in your handler.

When an output field is a literal, give it a runtime field in a named type. For example, `const Summary = struct { count: usize }; try ctx.write(Summary{ .count = 0 });` also works with `ctx.writeJson`.

## AXI behavior

- Pass the original argv once. Bare `-v`, `-V` and `--version` print the version and skip command construction. Other invocations reach the handler with the executable name removed.
- Compose live top-level data with `axi.Identify` or `ctx.identify`. `axi.Home` and `ctx.home` also write those fields directly as TOON. `axi.Write` and `ctx.write` encode JSON-shaped values as [TOON](https://toonformat.dev/reference/spec.html). Go accepts `toon` or `json` tags. For explicit JSON, encode the entire response once with Go's `json.Encoder` or Zig's `ctx.writeJson`. Zig uses [json.zig](https://github.com/tylergannon/json.zig) and needs typed runtime fields.
- Let root help show the live context with a copyable manual breadcrumb. Keep a full reference and any scoped equivalents where an application has subcommands. Choose the CLI's format flags and which responses honor them. Preserve scope in next commands and quote executable paths containing spaces or shell metacharacters.
- Keep lists small, include total counts and state empty results explicitly. Offer `--fields`. For long text, use `axi.Preview(text, 1000, fullCommand)` or `try axi.preview(ctx.arena, text, 1000, full_command)`. Limit zero returns full text. Include the returned hint only when present.
- Send data, help and actionable errors to stdout. Reserve stderr for diagnostics. Return 0 for success and no-ops, 1 for operational failures and 2 for usage errors. In Zig use `try ctx.failure(message, hint)` or `try ctx.usage(message, hint)`.
- The application supplies live state, suggestions, domain validation, safe input sources and any opt-in session hooks. See the [Axolotl skill](skills/axolotl/SKILL.md) for the implementation checklist. Install with `npx skills add tylergannon/axolotl --skill axolotl`.

## Existing CLI entry points

Use Go's `axi.RunStatus(os.Args, run)` or Zig's `axi.runStatus(init, run)` to add the ledger to an existing CLI. The Go callback is `func() int`, and the Zig callback is `fn (std.process.Init) u8`. Return the native status after writing and flushing the command's output. The status runner does not parse arguments, handle help, or render errors on the caller's behalf.

## Invocation log

Both implementations append to `$XDG_STATE_HOME/axolotl/invocations.log`. If the state root is absent or relative, they use `$HOME/.local/state/axolotl/invocations.log`. Existing JSONL and TSV ledgers stay in place.

Each physical line starts with eight space-separated fields in order: `ts_ms caller caller_source session invocation_id event exit_code duration_ms`. A dash marks an absent field. Session labels are quoted, so `"-"` is a literal label. On an attempt the remaining fields are individually double-quoted arguments, starting with the program. Commas and spaces inside a quoted argument are literal. Decode `\\`, `\"`, `\t`, `\n`, `\r`, and `\xhh` inside arguments. Hex escapes represent bytes, so binary arguments round-trip without a separate encoding. An empty argument appears as `""`.

```text
1780000000000 codex explicit "synthetic-review" 1c6b7a8d993e40b291b7833eb7c02419 attempt - - "tasks" "--help"
- - - - 1c6b7a8d993e40b291b7833eb7c02419 result 0 3
```

The runner appends an attempt before parsing and a result on return, including Zig's stdout flush. Results contain the exit code and monotonic milliseconds when available. Join by invocation ID across interleaved writers. Direct `Record` calls leave the ID absent. An attempt without a result has an unknown outcome.

```sh
rg -n -- '"--help"|"--manual"' "$XDG_STATE_HOME/axolotl/invocations.log"
awk '$2 == "codex" && $6 == "attempt"' "$XDG_STATE_HOME/axolotl/invocations.log"
```

### Caller attribution

`caller` identifies the agent issuing the invocation. The executable name and provider selected by its arguments play no role. Values are `claude`, `codex`, `antigravity`, `manual`, and `unknown`.

- An explicit `AXOLOTL_CALLER` takes precedence. Values use lowercase. The aliases `openai`, `agy`, and `shell` normalize to `codex`, `antigravity`, and `manual`. An invalid or empty explicit value produces `unknown` and suppresses inference. A valid value has `caller_source: "explicit"`.
- With no explicit value, a single native marker gives `caller_source: "inferred"`. The recognized signals are `CLAUDECODE=1` for Claude Code, a nonempty `CODEX_THREAD_ID` for Codex, and `ANTIGRAVITY_AGENT=1` for Antigravity. Conflicting or absent signals give `caller: "unknown"` and `caller_source: "unknown"`. The marker values and native session IDs are not copied to the ledger.
- Scope `AXOLOTL_CALLER` and an opaque, non-sensitive `AXOLOTL_SESSION` to the provider child environment when launching an agent. This keeps the parent invocation attributable to its own caller. Use `AXOLOTL_CALLER=manual` for a known manual invocation. These labels are diagnostic hints and are not authentication.

Set `AXOLOTL_LOG=0` in the environment to disable both writes before any state access. Logging is enabled by default. For a controlled evaluation, set `AXOLOTL_SESSION` to an opaque non-sensitive label shared by the related invocations. Labels must contain 1–64 ASCII letters, digits, periods, underscores, or hyphens. Other values are ignored. Valid labels appear as `session` on attempts. The ledger emits only this validated label and the normalized caller attribution from the environment. Stdin, output, process ancestry and surrounding shell commands are outside the record.

New directories request mode `0700` and files `0600`. Writers take the same exclusive advisory lock for each append on a local filesystem. Zig uses `std.Io`, Go uses the standard library's `syscall.Flock`. Writers release the lock while running the command. The two writes use the same open file. If an external process renames the ledger while a command runs, its result follows the attempt into the renamed file. The ledger is local and has no automatic rotation.

Logging is best effort. Each append retries a busy lock for up to 50 ms. A busy ledger can leave an attempt unrecorded or a recorded attempt without a result. Unavailable storage, a non-private log file, or lock contention leaves stdout and the exit code intact. Custom entry points can call Go's `axi.Record(os.Args)` or Zig's `axi.record(io, gpa, env, argv)` once before parsing to record an attempt and handle write errors directly. The runners already record their own attempt.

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
