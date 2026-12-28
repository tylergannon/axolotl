---
name: axolotl
description: Build, migrate, or review agent-facing Zig and Go CLIs with Axolotl, TOON output, standard AXI behavior, and local invocation logs. Use for zig-clap, Go flag, or Cobra entry points.
---

# Build an AXI with Axolotl

**Never put secrets in command-line arguments.** Axolotl records every argument before validation, without redaction. That includes rejected input, inline assignments, positional text, URLs, prompt bodies, shell-expanded values and everything after `--`. Quoting and Base64 provide no confidentiality. Before migrating a CLI, replace any secret-bearing argument with stdin, a protected file, a credential store or an environment variable read by the process. Avoid copying sensitive contents into examples, suggested commands or test fixtures.

Read the [TOON specification](https://toonformat.dev/reference/spec.html) before building output. Apply the AXI skill when available.

## Wire the entry point once

Use the repository's pinned library version. Preserve the original argv including the executable name. The runner records once, then answers bare `-v`, `-V` and `--version` with just the version and a newline. Keep service initialization and command construction off this path. Never also log inside a command, parser or hook.

- **Go** — use the single module `github.com/tylergannon/axolotl`, imported as `axi`. Call `os.Exit(axi.Run(os.Args, version, os.Stdout, handler))` from main. A handler receives `(out io.Writer, args []string)` and returns an error.
- **Go flag** — import the module's `axiflag` package. Inside the handler select a leaf, create `cmd := axiflag.New(usage, description)`, register flags on its embedded FlagSet, supply `Examples`, `NArgs`, `Required` and `Run`, then return `cmd.Execute(out, args)`. Put options before positionals.
- **Cobra** — pass `axicobra.Commands(newRoot)` as the handler. Return a fresh command tree. Set `Use`, `Short`, `Example`, `Args` and `RunE`. The default accepts no operands. Write to `cmd.OutOrStdout()`. Avoid separate calls to `Execute` and logging in `PersistentPreRun`.
- **Zig 0.17.1** — import the dependency module `axolotl` as `axi`. In `main(init: std.process.Init) u8` return `axi.run(init, version, handle)`. In `fn handle(ctx: axi.Context) !void`, use `ctx.args` or `try MyCommand.parse(ctx)` where `MyCommand = axi.Command(.{ .usage = ..., .description = ..., .examples = ..., .flags = ..., .positionals = ... })`. Use zig-clap option declarations. Help and positional collection are automatic. Validate required options explicitly. Parsed values use the command arena or borrow argv.

## Shape the response

1. On no arguments, call `axi.Home` or `ctx.home` with a one-sentence description. Follow the executable identity with relevant live state. Emit structured data through `axi.Write` or `ctx.write`. Keep application values JSON-shaped until this boundary.
2. List a few useful fields, allow `--fields`, include the total and cheap status summaries, and state zero results with context. Suggest how to see remaining rows. Preview long bodies with `axi.Preview` or `axi.preview`. Show the full character count and a scoped `--full` command only on truncation.
3. Give each subcommand concise `--help` with defaults, requirements and two or three examples. Carry scope flags into useful next actions. Use placeholders for unknown values. Leave self-contained answers alone.
4. Validate commands, flags and operands before contacting dependencies. List valid flags on unknown input. Give targeted migration hints for renamed options. Never prompt. Return actionable TOON errors on stdout through Go's `axi.Usage` or `axi.Failure`, or Zig's `try ctx.usage` or `try ctx.failure`. Reserve stderr for diagnostics. Use 0 for success including no-ops, 1 for operational failure and 2 for usage.
5. When live session context is useful, offer an explicit idempotent setup command for directory-scoped hooks. Keep setup opt-in. Ship an on-demand skill from the same static guidance as the home view and check it for drift.

## Verify at the process boundary

Run real binaries with a temporary absolute `XDG_STATE_HOME`. Inspect `$XDG_STATE_HOME/axolotl/invocations.jsonl`. The default fallback is `$HOME/.local/state/axolotl/invocations.jsonl`. Expect one JSON line per process with `ts_ms` and the original `argv` array. For non-UTF-8 input decode each `argv_base64` item separately. Keep the log private and local.

Test the home view, all three version probes, command help, bad flags, missing values, extra operands, no-ops and runtime failures. Assert stdout, stderr and status separately. Check arguments containing spaces, newlines, quotes and empty strings. Verify that an unavailable log leaves command behavior intact.
