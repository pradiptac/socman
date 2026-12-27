import { type Page } from "@playwright/test";

import { expect, inspect, signIn, test } from "./kit";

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
      if (/[A-Z ]/.test(value)) for (const line of value.split("\n")) texts.add(line.trim());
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

async function leftovers(page: Page, written: string[] = []) {
  const lines = (await page.locator("body").innerText()).split("\n").map((line) => line.trim());
  return [...new Set(lines)].filter((line) =>
    english.test(written.reduce((rest, text) => rest.replaceAll(text, ""), line)),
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

const walks: Record<string, string[]> = {
  "resident@example.com": [
    "/",
    "/messages",
    "/safety",
    "/visitors",
    "/helpers",
    "/parcels",
    "/material",
    "/my-bills",
    "/maintenance",
    "/places",
    "/place-bookings",
    "/clubs",
    "/notices",
    "/documents",
    "/committees",
    "/meetings",
    "/resolutions",
    "/my-details",
    "/emails",
    "/security",
    "/requests",
    "/vehicles",
    "/neighbours",
    "/incidents",
    "/adverts",
    "/services",
    "/homes-on-offer",
    "/my-adverts",
    "/pets",
    "/find-help",
    "/language",
  ],
  "guard.back@example.com": [
    "/",
    "/gate",
    "/parcels",
    "/material",
    "/incidents",
    "/patrol",
    "/safety",
  ],
  "technician@example.com": ["/", "/work", "/maintenance", "/my-work", "/notices"],
  "gardener@example.com": ["/", "/my-work"],
};

for (const [email, paths] of Object.entries(walks)) {
  test(`${email} reads their screens in Hindi`, async ({ page }) => {
    test.setTimeout(120_000);
    const sent = sentTo(page);
    await signIn(page, email);
    if (email === "resident@example.com")
      await page.getByRole("button", { name: /Lakeview Residency/ }).click();
    await expect(page.getByRole("button", { name: "Sign out" })).toBeVisible();
    await inHindi(page);
    await page.goto("/");
    await expect(page.locator("html")).toHaveAttribute("lang", "hi");
    const wrong: Record<string, string[]> = {};
    // One page of each kind behind these, such as the first bill in the list.
    const seen = new Set<string>();
    const kind = (path: string) => path.replace(/[0-9a-f-]{36}/, "*").replace(/[?#].*/, "");
    const todo = [...paths];
    for (const path of todo) {
      seen.add(kind(path));
      await page.goto(path);
      await expect(page.getByRole("heading", { level: 1 }).first()).toBeVisible();
      await expect(page.locator(".bone")).toHaveCount(0);
      const found = await leftovers(page, await sent());
      if (found.length) wrong[path] = found;
      for (const link of await page.locator("main a[href^='/']").all()) {
        const to = (await link.getAttribute("href"))!;
        if (kind(to).includes("*") && !seen.has(kind(to))) {
          seen.add(kind(to));
          todo.push(to);
        }
      }
    }
    expect(wrong).toEqual({});
    const who = email.split("@")[0];
    // "/" sends these two on to their own screen, which must not happen while it is looked at.
    const home = { "guard.back": "/gate", gardener: "/my-work" }[who!] ?? "/";
    await page.goto(home);
    await inspect(page, `hindi-${who}`);
    await page.setViewportSize({ width: 360, height: 740 });
    await inspect(page, `phone-hindi-${who}`);
  });
}

test("a language chosen before signing in becomes the person's own", async ({ page, context }) => {
  await page.goto("/login");
  await page.getByRole("button", { name: "हिन्दी" }).click();
  await expect(page.locator("html")).toHaveAttribute("lang", "hi");
  await expect(page.locator("input[type=email]")).toBeVisible();
  expect(await leftovers(page)).toEqual([]);
  await inspect(page, "hindi-sign-in");

  // The server answers in Hindi too.
  await page.locator("input[type=email]").fill("palm.desk@example.com");
  await page.locator("input[type=password]").fill("not this one at all");
  await page.locator("button[type=submit]").click();
  await expect(page.getByRole("alert").filter({ hasText: /पासवर्ड/ })).toBeVisible();
  expect(await leftovers(page)).toEqual([]);
  await page.locator("input[type=password]").fill("communityos-dev");
  await page.locator("button[type=submit]").click();
  await expect(page.getByRole("link", { name: "भाषा" })).toBeVisible();

  // Another device follows the account.
  await context.clearCookies();
  await page.goto("/login");
  await signIn(page, "palm.desk@example.com");
  await expect(page.locator("html")).toHaveAttribute("lang", "hi");
  await page.goto("/language");
  await expect(page.getByRole("radio", { name: "हिन्दी" })).toBeChecked();
  await inspect(page, "hindi-language");
  await page.getByRole("radio", { name: "English" }).click();
  await expect(page.getByRole("heading", { name: "Language" })).toBeVisible();
  await expect(page.locator("html")).toHaveAttribute("lang", "en");
  await inspect(page, "language");
});

for (const [code, name] of [
  ["kn", "ಕನ್ನಡ"],
  ["mr", "मराठी"],
] as const) {
  test(`the sign-in and the gate without a connection speak ${name}`, async ({ page }) => {
    await page.goto("/login");
    await page.getByRole("button", { name }).click();
    await expect(page.locator("html")).toHaveAttribute("lang", code);
    await expect(page.locator("input[type=email]")).toBeVisible();
    expect(await leftovers(page)).toEqual([]);
    await inspect(page, `sign-in-${code}`);
    await page.goto("/gate/offline");
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    expect(await leftovers(page)).toEqual([]);
  });
}
