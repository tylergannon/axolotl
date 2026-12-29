---
name: axolotl
description: Build, migrate, or review agent-facing Zig and Go CLIs with Axolotl, TOON output, standard AXI behavior, and local invocation logs. Use for zig-clap, Go flag, or Cobra entry points.
---

# Build an AXI with Axolotl

**Never put secrets in command-line arguments.** Axolotl records every argument before validation, without redaction. That includes rejected input, inline assignments, positional text, URLs, prompt bodies, shell-expanded values and everything after `--`. Quoting and Base64 provide no confidentiality. Before migrating a CLI, replace any secret-bearing argument with stdin, a protected file, a credential store or an environment variable read by the process. Avoid copying sensitive contents into examples, suggested commands or test fixtures.

Read the [TOON specification](https://toonformat.dev/reference/spec.html) before building output. Apply the AXI skill when available.

## Wire the entry point once

Use the repository's pinned library version. Preserve the original argv including the executable name. The runner records one attempt before parsing and appends the runner status on normal return. Bare `-v`, `-V` and `--version` print just the version and a newline. Keep service initialization and command construction off this path. Never also log inside a command, parser or hook.

- **Go** — use the single module `github.com/tylergannon/axolotl`, imported as `axi`. Call `os.Exit(axi.Run(os.Args, version, os.Stdout, handler))` from main. A handler receives `(out io.Writer, args []string)` and returns an error.
- **Go flag** — import the module's `axiflag` package. Inside the handler select a leaf, create `cmd := axiflag.New(usage, description)`, register flags on its embedded FlagSet, supply `Examples`, `NArgs`, `Required` and `Run`, then return `cmd.Execute(out, args)`. Put options before positionals.
- **Cobra** — pass `axicobra.Commands(newRoot)` as the handler. Return a fresh command tree. Set `Use`, `Short`, `Example`, `Args` and `RunE`. The default accepts no operands. Write to `cmd.OutOrStdout()`. Avoid separate calls to `Execute` and logging in `PersistentPreRun`.
- **Zig 0.17.1** — import the dependency module `axolotl` as `axi`. In `main(init: std.process.Init) u8` return `axi.run(init, version, handle)`. In `fn handle(ctx: axi.Context) !void`, use `ctx.args` or `try MyCommand.parse(ctx)` where `MyCommand = axi.Command(.{ .usage = ..., .description = ..., .examples = ..., .flags = ..., .positionals = ... })`. Use zig-clap option declarations. Help and positional collection are automatic. Validate required options explicitly. Parsed values use the command arena or borrow argv.

## Shape the response

1. On no arguments, show executable identity and relevant live state. Use `axi.Identify` or `ctx.identify` to compose a response, or write a TOON prefix with `axi.Home` or `ctx.home`. Encode application values through `axi.Write` or `ctx.write`. Where scripts need JSON, choose an app-owned format flag and encode a single document with Go's `json.Encoder` or Zig's `ctx.writeJson`.
2. List a few useful fields, allow `--fields`, include the total and cheap status summaries, and state zero results with context. Suggest how to see remaining rows. Preview long bodies with `axi.Preview` or `axi.preview`. Show the full character count and a scoped `--full` command only on truncation.
3. Make root `--help` show the live view with a copyable `--manual` command. Give each subcommand concise help with defaults, requirements and examples. For app-owned help and manuals, use `axicobra.CommandsWithHelp` and `axicobra.Reference(cmd)`, `cmd.Reference()` with Go flag, or `try MyCommand.writeReference(ctx)` in Zig. Carry scope flags into useful next actions. Use placeholders for unknown values and quote the executable when needed. Leave self-contained answers alone.
4. Validate commands, flags and operands before contacting dependencies. List valid flags on unknown input. Give targeted migration hints for renamed options. Never prompt. Return actionable TOON errors on stdout through Go's `axi.Usage` or `axi.Failure`, or Zig's `try ctx.usage` or `try ctx.failure`. Reserve stderr for diagnostics. Use 0 for success including no-ops, 1 for operational failure and 2 for usage.
5. When live session context is useful, offer an explicit idempotent setup command for directory-scoped hooks. Keep setup opt-in. Ship an on-demand skill from the same static guidance as the home view and check it for drift.

## Verify at the process boundary

Run real binaries with a temporary absolute `XDG_STATE_HOME`. Inspect `$XDG_STATE_HOME/axolotl/invocations.log`. The fallback is `$HOME/.local/state/axolotl/invocations.log`. Prior JSONL and TSV ledgers stay in place. Each line starts with eight space-separated fields in order: `ts_ms caller caller_source session invocation_id event exit_code duration_ms`. A dash marks absence and literal session labels are quoted. Attempts then contain individually double-quoted argv entries starting with the program. Decode `\\`, `\"`, `\t`, `\n`, `\r`, and `\xhh` escapes as bytes. Keep the log private and local.

Set `AXOLOTL_LOG=0` to disable both writes before state access. Each append retries a busy lock for up to 50 ms. If the lock stays busy, the runner skips that write and keeps its normal output and status. Set `AXOLOTL_SESSION` to an opaque non-sensitive group label to include a `session` field on attempts. Use 1–64 ASCII letters, digits, dots, underscores, or hyphens. Join runner attempts to results by `invocation_id`. A result has `exit_code` and usually `duration_ms`. Old rows, direct `Record` calls, and attempts without a matching result have an unknown outcome. The result reflects the runner's status. Shell receipts still provide information about surrounding shell commands.

For an existing parser, use Go's `axi.RunStatus(os.Args, run)` or Zig's `axi.runStatus(init, run)` and return the native status after output flush. The original argv is logged before parsing.

Read rows with `event=attempt` in file order. For example, `awk '$2 == "codex" && $6 == "attempt"' invocations.log` filters Codex attempts. Set `AXOLOTL_CALLER=claude|codex|antigravity|manual|unknown` explicitly as applicable. `openai`, `agy`, and `shell` are aliases. Invalid or empty explicit values give `unknown`. Otherwise infer from a single `CLAUDECODE=1`, nonempty `CODEX_THREAD_ID`, or `ANTIGRAVITY_AGENT=1` marker. Conflicting or absent signals give `unknown`. Scope explicit caller and session labels to provider children. Treat the labels as diagnostic hints.

Test the home view, all three version probes, command help, bad flags, missing values, extra operands, no-ops and runtime failures. Assert stdout, stderr and status separately. Check arguments containing spaces, newlines, quotes and empty strings. Verify that an unavailable log leaves command behavior intact.
