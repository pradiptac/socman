import type { Page } from "@playwright/test";

import { expect } from "./kit";

/**
 * Words of the product are looked for by the small words between them. What people wrote stays as it is, and
 * so do names. All of that comes from the server, so what it sent is left out of the search.
 */
const english =
  /\b(the|your|you|and|with|this|that|from|until|since|for|not|who|when|are|was|were|has|have|cancel|save|close|closed|open|add|new|today|name|phone|email|unit|date|home|menu|status|late|free|full|day|days|hours?|people|places?|by|at)\b/i;

/** Collects what the server sends to a page. Codes such as "in_progress" do not count: they need words. */
function sentTo(page: Page) {
  const texts = new Set<string>(["@example.com"]);
  const answers: Promise<unknown>[] = [];
  const collect = (value: unknown): void => {
    if (typeof value === "string") {
      if (/[A-Z ]/.test(value))
        for (const line of value.split(/\n|\{\w+\}/)) texts.add(line.trim());
    } else if (value && typeof value === "object") Object.values(value).forEach(collect);
  };
  // Finished ones only: an answer that the browser drops when the page changes never ends.
  page.on("requestfinished", (request) => {
    if (!request.url().includes("/api/v1/")) return;
    const read = request.response().then((answer) => answer?.json());
    // Some have no content.
    const late = new Promise((done) => setTimeout(done, 2000));
    answers.push(Promise.race([read.then(collect, () => undefined), late]));
  });
  return async () => {
    await Promise.all(answers);
    return [...texts].filter(Boolean).sort((a, b) => b.length - a.length);
  };
}

/** Files have English headings, and are marked so. Places of the world for the clock have only an English name. */
export async function leftovers(page: Page, written: string[] = []) {
  const marked = await page.locator("body [lang=en]").allInnerTexts();
  const left = [...written, ...marked.map((text) => text.trim()).filter(Boolean)];
  const lines = (await page.locator("body").innerText()).split("\n").map((line) => line.trim());
  return [...new Set(lines)].filter(
    (line) =>
      !/^(Africa|America|Antarctica|Arctic|Asia|Atlantic|Australia|Europe|Indian|Pacific)\/\S/.test(
        line,
      ) && english.test(left.reduce((rest, text) => rest.replaceAll(text, ""), line)),
  );
}

/** The account reads Hindi, for this page alone: other tests sign in with it too. */
async function inHindi(page: Page) {
  await page.route("**/api/v1/me", async (route) => {
    const response = await route.fetch();
    const body = await response.json();
    if (body.data) Object.assign(body.data, { language: "hi", own_language: "hi" });
    await route.fulfill({ response, json: body });
  });
}

/**
 * Opens screens in Hindi, and one page of each kind behind them, such as the first bill in the list. None may
 * have English left or be wider than a phone. With `menu`, every place in the menu is opened too.
 */
export async function readInHindi(page: Page, paths: string[], menu = false) {
  const sent = sentTo(page);
  await inHindi(page);
  await page.goto("/");
  await expect(page.locator("html")).toHaveAttribute("lang", "hi");
  const wrong: Record<string, string[]> = {};
  // The draft about privacy is in English until the lawyer has confirmed it.
  const seen = new Set<string>(["/privacy"]);
  const kind = (path: string) => path.replace(/[0-9a-f-]{36}/g, "*").replace(/[?#].*/, "");
  const closed = new Map<string, string>();
  const todo = [...paths];
  for (const path of todo) {
    if (seen.has(kind(path))) continue;
    seen.add(kind(path));
    await page.goto(path);
    const title = page.getByRole("heading", { level: 1 }).first();
    await expect(title.or(page.locator("main [role=alert]")).first()).toBeVisible();
    // Another test can take away what a list still showed. Then the next of its kind has to open.
    if (!(await title.isVisible())) {
      seen.delete(kind(path));
      closed.set(kind(path), path);
      continue;
    }
    await expect(page.locator(".bone")).toHaveCount(0);
    let found = await leftovers(page, await sent());
    // A part that came while the page was being read was not among what had been sent.
    for (let tries = 0; found.length && tries < 5; tries++) {
      await page.waitForTimeout(300);
      found = await leftovers(page, await sent());
    }
    if (found.length) wrong[path] = found;
    const size = page.viewportSize()!;
    await page.setViewportSize({ width: 360, height: 740 });
    const extra = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    );
    if (extra) (wrong[path] ??= []).push(`scrolls sideways by ${extra}`);
    await page.setViewportSize(size);
    for (const link of await page.locator(`${menu ? "body" : "main"} a[href^='/']`).all()) {
      const to = (await link.getAttribute("href"))!;
      if (to.startsWith("/api/")) continue;
      if (!seen.has(kind(to)) && (menu || kind(to).includes("*"))) todo.push(to);
    }
  }
  for (const [what, path] of closed) if (!seen.has(what)) wrong[path] = ["does not open"];
  expect(wrong).toEqual({});
}
