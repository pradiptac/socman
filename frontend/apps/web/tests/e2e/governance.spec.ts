import type { Browser } from "@playwright/test";

import { expect, inspect, signIn, test } from "./kit";

async function as(browser: Browser, email: string) {
  const page = await (await browser.newContext()).newPage();
  await signIn(page, email);
  await expect(page.getByRole("heading", { name: /^Hello/ })).toBeVisible();
  return page;
}

test("a notice is written, published, confirmed and withdrawn", async ({ browser }) => {
  const secretary = await as(browser, "secretary@example.com");
  const dialog = secretary.getByRole("dialog");
  const open = (name: string) =>
    secretary.getByRole("navigation").getByRole("link", { name }).click();
  await expect(secretary.getByRole("link", { name: /^Staff at work now/ })).toBeVisible();
  // They may see only their own bills, so there is no sum of all homes.
  await expect(secretary.getByRole("link", { name: /^Homes still owe/ })).toHaveCount(0);
  await inspect(secretary, "secretary-home");
  await open("Notices");
  await expect(secretary.getByRole("link", { name: "Water off on Tuesday" })).toBeVisible();
  await inspect(secretary, "notices");
  await secretary.getByRole("button", { name: "Write a notice" }).click();
  await dialog.getByRole("button", { name: "Save draft" }).click();
  await expect(dialog.getByText("This is required.")).toHaveCount(2);
  await dialog.getByLabel("About", { exact: true }).selectOption("Safety");
  await dialog.getByLabel("Title").fill("Fire drill on Friday");
  await dialog.getByLabel("Text").fill("Leave by the stairs.\nMeet at the gate.");
  await dialog.getByRole("checkbox", { name: "Ask readers to confirm" }).check();
  await inspect(secretary, "write-notice");
  await dialog.getByRole("button", { name: "Save draft" }).click();
  await expect(secretary.getByText("This is a draft. Residents do not see it.")).toBeVisible();

  const resident = await as(browser, "owner@example.com");
  await expect(resident.getByText("Fire drill on Friday")).toHaveCount(0);
  await secretary.getByRole("button", { name: "Publish" }).click();
  await dialog.getByRole("button", { name: "Publish" }).click();
  await expect(secretary.getByText("The notice was published.")).toBeVisible();

  await resident.reload();
  await resident.getByRole("link", { name: "Fire drill on Friday" }).click();
  await expect(resident.getByText("Meet at the gate.")).toBeVisible();
  await expect(resident.getByRole("button", { name: "Withdraw" })).toHaveCount(0);
  await resident.getByRole("button", { name: "I have read this" }).click();
  await expect(resident.getByText("You confirmed this notice")).toBeVisible();
  await inspect(resident, "notice");
  await secretary.reload();
  await expect(secretary.getByText("2 people opened it, 1 confirmed it.")).toBeVisible();

  // Messages that failed show here, and can be sent again.
  await secretary.route(/\/notices\/[^/]+$/, async (route) => {
    const response = await route.fetch();
    const body = await response.json();
    body.data.deliveries = [
      { channel: "email", sent: 5, waiting: 0, failed: 2 },
      { channel: "push", sent: 1, waiting: 1, failed: 0 },
    ];
    await route.fulfill({ response, json: body });
  });
  await secretary.reload();
  await expect(secretary.getByText("2 messages could not be delivered.")).toBeVisible();
  await inspect(secretary, "notice-failed-messages");
  await secretary.getByRole("button", { name: "Send again" }).click();
  await dialog.getByRole("button", { name: "Send again" }).click();
  await expect(dialog.getByText("No message about this notice has failed.")).toBeVisible();
  await dialog.getByRole("button", { name: "Cancel" }).click();
  await secretary.unrouteAll();

  await secretary.getByRole("button", { name: "Withdraw" }).click();
  await dialog.getByLabel("Reason").fill("The drill moved to June");
  await dialog.getByRole("button", { name: "Withdraw" }).click();
  await expect(secretary.getByText("This notice was withdrawn: The drill moved")).toBeVisible();
  await resident.reload();
  await expect(resident.getByText("Meet at the gate.")).toHaveCount(0);
});

