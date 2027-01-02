import type { Browser, Page } from "@playwright/test";

import { expect, inspect, signIn, test, turnOnTwoStep } from "./kit";
import { readInHindi } from "./hindi";

test.setTimeout(240_000);

const phone = { viewport: { width: 360, height: 740 }, hasTouch: true };
const clubName = "Lakeview Sports Club";
const heading = (page: Page, name: string | RegExp) =>
  page.getByRole("heading", { level: 1, name });
const go = async (page: Page, tab: string, title = tab) => {
  await page.getByRole("navigation", { name: clubName }).getByRole("link", { name: tab }).click();
  await expect(heading(page, title)).toBeVisible();
};

async function member(browser: Browser) {
  const page = await (await browser.newContext(phone)).newPage();
  await signIn(page, "resident@example.com");
  await page.getByRole("button", { name: /^Lakeview Residency/ }).click();
  await page.getByRole("button", { name: "Menu" }).click();
  await page.locator("#menu").getByRole("link", { name: "Clubs" }).click();
  await expect(heading(page, "Clubs")).toBeVisible();
  return page;
}

/** What the QR code of the card holds. */
async function cardOf(page: Page): Promise<string> {
  const answer = page.waitForResponse(/\/club-people\/[^/]+\/card$/);
  await page.getByRole("button", { name: "Show your card" }).click();
  const { data } = await (await answer).json();
  await expect(page.getByRole("img", { name: /^QR code of/ })).toBeVisible();
  return data.code;
}

