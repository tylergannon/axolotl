//! AXI process boundary. The command borrows args and stdout for one call.
const std = @import("std");
const Io = std.Io;
const codec = @import("codec");
const log = @import("log.zig");
pub const clap = @import("clap");
pub const record = log.record;
const Args = []const []const u8;

pub const Identity = struct { bin: []const u8, description: []const u8 };

pub const Context = struct {
    io: Io,
    arena: std.mem.Allocator,
    env: *const std.process.Environ.Map,
    out: *Io.Writer,
    args: Args,

    /// Render a JSON-shaped value as a TOON document or top-level fields.
    pub fn write(ctx: Context, value: anytype) !void {
        try codec.Toon(@TypeOf(value)).encode(ctx.out, value);
        try ctx.out.writeByte('\n');
    }

    /// Render a JSON-shaped value as one JSON document.
    pub fn writeJson(ctx: Context, value: anytype) !void {
        try codec.Json(@TypeOf(value)).encode(ctx.out, value);
        try ctx.out.writeByte('\n');
    }

    /// Return identity fields using the command arena.
    pub fn identify(ctx: Context, description: []const u8) !Identity {
        const path = try std.process.executablePathAlloc(ctx.io, ctx.arena);
        var bin: []const u8 = path;
        if (ctx.env.get("HOME")) |dir| {
            if (std.fs.path.isAbsolute(dir)) {
                const home_dir = std.mem.trimEnd(u8, dir, &.{std.fs.path.sep});
                const prefix = if (underHome(path, home_dir))
                    home_dir
                else
                    Io.Dir.realPathFileAbsoluteAlloc(ctx.io, dir, ctx.arena) catch home_dir;
                if (underHome(path, prefix))
                    bin = try std.mem.concat(ctx.arena, u8, &.{ "~", path[prefix.len..] });
            }
        }
        return .{ .bin = bin, .description = description };
    }

    fn underHome(path: []const u8, dir: []const u8) bool {
        return dir.len > 0 and path.len > dir.len and path[dir.len] == std.fs.path.sep and std.mem.startsWith(u8, path, dir);
    }

    /// Write the TOON identity prefix before the caller's live home fields.
    pub fn home(ctx: Context, description: []const u8) !void {
        try ctx.write(try ctx.identify(description));
    }

    pub fn usage(ctx: Context, message: []const u8, help: []const u8) !noreturn {
        try ctx.write(.{ .@"error" = message, .help = help });
        return error.AxiUsage;
    }

    pub fn failure(ctx: Context, message: []const u8, help: []const u8) !noreturn {
        try ctx.write(.{ .@"error" = message, .help = help });
        return error.AxiFailure;
    }
};

/// The handler can dispatch subcommands using ctx.args or call Command.parse.
pub fn run(init: std.process.Init, version: []const u8, comptime handler: fn (Context) anyerror!void) u8 {
    const argv: Args = init.minimal.args.toSlice(init.arena.allocator()) catch return 1;
    const attempt = log.writeAttempt(init.io, init.gpa, init.environ_map, argv, true) catch null;
    defer if (attempt) |entry| entry.close(init.io);
    const status = runCommand(init, argv, version, handler);
    if (attempt) |entry| entry.complete(init.io, status) catch {};
    return status;
}

/// Record an existing CLI entry point without changing its parsing or output.
/// The handler returns the status after its own output has been flushed.
pub fn runStatus(init: std.process.Init, comptime handler: fn (std.process.Init) u8) u8 {
    var scratch = std.heap.ArenaAllocator.init(init.gpa);
    const argv: ?Args = init.minimal.args.toSlice(scratch.allocator()) catch null;
    const attempt = if (argv) |args| log.writeAttempt(init.io, init.gpa, init.environ_map, args, true) catch null else null;
    scratch.deinit();
    defer if (attempt) |entry| entry.close(init.io);
    const status = handler(init);
    if (attempt) |entry| entry.complete(init.io, status) catch {};
    return status;
}

