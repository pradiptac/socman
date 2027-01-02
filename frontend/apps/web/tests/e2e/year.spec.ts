import { readFile } from "node:fs/promises";

import type { Browser } from "@playwright/test";

import { expect, inspect, signIn, test } from "./kit";

async function as(browser: Browser, email: string) {
  const page = await (await browser.newContext()).newPage();
  await signIn(page, email);
  await expect(page.getByRole("heading", { name: /^Hello/ })).toBeVisible();
  return page;
}

test("the office writes a letter that anybody can check", async ({ browser }) => {
  test.setTimeout(90_000);
  const office = await as(browser, "joint.secretary@example.com");
  const dialog = office.getByRole("dialog");
  await office.getByRole("navigation").getByRole("link", { name: "Letters" }).click();
  await expect(office.getByText(/^There is no letter to ask for yet/)).toBeVisible();
  await office.getByRole("link", { name: "Wording" }).click();

  // Our text is a draft until somebody here confirms it.
  await office.getByRole("button", { name: "Add a letter" }).click();
  await dialog.getByLabel("Kind").selectOption("Proof of residence");
  await expect(dialog.getByLabel("Title")).toHaveValue("Proof of residence");
  await inspect(office, "letter-wording-new");
  await dialog.getByRole("button", { name: "Save the draft" }).click();
  await expect(office.getByText("Not confirmed yet")).toBeVisible();
  const resident = await as(browser, "host@example.com");
  await resident.goto("/letters");
  await expect(resident.getByText(/has not prepared any letter/)).toBeVisible();
  await expect(resident.getByRole("button", { name: "Ask for a letter" })).toHaveCount(0);
  await office.getByRole("button", { name: "Confirm Proof of residence" }).click();
  await dialog.getByRole("button", { name: "Confirm" }).click();
  await expect(office.getByText("The letter can be used now.")).toBeVisible();
  await office.getByRole("button", { name: "Add a letter" }).click();
  await expect(dialog.getByLabel("Title")).toHaveValue("No dues letter");
  await dialog.getByRole("button", { name: "Save the draft" }).click();
  await office.getByRole("button", { name: "Confirm No dues letter" }).click();
  await dialog.getByRole("button", { name: "Confirm" }).click();
  await expect(office.getByText("The letter can be used now.")).toBeVisible();
  await inspect(office, "letter-wording");

  await resident.reload();
  await resident.getByRole("button", { name: "Ask for a letter" }).click();
  const asks = resident.getByRole("dialog");
  await asks.getByLabel("Letter", { exact: true }).selectOption("Proof of residence");
  await asks.getByLabel("What it has to say (optional)").fill("For the passport office.");
  await inspect(resident, "letter-ask");
  await asks.getByRole("button", { name: "Ask the office" }).click();
  await expect(resident.getByText("Waits for the office")).toBeVisible();

  await office.getByRole("link", { name: "All letters" }).click();
  await office.getByLabel("Only those that wait for an answer").check();
  await office.getByRole("link", { name: /^Proof of residence.*B-201/ }).click();
  await expect(office.getByText(/lives in the home B-201/)).toBeVisible();
  await inspect(office, "letter-decide");
  await office.getByRole("button", { name: "Issue the letter" }).click();
  await dialog.getByRole("button", { name: "Issue the letter" }).click();
  await expect(office.getByText("The letter was issued. The person was told.")).toBeVisible();

  await resident.reload();
  await expect(resident.getByText("For the passport office.")).toHaveCount(2);
  await expect(resident.getByRole("button", { name: "Print or save as PDF" })).toBeVisible();
  await inspect(resident, "letter");
  await resident.emulateMedia({ media: "print" });
  await expect(resident.getByRole("button", { name: "Print or save as PDF" })).toBeHidden();
  await expect(resident.getByRole("img", { name: "Code to check this letter" })).toBeVisible();
  await resident.emulateMedia({ media: "screen" });

  // Whoever has the paper scans its code.
  const id = new URL(resident.url()).pathname.split("/").at(-1);
  const { data } = await (await resident.request.get(`/api/v1/letters/${id}`)).json();
  const bank = await (await browser.newContext()).newPage();
  await bank.goto(`/check-letter#${data.check_code}`);
  await expect(bank.getByRole("status")).toContainText("and it is valid");
  await expect(bank.getByText("B-201")).toHaveCount(0);
  await expect(bank.getByText("passport")).toHaveCount(0);
  await inspect(bank, "letter-check");
  await office.getByRole("button", { name: "It no longer counts" }).click();
  await dialog.getByLabel("Reason").fill("They moved away.");
  await dialog.getByRole("button", { name: "It no longer counts" }).click();
  await expect(office.getByText(/^Whoever checks this letter now/)).toBeVisible();
  await bank.reload();
  await expect(bank.getByRole("status")).toContainText("no longer counts");
  await bank.goto("/check-letter#" + "x".repeat(43));
  await expect(bank.getByText(/^We know no letter with this code/)).toBeVisible();
  await inspect(bank, "letter-check-unknown");

  // A home that owes something gets no letter that it does not.
  await office.goto("/letters");
  await office.getByRole("button", { name: "Write a letter" }).click();
  await dialog.getByLabel("Letter", { exact: true }).selectOption("No dues letter");
  await dialog.getByRole("searchbox").fill("A-102");
  await dialog.getByRole("list").getByRole("button", { name: /A-102/ }).click();
  await dialog.getByLabel("Name of the person").fill("Tara Treasurer");
  await dialog.getByRole("button", { name: "Write a letter" }).click();
  await expect(
    office.getByText(/is unpaid for this home\. The letter can be issued/),
  ).toBeVisible();
  await expect(office.getByRole("button", { name: "Issue the letter" })).toBeDisabled();
  await inspect(office, "letter-unpaid");
  await office.getByRole("button", { name: "Decline" }).click();
  await dialog.getByLabel("Reason").fill("Please pay the open bill first.");
  await dialog.getByRole("button", { name: "Decline" }).click();
  await expect(office.getByText("The letter was declined.")).toBeVisible();
});

