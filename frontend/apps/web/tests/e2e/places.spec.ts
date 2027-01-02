import type { Page } from "@playwright/test";

import { expect, inspect, signIn, test } from "./kit";

test.setTimeout(120_000);

const phone = { viewport: { width: 360, height: 740 }, hasTouch: true };
const heading = (page: Page, name: string | RegExp) =>
  expect(page.getByRole("heading", { level: 1, name })).toBeVisible();
const tab = (page: Page, name: string) =>
  page.getByRole("navigation", { name: "Shared places" }).getByRole("link", { name }).click();

test("a resident asks for the hall, the office answers, and the resident cancels", async ({
  browser,
}) => {
  const rohan = await (await browser.newContext(phone)).newPage();
  await signIn(rohan, "resident@example.com");
  await rohan.getByRole("button", { name: /^Lakeview Residency/ }).click();
  await rohan.getByRole("button", { name: "Menu" }).click();
  await rohan.locator("#menu").getByRole("link", { name: "Shared places" }).click();
  await heading(rohan, "Shared places");
  await expect(rohan.getByText("From ₹2,000.00 for 2 hours")).toBeVisible();
  await inspect(rohan, "phone-places");

  // Residents change nothing about the places.
  await expect(rohan.getByRole("link", { name: "Settings" })).toHaveCount(0);
  await rohan.getByRole("link", { name: "Party hall" }).click();
  await heading(rohan, "Party hall");
  await expect(rohan.getByText("Music ends at 10 in the evening.")).toBeVisible();
  await rohan.getByRole("group", { name: "Days" }).getByRole("button").nth(5).click();
  await expect(rohan.getByRole("button", { name: "Book 10:00 AM to 12:00 PM" })).toBeVisible();
  await inspect(rohan, "phone-place");
  await rohan.getByRole("button", { name: "Book 10:00 AM to 12:00 PM" }).click();
  const form = rohan.getByRole("dialog");
  await form.getByLabel("How long").selectOption("4 hours");
  await form.getByLabel("How many people").fill("500");
  await form.getByLabel(/^What for/).fill("Reunion of old friends");
  await form.getByLabel("Cleaning").fill("2");
  await expect(form.getByText("Enter a number from 0 to 1.")).toBeVisible();
  await form.getByLabel("Cleaning").fill("1");
  await form.getByRole("button", { name: "Send request" }).click();
  await expect(form.getByText("There is room for 120 people.")).toBeVisible();
  await expect(form.getByText("Read the rules and agree to them first.")).toBeVisible();
  await form.getByLabel("How many people").fill("40");
  await form.getByLabel("I agree to these rules").check();
  await expect(form.getByText(/deposit of ₹5,000.00/)).toBeVisible();
  await inspect(rohan, "phone-place-book");
  await form.getByRole("button", { name: "Send request" }).click();
  await expect(rohan.getByText("The office has to confirm it. The time is kept")).toBeVisible();
  await expect(rohan.getByText("Cleaning", { exact: true })).toBeVisible();
  await inspect(rohan, "phone-place-booking");
  const address = new URL(rohan.url()).pathname;

  const office = await (await browser.newContext()).newPage();
  await signIn(office, "plumbing@example.com");
  await heading(office, /^Hello/);
  // Someone of a team sees nothing about bookings.
  await office.goto(address);
  await expect(office.getByText(/not allowed|cannot|permission/i).first()).toBeVisible();
  await office.context().close();

  const manoj = await (await browser.newContext()).newPage();
  await signIn(manoj, "maintenance@example.com");
  await manoj.getByRole("link", { name: "Shared places" }).click();
  await tab(manoj, "Bookings");
  await heading(manoj, "Bookings");
  await manoj.getByLabel("Only those that wait for an answer").check();
  await expect(manoj.getByText(/A-101, 40 people/)).toBeVisible();
  await expect(manoj.getByText(/B-201, 60 people/)).toBeVisible();
  await expect(manoj.getByRole("link", { name: "Badminton court" })).toHaveCount(0);
  await inspect(manoj, "place-bookings");
  await manoj
    .getByRole("listitem")
    .filter({ hasText: "A-101" })
    .getByRole("link", { name: "Party hall" })
    .click();
  await expect(manoj.getByText("Reunion of old friends")).toBeVisible();
  await manoj.getByRole("button", { name: "Confirm the booking" }).click();
  await expect(manoj.getByRole("dialog").getByText("The deposit is not paid yet.")).toBeVisible();
  await manoj
    .getByRole("dialog")
    .getByRole("button", { name: "Confirm the booking", exact: true })
    .click();
  await expect(manoj.getByText("The booking is confirmed.")).toBeVisible();
  // Taking money belongs to the accountant.
  await expect(manoj.getByRole("button", { name: "Record the deposit" })).toHaveCount(0);
  await inspect(manoj, "place-booking");

  await rohan.reload();
  await expect(rohan.getByText("Deposit of ₹5,000.00: not paid yet.")).toBeVisible();
  await rohan.getByRole("button", { name: "Cancel this booking" }).click();
  await expect(form.getByText("Nothing has to be paid for it.")).toBeVisible();
  await inspect(rohan, "phone-place-cancel");
  await form.getByRole("button", { name: "Cancel the booking" }).click();
  await expect(rohan.getByText("The booking was cancelled.")).toBeVisible();
  await tab(rohan, "Bookings");
  await heading(rohan, "Bookings of your home");
  await expect(rohan.getByRole("link", { name: "Party hall" })).toHaveCount(0);
  await rohan.getByLabel("Earlier and cancelled ones too").check();
  await expect(rohan.getByRole("link", { name: "Party hall" })).toBeVisible();
  await inspect(rohan, "phone-place-bookings");
});

