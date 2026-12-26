import { randomBytes } from "node:crypto";

import { expect, inspect, signIn, test } from "./kit";

// The light browser of the other tests never allows notifications.
test.use({ channel: "chromium" });

test("messages show on a device after its person turned them on", async ({ browser, baseURL }) => {
  const context = await browser.newContext({ permissions: ["notifications"] });
  // A browser without a push service cannot subscribe, so this one pretends. The rest is real.
  await context.addInitScript((auth) => {
    let made: object | null = null;
    PushManager.prototype.getSubscription = async () => made as PushSubscription | null;
    PushManager.prototype.subscribe = async () =>
      (made = {
        unsubscribe: async () => !(made = null),
        toJSON: () => ({
          endpoint: "https://fcm.googleapis.com/fcm/send/browser-test",
          keys: {
            p256dh:
              "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4",
            auth,
          },
        }),
      }) as unknown as PushSubscription;
  }, randomBytes(16).toString("base64url"));
  const page = await context.newPage();
  await signIn(page, "electrical@example.com");
  await expect(page.getByRole("heading", { name: /^Hello/ })).toBeVisible();
  await page.evaluate(() => navigator.serviceWorker.ready.then(() => undefined));
  await page.getByRole("link", { name: "How messages reach you" }).click();
  await page.getByRole("button", { name: "Turn on" }).click();
  await expect(page.getByText("Messages show on this device")).toBeVisible();
  await inspect(page, "message-choices");

  const devtools = await context.newCDPSession(page);
  const registration = new Promise<string>((found) =>
    devtools.on("ServiceWorker.workerRegistrationUpdated", ({ registrations }) => {
      if (registrations[0]) found(registrations[0].registrationId);
    }),
  );
  await devtools.send("ServiceWorker.enable");
  const message = {
    origin: baseURL!,
    registrationId: await registration,
    data: JSON.stringify({ tag: "t", title: "A visitor waits", text: "", path: "/messages" }),
  };
  // The browser does not say whether a message has arrived, and on a busy machine it can take long. So it is
  // sent until it shows. A message that comes twice must still show once.
  const shown = async () => {
    await devtools.send("ServiceWorker.deliverPushMessage", message);
    return page.evaluate(async () => {
      const worker = await navigator.serviceWorker.ready;
      return (await worker.getNotifications()).map((n) => `${n.title} ${n.data.path}`);
    });
  };
  await expect.poll(shown, { timeout: 15_000 }).toEqual(["A visitor waits /messages"]);
  expect(await shown()).toEqual(["A visitor waits /messages"]);

  await page.getByRole("button", { name: "Turn off" }).click();
  await expect(page.getByText("Messages do not show on this device")).toBeVisible();
});
