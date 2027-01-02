import type { Page } from "@playwright/test";

import { expect, inspect, signIn, test, turnOnTwoStep } from "./kit";
import { readInHindi } from "./hindi";

test.setTimeout(300_000);

const phone = { viewport: { width: 360, height: 740 }, hasTouch: true };
const heading = (page: Page, name: string | RegExp) =>
  page.getByRole("heading", { level: 1, name });
const go = async (page: Page, tab: string, title = tab) => {
  await page
    .getByRole("navigation", { name: "Staff" })
    .getByRole("link", { name: tab, exact: true })
    .click();
  await expect(heading(page, title)).toBeVisible();
};
const press = async (page: Page, button: string | RegExp) => {
  await page.getByRole("button", { name: button, exact: true }).click();
  return page.getByRole("dialog");
};
const dayFromNow = (days: number) =>
  new Date(Date.now() + days * 86_400_000).toLocaleDateString("en-CA", {
    timeZone: "Asia/Kolkata",
  });

test("a gardener checks in and asks for leave, and the supervisor answers", async ({ browser }) => {
  const ganesh = await (await browser.newContext(phone)).newPage();
  await signIn(ganesh, "gardener@example.com");
  // Their work is the only thing here, so it is the first screen.
  await expect(heading(ganesh, "My work")).toBeVisible();
  await expect(ganesh.getByText(/^You are (not checked in|here since)/)).toBeVisible();
  await inspect(ganesh, "phone-my-work");
  if (await ganesh.getByRole("button", { name: "Check in" }).isVisible()) {
    await ganesh.getByRole("button", { name: "Check in" }).click();
    await expect(ganesh.getByText(/^You are checked in since/)).toBeVisible();
  }
  await expect(ganesh.getByText(/^You are here since/)).toBeVisible();
  await inspect(ganesh, "phone-my-work-here");
  let form = await press(ganesh, "Check out");
  await form.getByRole("button", { name: "Check out" }).click();
  await expect(ganesh.getByText("You checked out. Have a good day.")).toBeVisible();

  form = await press(ganesh, "Ask for leave");
  await form.getByLabel("Kind").selectOption({ index: 1 });
  await form.getByLabel("First day").fill(dayFromNow(40));
  await form.getByLabel("Last day").fill(dayFromNow(39));
  await form.getByRole("button", { name: "Ask", exact: true }).click();
  await expect(form.getByText("Choose a day that is not before the first one.")).toBeVisible();
  await form.getByLabel("Last day").fill(dayFromNow(41));
  await form.getByLabel("Note (optional)").fill("Wedding in the family");
  await inspect(ganesh, "phone-leave-form");
  await form.getByRole("button", { name: "Ask", exact: true }).click();
  await expect(ganesh.getByText(/^Your request was sent/)).toBeVisible();
  // Nobody else's work is open to them.
  await ganesh.goto("/staff/people");
  await expect(ganesh.getByText("You do not look after any staff here.")).toBeVisible();

  const usha = await (await browser.newContext(phone)).newPage();
  await signIn(usha, "housekeeping@example.com");
  await expect(heading(usha, "My work")).toBeVisible();
  await usha.getByRole("link", { name: "Your people" }).click();
  await expect(heading(usha, "Attendance")).toBeVisible();
  await expect(usha.getByText("Lalit")).toHaveCount(0);
  await inspect(usha, "phone-staff-attendance");
  await usha
    .getByRole("button", { name: /^Enter a time/ })
    .first()
    .click();
  await inspect(usha, "phone-staff-time");
  await usha.keyboard.press("Escape");
  await go(usha, "Leave");
  const wedding = usha.getByRole("row", { name: /Wedding in the family/ });
  await expect(wedding).toBeVisible();
  await inspect(usha, "phone-staff-leave");
  await wedding.getByRole("button", { name: /^Approve/ }).click();
  await usha.getByRole("dialog").getByRole("button", { name: "Approve" }).click();
  await expect(usha.getByText(/was told that it is approved/)).toBeVisible();
  await go(usha, "Roster");
  await inspect(usha, "phone-staff-roster");
  await go(usha, "People", "Staff");
  await inspect(usha, "phone-staff-people");

  await ganesh.goto("/my-work");
  await expect(
    ganesh.getByRole("row", { name: /Wedding in the family/ }).getByText("Approved"),
  ).toBeVisible();
});