test("tasks come from a meeting by video, and are done", async ({ browser }) => {
  test.setTimeout(90_000);
  const office = await as(browser, "secretary@example.com");
  const dialog = office.getByRole("dialog");
  await office.getByRole("navigation").getByRole("link", { name: "Meetings" }).click();
  await office.getByRole("button", { name: "Plan a meeting" }).click();
  await dialog.getByLabel("Title").fill("Talk about the garden");
  await dialog.getByLabel("Date and time").fill("2030-01-10T18:30");
  await dialog.getByLabel("Link to a video meeting (optional)").fill("meet.example.com/garden");
  await dialog.getByRole("button", { name: "Plan meeting" }).click();
  await expect(dialog.getByText(/It begins with https/)).toBeVisible();
  await dialog
    .getByLabel("Link to a video meeting (optional)")
    .fill("https://meet.example.com/garden");
  await dialog.getByRole("button", { name: "Plan meeting" }).click();
  const join = office.getByRole("link", { name: "Join by video" });
  await expect(join).toHaveAttribute("href", "https://meet.example.com/garden");
  await office.getByRole("button", { name: "Add a task" }).click();
  await dialog.getByLabel("What has to be done").fill("Ask a gardener for a price");
  await dialog.getByLabel("Who does it").selectOption("Prem President");
  await dialog.getByLabel("By when").fill("2020-01-01");
  await inspect(office, "task-add");
  await dialog.getByRole("button", { name: "Add task" }).click();
  await expect(office.getByText("The task was added. They were told.")).toBeVisible();
  await expect(office.getByText(/days late$/)).toBeVisible();
  await inspect(office, "meeting-by-video");
  const address = office.url();

  // Residents can join, and see no tasks.
  const resident = await as(browser, "host@example.com");
  await resident.goto(address);
  await expect(resident.getByRole("link", { name: "Join by video" })).toBeVisible();
  await expect(resident.getByText("Ask a gardener")).toHaveCount(0);
  await expect(resident.getByRole("link", { name: "Tasks" })).toHaveCount(0);

  const president = await as(browser, "president@example.com");
  const answer = president.getByRole("dialog");
  await president.getByRole("navigation").getByRole("link", { name: "Tasks" }).click();
  await president.getByLabel("Only mine").check();
  await expect(president.getByRole("heading", { name: /^Late/ })).toBeVisible();
  await inspect(president, "tasks");
  await president.getByRole("link", { name: "Ask a gardener for a price" }).click();
  await president.getByRole("button", { name: "Write something" }).click();
  await answer.getByLabel(/^How far it is/).fill("Two have answered.");
  await answer.getByRole("button", { name: "Save" }).click();
  await expect(president.getByText("Two have answered.")).toBeVisible();
  await expect(president.getByRole("link", { name: "Talk about the garden" })).toBeVisible();
  await president.getByRole("button", { name: "Edit" }).click();
  await answer.getByLabel("By when").fill("2030-01-05");
  await answer.getByRole("button", { name: "Save changes" }).click();
  await expect(president.getByText(/^Moved from/)).toBeVisible();
  await president.getByRole("button", { name: "It is done" }).click();
  await answer.getByRole("button", { name: "It is done" }).click();
  await expect(president.getByText("The task is done.")).toBeVisible();
  await inspect(president, "task");
  await office.reload();
  await expect(office.getByText(/^Done on/)).toBeVisible();
});

