import { createHmac } from "node:crypto";
import { mkdtemp, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";

import AxeBuilder from "@axe-core/playwright";
import { expect, test as base, type Page } from "@playwright/test";
import encodeQR from "qr";

/** Every seeded person has it. See backend/internal/devseed. */
export const password = "communityos-dev";

/** Fails a test when the browser reports an error, which includes blocked scripts and styles. */
export const test = base.extend<{ problems: string[] }>({
  problems: [
    async ({ context }, use) => {
      const problems: string[] = [];
      context.on("console", (message) => {
        // The browser logs refused requests by itself. Tests check those on the screen.
        if (message.type() === "error" && !message.text().startsWith("Failed to load resource")) {
          problems.push(message.text());
        }
      });
      context.on("weberror", (error) => problems.push(error.error().message));
      await use(problems);
      expect(problems).toEqual([]);
    },
    { auto: true },
  ],
});

export { expect };

export async function signIn(page: Page, email: string, secret = password) {
  // Each worker is a computer of its own. From a single one, so many people signing in would be stopped as an attack.
  const address = `10.9.0.${Number(process.env.TEST_WORKER_INDEX) + 1}`;
  await page.route("**/auth/login", (route) =>
    route.continue({ headers: { ...route.request().headers(), "x-forwarded-for": address } }),
  );
  await page.goto("/login");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Password").fill(secret);
  await page.getByRole("button", { name: "Sign in" }).click();
}

/** Turns on two-step verification from inside the workspace. Returns the recovery codes. */
export async function turnOnTwoStep(page: Page, secret = password): Promise<string[]> {
  await page.getByRole("link", { name: "Set it up" }).click();
  await page.getByRole("button", { name: "Turn on" }).click();
  await page.getByRole("textbox", { name: "Password" }).fill(secret);
  await page.getByRole("button", { name: "Continue" }).click();
  await expect(page.getByRole("img", { name: "QR code for your authenticator app" })).toBeVisible();
  const uri = await page.getByRole("link", { name: "open it in the app" }).getAttribute("href");
  await page.getByLabel("Code from the app").fill(totp(new URL(uri!).searchParams.get("secret")!));
  await page.getByRole("button", { name: "Turn on" }).click();
  await expect(page.getByText("Save these recovery codes now.")).toBeVisible();
  const codes = await page
    .getByRole("list")
    .filter({ hasNot: page.getByRole("link") })
    .first()
    .getByRole("listitem")
    .allInnerTexts();
  await page.getByRole("button", { name: "I have saved them" }).click();
  return codes;
}

function totp(base32: string): string {
  const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567";
  const bits = [...base32].map((c) => alphabet.indexOf(c).toString(2).padStart(5, "0")).join("");
  const key = Buffer.from(bits.match(/.{8}/g)!.map((b) => parseInt(b, 2)));
  const counter = Buffer.alloc(8);
  counter.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30_000)));
  const mac = createHmac("sha1", key).update(counter).digest();
  const at = mac[19]! & 15;
  return String((mac.readUInt32BE(at) & 0x7fffffff) % 1_000_000).padStart(6, "0");
}

const mailbox = process.env.MAILBOX_URL ?? "http://localhost:8025";
const started = Date.now(); // The mailbox keeps the emails of earlier runs.

/** Waits for the newest email to an address, about something if given, and returns its text. */
export async function emailed(to: string, about = ""): Promise<string> {
  let text = "";
  await expect
    .poll(
      async () => {
        const query = encodeURIComponent(`to:${to}${about && ` subject:"${about}"`}`);
        const found = await (await fetch(`${mailbox}/api/v1/search?query=${query}`)).json();
        if (!found.messages.length || Date.parse(found.messages[0].Created) < started) return "";
        const message = await fetch(`${mailbox}/api/v1/message/${found.messages[0].ID}`);
        text = (await message.json()).Text;
        return text;
      },
      { timeout: 15_000 },
    )
    .toBeTruthy();
  return text;
}

/** The first link in such an email. */
export const emailedLink = async (to: string, about = "") =>
  (await emailed(to, about)).match(/https?:\S+/)![0];

/** Checks a finished screen for accessibility faults and sideways scrolling. */
export async function inspect(page: Page, name: string) {
  // When moving between screens, the title follows a moment after the content.
  await expect(page, `${name} has a title`).toHaveTitle(/\S/);
  // A colour that is still changing has no contrast to measure yet.
  await page.waitForFunction(() =>
    document
      .getAnimations()
      .every(
        (one) =>
          one.playState !== "running" || one.effect?.getComputedTiming().iterations === Infinity,
      ),
  );
  const { violations } = await new AxeBuilder({ page })
    .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
    .analyze();
  expect(violations.map((v) => `${name}: ${v.id} at ${v.nodes[0]?.target}`)).toEqual([]);
  const extra = await page.evaluate(
    () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
  );
  expect(extra, `${name} scrolls sideways`).toBe(0);
  const folder = process.env.SCREENSHOTS;
  if (folder) await page.screenshot({ path: `${folder}/${name}.png` });
}

/** A film for the camera of the browser that shows one QR code. */
export async function film(text: string) {
  const [width, height] = [640, 480];
  const code = encodeQR(text, "raw", { ecc: "medium", border: 4 });
  const size = Math.floor(height / code.length);
  const frame = Buffer.alloc((width * height * 3) / 2, 128);
  frame.fill(235, 0, width * height);
  code.forEach((row, y) =>
    row.forEach((dark, x) => {
      if (!dark) return;
      for (let line = y * size; line < (y + 1) * size; line++) {
        const from = line * width + 80 + x * size;
        frame.fill(16, from, from + size);
      }
    }),
  );
  const file = join(await mkdtemp(join(tmpdir(), "gate-")), "code.y4m");
  const head = Buffer.from(`YUV4MPEG2 W${width} H${height} F10:1 Ip A1:1 C420jpeg\n`);
  await writeFile(file, Buffer.concat([head, Buffer.from("FRAME\n"), frame]));
  return file;
}
