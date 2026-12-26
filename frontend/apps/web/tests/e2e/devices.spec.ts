import { execFile, spawn } from "node:child_process";
import { mkdtemp } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { promisify } from "node:util";

import type { Locator, Page } from "@playwright/test";

import { expect, inspect, signIn, test, turnOnTwoStep } from "./kit";

// One after the other: the later ones use the devices that the first one connects.
test.describe.configure({ mode: "serial" });
test.setTimeout(90_000);

const phone = { viewport: { width: 360, height: 740 }, hasTouch: true };
const tool = join(__dirname, "../../../../../bin/device-simulator");
const run = promisify(execFile);

/** A device made of software, which keeps its key in a file. */
class Machine {
  private constructor(
    private memory: string,
    private url: string,
  ) {}

  static async connect(page: Page, dialog: Locator) {
    const code = await dialog.locator("dd").first().innerText();
    const url = await dialog.locator("dd").nth(1).innerText();
    const memory = join(await mkdtemp(join(tmpdir(), "device-")), "memory.json");
    await run(tool, ["pair", "-url", url, "-memory", memory, "-code", code]);
    await dialog.getByRole("button", { name: "Done" }).click();
    return new Machine(memory, url);
  }

  private args = (what: string, more: string[]) => [
    what,
    "-url",
    this.url,
    "-memory",
    this.memory,
    ...more,
  ];

  show = async (...what: string[]) => (await run(tool, this.args("show", what))).stdout.trim();

  /** Works until the returned function is called. */
  start(...how: string[]) {
    const process = spawn(tool, this.args("run", how), { stdio: "ignore" });
    return () => new Promise((done) => process.once("exit", done) && process.kill());
  }
}

let barrier: Machine;
let reader: Machine;