test("the annual meeting has its papers, and the homes that came", async ({ browser }) => {
  const office = await as(browser, "joint.secretary@example.com");
  const dialog = office.getByRole("dialog");
  await office.getByRole("navigation").getByRole("link", { name: "Meetings" }).click();
  await office.getByRole("button", { name: "Plan a meeting" }).click();
  await dialog.getByLabel("Title").fill("Meeting of the whole year");
  // Who came is noted on the day, so the meeting starts in three hours.
  const starts = new Date(Date.now() + 3 * 36e5);
  const soon = new Date(starts.getTime() + 5.5 * 36e5).toISOString().slice(0, 16);
  await dialog.getByLabel("Date and time").fill(soon);
  await dialog.getByLabel("Agenda").fill("Accounts\n\nBudget");
  await dialog.getByRole("button", { name: "Plan meeting" }).click();
  await office.getByRole("button", { name: "Put the papers together" }).click();
  await inspect(office, "meeting-prepare-papers");
  await dialog.getByRole("button", { name: "Put the papers together" }).click();
  await expect(office.getByText("Only the office sees them")).toBeVisible();
  const address = office.url();
  const owner = await as(browser, "host@example.com");
  await owner.goto(address);
  await expect(owner.getByRole("heading", { name: "Meeting of the whole year" })).toBeVisible();
  await expect(owner.getByRole("heading", { name: "Papers for the owners" })).toHaveCount(0);

  await office.getByRole("link", { name: "Read the papers" }).click();
  await expect(office.getByText("Draft, the owners do not see it yet")).toBeVisible();
  await expect(office.getByText("Total income")).toBeVisible();
  await inspect(office, "meeting-papers");
  await office.getByRole("link", { name: "Back to the meeting" }).click();
  await office.getByRole("button", { name: "Give them to the owners" }).click();
  await dialog.getByRole("button", { name: "Give them to the owners" }).click();
  await expect(office.getByText("The owners have them")).toBeVisible();
  await expect(office.getByRole("button", { name: /Put them together/ })).toHaveCount(0);

  await office.getByRole("button", { name: "Note who came" }).click();
  await dialog.getByRole("searchbox").fill("B-201");
  await dialog.getByRole("list").getByRole("button", { name: /B-201/ }).click();
  await expect(dialog.getByLabel("Who came for this home")).not.toHaveValue("");
  await inspect(office, "meeting-note-who-came");
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(office.getByText("B-201 is noted.")).toBeVisible();
  await expect(office.getByText(/^1 of \d+ homes$/)).toBeVisible();
  await inspect(office, "meeting-folder");

  await owner.reload();
  await expect(owner.getByText(/^1 of \d+ homes$/)).toBeVisible();
  await expect(owner.getByRole("button", { name: "Note who came" })).toHaveCount(0);
  await owner.getByRole("link", { name: "Read the papers" }).click();
  await expect(owner.getByText("Total income")).toBeVisible();

  // The meeting is in the calendar of the owner, and from there in their own.
  await owner.getByRole("navigation").getByRole("link", { name: "Calendar" }).click();
  await expect(owner.getByRole("heading", { level: 1, name: "Calendar" })).toBeVisible();
  const meeting = owner.getByRole("link", { name: "Meeting of the whole year" });
  await expect(owner.locator(".bone")).toHaveCount(0);
  if (!(await meeting.isVisible()))
    await owner.getByRole("button", { name: "Month after" }).click();
  await expect(meeting).toBeVisible();
  await inspect(owner, "calendar");
  const [download] = await Promise.all([
    owner.waitForEvent("download"),
    owner.getByRole("button", { name: /^Into my calendar.*whole year/ }).click(),
  ]);
  expect(download.suggestedFilename()).toBe(`${soon.slice(0, 10)}.ics`);
  const file = await readFile(await download.path(), "utf8");
  expect(file).toContain("SUMMARY:Meeting: Meeting of the whole year\r\n");
  expect(file).toContain(`DTSTART:${starts.toISOString().slice(0, 16).replace(/[-:]/g, "")}00Z`);
});

