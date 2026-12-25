import { describe, expect, it } from "vitest";

import { readUnitAmounts, writeUnitAmounts } from "./unit-amounts";

const ids = new Map([
  ["a-101", "1"],
  ["shop 4", "2"],
]);
const read = (typed: string) => readUnitAmounts(typed, ids, "INR");

describe("amounts for units", () => {
  it("reads typed lines and two columns of a spreadsheet", () => {
    expect(read("a-101 500\n\nShop 4\t1,250.50\n")).toEqual([
      { unit_id: "1", amount_minor: 50_000 },
      { unit_id: "2", amount_minor: 125_050 },
    ]);
  });

  it("says in which line a mistake is", () => {
    expect(read("A-101 500\nB-9 100")).toBe("Line 2: there is no unit B-9 in use.");
    expect(read("A-101 500\nA-101 100")).toBe("Line 2: A-101 is there twice.");
    for (const wrong of ["A-101", "500", "A-101 0", "A-101 1.234"]) {
      expect(read(wrong)).toMatch(/^Line 1 needs a unit and an amount/);
    }
    expect(read("  \n")).toBe("Enter at least one unit.");
  });

  it("writes what it can read again", () => {
    const units = [{ unit_id: "2", unit_code: "Shop 4", amount_minor: 125_050 }];
    expect(writeUnitAmounts(units, "INR")).toBe("Shop 4 1250.50");
    expect(read(writeUnitAmounts(units, "INR"))).toEqual([{ unit_id: "2", amount_minor: 125_050 }]);
  });
});