test("a court is booked every week, and only its free days", async ({ browser }) => {
  const page = await (await browser.newContext(phone)).newPage();
  await signIn(page, "host@example.com");
  await heading(page, /^Hello/);
  await page.goto("/places");
  await page.getByRole("link", { name: "Badminton court" }).click();
  const days = page.getByRole("group", { name: "Days" }).getByRole("button");
  const book = async (day: number, time: string, times?: string) => {
    await days.nth(day).click();
    await page.getByRole("button", { name: `Book ${time}` }).click();
    await page.getByRole("dialog").getByLabel("How many people").fill("4");
    if (times) await page.getByLabel("How often").selectOption(times);
    await page.getByRole("dialog").getByRole("button", { name: "Book", exact: true }).click();
  };
  await book(3, "7:00 AM to 8:00 AM");
  await expect(page.getByRole("heading", { name: "What happened" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "What it costs" })).toHaveCount(0);
  await page.goBack();
  // The same time is gone on that day, so a longer row of weeks leaves it out.
  await days.nth(3).click();
  await expect(page.getByText("Your booking")).toBeVisible();
  await expect(page.getByRole("button", { name: "Book 7:00 AM to 8:00 AM" })).toHaveCount(0);
  await book(3, "8:00 AM to 9:00 AM", "Every week, 3 times");
  await expect(page.getByRole("heading", { name: "Booked together" })).toBeVisible();
  await expect(page.getByText("(this one)")).toBeVisible();
  await page.getByRole("button", { name: "Cancel this booking" }).click();
  await page.getByLabel(/^Also the later ones/).check();
  await page.getByRole("dialog").getByRole("button", { name: "Cancel the booking" }).click();
  await expect(page.getByText("The booking was cancelled.")).toBeVisible();
  await expect(page.getByText("Cancelled", { exact: true })).toHaveCount(5);
});

test("who waits for a time gets it when it becomes free", async ({ browser }) => {
  const host = await (await browser.newContext(phone)).newPage();
  await signIn(host, "host@example.com");
  await heading(host, /^Hello/);
  const open = async (page: Page) => {
    await page.goto("/places");
    await page.getByRole("link", { name: "Badminton court" }).click();
    await page.getByRole("group", { name: "Days" }).getByRole("button").nth(4).click();
  };
  const time = "9:00 AM to 10:00 AM";
  await open(host);
  await host.getByRole("button", { name: `Book ${time}` }).click();
  await host.getByRole("dialog").getByLabel("How many people").fill("2");
  await host.getByRole("dialog").getByRole("button", { name: "Book", exact: true }).click();
  await expect(host.getByRole("button", { name: "Cancel this booking" })).toBeVisible();

  const rohan = await (await browser.newContext(phone)).newPage();
  await signIn(rohan, "resident@example.com");
  await rohan.getByRole("button", { name: /^Lakeview Residency/ }).click();
  await heading(rohan, /^Hello/);
  await open(rohan);
  await rohan.getByRole("button", { name: `Wait for it ${time}` }).click();
  await inspect(rohan, "phone-place-wait");
  await rohan.getByRole("dialog").getByRole("button", { name: "Wait for it" }).click();
  await expect(rohan.getByText("You are in the line.")).toBeVisible();
  await expect(rohan.getByText("A-101, first in line")).toBeVisible();

  await host.getByRole("button", { name: "Cancel this booking" }).click();
  await host.getByRole("dialog").getByRole("button", { name: "Cancel the booking" }).click();
  await expect(host.getByText("The booking was cancelled.")).toBeVisible();
  // It is kept for the first in line, so others cannot take it.
  await open(host);
  await expect(host.getByRole("button", { name: `Book ${time}` })).toHaveCount(0);

  await tab(rohan, "Bookings");
  await expect(rohan.getByText(/^Free now\. Kept until/)).toBeVisible();
  await inspect(rohan, "phone-place-offer");
  await rohan.getByRole("link", { name: "Book it" }).click();
  await rohan.getByRole("button", { name: `Book ${time}` }).click();
  await rohan.getByRole("dialog").getByLabel("How many people").fill("2");
  await rohan.getByRole("dialog").getByRole("button", { name: "Book", exact: true }).click();
  await expect(rohan.getByRole("button", { name: "Cancel this booking" })).toBeVisible();
  await tab(rohan, "Bookings");
  await expect(rohan.getByRole("link", { name: "Badminton court" })).toBeVisible();
  await expect(rohan.getByRole("heading", { name: "Waiting for a time" })).toHaveCount(0);
});

