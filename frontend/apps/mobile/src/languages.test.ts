import { expect, test } from "vitest";

import { all, choose } from "./languages";

test("the phone's first language that we speak is used", () => {
  expect(choose(["fr", "mr", "hi"])).toBe(all.mr);
  expect(choose(["fr", null, "constructor"])).toBe(all.en);
  expect(choose([])).toBe(all.en);
});

test("nothing is left in English", () => {
  for (const name of ["hi", "kn", "mr"])
    for (const [key, text] of Object.entries(all[name]!))
      expect(text, `${name} ${key}`).not.toBe(all.en![key as keyof typeof all.en]);
});
