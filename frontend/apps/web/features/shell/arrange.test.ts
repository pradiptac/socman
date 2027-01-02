import { expect, test } from "vitest";

import { arrange } from "./arrange";

const parts = [{ name: "figures" }, { name: "for_you", stays: true }, { name: "notices" }];
const names = (own?: { parts: string[]; hidden: string[] }) =>
  arrange(parts, own).map(({ part, shown }) => (shown ? part.name : `(${part.name})`));

test("the usual order stays until somebody chooses another", () => {
  expect(names()).toEqual(["figures", "for_you", "notices"]);
  expect(names({ parts: [], hidden: [] })).toEqual(["figures", "for_you", "notices"]);
});

test("new parts come after the chosen ones, and unknown names do nothing", () => {
  expect(names({ parts: ["notices", "gone"], hidden: [] })).toEqual([
    "notices",
    "figures",
    "for_you",
  ]);
});

test("what waits for the person cannot be hidden", () => {
  expect(names({ parts: [], hidden: ["figures", "for_you"] })).toEqual([
    "(figures)",
    "for_you",
    "notices",
  ]);
});
