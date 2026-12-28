const std = @import("std");

pub fn build(b: *std.Build) void {
    const opts = .{ .target = b.standardTargetOptions(.{}), .optimize = b.standardOptimizeOption(.{}) };
    const axi = b.addModule("axolotl", .{
        .root_source_file = b.path("zig/root.zig"),
        .target = opts.target,
        .optimize = opts.optimize,
    });
    inline for (.{ "clap", "codec" }) |name| {
        axi.addImport(name, b.dependency(name, opts).module(name));
    }

    const example = b.addExecutable(.{
        .name = "here",
        .root_module = b.createModule(.{
            .root_source_file = b.path("examples/here.zig"),
            .target = opts.target,
            .optimize = opts.optimize,
        }),
    });
    example.root_module.addImport("axolotl", axi);
    b.step("example", "Build the example CLI").dependOn(&b.addInstallArtifact(example, .{}).step);
    const test_step = b.step("test", "Run unit tests and compile the example");
    test_step.dependOn(&b.addRunArtifact(b.addTest(.{ .root_module = axi })).step);
    test_step.dependOn(&example.step);
}