test("a member books, waits, cancels, and is let in with the card", async ({ browser }) => {
  const rohan = await member(browser);
  await expect(rohan.getByText("Family, until")).toBeVisible();
  await inspect(rohan, "phone-clubs");
  await rohan.getByRole("link", { name: clubName }).click();
  await expect(heading(rohan, clubName)).toBeVisible();
  await expect(rohan.getByRole("heading", { name: "Next events and classes" })).toBeVisible();
  await inspect(rohan, "phone-club");
  const card = await cardOf(rohan);
  await inspect(rohan, "phone-club-card");
  await rohan.getByRole("button", { name: "Done" }).click();

  await rohan.getByRole("link", { name: "Tennis", exact: true }).click();
  await expect(heading(rohan, "Tennis")).toBeVisible();
  await expect(rohan.getByText("Every day")).toBeVisible();
  // Only managers change it.
  await expect(rohan.getByRole("button", { name: "Edit" })).toHaveCount(0);
  await inspect(rohan, "phone-club-facility");
  await rohan.getByRole("link", { name: "See what is free" }).click();
  await expect(heading(rohan, "Book a place")).toBeVisible();
  const days = rohan.getByRole("group", { name: "Days" }).getByRole("button");
  await days.nth(1).click();
  // The list below changes with it.
  await expect(days.nth(1)).toHaveAttribute("aria-pressed", "true");
  // Both courts are taken at seven.
  await expect(rohan.getByRole("button", { name: /Join the waiting list at 7:00 AM/ })).toHaveCount(
    2,
  );
  await inspect(rohan, "phone-club-day");
  await days.nth(3).click();
  // The list below changes with it.
  await expect(days.nth(3)).toHaveAttribute("aria-pressed", "true");
  await rohan.getByRole("button", { name: /^Court 1 free Book at 9:00 AM/ }).click();
  const form = rohan.getByRole("dialog");
  await expect(form.getByText("₹200.00", { exact: true })).toBeVisible();
  await form.getByLabel("Ira Resident").check();
  await form.getByLabel(/^Guests/).fill("Asha\nBina\nChitra");
  await expect(form.getByText("₹500.00", { exact: true })).toBeVisible();
  await form.getByRole("button", { name: "Book" }).click();
  await expect(form.getByText("There is room for 4 people.")).toBeVisible();
  await form.getByLabel(/^Guests/).fill("Asha");
  await expect(form.getByText("There is room for 4 people.")).toHaveCount(0);
  await inspect(rohan, "phone-club-book");
  await form.getByRole("button", { name: "Book" }).click();
  await expect(heading(rohan, "Tennis, Court 1")).toBeVisible();
  await expect(rohan.getByText("Asha, guest")).toBeVisible();
  await inspect(rohan, "phone-club-booking");
  await rohan.getByRole("link", { name: "Bill, ₹300.00 to pay" }).click();
  await expect(heading(rohan, /^Bill \d+$/)).toBeVisible();
  await expect(rohan.getByRole("button", { name: "Record a payment" })).toHaveCount(0);
  await inspect(rohan, "phone-club-bill");
  await rohan.goBack();
  await rohan.getByRole("button", { name: "Cancel this booking" }).click();
  await expect(rohan.getByText("Nothing has to be paid for it.")).toBeVisible();
  await rohan.getByRole("dialog").getByRole("button", { name: "Cancel the booking" }).click();
  await expect(rohan.getByText("The booking was cancelled.")).toBeVisible();

  await rohan.getByRole("link", { name: "Events and classes" }).click();
  await rohan.getByRole("link", { name: "Quiz night" }).click();
  await expect(heading(rohan, "Quiz night")).toBeVisible();
  await inspect(rohan, "phone-club-event");
  await rohan.getByRole("button", { name: /^Book/ }).click();
  await rohan.getByRole("dialog").getByRole("button", { name: "Book" }).click();
  await expect(rohan.getByRole("link", { name: "About Quiz night" })).toBeVisible();

  await rohan.getByRole("link", { name: "Rohan Resident" }).click();
  await expect(heading(rohan, "Your membership")).toBeVisible();
  await expect(rohan.getByRole("button", { name: "Suspend" })).toHaveCount(0);
  await inspect(rohan, "phone-club-membership");

  // The other club is open to everyone, once it has said yes.
  await rohan.goto("/clubs");
  await rohan.getByRole("link", { name: "Lakeview Arts Circle" }).click();
  await expect(heading(rohan, "Lakeview Arts Circle")).toBeVisible();
  await expect(rohan.getByRole("heading", { name: "Friend of the circle" })).toBeVisible();
  await inspect(rohan, "phone-club-plans");
  await rohan.getByRole("button", { name: /^Ask to join/ }).click();
  await inspect(rohan, "phone-club-join");
  await rohan.getByRole("dialog").getByRole("button", { name: "Ask to join" }).click();
  await expect(rohan.getByText("The club has your request and will answer.")).toBeVisible();
  await rohan.getByRole("button", { name: "Take it back" }).click();
  await rohan.getByRole("dialog").getByRole("button", { name: "Take it back" }).click();
  await expect(rohan.getByText("Your request was taken back.")).toBeVisible();

  // The desk reads the card and sees the way to the membership. It does not run the club.
  const desk = await (await browser.newContext()).newPage();
  await signIn(desk, "club.desk@example.com");
  await desk.getByRole("link", { name: clubName }).click();
  await expect(heading(desk, "Reception")).toBeVisible();
  await expect(desk.getByRole("link", { name: "Settings", exact: true })).toHaveCount(0);
  await expect(desk.getByRole("link", { name: "Its accounts" })).toHaveCount(0);
  await desk.getByLabel("Member card").fill(card);
  await desk.keyboard.press("Enter");
  await expect(desk.getByText("Rohan Resident is a member")).toBeVisible();
  await inspect(desk, "club-desk");
  await go(desk, "Book a place");
  await desk.getByLabel("Where").selectOption("Tennis");
  await desk.getByRole("group", { name: "Days" }).getByRole("button").nth(4).click();
  await desk.getByRole("button", { name: /^Court 2 free Book at 10:00 AM/ }).click();
  const forOther = desk.getByRole("dialog");
  await forOther.getByLabel("Who is it for?").fill("Hema");
  await forOther.getByRole("button", { name: /^Hema/ }).click();
  await expect(forOther.getByText("Who comes")).toBeVisible();
  await inspect(desk, "club-desk-book");
  await forOther.getByRole("button", { name: "Book" }).click();
  await expect(heading(desk, "Tennis, Court 2")).toBeVisible();

  // The guard lets the members of every club in.
  const guard = await (await browser.newContext(phone)).newPage();
  await signIn(guard, "guard.back@example.com");
  await expect(guard.getByRole("button", { name: "Menu" })).toBeVisible();
  await guard.goto("/club-cards");
  await guard.getByLabel("Member card").fill("something else");
  await guard.getByRole("button", { name: "Check card" }).click();
  await expect(guard.getByText("This is not a valid member card.")).toBeVisible();
  await guard.getByLabel("Member card").fill(card);
  await guard.getByRole("button", { name: "Check card" }).click();
  await expect(guard.getByText("Rohan Resident is a member")).toBeVisible();
  await inspect(guard, "phone-club-guard");
});

