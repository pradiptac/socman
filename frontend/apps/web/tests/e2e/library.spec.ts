import type { Page } from "@playwright/test";

import { expect, inspect, signIn, test } from "./kit";

const pdf = (words: string) => ({
  name: `${words}.pdf`,
  mimeType: "application/pdf",
  buffer: Buffer.from(`%PDF-1.4\n% ${words}\n%%EOF\n`),
});

const heading = (page: Page, name: string | RegExp) =>
  expect(page.getByRole("heading", { level: 1, name })).toBeVisible();

test("the office shares documents, and each reader sees their own", async ({ page, browser }) => {
  test.setTimeout(90_000);
  await signIn(page, "joint.secretary@example.com");
  await page.getByRole("link", { name: "Documents" }).click();
  await expect(page.getByRole("link", { name: "Insurance policy" })).toBeVisible();
  await expect(page.getByRole("link", { name: "How long records are kept" })).toHaveCount(0);
  await inspect(page, "documents");
  await page.getByLabel("Search documents").fill("pets");
  await expect(page.getByRole("link", { name: "By-laws" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Insurance policy" })).toHaveCount(0);
  await page.getByRole("link", { name: "By-laws" }).click();
  await heading(page, "By-laws");
  await expect(page.getByText("Shown to readers")).toBeVisible();
  const older = page.waitForEvent("download");
  await page.getByRole("button", { name: "Download version 1" }).click();
  expect((await older).suggestedFilename()).toBe("By-laws.pdf");
  await inspect(page, "document-versions");

  // One that everyone gets at first, and that records its readers.
  const dialog = page.getByRole("dialog");
  await page.getByRole("link", { name: "Documents" }).click();
  await page.getByRole("button", { name: "Add a document" }).click();
  await dialog.getByLabel("Title").fill("Parking plan");
  await dialog.getByLabel("Kind").selectOption("Plans");
  await dialog.getByRole("checkbox", { name: /^Record who opens it/ }).check();
  await inspect(page, "document-new");
  await dialog.getByRole("button", { name: "Continue to the file" }).click();
  await dialog.locator("input[type=file]").setInputFiles(pdf("Parking plan"));
  await dialog.getByRole("button", { name: "Add the file" }).click();
  await heading(page, "Parking plan");
  await expect(page.getByText("Nobody yet.")).toBeVisible();

  const reader = await (
    await browser.newContext({ viewport: { width: 360, height: 740 }, hasTouch: true })
  ).newPage();
  await signIn(reader, "electrical@example.com");
  await expect(reader.getByRole("heading", { name: /^Hello/ })).toBeVisible();
  await reader.goto("/documents");
  await expect(reader.getByRole("link", { name: "Fire safety plan" })).toBeVisible();
  await expect(reader.getByRole("link", { name: "Insurance policy" })).toHaveCount(0);
  await expect(reader.getByRole("link", { name: "Lift maintenance contract" })).toHaveCount(0);
  await expect(reader.getByRole("button", { name: "Add a document" })).toHaveCount(0);
  await inspect(reader, "phone-documents");
  await reader.getByRole("link", { name: "Parking plan" }).click();
  await heading(reader, "Parking plan");
  await expect(reader.getByText("The office sees who opened this document")).toBeVisible();
  await expect(reader.getByRole("heading", { name: "Who opened it" })).toHaveCount(0);
  const opened = reader.waitForEvent("download");
  await reader.getByRole("button", { name: /^Download/ }).click({ timeout: 20_000 });
  expect((await opened).suggestedFilename()).toBe("Parking plan.pdf");
  await inspect(reader, "phone-document");

  await page.reload();
  await expect(page.getByText(/, version 1$/)).toBeVisible();
  await page.getByRole("button", { name: "Add a new version" }).click();
  await dialog.locator("input[type=file]").setInputFiles(pdf("Parking plan with visitors"));
  await dialog.getByRole("button", { name: "Add the file" }).click();
  await expect(page.getByText("The file was added.")).toBeVisible();
  await expect(page.getByText("Version 2")).toBeVisible();
  await inspect(page, "document");

  // Now for the office alone, and then for nobody.
  await page.getByRole("button", { name: "Edit" }).click();
  await dialog.getByLabel("Who can open it").selectOption("The office only");
  await dialog.getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByText("Changes saved.")).toBeVisible();
  const address = new URL(page.url()).pathname;
  await reader.goto(address);
  await expect(reader.getByRole("heading", { name: "Parking plan" })).toHaveCount(0);
  await expect(reader.getByText(/does not exist/)).toBeVisible();
  await inspect(reader, "phone-document-closed");
  await page.getByRole("button", { name: "Withdraw" }).click();
  await dialog.getByLabel("Reason").fill("The painters moved the lines");
  await dialog.getByRole("button", { name: "Withdraw" }).click();
  await expect(page.getByText("This document was withdrawn: The painters")).toBeVisible();
  await page.getByRole("link", { name: "Documents" }).click();
  await expect(page.getByRole("link", { name: "Fire safety plan" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Parking plan" })).toHaveCount(0);
  await page.getByRole("checkbox", { name: "Withdrawn ones" }).check();
  await page.getByRole("link", { name: "Parking plan" }).click();
  await page.getByRole("button", { name: "Bring it back" }).click();
  await dialog.getByRole("button", { name: "Bring it back" }).click();
  await expect(page.getByText("The document is back.")).toBeVisible();
});

test("a society uses its own words, and sees what did not arrive", async ({ page }) => {
  await signIn(page, "joint.secretary@example.com");
  await page.getByRole("link", { name: /Messages/ }).click();
  const tabs = page.getByRole("navigation", { name: "Messages" });
  await expect(tabs.getByRole("link", { name: "SMS and WhatsApp" })).toHaveCount(0);
  await tabs.getByRole("link", { name: "Wording" }).click();
  await expect(page.getByText("Please pay your bill for A-101: Maintenance for May")).toBeVisible();
  await page.getByRole("button", { name: "Change A bill that is due soon" }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel("Message").fill("Soon due for {unit}, by {due_date}");
  await expect(dialog.getByText("Soon due for A-101, by 10 May 2026")).toBeVisible();
  await inspect(page, "wording-edit");
  await dialog.getByLabel("Message").fill("Soon due, {name}");
  await dialog.getByRole("button", { name: "Save these words" }).click();
  await expect(dialog.getByText(/name/).first()).toBeVisible();
  await dialog.getByLabel("Message").fill("Soon due for {unit}, by {due_date}");
  await dialog.getByRole("button", { name: "Save these words" }).click();
  await expect(page.getByText("The next messages use these words.")).toBeVisible();
  await inspect(page, "wording");
  await page
    .getByRole("button", { name: "Use the usual words for A bill that is due soon" })
    .click();
  await dialog.getByRole("button", { name: "Use the usual words" }).click();
  await expect(page.getByText("The next messages use the usual words.")).toBeVisible();

  await tabs.getByRole("link", { name: "Delivery" }).click();
  await heading(page, "Delivery");
  await expect(page.getByText("Loading…")).toHaveCount(0);
  await expect(page.getByText("Everything arrived.")).toBeVisible();
  await inspect(page, "delivery");

  // One that failed.
  await page.route(/\/deliveries\/failed/, (route) =>
    route.fulfill({
      json: {
        data: [
          {
            id: "019a0000-0000-7000-8000-000000000001",
            channel: "sms",
            topic: "gate",
            person: "Oscar Owner",
            failed_at: "2026-05-04T06:30:00Z",
            reason: "refused",
          },
        ],
        meta: { next_cursor: null },
      },
    }),
  );
  await page.reload();
  await expect(page.getByRole("row", { name: /Oscar Owner/ })).toContainText("refuses messages");
  await inspect(page, "delivery-failed");
  await page.getByRole("button", { name: "Send again to Oscar Owner" }).click();
  await dialog.getByRole("button", { name: "Send again" }).click();
  await expect(dialog.getByRole("alert")).toBeVisible();
});
