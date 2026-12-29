//! Local plain-text attempts and runner results.
const std = @import("std");
const Io = std.Io;
const Allocator = std.mem.Allocator;
const Args = []const []const u8;
const filename = "invocations.log";

fn absolute(path: ?[]const u8) ?[]const u8 {
    const p = path orelse return null;
    return if (std.fs.path.isAbsolute(p)) p else null;
}

fn directory(arena: Allocator, env: *const std.process.Environ.Map) ![]const u8 {
    if (absolute(env.get("XDG_STATE_HOME"))) |state|
        return std.fs.path.join(arena, &.{ state, "axolotl" });
    const home = absolute(env.get("HOME")) orelse return error.NoStateDirectory;
    return std.fs.path.join(arena, &.{ home, ".local", "state", "axolotl" });
}

fn sessionLabel(value: ?[]const u8) ?[]const u8 {
    const label = value orelse return null;
    if (label.len == 0 or label.len > 64) return null;
    for (label) |c| {
        if (!std.ascii.isAlphanumeric(c) and c != '.' and c != '_' and c != '-') return null;
    }
    return label;
}

const Caller = struct {
    name: []const u8 = "unknown",
    source: []const u8 = "unknown",
};

fn detectCaller(env: *const std.process.Environ.Map) Caller {
    const eql = std.mem.eql;
    if (env.get("AXOLOTL_CALLER")) |value| {
        for ([_][2][]const u8{
            .{ "claude", "claude" },           .{ "codex", "codex" },     .{ "openai", "codex" },
            .{ "antigravity", "antigravity" }, .{ "agy", "antigravity" }, .{ "manual", "manual" },
            .{ "shell", "manual" },            .{ "unknown", "unknown" },
        }) |entry| {
            if (eql(u8, value, entry[0])) return .{ .name = entry[1], .source = "explicit" };
        }
        return .{};
    }
    const claude = eql(u8, env.get("CLAUDECODE") orelse "", "1");
    const codex = if (env.get("CODEX_THREAD_ID")) |id| id.len != 0 else false;
    const antigravity = eql(u8, env.get("ANTIGRAVITY_AGENT") orelse "", "1");
    if (claude and !codex and !antigravity) return .{ .name = "claude", .source = "inferred" };
    if (!claude and codex and !antigravity) return .{ .name = "codex", .source = "inferred" };
    if (!claude and !codex and antigravity) return .{ .name = "antigravity", .source = "inferred" };
    return .{};
}

fn encode(arena: Allocator, timestamp: i64, argv: Args, session: ?[]const u8, id: ?[]const u8, caller: Caller) ![]const u8 {
    var line: Io.Writer.Allocating = .init(arena);
    try line.writer.print("{d} {s} {s}", .{ timestamp, caller.name, caller.source });
    if (session) |label| {
        try writeArg(&line.writer, label);
    } else {
        try line.writer.writeAll(" -");
    }
    try line.writer.print(" {s} attempt - -", .{id orelse "-"});
    for (argv) |arg| {
        try writeArg(&line.writer, arg);
    }
    try line.writer.writeByte('\n');
    return line.written();
}

/// Escape bytes rather than runes so any OS argument can be recovered exactly.
fn writeArg(writer: *Io.Writer, arg: []const u8) !void {
    const digits = "0123456789abcdef";
    try writer.writeAll(" \"");
    for (arg) |c| switch (c) {
        '"', '\\' => try writer.writeAll(&.{ '\\', c }),
        '\t' => try writer.writeAll("\\t"),
        '\n' => try writer.writeAll("\\n"),
        '\r' => try writer.writeAll("\\r"),
        0x20...0x21, 0x23...0x5b, 0x5d...0x7e => try writer.writeByte(c),
        else => try writer.writeAll(&.{ '\\', 'x', digits[c >> 4], digits[c & 0xf] }),
    };
    try writer.writeByte('"');
}

/// Record a full argv (including argv[0]) unless AXOLOTL_LOG=0.
/// AXOLOTL_SESSION can attach an opaque correlation label.
/// Call only when bypassing run.
pub fn record(io: Io, gpa: Allocator, env: *const std.process.Environ.Map, argv: Args) !void {
    _ = try writeAttempt(io, gpa, env, argv, false);
}

pub const Attempt = struct {
    file: Io.File,
    id: [32]u8,
    started: Io.Timestamp,

    pub fn close(attempt: Attempt, io: Io) void {
        attempt.file.close(io);
    }

    pub fn complete(attempt: Attempt, io: Io, status: u8) !void {
        const finished = Io.Timestamp.now(io, .awake);
        const elapsed = attempt.started.durationTo(finished);
        var buffer: [160]u8 = undefined;
        var writer: Io.Writer = .fixed(&buffer);
        try writer.print("- - - - {s} result {d} ", .{ &attempt.id, status });
        if (attempt.started.nanoseconds > 0 and elapsed.nanoseconds >= 0) {
            try writer.print("{d}", .{elapsed.toMilliseconds()});
        } else {
            try writer.writeByte('-');
        }
        try writer.writeByte('\n');
        try appendLine(io, attempt.file, writer.buffered());
    }
};

