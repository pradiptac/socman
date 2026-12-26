import { describe, expect, it } from "vitest";

import { readNumbers } from "./settings";

describe("readNumbers", () => {
  it("reads one number from each line", () => {
    expect(readNumbers("Ambulance: 108\n\n Lift: company : +91 484 555-12 ")).toEqual([
      { name: "Ambulance", phone: "108" },
      { name: "Lift: company", phone: "+91 484 555-12" },
    ]);
    expect(readNumbers("")).toEqual([]);
  });
  it("refuses a line without a name or a number", () => {
    for (const typed of ["108", ": 108", "Ambulance:", "Ambulance: soon"]) {
      expect(readNumbers(typed)).toBeUndefined();
    }
  });
});