test("a meeting leads to a resolution that someone else approves", async ({ browser }) => {
  test.setTimeout(60_000);
  const secretary = await as(browser, "secretary@example.com");
  const dialog = secretary.getByRole("dialog");
  const open = (name: string) =>
    secretary.getByRole("navigation").getByRole("link", { name }).click();
  await open("Meetings");
  await expect(secretary.getByRole("link", { name: "Annual general meeting" })).toBeVisible();
  await inspect(secretary, "meetings");
  await secretary.getByRole("button", { name: "Plan a meeting" }).click();
  await dialog.getByLabel("Kind").selectOption("Committee meeting");
  await dialog.getByLabel("Title").fill("Painting quotes");
  await dialog.getByLabel("Date and time").fill("2026-01-10T18:30");
  await dialog.getByLabel("Agenda").fill("Compare three quotes\n\nChoose colours");
  await dialog.getByRole("button", { name: "Plan meeting" }).click();
  await expect(dialog.getByText("Choose a committee.")).toBeVisible();
  await dialog.getByLabel("Committee", { exact: true }).selectOption("Managing committee");
  await inspect(secretary, "plan-meeting");
  await dialog.getByRole("button", { name: "Plan meeting" }).click();
  await expect(secretary.getByRole("listitem").filter({ hasText: "Choose colours" })).toBeVisible();
  await secretary.getByRole("button", { name: "Record minutes" }).click();
  await dialog.getByLabel("Minutes").fill("The second quote is the best.");
  await dialog.getByRole("button", { name: "Save minutes" }).click();
  await secretary.getByRole("button", { name: "Correct the minutes" }).click();
  await dialog.getByLabel("Minutes").fill("The third quote is the best.");
  await dialog.getByRole("button", { name: "Save minutes" }).click();
  await expect(secretary.getByText("The third quote is the best.")).toBeVisible();
  await expect(secretary.getByText("Earlier versions (1)")).toBeVisible();
  await inspect(secretary, "meeting");

  await open("Resolutions");
  await secretary.getByRole("button", { name: "Draft a resolution" }).click();
  await dialog.getByLabel("Title").fill("Repaint both towers");
  await dialog.getByLabel("Text of the resolution").fill("Resolved to accept the third quote.");
  await dialog.getByLabel("Decided at").selectOption({ index: 1 });
  await inspect(secretary, "draft-resolution");
  await dialog.getByRole("button", { name: "Save draft" }).click();
  await secretary.getByRole("button", { name: "Ask for approval" }).click();
  await dialog.getByRole("button", { name: "Ask for approval" }).click();
  await expect(secretary.getByText("Waiting for approval")).toBeVisible();
  await expect(secretary.getByRole("button", { name: "Approve" })).toHaveCount(0);

  const president = await as(browser, "president@example.com");
  await president.getByRole("link", { name: /decisions? waits? for you$/ }).click();
  await president.getByRole("link", { name: "Repaint both towers" }).click();
  await expect(
    president.getByRole("heading", { level: 1, name: "Repaint both towers" }),
  ).toBeVisible();
  await inspect(president, "resolution-waiting");
  await president.getByRole("button", { name: "Send back" }).click();
  await president.getByLabel("Reason").fill("Name the price");
  await president.getByRole("dialog").getByRole("button", { name: "Send back" }).click();
  await expect(president.getByText("The resolution is a draft again.")).toBeVisible();

  await secretary.reload();
  await expect(secretary.getByText(/sent it back.*Name the price/)).toBeVisible();
  await secretary.getByRole("button", { name: "Edit" }).click();
  await dialog.getByLabel("Text of the resolution").fill("Resolved to pay 12 lakh rupees.");
  await dialog.getByRole("button", { name: "Save changes" }).click();
  await secretary.getByRole("button", { name: "Ask for approval" }).click();
  await dialog.getByRole("button", { name: "Ask for approval" }).click();
  await expect(secretary.getByText("Waiting for approval")).toBeVisible();
  await president.reload();
  await president.getByRole("button", { name: "Approve" }).click();
  await president.getByRole("dialog").getByRole("button", { name: "Approve" }).click();
  await expect(president.getByRole("heading", { name: /^\d+\. Repaint/ })).toBeVisible();

  const resident = await as(browser, "owner@example.com");
  await resident.getByRole("link", { name: "Resolutions" }).click();
  await expect(resident.getByText("No resolutions were published yet.")).toBeVisible();
  await secretary.reload();
  await secretary.getByRole("button", { name: "Publish" }).click();
  await dialog.getByRole("button", { name: "Publish" }).click();
  await expect(secretary.getByText("The resolution was published.")).toBeVisible();
  await resident.reload();
  await resident.getByRole("link", { name: /Repaint both towers/ }).click();
  await expect(resident.getByText("Resolved to pay 12 lakh rupees.")).toBeVisible();
  await inspect(resident, "resolution");
  // The committee's own meeting stays among its members.
  await resident.getByRole("link", { name: "Meetings" }).click();
  await expect(resident.getByRole("link", { name: "Annual general meeting" })).toBeVisible();
  await expect(resident.getByText("Painting quotes")).toHaveCount(0);
});

test("a committee keeps the history of its terms", async ({ browser }) => {
  const secretary = await as(browser, "secretary@example.com");
  const dialog = secretary.getByRole("dialog");
  await secretary.getByRole("link", { name: "Committees" }).click();
  await secretary.getByRole("link", { name: "Managing committee" }).click();
  await expect(secretary.getByRole("row", { name: /Farid Former President/ })).toBeVisible();
  await inspect(secretary, "committee");

  await secretary.getByRole("link", { name: "Committees" }).click();
  await secretary.getByRole("button", { name: "Add committee" }).click();
  await dialog.getByLabel("Name").fill("Garden committee");
  await dialog.getByRole("button", { name: "Add committee" }).click();
  await secretary.getByRole("button", { name: "Add member" }).click();
  await dialog.getByRole("searchbox").fill("ira");
  await dialog.getByRole("button", { name: /Ira Resident/ }).click();
  await dialog.getByLabel("Position").selectOption("Treasurer");
  await dialog.getByLabel("In office from").fill("2025-01-01");
  await dialog.getByRole("button", { name: "Add member" }).click();
  await expect(secretary.getByText("Ira Resident was added as treasurer.")).toBeVisible();
  await secretary.getByRole("button", { name: "End term of Ira Resident" }).click();
  await dialog.getByLabel("No longer in office from").fill("2025-12-31");
  await dialog.getByRole("button", { name: "End term" }).click();
  await expect(secretary.getByText("Nobody serves on this committee today.")).toBeVisible();
  await expect(
    secretary.getByRole("row", { name: /Ira Resident Treasurer Jan 1, 2025 to Dec 31, 2025/ }),
  ).toBeVisible();
  await secretary.getByRole("link", { name: "Committees" }).click();
  await expect(secretary.getByRole("heading", { level: 1, name: "Committees" })).toBeVisible();
  await inspect(secretary, "committees");
});
