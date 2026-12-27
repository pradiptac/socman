import { afterEach, beforeEach, expect, test, vi } from "vitest";

import { appCan, askApp, canPrint, print } from "./app";

const sent: { id: number; ask: string; with?: unknown }[] = [];
const page = Object.assign(new EventTarget(), {
  print: vi.fn(),
  communityOSApp: undefined as Window["communityOSApp"],
  ReactNativeWebView: undefined as Window["ReactNativeWebView"],
});
const inApp = (can: string[]) => {
  page.communityOSApp = { kind: "resident", service: "fcm", can };
  page.ReactNativeWebView = { postMessage: (text) => sent.push(JSON.parse(text)) };
};
const reply = (id: number, ok: boolean, value: unknown = null) =>
  page.dispatchEvent(new CustomEvent("communityos-app", { detail: { id, ok, value } }));

beforeEach(() => {
  sent.length = 0;
  page.communityOSApp = page.ReactNativeWebView = undefined;
  page.print.mockClear();
  vi.stubGlobal("window", page);
});
afterEach(() => vi.unstubAllGlobals());

test("each answer goes to its own question", async () => {
  inApp(["messages.token", "share"]);
  const token = askApp("messages.token");
  const share = askApp("share", { text: "x" });
  expect(sent.map(({ ask, with: values }) => [ask, values])).toEqual([
    ["messages.token", undefined],
    ["share", { text: "x" }],
  ]);
  reply(sent[1]!.id, false);
  reply(sent[0]!.id, true, "abc");
  await expect(token).resolves.toBe("abc");
  await expect(share).rejects.toThrow("share");
});

test("a browser prints by itself, and an app only if it can", () => {
  expect([appCan("print"), canPrint()]).toEqual([false, true]);
  print();
  expect(page.print).toHaveBeenCalledOnce();
  inApp([]);
  expect(canPrint()).toBe(false);
  inApp(["print"]);
  expect(canPrint()).toBe(true);
  print();
  expect(page.print).toHaveBeenCalledOnce();
  expect(sent.map(({ ask }) => ask)).toEqual(["print"]);
});
