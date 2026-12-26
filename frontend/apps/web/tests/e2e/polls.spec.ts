import type { Page } from "@playwright/test";

import { expect, inspect, signIn, test } from "./kit";

test.setTimeout(120_000);

const phone = { viewport: { width: 360, height: 740 }, hasTouch: true };
const heading = (page: Page, name: string | RegExp) =>
  expect(page.getByRole("heading", { level: 1, name })).toBeVisible();

async function resident(page: Page, email: string) {
  await signIn(page, email);
  await page.getByRole("button", { name: /^Lakeview Residency/ }).click();
  await heading(page, /^Hello/);
}

test("a resident answers a poll, changes the answer and sees the result of another", async ({
  browser,
}) => {
  const rohan = await (await browser.newContext(phone)).newPage();
  await resident(rohan, "resident@example.com");
  await rohan.getByRole("link", { name: "Garden behind block B" }).first().click();
  await heading(rohan, "Garden behind block B");
  await expect(rohan.getByText("It is not a legal vote")).toBeVisible();
  const send = rohan.getByRole("button", { name: "Send answer" });
  await send.click();
  await expect(rohan.getByText("Please answer this question.")).toBeVisible();
  await rohan.getByLabel("Swings for children").check();
  await rohan.getByLabel("In the morning").check();
  await rohan.getByLabel("In the evening").check();
  await rohan.getByLabel("3 of 5 stars").check({ force: true });
  await rohan.getByLabel("Anything else we should think of?").fill("A tap for the dogs");
  await inspect(rohan, "phone-poll");
  await send.click();
  await expect(rohan.getByText("Your answer was saved.")).toBeVisible();
  await expect(rohan.getByText("In the morning, In the evening")).toBeVisible();
  await expect(rohan.getByText("3 of 5 stars")).toBeVisible();
  // Nobody sees numbers before the end.
  await expect(rohan.getByRole("heading", { name: "Result" })).toHaveCount(0);
  await rohan.getByRole("button", { name: "Change the answer" }).click();
  await expect(rohan.getByLabel("Swings for children")).toBeChecked();
  await rohan.getByLabel("Benches in the shade").check();
  await rohan.getByRole("button", { name: "Save the new answer" }).click();
  await expect(rohan.getByText("Rohan Resident answered for this home.")).toBeVisible();
  await expect(rohan.getByRole("definition").getByText("Benches in the shade")).toBeVisible();
  await inspect(rohan, "phone-poll-answered");

  await rohan.getByRole("button", { name: "Menu" }).click();
  await rohan.locator("#menu").getByRole("link", { name: "Polls" }).click();
  await heading(rohan, "Polls");
  await expect(rohan.getByRole("button", { name: "Write a poll" })).toHaveCount(0);
  await inspect(rohan, "phone-polls");
  await rohan.getByRole("link", { name: "Water tanker in summer" }).click();
  await heading(rohan, "Water tanker in summer");
  // The worker counts it a moment after the example data was made.
  await expect(async () => {
    await rohan.reload();
    await expect(rohan.getByRole("heading", { name: "Result" })).toBeVisible({ timeout: 6_000 });
  }).toPass({ timeout: 60_000 });
  await expect(rohan.getByText(/^On average|On average/)).toBeVisible();
  await expect(rohan.getByRole("button", { name: "Show who chose what" })).toHaveCount(0);
  await inspect(rohan, "phone-poll-result");
});

test("the secretary writes a poll, opens it, gives more time and stops it", async ({ page }) => {
  await signIn(page, "secretary@example.com");
  await page.getByRole("link", { name: "Polls", exact: true }).click();
  await heading(page, "Polls");
  await inspect(page, "polls");
  await page.getByRole("button", { name: "Write a poll" }).click();
  const form = page.getByRole("dialog");
  await form.getByLabel("What it is about").fill("Cleaning of the stairs");
  await form.getByLabel("Question", { exact: true }).fill("How often?");
  await form.getByRole("button", { name: "Save draft" }).click();
  await expect(form.getByText("Give at least two answers, each on its own line.")).toBeVisible();
  await form.getByLabel("Answers to choose from").fill("Every day\nEvery second day");
  await form.getByRole("button", { name: "Add a question" }).click();
  const second = form.getByRole("group", { name: "Question 2" });
  await second.getByLabel("Question", { exact: true }).fill("How clean are they now?");
  await second.getByLabel("How to answer it").selectOption("One to five stars");
  await second.getByLabel("Has to be answered").uncheck();
  await inspect(page, "poll-form");
  await form.getByRole("button", { name: "Save draft" }).click();
  await heading(page, "Cleaning of the stairs");
  await expect(page.getByText("Every second day")).toBeVisible();
  await page.getByRole("button", { name: "Edit" }).click();
  await expect(form.getByLabel("Answers to choose from")).toHaveValue(
    "Every day\nEvery second day",
  );
  await form.getByLabel("Is it secret?").selectOption({ index: 1 });
  await form.getByLabel("Answers to choose from").fill("Every day\nEvery second day\nOnce a week");
  await form.getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByText("Once a week")).toBeVisible();
  await expect(page.getByText("Nobody can see who chose what, not even the office.")).toBeVisible();
  await inspect(page, "poll-draft");
  await page.getByRole("button", { name: "Open the poll" }).click();
  await form.getByRole("button", { name: "Open the poll" }).click();
  // Few homes of the example have a login, so either it opens or the reason is there.
  const refused = form.getByText(/could not stay secret/);
  await expect(refused.or(page.getByText("The poll is open."))).toBeVisible();
  if (await refused.isVisible()) {
    await form.getByRole("button", { name: "Cancel" }).click();
    await page.getByRole("button", { name: "Edit" }).click();
    await form.getByLabel("Is it secret?").selectOption({ index: 0 });
    await form.getByRole("button", { name: "Save changes" }).click();
    await expect(page.getByText("Changes saved.")).toBeVisible();
    await page.getByRole("button", { name: "Open the poll" }).click();
    await form.getByRole("button", { name: "Open the poll" }).click();
    await expect(page.getByText("The poll is open.")).toBeVisible();
  }
  await page.getByRole("button", { name: "Give more time" }).click();
  const day = form.getByLabel("New last day");
  const later = new Date(Date.parse(await day.inputValue()) + 3 * 86_400_000);
  await day.fill(later.toISOString().slice(0, 10));
  await form.getByRole("button", { name: "Save" }).click();
  await expect(page.getByText("There is more time now")).toBeVisible();
  await page.getByRole("button", { name: "Stop the poll" }).click();
  await form.getByLabel("Reason").fill("The cleaner chose the days");
  await form.getByRole("button", { name: "Stop the poll" }).click();
  await expect(page.getByText("This poll was stopped: The cleaner chose the days")).toBeVisible();

  await page.getByRole("link", { name: "Polls", exact: true }).click();
  await page.getByRole("link", { name: "Water tanker in summer" }).click();
  await page.getByRole("button", { name: "Show who chose what" }).click();
  await expect(page.getByText("A-101, Rohan Resident")).toBeVisible();
  await inspect(page, "poll-result");
});

