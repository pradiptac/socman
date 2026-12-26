import { expect, it } from "vitest";

import { safePath } from "./safe-path";

it.each([
  ["/people", "/people"],
  ["/audit?cursor=a", "/audit?cursor=a"],
  [null, "/"],
  ["", "/"],
  ["people", "/"],
  ["https://evil.example", "/"],
  ["//evil.example", "/"],
  ["/\\evil.example", "/"],
  ["/\t/evil.example", "/"],
  ["/.//evil.example", "/"],
  ["/a/..//evil.example", "/"],
  ["/%2e//evil.example", "/"],
  ["javascript:alert(1)", "/"],
])("safePath(%j) is %j", (given, expected) => {
  expect(safePath(given)).toBe(expected);
});