fn invocationID(io: Io) ?[32]u8 {
    var bytes: [16]u8 = undefined;
    io.randomSecure(&bytes) catch return null;
    return std.fmt.bytesToHex(bytes, .lower);
}

pub fn writeAttempt(io: Io, gpa: Allocator, env: *const std.process.Environ.Map, argv: Args, track_outcome: bool) !?Attempt {
    if (std.mem.eql(u8, env.get("AXOLOTL_LOG") orelse "", "0")) return null;
    const timestamp = Io.Timestamp.now(io, .real).toMilliseconds();
    const started = if (track_outcome) Io.Timestamp.now(io, .awake) else Io.Timestamp.zero;
    var scratch = std.heap.ArenaAllocator.init(gpa);
    defer scratch.deinit();
    const arena = scratch.allocator();
    const path = try directory(arena, env);
    const id = if (track_outcome) invocationID(io) else null;
    const line = try encode(arena, timestamp, argv, sessionLabel(env.get("AXOLOTL_SESSION")), if (id) |*value| value else null, detectCaller(env));
    const dir = try Io.Dir.cwd().createDirPathOpen(io, path, .{
        .permissions = .fromMode(0o700),
        .open_options = .{ .follow_symlinks = false },
    });
    defer dir.close(io);
    const file = try openLedger(io, dir);
    errdefer file.close(io);
    // Do not keep a closed standard descriptor occupied across dispatch.
    const standard = file.handle == Io.File.stdin().handle or file.handle == Io.File.stdout().handle or file.handle == Io.File.stderr().handle;
    try appendLine(io, file, line);
    if (!standard and id != null) {
        return .{ .file = file, .id = id.?, .started = started };
    }
    file.close(io);
    return null;
}

fn openLedger(io: Io, dir: Io.Dir) !Io.File {
    return dir.createFile(io, filename, .{
        .exclusive = true,
        .permissions = .fromMode(0o600),
    }) catch |err| switch (err) {
        error.PathAlreadyExists => blk: {
            const info = try dir.statFile(io, filename, .{ .follow_symlinks = false });
            if (info.kind != .file) return error.InvalidLogFile;
            break :blk try dir.openFile(io, filename, .{
                .mode = .write_only,
                .follow_symlinks = false,
            });
        },
        else => return err,
    };
}

fn lockLedger(io: Io, file: Io.File) !void {
    const deadline = Io.Timestamp.now(io, .awake).addDuration(.fromMilliseconds(50));
    while (!try file.tryLock(io, .exclusive)) {
        const remaining = Io.Timestamp.now(io, .awake).durationTo(deadline);
        if (remaining.nanoseconds <= 0) return error.WouldBlock;
        try io.sleep(.fromNanoseconds(@min(remaining.nanoseconds, 2 * std.time.ns_per_ms)), .awake);
    }
}

fn appendLine(io: Io, file: Io.File, line: []const u8) !void {
    // Take the same exclusive lock as Go before measuring the file.
    try lockLedger(io, file);
    defer file.unlock(io);
    const stat = try file.stat(io);
    if (stat.kind != .file or stat.permissions.toMode() & 0o077 != 0) return error.InvalidLogFile;
    try file.writePositionalAll(io, line, stat.size);
}

test "one line, including empty arguments and control characters" {
    var scratch = std.heap.ArenaAllocator.init(std.testing.allocator);
    defer scratch.deinit();
    const arena = scratch.allocator();
    const line = try encode(arena, 42, &.{ "tool", "", "a\nb\t", "a b" }, null, null, .{});
    try std.testing.expectEqualStrings("42 unknown unknown - - attempt - - \"tool\" \"\" \"a\\nb\\t\" \"a b\"\n", line);
    try std.testing.expectEqualStrings("7 codex explicit \"-\" - attempt - - \"a\" \"\\xff\" \"\"\n", try encode(arena, 7, &.{ "a", "\xff", "" }, "-", null, .{ .name = "codex", .source = "explicit" }));
}

test "successive writes append" {
    var tmp = std.testing.tmpDir(.{});
    defer tmp.cleanup();
    const io = std.testing.io;
    const file = try openLedger(io, tmp.dir);
    defer file.close(io);
    try appendLine(io, file, "a\n");
    try appendLine(io, file, "b\n");
    var buf: [8]u8 = undefined;
    try std.testing.expectEqualStrings("a\nb\n", try tmp.dir.readFile(io, filename, &buf));
}

test "allocation failure leaves no resources behind" {
    var env = std.process.Environ.Map.init(std.testing.allocator);
    defer env.deinit();
    try env.put("HOME", "/unused");
    var failing = std.testing.FailingAllocator.init(std.testing.allocator, .{ .fail_index = 0 });
    try std.testing.expectError(error.OutOfMemory, record(std.testing.io, failing.allocator(), &env, &.{"here"}));
    try env.put("AXOLOTL_LOG", "0");
    try record(std.testing.io, failing.allocator(), &env, &.{"here"});
}