test("a manager runs a club without the society's accounts", async ({ browser }) => {
  const kavya = await (await browser.newContext()).newPage();
  await signIn(kavya, "club.manager@example.com");
  await turnOnTwoStep(kavya);
  await kavya.getByRole("link", { name: "Home" }).click();
  const works = kavya.getByRole("region", { name: "Where you work" });
  await works.getByRole("link", { name: clubName }).click();
  await expect(heading(kavya, "Reception")).toBeVisible();

  await go(kavya, "Members");
  await expect(kavya.getByRole("link", { name: /^Hema/ })).toBeVisible();
  await inspect(kavya, "club-members");
  await kavya.getByLabel("Which members").selectOption("Waiting for an answer");
  await expect(kavya.getByRole("link", { name: /^Hema/ })).toHaveCount(0);
  await kavya.getByRole("link", { name: /^Prem/ }).click();
  await expect(kavya.getByText("Mostly for the pool.")).toBeVisible();
  await inspect(kavya, "club-application");
  await kavya.getByRole("button", { name: "Accept as a member" }).click();
  await kavya.getByRole("dialog").getByRole("button", { name: "Accept as a member" }).click();
  await expect(kavya.getByText(/is a member now and got the first bill/)).toBeVisible();
  await kavya.getByRole("button", { name: "Suspend" }).click();
  await kavya.getByLabel("Reason").fill("Lost the card.");
  await kavya.getByRole("dialog").getByRole("button", { name: "Suspend" }).click();
  await expect(kavya.getByText("It is suspended: Lost the card.")).toBeVisible();
  await kavya.getByRole("button", { name: "Make it active again" }).click();
  await kavya.getByRole("button", { name: "Make it active", exact: true }).click();
  await expect(kavya.getByText("The membership is active again.")).toBeVisible();

  await go(kavya, "Members");
  await kavya.getByRole("button", { name: "Add a member" }).click();
  const add = kavya.getByRole("dialog");
  await add.getByRole("button", { name: "Add member" }).click();
  await expect(add.getByText("Choose a plan.")).toBeVisible();
  await expect(add.getByText("Choose who becomes a member.")).toBeVisible();
  await inspect(kavya, "club-member-new");
  await add.getByRole("button", { name: "Cancel" }).click();

  await go(kavya, "Settings");
  await inspect(kavya, "club-settings");
  await kavya.getByRole("button", { name: "Add a facility" }).click();
  const facility = kavya.getByRole("dialog");
  await facility.getByLabel("Name", { exact: true }).fill("Squash");
  await facility.getByRole("textbox", { name: "Monday" }).fill("6 to 10");
  await facility.getByRole("button", { name: "Add facility" }).click();
  await expect(facility.getByText("Enter a name and a number of people")).toBeVisible();
  await expect(facility.getByText("Enter times such as 6-22")).toBeVisible();
  await inspect(kavya, "club-facility-new");
  await facility.getByRole("textbox", { name: "Monday" }).fill("6-10, 16-21:30");
  await facility.getByLabel("Name 1").fill("Squash court");
  await facility.getByLabel("People 1").fill("2");
  await facility.getByRole("button", { name: "Add facility" }).click();
  await expect(heading(kavya, "Squash")).toBeVisible();
  await expect(kavya.getByText("6:00 AM to 10:00 AM, 4:00 PM to 9:30 PM")).toBeVisible();

  await go(kavya, "Settings");
  await kavya.getByRole("link", { name: "Terrace" }).click();
  await expect(kavya.getByRole("heading", { name: "Mains" })).toBeVisible();
  await inspect(kavya, "club-restaurant");
  // Something is booked at one of the tables, so closing asks once more.
  await kavya.getByRole("button", { name: "Close it for some time" }).click();
  const closing = kavya.getByRole("dialog");
  const local = (days: number) =>
    new Date(Date.now() + days * 86_400_000 + 5.5 * 3_600_000).toISOString().slice(0, 10);
  await closing.getByLabel("From").fill(`${local(1)}T12:00`);
  await closing.getByLabel("Until").fill(`${local(1)}T23:00`);
  await closing.getByLabel("Reason").fill("The kitchen is being repaired");
  await closing.getByRole("button", { name: "Close it" }).click();
  await expect(closing.getByText(/Everyone who booked is told/)).toBeVisible();
  await inspect(kavya, "club-close");
  await closing.getByRole("button", { name: "Cancel", exact: true }).click();

  await go(kavya, "Events and classes");
  await inspect(kavya, "club-events");
  await kavya.getByRole("button", { name: "Plan an event or class" }).click();
  const event = kavya.getByRole("dialog");
  await event.getByLabel("Name", { exact: true }).fill("Chess evening");
  await event.getByLabel("Starts").fill(`${local(5)}T18:00`);
  await event.getByLabel("Ends").fill(`${local(5)}T20:00`);
  await event.getByLabel("Where").selectOption({ label: "Hall (60)" });
  await inspect(kavya, "club-event-new");
  await event.getByRole("button", { name: "Publish" }).click();
  await expect(heading(kavya, "Chess evening")).toBeVisible();
  await expect(kavya.getByText("20 of 20 places free")).toBeVisible();
  await kavya.getByRole("button", { name: "Cancel the event" }).click();
  await kavya.getByLabel("Reason").fill("Not enough boards");
  await kavya.getByRole("button", { name: "Cancel all dates" }).click();
  await expect(kavya.getByText("This was cancelled.")).toBeVisible();

  await go(kavya, "Report");
  await expect(kavya.getByRole("heading", { name: "Memberships today" })).toBeVisible();
  await inspect(kavya, "club-report");

  // The other club does not exist for someone who works in this one.
  const amrita = await (await browser.newContext()).newPage();
  await signIn(amrita, "arts.manager@example.com");
  await turnOnTwoStep(amrita);
  await amrita.getByRole("link", { name: "Clubs" }).click();
  await expect(amrita.getByRole("link", { name: clubName })).toHaveCount(0);
  await amrita.goto(new URL(kavya.url()).pathname);
  await expect(amrita.getByText(/does not exist or you cannot see it/)).toBeVisible();
  await readInHindi(kavya, ["/"], true);
});

