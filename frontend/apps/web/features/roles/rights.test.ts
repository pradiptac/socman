import { readdirSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { expect, it } from "vitest";

import { rights } from "./rights";

it("says every right as the server does", () => {
  const folder = fileURLToPath(new URL("../../../../../backend/migrations/", import.meta.url));
  const described: Record<string, string> = {};
  for (const name of readdirSync(folder)
    .filter((one) => one.endsWith(".up.sql"))
    .sort()) {
    const inserts = readFileSync(folder + name, "utf8").match(
      /INSERT INTO iam\.permissions[\s\S]*?;\n/g,
    );
    for (const insert of inserts ?? [])
      for (const [, code, rest] of insert.matchAll(
        /\(\s*'([a-z_]+(?:\.[a-z_]+)+)'((?:\s*,\s*(?:true|false|NULL|'(?:[^']|'')*'))+)/g,
      ))
        described[code!] = [...rest!.matchAll(/'((?:[^']|'')*)'/g)].at(-1)![1]!.replace("''", "'");
  }
  expect(Object.keys(described).length).toBeGreaterThan(200);
  expect(Object.fromEntries(Object.entries(rights).map(([code, say]) => [code, say()]))).toEqual(
    described,
  );
});
