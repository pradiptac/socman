import { existsSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { expect, it } from "vitest";

import here from "./words.json";
import { inTable, tables } from "./words";

const there = fileURLToPath(
  new URL("../../../../../backend/internal/intake/words.json", import.meta.url),
);

// The image of the web app is built without the server.
it.runIf(existsSync(there))("The server reads the same words as the empty tables have", () => {
  expect(here).toEqual(JSON.parse(readFileSync(there, "utf8")));
});

it("has a Hindi word for every heading of a table", () => {
  const headings = Object.values(tables).flatMap((table) => table.columns.map(([name]) => name));
  expect(headings.filter((name) => !(name in here.hi))).toEqual([]);
  expect(inTable("Unit")).toBe("Unit");
});
