import { existsSync, readFileSync, readdirSync } from "node:fs";
import { dirname, sep } from "node:path";
import { fileURLToPath } from "node:url";
import { expect, it } from "vitest";

const path = (from: string) => fileURLToPath(new URL(from, import.meta.url));
const document = path("../../../../FEATURES.md");

/** Addresses of the screens, with … for the ID of a record. */
const screens = readdirSync(path("../app"), { recursive: true, encoding: "utf8" })
  .filter((file) => file.split(sep).at(-1) === "page.tsx")
  .map((file) => {
    const parts = dirname(file)
      .split(sep)
      .filter((part) => part !== "." && !part.startsWith("("));
    return "/" + parts.map((part) => (part.startsWith("[") ? "…" : part)).join("/");
  });

// The image of the web app is built without the documents around it.
it.runIf(existsSync(document))("FEATURES.md names every screen, and no other", () => {
  const named = [...readFileSync(document, "utf8").matchAll(/`(\/[^`]*)`/g)].map((found) =>
    String(found[1]),
  );
  // A record is found through its list, where there is one.
  const own = screens.filter(
    (href) => !(href.endsWith("/…") && screens.includes(href.slice(0, -2))),
  );
  expect(own.filter((href) => !named.includes(href))).toEqual([]);
  expect(named.filter((href) => !screens.includes(href))).toEqual([]);
});
