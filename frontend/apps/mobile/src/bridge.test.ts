import { expect, test } from "vitest";

import { answer, goTo, introduce, read } from "./bridge";

test("only known questions are read", () => {
  expect(read('{"id":1,"ask":"share","with":{"text":"x"}}')).toEqual({
    id: 1,
    ask: "share",
    with: { text: "x" },
  });
  expect(read('{"id":2,"ask":"print"}')).toEqual({ id: 2, ask: "print", with: {} });
  for (const wrong of [
    "",
    "null",
    "[]",
    '{"id":1}',
    '{"id":"1","ask":"print"}',
    '{"id":1,"ask":"constructor"}',
    '{"id":1,"ask":"open"}',
  ])
    expect(read(wrong)).toBeNull();
});

test("an answer cannot end its own script", () => {
  const nasty = '</script>"); alert(1); ("\u2028';
  let heard: unknown;
  const page = {
    dispatchEvent: (event: CustomEvent) => (heard = event.detail),
    location: { assign: (to: string) => (heard = to) },
    communityOSApp: undefined as unknown,
  };
  const run = (script: string) => {
    expect(script).not.toMatch(/<|\u2028/);
    new Function("window", "CustomEvent", script)(page, CustomEvent);
  };
  run(answer(3, true, nasty));
  expect(heard).toEqual({ id: 3, ok: true, value: nasty });
  run(goTo(nasty));
  expect(heard).toBe(nasty);
  run(introduce({ kind: "guard", service: "fcm", can: ["print"] }));
  expect(page.communityOSApp).toEqual({ kind: "guard", service: "fcm", can: ["print"] });
});
