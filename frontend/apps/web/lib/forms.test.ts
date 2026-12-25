import { describe, expect, it } from "vitest";

import { optionalEmail, share } from "./forms";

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