test("the office keeps the staff, the roster and the pay", async ({ browser }) => {
  const office = await (await browser.newContext()).newPage();
  await signIn(office, "hr@example.com");
  await turnOnTwoStep(office);
  await office.goto("/staff/people");
  await expect(heading(office, "Staff")).toBeVisible();
  await expect(office.getByRole("link", { name: /Ganesh/ })).toBeVisible();
  await inspect(office, "staff-people");
  let form = await press(office, "Add someone");
  await inspect(office, "staff-person-form");
  await form.getByLabel("Name").fill("Naveen Sweeper");
  await form.getByLabel("Work").fill("Sweeper");
  await form.getByLabel("First day").fill(dayFromNow(-3));
  await form.getByLabel(/^Pay for a month/).fill("14000");
  await form.getByRole("button", { name: "Add", exact: true }).click();
  await expect(heading(office, "Naveen Sweeper")).toBeVisible();
  await inspect(office, "staff-person");
  await office.goto("/staff/people");
  await office.getByRole("link", { name: /Ganesh/ }).click();
  await expect(office.getByText("Attendance in the last 31 days")).toBeVisible();
  await inspect(office, "staff-person-history");

  await go(office, "Roster");
  await expect(office.getByText("Usha", { exact: false }).first()).toBeVisible();
  await inspect(office, "staff-roster");
  await office.getByRole("button", { name: "Week after" }).click();
  await expect(office.getByText("Gardens and paths").first()).toBeVisible();
  await inspect(office, "staff-roster-week");
  form = await press(office, "Plan shifts");
  await form.getByLabel("Naveen Sweeper").check();
  await form.getByRole("group", { name: "Days" }).getByRole("checkbox").first().check();
  await inspect(office, "staff-shift-form");
  await form.getByRole("button", { name: "Plan shifts" }).click();
  await expect(office.getByText("1 shift was planned.")).toBeVisible();
  await office.getByRole("button", { name: /^Take out Naveen/ }).click();
  await office.getByRole("dialog").getByRole("button", { name: "Take out" }).click();
  await expect(office.getByText(/^The shift was taken out/)).toBeVisible();

  await go(office, "Attendance");
  await inspect(office, "staff-attendance");
  await go(office, "Settings", "Staff settings");
  await expect(office.getByRole("button", { name: "Change Casual leave" })).toBeVisible();
  await inspect(office, "staff-settings");

  await go(office, "Pay");
  await inspect(office, "staff-pay");
  form = await press(office, "Prepare a month");
  await form.getByRole("button", { name: "Prepare" }).click();
  await expect(heading(office, /^Pay for/)).toBeVisible();
  await office.getByRole("button", { name: /^Change the pay of Naveen/ }).click();
  await form.getByLabel("Add", { exact: true }).fill("500");
  await form.getByRole("button", { name: "Save" }).click();
  await expect(form.getByText("Write down what this is for.")).toBeVisible();
  await form.getByLabel("What for").first().fill("Festival");
  await form.getByRole("button", { name: "Save" }).click();
  await expect(office.getByText("The pay of Naveen Sweeper was saved.")).toBeVisible();
  await inspect(office, "staff-pay-month");
  await press(office, "Send for approval");
  await form.getByRole("button", { name: "Send", exact: true }).click();
  await expect(office.getByText("The month waits for approval.")).toBeVisible();
  // Someone else approves it.
  await expect(office.getByRole("button", { name: "Approve", exact: true })).toHaveCount(0);

  // The last day ends the shifts and, on the day after, the login.
  await office.goto("/staff/people");
  await office.getByRole("link", { name: /Naveen/ }).click();
  await expect(heading(office, "Naveen Sweeper")).toBeVisible();
  await office.getByRole("button", { name: "Record that they leave" }).click();
  await form.getByLabel("Last day").fill(dayFromNow(2));
  await form.getByLabel("Reason").fill("Found work closer to home");
  await form.getByRole("button", { name: "Save last day" }).click();
  await expect(office.getByText("The last day was saved.")).toBeVisible();
  await readInHindi(office, ["/"], true);
});