fn runCommand(init: std.process.Init, argv: Args, version: []const u8, comptime handler: fn (Context) anyerror!void) u8 {
    var buffer: [4096]u8 = undefined;
    var stdout = Io.File.stdout().writerStreaming(init.io, &buffer);
    const ctx: Context = .{
        .io = init.io,
        .arena = init.arena.allocator(),
        .env = init.environ_map,
        .out = &stdout.interface,
        .args = if (argv.len == 0) &.{} else argv[1..],
    };
    const dispatched = dispatch(ctx, version, handler);
    return if (ctx.out.flush()) |_| dispatched else |_| 1;
}

fn dispatch(ctx: Context, version: []const u8, comptime handler: fn (Context) anyerror!void) u8 {
    if (ctx.args.len == 1) {
        for ([_][]const u8{ "-v", "-V", "--version" }) |flag| {
            if (std.mem.eql(u8, ctx.args[0], flag)) {
                ctx.out.print("{s}\n", .{version}) catch return 1;
                return 0;
            }
        }
    }
    handler(ctx) catch |err| switch (err) {
        error.AxiHelp => return 0,
        error.AxiUsage => return 2,
        error.AxiFailure, error.WriteFailed => return 1,
        else => {
            ctx.failure("Command failed", "Check the input and retry") catch {};
            return 1;
        },
    };
    return 0;
}

pub const Spec = struct {
    usage: []const u8,
    description: []const u8,
    examples: Args,
    /// zig-clap option declarations. Help and positional collection are automatic.
    flags: []const u8 = "",
    positionals: usize = 0,
};

/// A command with typed zig-clap flags and an exact positional count.
pub fn Command(comptime spec: Spec) type {
    return struct {
        const help_flag = "-h, --help  Show command help";
        const options = if (spec.flags.len == 0) help_flag else help_flag ++ "\n" ++ spec.flags;
        const params = clap.parseParamsComptime(options ++ "\n<str>...\n");
        pub const Result = clap.ResultEx(clap.Help, &params, clap.parsers.default);

        /// The result and parser scratch live in ctx.arena.
        pub fn parse(ctx: Context) !Result {
            var iter: clap.args.SliceIterator = .{ .args = ctx.args };
            var diag: clap.Diagnostic = .{};
            const result = clap.parseEx(clap.Help, &params, clap.parsers.default, &iter, .{
                .allocator = ctx.arena,
                .diagnostic = &diag,
            }) catch |err| {
                if (err == error.OutOfMemory) return err;
                const message = switch (err) {
                    error.InvalidArgument => "Unknown option",
                    error.MissingValue => "Missing value for",
                    error.DoesntTakeValue => "Unexpected value for",
                    else => "Invalid value",
                };
                const name = diag.name.longest();
                if (!std.unicode.utf8ValidateSlice(name.name)) try invalid(ctx, "Invalid option encoding");
                const detail = try std.fmt.allocPrint(ctx.arena, "{s} {s}{s}", .{ message, name.kind.prefix(), name.name });
                try invalid(ctx, std.mem.trimEnd(u8, detail, " "));
            };
            if (result.args.help != 0) {
                try writeReference(ctx);
                return error.AxiHelp;
            }
            const count = result.positionals[0].len;
            if (count != spec.positionals) {
                const message = try std.fmt.allocPrint(ctx.arena, "Expected {d} positional argument{s}, got {d}", .{
                    spec.positionals, if (spec.positionals == 1) "" else "s", count,
                });
                try invalid(ctx, message);
            }
            return result;
        }

        /// Write the command's declared reference independently of parsing.
        pub fn writeReference(ctx: Context) !void {
            const Help = struct { usage: []const u8, description: []const u8, flags: []const u8, examples: Args };
            try ctx.write(Help{
                .usage = spec.usage,
                .description = spec.description,
                .flags = options,
                .examples = spec.examples,
            });
        }

        fn invalid(ctx: Context, message: []const u8) !noreturn {
            return ctx.usage(message, spec.usage ++ "\n" ++ options);
        }
    };
}

