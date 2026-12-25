import { describe, expect, it } from "vitest";

import { deviceName, formatMoney, formatShare, phase, typedMoney } from "./format";

it.each([
  [
    "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/143.0.0.0 Safari/537.36 Edg/143.0.0.0",
    "Edge on Windows",
  ],
  [
    "Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/143.0.0.0 Mobile Safari/537.36",
    "Chrome on Android",
  ],
  [
    "Mozilla/5.0 (iPhone; CPU iPhone OS 18_7 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.0 Mobile/15E148 Safari/604.1",
    "Safari on iPhone",
  ],
  ["curl/8.5.0", "Unknown device"],
  [null, "Unknown device"],
])("deviceName(%j)", (userAgent, name) => {
  expect(deviceName(userAgent)).toBe(name);
});

it("writes rupees the way they are written in India", () => {
  expect(formatMoney(12345678950, "INR")).toBe("₹12,34,56,789.50");
  expect(formatMoney(-5, "INR")).toBe("−₹0.05");
  expect(formatMoney(100000, "INR", false)).toBe("1,000.00");
  expect(typedMoney(125050, "INR")).toBe("1250.50");
});

describe("phase", () => {
  const on = "2026-07-01";
  it.each([
    ["2026-01-01", null, "current"],
    ["2026-07-01", null, "current"],
    ["2026-07-02", null, "upcoming"],
    ["2026-01-01", "2026-07-01", "past"],
    ["2026-01-01", "2026-07-02", "current"],
    // Cancelled before it began.
    ["2026-08-01", "2026-08-01", "past"],
  ])("from %s until %s is %s", (valid_from, valid_until, expected) => {
    expect(phase({ valid_from, valid_until }, on)).toBe(expected);
  });
});

it("shows a share without losing a part", () => {
  expect(formatShare(3333)).toBe("33.33%");
  expect(formatShare(10000)).toBe("100%");
});