test("the office adds a place, changes its prices and closes it for some time", async ({
  page,
}) => {
  await signIn(page, "maintenance@example.com");
  await page.getByRole("link", { name: "Shared places" }).click();
  await tab(page, "Settings");
  await heading(page, "Settings of shared places");
  await inspect(page, "place-settings");
  await page.getByRole("button", { name: "Add a place" }).click();
  const form = page.getByRole("dialog");
  await form.getByLabel("Name", { exact: true }).fill("Roof terrace");
  await form.getByLabel("Monday").fill("late");
  await form.getByRole("button", { name: "Add place" }).click();
  await expect(form.getByText("Enter times such as 6-22, or 6-10, 16-21:30.")).toBeVisible();
  await form.getByLabel("Monday").fill("17-22");
  await form.getByLabel("Price of one time in INR").fill("500");
  await form.getByRole("button", { name: "Add another price" }).click();
  await form.getByRole("button", { name: "Add place" }).click();
  await expect(form.getByText("Each other price needs a name")).toBeVisible();
  await form.getByLabel("Name of price 1").fill("Weekend evening");
  await form.getByLabel("Price 1 in INR").fill("750");
  await form.getByRole("button", { name: "Add an extra" }).click();
  await form.getByLabel("Name of extra 1").fill("Grill");
  await form.getByLabel("Price of extra 1 in INR").fill("150");
  await form.getByRole("button", { name: "Add place" }).click();
  await expect(form.getByText("Choose which income the price is.")).toBeVisible();
  await form.getByLabel("Counts as this income").selectOption("Other income");
  await inspect(page, "place-form");
  await form.getByRole("button", { name: "Add place" }).click();
  await expect(page.getByText("The place was added.")).toBeVisible();
  await expect(page.getByText("From ₹500.00 for 1 hour")).toBeVisible();

  await page.getByRole("button", { name: "Edit Roof terrace" }).click();
  await expect(form.getByLabel("Price 1 in INR")).toHaveValue("750.00");
  await form.getByLabel("Price of one time in INR").fill("600");
  await form.getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByText("From ₹600.00 for 1 hour")).toBeVisible();

  await page.getByRole("button", { name: "Close for some time Roof terrace" }).click();
  const year = new Date().getFullYear() + 1;
  await form.getByLabel("From").fill(`${year}-12-01T08:00`);
  await form.getByLabel("Until").fill(`${year}-12-05T08:00`);
  await form.getByLabel("Reason").fill("Painting");
  await form.getByRole("button", { name: "Close it" }).click();
  await expect(page.getByText(/^Closed .*: Painting$/)).toBeVisible();
  await page.getByRole("button", { name: "Open again Roof terrace, Painting" }).click();
  await form.getByRole("button", { name: "Open it again" }).click();
  await expect(page.getByText(/: Painting$/)).toHaveCount(0);

  await page.getByRole("button", { name: "Holidays of Roof terrace" }).click();
  await form.getByRole("button", { name: "Close on these days" }).click();
  await expect(form.getByText("Choose at least one day.")).toBeVisible();
  await form.getByLabel(/^(Another day|Day)/).fill(`${year}-12-25`);
  await form.getByLabel("What it is called").fill("Christmas");
  await inspect(page, "place-holidays");
  await form.getByRole("button", { name: "Close on these days" }).click();
  await expect(page.getByText(/^Closed .*: Christmas$/)).toBeVisible();

  await page.getByRole("button", { name: "Add a limit" }).click();
  await form.getByLabel("Name").fill("Places outside");
  await form.getByLabel("Bookings of one home in a month").fill("3");
  await form.getByRole("button", { name: "Add limit" }).click();
  await expect(page.getByText("The limit was added.")).toBeVisible();
  await page.getByRole("button", { name: "Edit Roof terrace" }).click();
  await form.getByLabel("Shares a limit with similar places").selectOption("Places outside");
  await form.getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByText(/all counted together: Roof terrace\./)).toBeVisible();
  await inspect(page, "place-limits");

  await page.getByRole("button", { name: "Change", exact: true }).click();
  await form.getByLabel("Homes with late bills cannot book").check();
  await form.getByLabel("Days a bill may be late").fill("400");
  await form.getByRole("button", { name: "Save changes" }).click();
  await expect(form.getByText(/365/)).toBeVisible();
  await form.getByRole("button", { name: "Cancel" }).click();
});

