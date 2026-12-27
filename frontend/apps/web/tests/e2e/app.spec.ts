import { devices, type Page } from "@playwright/test";

import { expect, inspect, signIn, test } from "./kit";

type Asked = { ask: string; with?: Record<string, string> };

/** Pretends to be the app around the screens. The real one is in frontend/apps/mobile. */
async function inApp(page: Page, { can = everything, token = "", allowed = false } = {}) {
  await page.addInitScript(
    ({ about, given, before }) => {
      let permission = before;
      const asked: object[] = [];
      Object.assign(window, {
        asked,
        communityOSApp: about,
        ReactNativeWebView: {
          postMessage: (text: string) => {
            const { id, ask, with: values } = JSON.parse(text);
            asked.push({ ask, with: values });
            if (ask === "messages.token") permission = given ? "granted" : "denied";
            const answers: Record<string, unknown> = {
              "messages.permission": permission,
              "messages.token": given || null,
            };
            setTimeout(() =>
              window.dispatchEvent(
                new CustomEvent("communityos-app", {
                  detail: { id, ok: true, value: answers[ask] ?? null },
                }),
              ),
            );
          },
        },
      });
    },
    {
      about: { kind: "resident", service: "fcm", can },
      given: token,
      before: allowed ? "granted" : "undetermined",
    },
  );
  return {
    asked: (ask: string) =>
      page.evaluate(
        (wanted) =>
          (window as unknown as { asked: Asked[] }).asked.filter((one) => one.ask === wanted),
        ask,
      ),
  };
}
const messages = ["messages.permission", "messages.token", "messages.reminder"];
const everything = [...messages, "settings", "share", "print"];
async function menu(page: Page, name: string) {
  await page.getByRole("button", { name: "Menu" }).click();
  await page.locator("#menu").getByRole("link", { name, exact: true }).click();
}
const phone = devices["Pixel 7"];

test("the app offers messages, and brings them until the person signs out", async ({ browser }) => {
  const page = await (await browser.newContext(phone)).newPage();
  const app = await inApp(page, { token: `abc:${"x".repeat(140)}` });
  await signIn(page, "host@example.com");
  await expect(page.getByRole("heading", { name: "Get messages on this phone" })).toBeVisible();
  await inspect(page, "app-offer");
  await page.getByRole("button", { name: "Turn on" }).click();
  await expect(page.getByRole("heading", { name: "Get messages on this phone" })).toBeHidden();
  const reminders = () => app.asked("messages.reminder");
  await expect.poll(async () => (await reminders())[0]?.with?.title).toBe("Sign in again");
  const [first] = await reminders();
  expect(Date.parse(first!.with!.at!)).toBeGreaterThan(Date.now() + 29 * 86_400_000);

  await menu(page, "How messages reach you");
  await expect(page.getByText("Messages show on this device")).toBeVisible();
  await page.getByRole("button", { name: "Turn off" }).click();
  await expect(page.getByText("Messages do not show on this device")).toBeVisible();
  expect((await reminders()).at(-1)!.with).toEqual({});
});

test("who refuses is told where to allow it", async ({ browser }) => {
  const page = await (await browser.newContext(phone)).newPage();
  const app = await inApp(page);
  await signIn(page, "host@example.com");
  await page.getByRole("button", { name: "Not now" }).click();
  await expect(page.getByRole("heading", { name: "Get messages on this phone" })).toBeHidden();
  await menu(page, "How messages reach you");
  await page.getByRole("button", { name: "Turn on" }).click();
  await expect(
    page.getByText("Your phone does not allow messages from CommunityOS."),
  ).toBeVisible();
  await page.getByRole("button", { name: "Open the settings of the phone" }).click();
  expect(await app.asked("settings")).toHaveLength(1);
  await inspect(page, "app-refused");
});

test("an app without messages says so, and an older one still works", async ({ browser }) => {
  const page = await (await browser.newContext(phone)).newPage();
  await inApp(page, { can: [] });
  await signIn(page, "host@example.com");
  await expect(page.getByRole("heading", { name: /^Hello/ })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Get messages on this phone" })).toBeHidden();
  await menu(page, "How messages reach you");
  await expect(page.getByText("Messages in the app are not set up yet.")).toBeVisible();
});

test("the next person on the same phone is asked for themselves", async ({ browser }) => {
  const page = await (await browser.newContext(phone)).newPage();
  await inApp(page, { token: `abc:${"y".repeat(140)}`, allowed: true });
  await signIn(page, "host@example.com");
  const offer = page.getByRole("heading", { name: "Get messages on this phone" });
  await expect(offer).toBeVisible();
  await page.getByRole("button", { name: "Not now" }).click();
  await expect(offer).toBeHidden();
  await page.getByRole("button", { name: "Menu" }).click();
  await page.locator("#menu").getByRole("button", { name: "Sign out" }).click();
  await signIn(page, "resident@example.com");
  await page.getByRole("button", { name: "Lakeview Residency" }).click();
  await expect(offer).toBeVisible();
  await menu(page, "How messages reach you");
  await expect(page.getByText("Messages do not show on this device")).toBeVisible();
});

test("no app may open links until the installation names one", async ({ request }) => {
  const android = await request.get("/.well-known/assetlinks.json");
  expect([android.status(), await android.json()]).toEqual([200, []]);
  expect((await request.get("/.well-known/apple-app-site-association")).status()).toBe(404);
});
