import { expect, it } from "vitest";

import { numberUnits } from "./numbering";

const codes = (...pattern: [string, number, number, number]) => {
  const [prefix, first, last, perFloor] = pattern;
  return numberUnits({ prefix, first, last, perFloor }).map((unit) => unit.code);
};

it("numbers by floor and position", () => {
  expect(codes("A-", 1, 2, 2)).toEqual(["A-101", "A-102", "A-201", "A-202"]);
});

it("keeps three digits on the ground floor and grows above the ninth", () => {
  expect(codes("", 0, 0, 1)).toEqual(["001"]);
  expect(codes("B-", 12, 12, 1)).toEqual(["B-1201"]);
});

it("gives nothing for an upside-down range", () => {
  expect(codes("A-", 3, 1, 4)).toEqual([]);
});