test {
    _ = @import("log.zig");
}

test "typed flags, validation and the version fast path" {
    const TestCommand = struct {
        const View = Command(.{
            .usage = "tasks view <id> [--limit N]",
            .description = "Read a task",
            .examples = &.{ "tasks view 1", "tasks view 1 --limit 5" },
            .flags = "--limit <usize>  Row count (default 1)",
            .positionals = 1,
        });

        fn handle(ctx: Context) !void {
            const parsed = try View.parse(ctx);
            const limit = parsed.args.limit orelse 1;
            if (limit == 0) try ctx.usage("Limit is zero", "Use --limit 1");
            if (limit == 10) return error.PrivateDependency;
            try ctx.write(.{ .id = parsed.positionals[0][0], .limit = limit });
        }
    };
    const Case = struct { Args, u8, []const u8 };
    const cases = [_]Case{
        .{ &.{"-V"}, 0, "2.0.0\n" },
        .{ &.{"--help"}, 0, "examples[2]" },
        .{ &.{ "first", "--limit=3" }, 0, "id: first\nlimit: 3\n" },
        .{ &.{ "first", "--limit=bad" }, 2, "Invalid value" },
        .{ &.{ "first", "--limit=0" }, 2, "Use --limit 1" },
        .{ &.{ "first", "--limit=10" }, 1, "Command failed" },
        .{ &.{"--lim"}, 2, "--limit" },
        .{ &.{ "first", "--version" }, 2, "Unknown option --version" },
        .{ &.{ "first", "second" }, 2, "Expected 1 positional" },
        .{ &.{}, 2, "Expected 1 positional" },
    };
    var env = std.process.Environ.Map.init(std.testing.allocator);
    defer env.deinit();
    for (cases) |case| {
        var arena = std.heap.ArenaAllocator.init(std.testing.allocator);
        defer arena.deinit();
        var out: Io.Writer.Allocating = .init(std.testing.allocator);
        defer out.deinit();
        const ctx: Context = .{
            .io = std.testing.io,
            .arena = arena.allocator(),
            .env = &env,
            .out = &out.writer,
            .args = case[0],
        };
        try std.testing.expectEqual(case[1], dispatch(ctx, "2.0.0", TestCommand.handle));
        try std.testing.expect(std.mem.find(u8, out.written(), case[2]) != null);
    }
}

pub const Preview = struct {
    body: []const u8,
    hint: ?[]const u8 = null,
};

/// A zero limit requests full text. The result borrows text or uses arena.
pub fn preview(arena: std.mem.Allocator, text: []const u8, limit: usize, full_command: []const u8) !Preview {
    if (limit == 0 or text.len <= limit) return .{ .body = text };
    const view = try std.unicode.Utf8View.init(text);
    var it = view.iterator();
    const prefix = it.peek(limit);
    if (prefix.len == text.len) return .{ .body = text };
    const count = limit + try std.unicode.utf8CountCodepoints(text[prefix.len..]);
    return .{
        .body = try std.mem.concat(arena, u8, &.{ prefix, "…" }),
        .hint = try std.fmt.allocPrint(arena, "Truncated, {d} characters total. Run {s}", .{ count, full_command }),
    };
}

test "preview counts Unicode code points and offers help only for truncated text" {
    var arena = std.heap.ArenaAllocator.init(std.testing.allocator);
    defer arena.deinit();
    const text = "a界🦎z";
    for ([_]usize{ 0, 4, 100 }) |limit| {
        const full = try preview(arena.allocator(), text, limit, "unused");
        try std.testing.expectEqualStrings(text, full.body);
        try std.testing.expect(full.hint == null);
    }
    const partial = try preview(arena.allocator(), text, 3, "show --full");
    try std.testing.expectEqualStrings("a界🦎…", partial.body);
    try std.testing.expectEqualStrings("Truncated, 4 characters total. Run show --full", partial.hint.?);
}