test("an office is handed over, and both confirm it", async ({ browser }) => {
  const old = await as(browser, "joint.secretary@example.com");
  const dialog = old.getByRole("dialog");
  await old.getByRole("navigation").getByRole("link", { name: "Handing over" }).click();
  await old.getByRole("button", { name: "Start handing over" }).click();
  await dialog.getByRole("button", { name: "Start handing over" }).click();
  await expect(dialog.getByText("Choose who leaves.")).toBeVisible();
  await dialog.getByLabel("Office").fill("Second secretary");
  await dialog.getByLabel("Who leaves").fill("Juhi");
  await dialog.getByRole("button", { name: "Juhi Secretary" }).click();
  await dialog.getByLabel("Who takes over").fill("Vikram");
  await dialog.getByRole("button", { name: "Vikram President" }).click();
  await inspect(old, "handover-start");
  await dialog.getByRole("button", { name: "Start handing over" }).click();
  await expect(old.getByRole("heading", { name: "Money in bank and cash" })).toBeVisible();
  await expect(old.getByText(/Nobody is locked out by this/)).toBeVisible();
  await old.getByRole("button", { name: "Hand over" }).click();
  await dialog.getByLabel(/^What the next one should know/).fill("The keys are in the safe.");
  await dialog.getByRole("button", { name: "Hand over" }).click();
  await expect(old.getByText("Vikram President was told, and confirms it next.")).toBeVisible();
  await inspect(old, "handover");

  const next = await as(browser, "vice.president@example.com");
  await next.goto("/handovers");
  await inspect(next, "handovers");
  await next.getByRole("link", { name: /^Second secretary/ }).click();
  await expect(next.getByText("The keys are in the safe.")).toBeVisible();
  await next.getByRole("button", { name: "I take it over" }).click();
  await next.getByRole("dialog").getByRole("button", { name: "I take it over" }).click();
  await expect(next.getByText("You have taken over this office.")).toBeVisible();
  await expect(next.getByText("Complete", { exact: true })).toBeVisible();
});

test("the office finds a home, a person and a vehicle by typing", async ({ browser }) => {
  const office = await as(browser, "joint.secretary@example.com");
  const dialog = office.getByRole("dialog", { name: "Find a screen" });
  await office.getByRole("button", { name: "Find a screen" }).first().click();
  await dialog.getByRole("combobox").fill("B-201");
  await expect(dialog.getByRole("option", { name: /B-201.*Home/ })).toBeVisible();
  await inspect(office, "find-records");
  await dialog.getByRole("combobox").fill("hema");
  await dialog.getByRole("option", { name: /Hema.*Person/ }).click();
  await expect(office).toHaveURL(/\/residents\//);
  await expect(dialog).toBeHidden();
  // A resident looks for screens only.
  const resident = await as(browser, "host@example.com");
  await resident.getByRole("button", { name: "Find a screen" }).first().click();
  await resident.getByRole("combobox").fill("A-102");
  await expect(resident.getByText("There is no such screen for you here.")).toBeVisible();
});
