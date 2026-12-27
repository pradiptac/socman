import { describe, expect, test } from "vitest";

import { screenAt, wayOf } from "./address";

const home = "https://homes.example.com";

describe("wayOf", () => {
  test.each([
    ["https://homes.example.com/visitors?society=1", "inside"],
    ["about:blank", "inside"],
    ["https://files.example.com/a.pdf", "outside"],
    ["tel:+919876543210", "outside"],
    ["upi://pay?pa=x@bank", "outside"],
    ["https://homes.example.com.evil.test/", "outside"],
    ["https://homes.example.com@evil.test/", "outside"],
    ["https://homes.example.com:8443/", "outside"],
    ["http://homes.example.com/", "nowhere"],
    ["https://me:secret@homes.example.com/", "outside"],
    ["intent://x#Intent;scheme=https;end", "nowhere"],
    ["file:///data/data/app/x", "nowhere"],
    ["javascript:alert(1)", "nowhere"],
    ["data:text/html,x", "nowhere"],
    ["about:srcdoc", "nowhere"],
    ["not an address", "nowhere"],
  ])("%s goes %s", (address, way) => expect(wayOf(address, home)).toBe(way));

  test("a developer's file storage has no https", () => {
    expect(wayOf("http://10.0.2.2:7070/a.pdf", "http://10.0.2.2:3000")).toBe("outside");
  });
});

test.each([
  ["/visitors?society=1", "https://homes.example.com/visitors?society=1"],
  ["https://homes.example.com/notices", "https://homes.example.com/notices"],
  ["//evil.test/x", null],
  ["/\\evil.test/x", null],
  ["https://evil.test/", null],
  ["javascript:alert(1)", null],
  [undefined, null],
  [{}, null],
])("the screen at %s is %s", (path, screen) => expect(screenAt(path, home)).toBe(screen));
