const std = @import("std");
const axi = @import("axolotl");

const description = "Show the current directory";
const Here = axi.Command(.{
    .usage = "here [--base]",
    .description = description,
    .flags = "--base  Show only the last component (default false)",
    .examples = &.{ "here", "here --base" },
});

pub fn main(init: std.process.Init) u8 {
    return axi.run(init, "1.0.0", here);
}

fn here(ctx: axi.Context) !void {
    const parsed = try Here.parse(ctx);
    const path = std.process.currentPathAlloc(ctx.io, ctx.arena) catch
        try ctx.failure("Cannot read the current directory", "Change to an accessible directory and retry here");
    if (ctx.args.len == 0) try ctx.home(description);
    const directory: []const u8 = if (parsed.args.base == 0) path else std.fs.path.basename(path);
    try ctx.write(.{ .directory = directory });
}
