import { expect, it } from "vitest";

import { inYears } from "./words";

it("says how long records are kept", () => {
  expect([1, 6, 12, 18, 36, 25].map(inYears)).toEqual([
    "1 month",
    "6 months",
    "1 year",
    "1 year and 6 months",
    "3 years",
    "2 years and 1 month",
  ]);
});
