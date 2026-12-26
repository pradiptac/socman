import { describe, expect, it } from "vitest";

import { readMilli, showMilli } from "./readings";

describe("readings of a meter", () => {
  it.each([
    ["1204.5", 1204500],
    ["1,204", 1204000],
    ["1,20,400.5", 120400500],
    ["0.005", 5],
    [" 7 ", 7000],
    ["0", 0],
  ])("reads %s", (typed, milli) => expect(readMilli(typed)).toBe(milli));

  it.each(["", "-1", "12,1", "1.2345", "12a", "1.", "1234567890"])("refuses %j", (typed) =>
    expect(readMilli(typed)).toBeUndefined(),
  );

  it.each([
    [1204500, "1204.5"],
    [5, "0.005"],
    [7000, "7"],
    [0, "0"],
  ])("shows %d", (milli, shown) => expect(showMilli(milli)).toBe(shown));
});
