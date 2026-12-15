import { expect, test } from "vitest";
import { versionWritten, versionsOf, type Resource } from "./readings";

test("a version is written as the tag of the image, a whole commit cut short", () => {
  expect(versionWritten("us-central1-docker.pkg.dev/example-org/loja/api:1.4.0")).toBe("1.4.0");
  expect(versionWritten("registry.example:5000/loja/api:1.4.0")).toBe("1.4.0");
  expect(versionWritten("registry.example/loja/api:0123456789abcdef0123456789abcdef01234567")).toBe("0123456");
  // Named by its content: the start of that name, with or without a tag.
  expect(versionWritten("registry.example/loja/api@sha256:9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08")).toBe("9f86d081884c");
  expect(versionWritten("registry.example/loja/api:1.4.0@sha256:9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08")).toBe("9f86d081884c");
  // No tag and no content name: no version is told.
  expect(versionWritten("registry.example:5000/loja/api")).toBe("");
  expect(versionWritten("")).toBe("");
});

test("the versions of some resources are each told once, whatever does not run a program apart", () => {
  const r = (version?: string): Resource => ({ id: "x", kind: "service", name: "x", status: "fine", fields: version === undefined ? {} : { version } });
  expect(versionsOf([r("a/b:2"), r("a/c:2"), r()])).toEqual(["2"]);
  expect(versionsOf([r("a/b:2"), r("a/c:1")])).toEqual(["1", "2"]);
  // A program made of two images runs two versions when they differ.
  expect(versionsOf([r("a/b:2, a/side:7")])).toEqual(["2", "7"]);
  expect(versionsOf([r(), r("")])).toEqual([]);
});
