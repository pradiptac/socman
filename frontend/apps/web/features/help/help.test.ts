import { existsSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { expect, it } from "vitest";

import { everydayHelp } from "./everyday";
import { helpFor } from "./help";
import { officeHelp } from "./office";

const screens = [...Object.keys(everydayHelp), ...Object.keys(officeHelp)];

it("explains screens that exist, each once", () => {
  const missing = screens.filter(
    (href) =>
      !existsSync(fileURLToPath(new URL(`../../app/(app)${href}/page.tsx`, import.meta.url))),
  );
  expect(missing).toEqual([]);
  expect(new Set(screens).size).toBe(screens.length);
});

it("gives a record the help of its list, and no other screen the help of a similar name", () => {
  expect(helpFor("/maintenance/123")).toEqual(helpFor("/maintenance"));
  expect(helpFor("/maintenance-settings")).toBeUndefined();
  expect(helpFor("/")).toBeUndefined();
});
