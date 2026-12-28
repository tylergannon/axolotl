//! One local JSON line per invocation. All allocations belong to this call.
const std = @import("std");
const codec = @import("codec");
const Io = std.Io;
const Allocator = std.mem.Allocator;
const Args = []const []const u8;
const filename = "invocations.jsonl";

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

const Invocation = struct { ts_ms: i64, argv: Args };
const BinaryInvocation = struct { ts_ms: i64, argv_base64: Args };

fn encode(arena: Allocator, timestamp: i64, argv: Args) ![]const u8 {
    var line: Io.Writer.Allocating = .init(arena);
    for (argv) |arg| {
        if (std.unicode.utf8ValidateSlice(arg)) continue;
        const encoder = std.base64.standard.Encoder;
        const encoded = try arena.alloc([]const u8, argv.len);
        for (argv, encoded) |raw, *dest| {
            dest.* = encoder.encode(try arena.alloc(u8, encoder.calcSize(raw.len)), raw);
        }
        try codec.Json(BinaryInvocation).encode(&line.writer, .{ .ts_ms = timestamp, .argv_base64 = encoded });
        break;
    } else {
        try codec.Json(Invocation).encode(&line.writer, .{ .ts_ms = timestamp, .argv = argv });
    }
    try line.writer.writeByte('\n');
    return line.written();
}

/// Record a full argv (including argv[0]). Call only when bypassing run.
pub fn record(io: Io, gpa: Allocator, env: *const std.process.Environ.Map, argv: Args) !void {
    var scratch = std.heap.ArenaAllocator.init(gpa);
    defer scratch.deinit();
    const arena = scratch.allocator();
    const path = try directory(arena, env);
    const line = try encode(arena, Io.Timestamp.now(io, .real).toMilliseconds(), argv);
    const dir = try Io.Dir.cwd().createDirPathOpen(io, path, .{
        .permissions = .fromMode(0o700),
        .open_options = .{ .follow_symlinks = false },
    });
    defer dir.close(io);
    try append(io, dir, line);
}

fn append(io: Io, dir: Io.Dir, line: []const u8) !void {
    // Take the same exclusive lock as Go before measuring the file.
    const file = dir.createFile(io, filename, .{
        .exclusive = true,
        .lock = .exclusive,
        .permissions = .fromMode(0o600),
    }) catch |err| switch (err) {
        error.PathAlreadyExists => blk: {
            const info = try dir.statFile(io, filename, .{ .follow_symlinks = false });
            if (info.kind != .file) return error.InvalidLogFile;
            break :blk try dir.openFile(io, filename, .{
                .mode = .write_only,
                .follow_symlinks = false,
                .lock = .exclusive,
            });
        },
        else => return err,
    };
    defer file.close(io);
    const stat = try file.stat(io);
    if (stat.kind != .file or stat.permissions.toMode() & 0o077 != 0) return error.InvalidLogFile;
    try file.writePositionalAll(io, line, stat.size);
}

test "one line, including empty arguments and control characters" {
    var scratch = std.heap.ArenaAllocator.init(std.testing.allocator);
    defer scratch.deinit();
    const arena = scratch.allocator();
    const line = try encode(arena, 42, &.{ "tool", "", "a\nb\t", "a b" });
    try std.testing.expectEqualStrings("{\"ts_ms\":42,\"argv\":[\"tool\",\"\",\"a\\nb\\t\",\"a b\"]}\n", line);
    try std.testing.expectEqualStrings("{\"ts_ms\":7,\"argv_base64\":[\"YQ==\",\"/w==\"]}\n", try encode(arena, 7, &.{ "a", "\xff" }));
}

test "successive writes append" {
    var tmp = std.testing.tmpDir(.{});
    defer tmp.cleanup();
    const io = std.testing.io;
    try append(io, tmp.dir, "a\n");
    try append(io, tmp.dir, "b\n");
    var buf: [8]u8 = undefined;
    try std.testing.expectEqualStrings("a\nb\n", try tmp.dir.readFile(io, filename, &buf));
}

test "allocation failure leaves no resources behind" {
    var env = std.process.Environ.Map.init(std.testing.allocator);
    defer env.deinit();
    try env.put("HOME", "/unused");
    var failing = std.testing.FailingAllocator.init(std.testing.allocator, .{ .fail_index = 0 });
    try std.testing.expectError(error.OutOfMemory, record(std.testing.io, failing.allocator(), &env, &.{"here"}));
}