test("a group: its lead lets someone in and writes, and the office makes one", async ({
  browser,
}) => {
  const rohan = await (await browser.newContext(phone)).newPage();
  await resident(rohan, "resident@example.com");
  await rohan.getByRole("button", { name: "Menu" }).click();
  await rohan.locator("#menu").getByRole("link", { name: "Groups" }).click();
  await heading(rohan, "Groups");
  await expect(rohan.getByText("You look after it")).toBeVisible();
  await inspect(rohan, "phone-groups");
  await rohan.getByRole("link", { name: "Badminton" }).click();
  await heading(rohan, "Badminton");
  await rohan.getByRole("button", { name: "Let in Hema Host" }).click();
  const form = rohan.getByRole("dialog");
  await form.getByRole("button", { name: "Let in" }).click();
  await expect(rohan.getByText("Hema Host belongs to the group now.")).toBeVisible();
  await rohan.getByRole("button", { name: "Write to the group" }).click();
  await form.getByLabel("Title").fill("New nets");
  await form.getByLabel("Text").fill("They are in the cupboard beside the court.");
  await form.getByRole("button", { name: "Publish" }).click();
  await expect(rohan.getByRole("link", { name: "New nets" })).toBeVisible();
  await rohan.getByRole("button", { name: "Write a poll" }).click();
  await form.getByLabel("What it is about").fill("Day of the tournament");
  await form.getByLabel("Question", { exact: true }).fill("Which day?");
  await form.getByLabel("Answers to choose from").fill("Saturday\nSunday");
  await inspect(rohan, "phone-poll-form");
  await form.getByRole("button", { name: "Save draft" }).click();
  await rohan.getByRole("button", { name: "Open the poll" }).click();
  await form.getByRole("button", { name: "Open the poll" }).click();
  await expect(rohan.getByText("The poll is open.")).toBeVisible();
  await rohan.getByRole("link", { name: "Badminton" }).click();
  await expect(rohan.getByRole("link", { name: "Day of the tournament" })).toBeVisible();
  await inspect(rohan, "phone-group");

  // Hema reads it, and cannot write.
  const hema = await (await browser.newContext()).newPage();
  await signIn(hema, "host@example.com");
  await hema.getByRole("link", { name: "New nets" }).click();
  await expect(hema.getByText("For Badminton.")).toBeVisible();
  await hema.getByRole("link", { name: "Groups", exact: true }).click();
  await hema.getByRole("link", { name: "Badminton" }).click();
  await expect(hema.getByText("Rohan Resident", { exact: true })).toBeVisible();
  await expect(hema.getByRole("button", { name: "Write to the group" })).toHaveCount(0);

  const sara = await (await browser.newContext()).newPage();
  await signIn(sara, "secretary@example.com");
  await sara.getByRole("link", { name: "Groups", exact: true }).click();
  await sara.getByRole("button", { name: "Make a group" }).click();
  const make = sara.getByRole("dialog");
  await make.getByLabel("Name", { exact: true }).fill("People of block B");
  await make.getByLabel("Who belongs to it").selectOption({ index: 2 });
  await make.getByRole("button", { name: "Make the group" }).click();
  await expect(make.getByText("Choose who looks after the group.")).toBeVisible();
  await make.getByLabel("Who looks after it").fill("Hema");
  await make.getByRole("button", { name: /Hema Host/ }).click();
  await inspect(sara, "group-form");
  await make.getByRole("button", { name: "Make the group" }).click();
  await heading(sara, "People of block B");
  await expect(sara.getByText("Hema Host looks after it.")).toBeVisible();
  await inspect(sara, "group");
});