async function addDevice(page: Page, kind: string, name: string, more: Record<string, string>) {
  await page.getByRole("button", { name: "Add a device" }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel("What it is").selectOption(kind);
  await dialog.getByLabel("Gate", { exact: true }).selectOption("North gate");
  await dialog.getByLabel("Name", { exact: true }).fill(name);
  for (const [label, option] of Object.entries(more)) {
    await dialog.getByLabel(label).selectOption(option);
  }
  await inspect(page, `device-add-${kind.replaceAll(" ", "-").toLowerCase()}`);
  await dialog.getByRole("button", { name: "Add device" }).click();
  await expect(dialog.getByRole("heading", { name: `Connect ${name}` })).toBeVisible();
  await inspect(page, "device-code");
  return Machine.connect(page, dialog);
}

const row = (page: Page, name: string) => page.getByRole("row").filter({ hasText: name });

test("the office connects devices and gives out a card", async ({ page }) => {
  await signIn(page, "joint.admin@example.com");
  await turnOnTwoStep(page);
  await page.getByRole("link", { name: "Devices", exact: true }).click();
  await expect(row(page, "Office clock")).toContainText("Not connected yet");

  barrier = await addDevice(page, "Barrier", "Left barrier", {});
  await expect(row(page, "Left barrier")).toContainText("Working");
  reader = await addDevice(page, "Card reader", "Left reader", {
    "People who use it are": "Coming in",
    "Barrier that it opens": "Left barrier",
  });
  await expect(row(page, "Left reader")).toContainText("Working");
  await inspect(page, "devices");

  // A removed one is cut off at once.
  const other = await addDevice(page, "Card reader", "Right reader", {
    "People who use it are": "Going out",
  });
  expect(await other.show("-card", "1234")).toBe("see_guard");
  await page.getByRole("link", { name: "Right reader" }).click();
  await page.getByRole("button", { name: "Remove" }).click();
  await inspect(page, "device-remove");
  await page.getByRole("dialog").getByRole("button", { name: "Remove device" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Devices" })).toBeVisible();
  await expect(row(page, "Right reader")).toHaveCount(0);
  await expect(other.show("-card", "1234")).rejects.toThrow("not connected here");

  await page.getByRole("link", { name: "Gate cards" }).click();
  await page.getByRole("button", { name: "Give out a card" }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByRole("searchbox").fill("rohan");
  await dialog.getByRole("button", { name: /Rohan Resident/ }).click();
  await dialog.getByLabel("Unit").selectOption({ index: 1 });
  await dialog.getByLabel("Number of the card").fill("04 A3 9F 77 C1");
  await inspect(page, "card-issue");
  await dialog.getByRole("button", { name: "Give out card" }).click();
  await expect(page.getByText("can use the card now.")).toBeVisible();
  await expect(row(page, "77C1")).toContainText("Valid");
  await inspect(page, "cards");
});

test("a guard opens the barrier, and a card opens it too", async ({ browser }) => {
  const page = await (await browser.newContext(phone)).newPage();
  await signIn(page, "guard.north@example.com");
  await page.getByRole("button", { name: "North gate" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "North gate" })).toBeVisible();
  const line = page.getByRole("listitem").filter({ hasText: "Left barrier" });
  await expect(page.getByRole("listitem").filter({ hasText: "North barrier" })).toContainText(
    "Not connected yet. Open it by hand.",
  );

  let stop = barrier.start();
  await line.getByRole("button", { name: "Open Left barrier" }).click();
  await expect(line.getByRole("status")).toContainText("Closes by itself.");
  await expect(line.getByRole("status")).toContainText("Opened");

  expect(await reader.show("-card", "04a39f77c1")).toBe("welcome");
  const seen = page.getByRole("listitem").filter({ hasText: "Left reader" });
  await expect(seen.filter({ hasText: "Rohan" })).toContainText("Let in");
  expect(await reader.show("-card", "FFFF0000")).toBe("see_guard");
  await expect(seen.filter({ hasText: "Not recognised" })).toContainText(
    "Sent to the guard. The card belongs to nobody here.",
  );
  await inspect(page, "phone-barrier");

  // It is broken. The guard hears so at once, and what to do.
  await stop();
  stop = barrier.start("-broken", "jammed");
  await line.getByRole("button", { name: "Open Left barrier" }).click();
  await expect(line.getByRole("status")).toContainText(
    "It did not open. It is jammed. Open it by hand.",
  );
  await stop();
  await page.getByRole("button", { name: "End shift" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "End shift" }).click();
  await expect(page.getByRole("heading", { name: "Start your shift" })).toBeVisible();
});

test("the supervisor sees what happened, and notes a camera", async ({ page }) => {
  await signIn(page, "supervisor@example.com");
  await page.getByRole("link", { name: "Devices", exact: true }).click();
  await expect(page.getByRole("link", { name: "Office clock" })).toBeHidden();
  await page.getByRole("link", { name: "Left barrier" }).click();
  await expect(row(page, "Nitin Guard").first()).toContainText("It is jammed.");
  await expect(row(page, "Left reader")).toContainText("Opened");
  const stop = barrier.start();
  await page.getByRole("button", { name: "Open now" }).click();
  await inspect(page, "barrier-open");
  await page.getByRole("dialog").getByRole("button", { name: "Open now" }).click();
  await expect(row(page, "Sunita Supervisor")).toContainText("Opened");
  await stop();
  await inspect(page, "barrier");
  await page.getByRole("link", { name: "Devices", exact: true }).click();
  await page.getByRole("link", { name: "Left reader" }).click();
  await expect(row(page, "Rohan")).toContainText("Let in");
  await page.setViewportSize(phone.viewport);
  await inspect(page, "phone-reader");
  await page.setViewportSize({ width: 1280, height: 720 });

  await page.getByRole("link", { name: "Incidents" }).click();
  await page.getByRole("link", { name: "The barrier does not close" }).click();
  await page.getByRole("button", { name: "Note a camera" }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel("Camera", { exact: true }).selectOption("Garage camera");
  await dialog.getByLabel("When").fill("2026-01-05T08:30");
  await dialog.getByLabel("What it shows (optional)").fill("A van hits the barrier.");
  await inspect(page, "incident-camera");
  await dialog.getByRole("button", { name: "Note camera" }).click();
  await expect(page.getByText("A van hits the barrier.")).toBeVisible();
  await inspect(page, "incident-cameras");
});

test("a household blocks its lost card", async ({ browser }) => {
  const home = await (await browser.newContext(phone)).newPage();
  await signIn(home, "resident@example.com");
  await home.getByRole("button", { name: /^Lakeview Residency/ }).click();
  await home.getByRole("button", { name: "Menu" }).click();
  await home.locator("#menu").getByRole("link", { name: "Your units" }).click();
  await home.getByRole("link", { name: "A-101" }).click();
  await expect(row(home, "77C1")).toContainText("Valid");
  await inspect(home, "phone-unit-cards");
  await home.getByRole("button", { name: /^Block the card of/ }).click();
  await inspect(home, "phone-card-block");
  await home.getByRole("dialog").getByRole("button", { name: "Block card" }).click();
  await expect(row(home, "77C1")).toContainText("Blocked");
  expect(await reader.show("-card", "04a39f77c1")).toBe("see_guard");
});