test("a home that often cancels late has to wait before it books again", async ({ browser }) => {
  const manoj = await (await browser.newContext()).newPage();
  await signIn(manoj, "maintenance@example.com");
  await manoj.getByRole("link", { name: "Shared places" }).click();
  await tab(manoj, "Settings");
  await heading(manoj, "Settings of shared places");
  await expect(manoj.getByText(/Nothing happens to them/)).toBeVisible();
  await manoj.getByRole("button", { name: "Change rule" }).click();
  const rule = manoj.getByRole("dialog");
  await rule.getByLabel("They cannot book for some days").check();
  await expect(rule.getByLabel("After how many times")).toHaveValue("3");
  await rule.getByLabel("After how many times").fill("1");
  await rule.getByRole("button", { name: "Save changes" }).click();
  await expect(rule.getByText("Enter a number from 2 to 20.")).toBeVisible();
  await rule.getByLabel("After how many times").fill("2");
  await inspect(manoj, "place-often-form");
  await rule.getByRole("button", { name: "Save changes" }).click();
  await expect(manoj.getByText(/^After 2 times within 60 days, a home cannot book/)).toBeVisible();

  const rohan = await (await browser.newContext(phone)).newPage();
  await signIn(rohan, "resident@example.com");
  await rohan.getByRole("button", { name: /^Lakeview Residency/ }).click();
  await heading(rohan, /^Hello/);
  const form = rohan.getByRole("dialog");
  for (const time of ["7:00 AM to 8:00 AM", "9:00 AM to 10:00 AM"]) {
    await rohan.goto("/places");
    await rohan.getByRole("link", { name: "Reading room" }).click();
    await rohan.getByRole("group", { name: "Days" }).getByRole("button").nth(1).click();
    await rohan.getByRole("button", { name: `Book ${time}` }).click();
    await form.getByLabel("How many people").fill("1");
    await form.getByRole("button", { name: "Book", exact: true }).click();
    await rohan.getByRole("button", { name: "Cancel this booking" }).click();
    await expect(form.getByText(/^This is a late cancelling\. After 2 times/)).toBeVisible();
    if (time.startsWith("9")) await inspect(rohan, "phone-place-cancel-late");
    await form.getByRole("button", { name: "Cancel the booking" }).click();
    await expect(rohan.getByText("The booking was cancelled.")).toBeVisible();
  }
  await rohan.goto("/places");
  await expect(rohan.getByText(/^A-101 cannot book until/)).toBeVisible();
  await inspect(rohan, "phone-places-paused");
  await rohan.getByRole("link", { name: "Reading room" }).click();
  await rohan.getByRole("group", { name: "Days" }).getByRole("button").nth(2).click();
  await rohan.getByRole("button", { name: "Book 7:00 AM to 8:00 AM" }).click();
  await form.getByLabel("How many people").fill("1");
  await form.getByRole("button", { name: "Book", exact: true }).click();
  await expect(form.getByText(/^Your home cannot book until/)).toBeVisible();

  await manoj.reload();
  await expect(manoj.getByText(/^A-101 cannot book until/)).toBeVisible();
  await inspect(manoj, "place-pauses");
  await manoj.getByRole("button", { name: /^Let them book again ?: A-101/ }).click();
  await rule.getByLabel("Reason").fill("They were ill");
  await rule.getByRole("button", { name: "Let them book again" }).click();
  await expect(manoj.getByText("A-101 can book again.")).toBeVisible();
  await form.getByRole("button", { name: "Book", exact: true }).click();
  await expect(rohan.getByRole("heading", { name: "What happened" })).toBeVisible();

  await manoj.getByRole("button", { name: "Change rule" }).click();
  await rule.getByLabel("They cannot book for some days").uncheck();
  await rule.getByRole("button", { name: "Save changes" }).click();
  await expect(manoj.getByText(/Nothing happens to them/)).toBeVisible();
});
