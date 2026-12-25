import { expect, it } from "vitest";

import { hashToken, newDeviceKey, newStoreKey, open, seal, sign, unseal } from "./seal";
import { filesOf } from "./store";

it("signs so that nobody can change the content", async () => {
  const { pair, publicKey } = await newDeviceKey();
  expect(atob(publicKey)).toHaveLength(65);
  expect(pair.privateKey.extractable).toBe(false);
  const signed = await sign(pair.privateKey, { events: ["é"] });
  expect(await open(pair.publicKey, signed)).toEqual({ events: ["é"] });
  await expect(open(pair.publicKey, { ...signed, payload: '{"events":[]}' })).rejects.toThrow();
});

it("encrypts with a key that nobody can read", async () => {
  const key = await newStoreKey();
  expect(key.extractable).toBe(false);
  const sealed = await seal(key, { name: "Vikram" });
  expect(new TextDecoder().decode(sealed.data)).not.toContain("Vikram");
  expect(await unseal(key, sealed)).toEqual({ name: "Vikram" });
  await expect(unseal(await newStoreKey(), sealed)).rejects.toThrow();
  const again = await seal(key, { name: "Vikram" });
  expect(again.iv).not.toEqual(sealed.iv);
});

it("hashes a token as the server does", async () => {
  // printf %s abc | openssl dgst -sha256 -binary | base64
  expect(await hashToken("abc")).toBe("ungWv48Bz+pBQUDeXa4iI7ADYaOWF3qctBD/YfIAFa0=");
});

it("finds every script and style of a page", () => {
  const html = `<link href="/_next/static/chunks/a1.css"/><script src="/_next/static/chunks/b-2.js"></script>
    <script>self.__next_f.push([1,"static/chunks/c3.js\\",\\"static/chunks/b-2.js"])</script>`;
  expect(filesOf(html).sort()).toEqual([
    "/_next/static/chunks/a1.css",
    "/_next/static/chunks/b-2.js",
    "/_next/static/chunks/c3.js",
  ]);
});