test("the restaurant serves, and the club keeps its own books", async ({ browser }) => {
  const wilma = await (await browser.newContext(phone)).newPage();
  await signIn(wilma, "club.waiter@example.com");
  await wilma.getByRole("link", { name: clubName }).click();
  await expect(heading(wilma, "Reception")).toBeVisible();
  await go(wilma, "Restaurant", "Orders");
  await inspect(wilma, "phone-club-orders");
  await wilma.getByRole("button", { name: "Take an order" }).click();
  const order = wilma.getByRole("dialog");
  await order.getByLabel("Table").selectOption("Table 2");
  await order.getByLabel("Who pays").selectOption("Someone else");
  await order.getByLabel("Name (optional)").fill("Mr Guest");
  await order.getByRole("button", { name: "Take the order" }).click();
  await expect(order.getByText("Add something to the order.")).toBeVisible();
  await order.getByRole("button", { name: "One Lake thali more" }).click();
  await order.getByRole("button", { name: "One Lake thali more" }).click();
  await order.getByRole("button", { name: "One Fresh lime soda more" }).click();
  await expect(order.getByText("₹650.00", { exact: true })).toBeVisible();
  await inspect(wilma, "phone-club-order-new");
  await order.getByRole("button", { name: "Take the order" }).click();
  await expect(heading(wilma, "Table 2, Mr Guest")).toBeVisible();
  await wilma.getByRole("button", { name: "Change the order" }).click();
  await order.getByRole("button", { name: "One Fresh lime soda less" }).click();
  await order.getByRole("button", { name: "Save changes" }).click();
  await expect(wilma.getByText("The order was changed.")).toBeVisible();
  await inspect(wilma, "phone-club-order");
  await wilma.getByRole("button", { name: "Make the bill" }).click();
  await wilma.getByRole("dialog").getByRole("button", { name: "Make the bill" }).click();
  await wilma.getByRole("link", { name: /^Bill \d+, ₹560.00 to pay/ }).click();
  await expect(heading(wilma, /^Bill \d+$/)).toBeVisible();
  await wilma.getByRole("button", { name: "Record a payment" }).click();
  await wilma.getByRole("dialog").getByLabel("How").selectOption("UPI");
  await inspect(wilma, "phone-club-pay");
  await wilma.getByRole("dialog").getByRole("button", { name: "Record payment" }).click();
  await expect(wilma.getByText("₹560.00 was paid.")).toBeVisible();
  // The restaurant writes down what came in and what was used.
  await go(wilma, "Stock");
  await inspect(wilma, "phone-club-stock");
  await wilma.getByRole("button", { name: "Add a thing" }).click();
  const thing = wilma.getByRole("dialog");
  await thing.getByLabel("Name").fill("Basmati rice");
  await thing.getByLabel("Counted in").fill("kg");
  await thing.getByRole("button", { name: "Add thing" }).click();
  await wilma.getByRole("button", { name: "Add stock Basmati rice" }).click();
  await thing.getByLabel("Received, in kg").fill("25");
  await thing.getByRole("button", { name: "Add stock" }).click();
  await expect(wilma.getByText("25 kg")).toBeVisible();
  await wilma.getByRole("button", { name: "Take out Basmati rice" }).click();
  await thing.getByLabel("Used, in kg").fill("4.5");
  await thing.getByRole("button", { name: "Take out" }).click();
  await expect(wilma.getByText("20.5 kg")).toBeVisible();
  await inspect(wilma, "phone-club-stock-list");
  await wilma.goBack();
  // She takes payments, and only the accountant undoes them.
  await expect(wilma.getByRole("button", { name: /^Undo/ })).toHaveCount(0);
  const bill = new URL(wilma.url()).pathname;

  const karan = await (await browser.newContext()).newPage();
  await signIn(karan, "club.accountant@example.com");
  await turnOnTwoStep(karan);
  await karan.goto(bill);
  await karan.getByRole("button", { name: /^Undo Receipt/ }).click();
  await karan.getByLabel("Reason").fill("Entered for the wrong table");
  await karan.getByRole("button", { name: "Undo it" }).click();
  await expect(karan.getByRole("button", { name: "Record a payment" })).toBeVisible();
  await expect(karan.getByText(/^Receipt \d+ undone/)).toBeVisible();
  await inspect(karan, "club-bill-undone");
  await go(karan, "Bills");
  await inspect(karan, "club-bills");
  await karan.getByRole("link", { name: "Its accounts" }).click();
  await expect(heading(karan, "Statements")).toBeVisible();
  await expect(karan.getByText(`Accounts of ${clubName}`)).toBeVisible();
  await expect(karan.getByText("Restaurant").first()).toBeVisible();
  await expect(karan.getByText(`${clubName}, part of`)).toBeVisible();
  // There are no dues in the books of a club.
  await expect(karan.getByRole("link", { name: "Dues" })).toHaveCount(0);
  await inspect(karan, "club-accounts");
  await karan.getByRole("link", { name: "Settings" }).click();
  await inspect(karan, "club-book-settings");
});
