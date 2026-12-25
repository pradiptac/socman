import { describe, expect, it } from "vitest";

import { minorUnits, money, optionalEmail, share } from "./forms";

describe("money", () => {
  it.each([
    ["", null],
    ["1250", 125000],
    ["1,25,000.5", 12500050],
    [" 0.29 ", 29], // 0.29 * 100 is not 29 in floating point.
    ["1.234", undefined],
    ["-5", undefined],
    ["1.2.3", undefined],
    ["five", undefined],
  ])("reads %j as %j", (typed, minor) => {
    expect(minorUnits(typed, "INR")).toBe(minor);
  });

  it("follows the digits of the currency", () => {
    expect(minorUnits("500", "JPY")).toBe(500);
    expect(minorUnits("500.5", "JPY")).toBeUndefined();
    expect(minorUnits("1.234", "KWD")).toBe(1234);
  });

  it("asks for more than zero", () => {
    expect(money("INR").parse("10")).toBe(1000);
    for (const typed of ["", "0", "0.00", "x"]) {
      expect(money("INR").safeParse(typed).success).toBe(false);
    }
  });
});

describe("share", () => {
  it.each([
    ["", null],
    ["100", 10000],
    ["33.33", 3333],
    ["0.29", 29], // 0.29 * 100 is not 29 in floating point.
    ["12.5", 1250],
  ])("reads %j as %j", (typed, points) => {
    expect(share.parse(typed)).toBe(points);
  });

  it.each(["0", "100.01", "33.333", "half", "-5"])("refuses %j", (typed) => {
    expect(share.safeParse(typed).success).toBe(false);
  });
});

it("sends an empty address as none", () => {
  expect(optionalEmail.parse("")).toBeNull();
  expect(optionalEmail.safeParse("not an address").success).toBe(false);
});
