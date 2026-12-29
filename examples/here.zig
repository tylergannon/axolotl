const std = @import("std");
const axi = @import("axolotl");

const description = "Show the current directory";
const Here = axi.Command(.{
    .usage = "here [--base] [--format toon|json] [--manual]",
    .description = description,
    .flags =
    \\--base  Show only the last component
    \\--format <str>  Output format (toon or json, default toon)
    \\--manual  Show the complete reference
    ,
    .examples = &.{ "here", "here --base", "here --format json" },
});

pub fn main(init: std.process.Init) u8 {
    return axi.run(init, "1.0.0", here);
}

fn here(ctx: axi.Context) !void {
    if (ctx.args.len == 1) {
        for ([_][]const u8{ "-h", "--help", "help" }) |help| {
            if (std.mem.eql(u8, ctx.args[0], help)) return show(ctx, false, true, false);
        }
    }
    const parsed = try Here.parse(ctx);
    if (parsed.args.manual != 0) return Here.writeReference(ctx);
    const format = parsed.args.format orelse "toon";
    const json = std.mem.eql(u8, format, "json");
    if (!json and !std.mem.eql(u8, format, "toon")) {
        const message = try std.fmt.allocPrint(ctx.arena, "Unknown format {s}", .{format});
        try ctx.usage(message, "Use --format toon or --format json");
    }
    return show(ctx, parsed.args.base != 0, false, json);
}

fn show(ctx: axi.Context, base: bool, help: bool, json: bool) !void {
    const path: []const u8 = std.process.currentPathAlloc(ctx.io, ctx.arena) catch
        try ctx.failure("Cannot read the current directory", "Change to an accessible directory and retry here");
    const basename = std.fs.path.basename(path);
    if (base) {
        const document = .{ .directory = basename };
        return if (json) ctx.writeJson(document) else ctx.write(document);
    }
    const identity = try ctx.identify(description);
    const document = .{
        .bin = identity.bin,
        .description = identity.description,
        .directory = path,
        .basename = basename,
    };
    if (json) return ctx.writeJson(document);
    const bin = try std.process.executablePathAlloc(ctx.io, ctx.arena);
    var command: std.Io.Writer.Allocating = .init(ctx.arena);
    try command.writer.writeByte('\'');
    for (bin) |ch| {
        if (ch == '\'') {
            try command.writer.writeAll("'\\''");
        } else {
            try command.writer.writeByte(ch);
        }
    }
    try command.writer.writeByte('\'');
    const hint = try std.fmt.allocPrint(ctx.arena, "{s} --format json", .{command.written()});
    try ctx.write(document);
    try ctx.write(.{ .help = [_][]const u8{hint} });
    if (help) {
        const manual = try std.fmt.allocPrint(ctx.arena, "{s} --manual", .{command.written()});
        try ctx.write(.{ .manual = @as([]const u8, manual) });
    }
}
