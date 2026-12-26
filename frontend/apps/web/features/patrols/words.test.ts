import { describe, expect, it } from "vitest";

import { pointCode, readPointCode, readTimes } from "./words";

describe("times of a patrol", () => {
  it("reads what people type", () => {
    expect(readTimes("22:00, 1:30 04.15;")).toEqual([1320, 90, 255]);
    expect(readTimes("  ")).toEqual([]);
  });
  it("refuses what is no time", () => {
    for (const typed of ["24:00", "9", "9:5", "22:00, soon"])
      expect(readTimes(typed)).toBeUndefined();
  });
});

describe("the code of a point", () => {
  it("is not taken for a visitor's", () => {
    expect(readPointCode(pointCode("abc"))).toBe("abc");
    expect(readPointCode("abc")).toBeUndefined();
  });
});
