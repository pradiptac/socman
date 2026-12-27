import { expect, test } from "vitest";

import { androidLinks, appleLinks } from "./store-apps";

const print = Array(32).fill("AB").join(":");

test("without settings no app opens our links", () => {
  expect(androidLinks()).toEqual([]);
  expect(appleLinks("")).toBe(false);
});

test("each app is named with its key", () => {
  const [one, two] = androidLinks(`a.b=${print}, c.d=${print}`);
  expect(one!.target).toEqual({
    namespace: "android_app",
    package_name: "a.b",
    sha256_cert_fingerprints: [print],
  });
  expect(two!.target.package_name).toBe("c.d");
  expect(appleLinks("ABCDE12345.a.b")).toMatchObject({
    applinks: { details: [{ appIDs: ["ABCDE12345.a.b"] }] },
  });
});

test("a mistake is reported instead of published", () => {
  for (const wrong of ["a.b", "a.b=AB:CD", `=${print}`])
    expect(() => androidLinks(wrong)).toThrow();
  expect(() => appleLinks("a.b")).toThrow();
});
