import type { Page } from "@playwright/test";

import { expect, inspect, signIn, test } from "./kit";

test.describe.configure({ mode: "serial" });
test.setTimeout(150_000);

const phone = { viewport: { width: 360, height: 740 }, hasTouch: true };
const heading = (page: Page, name: string | RegExp) =>
  expect(page.getByRole("heading", { level: 1, name })).toBeVisible();

async function resident(page: Page, email: string) {
  await signIn(page, email);
  await page.getByRole("button", { name: /^Lakeview Residency/ }).click();
  await heading(page, /^Hello/);
}

async function menu(page: Page, name: string) {
  await page.getByRole("button", { name: "Menu" }).click();
  await page.locator("#menu").getByRole("link", { name, exact: true }).click();
}

const picture = {
  name: "photo.png",
  mimeType: "image/png",
  buffer: Buffer.from(
    "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==",
    "base64",
  ),
};

test("neighbours sell a bicycle to each other", async ({ browser }) => {
  const rohan = await (await browser.newContext(phone)).newPage();
  await resident(rohan, "resident@example.com");
  await menu(rohan, "Buy, sell and services");
  await heading(rohan, "Buy and sell");
  await expect(rohan.getByRole("link", { name: "Study table with a lamp" })).toBeVisible();
  await inspect(rohan, "phone-adverts");
  await rohan.getByLabel("Show", { exact: true }).selectOption("To give away");
  await expect(rohan.getByRole("link", { name: "Study table with a lamp" })).toHaveCount(0);
  await expect(rohan.getByRole("link", { name: "Baby clothes, up to one year" })).toBeVisible();

  await rohan.getByRole("button", { name: "Write an advert" }).click();
  const form = rohan.getByRole("dialog");
  await expect(form.getByText("No medicine, no alcohol and no weapons.")).toBeVisible();
  await form.getByRole("button", { name: "Publish" }).click();
  await expect(form.getByText("This is required.").first()).toBeVisible();
  await form.getByLabel("Title").fill("Blue bicycle");
  await form.getByLabel("Description").fill("Two years old, new tyres.");
  await form.getByLabel("Price in INR (optional)").fill("2500");
  await inspect(rohan, "phone-advert-form");
  await form.getByRole("button", { name: "Publish" }).click();
  await heading(rohan, "Blue bicycle");
  await expect(rohan.getByText("₹2,500.00")).toBeVisible();
  await rohan.getByRole("button", { name: "Add a photo" }).click();
  await form.getByLabel("File").setInputFiles(picture);
  await form.getByRole("button", { name: "Add a photo" }).click();
  await expect(rohan.getByText("The photo was added.")).toBeVisible();
  await expect(rohan.getByRole("img", { name: "Photo 1" })).toBeVisible({ timeout: 20_000 });
  await inspect(rohan, "phone-advert-own");
  const address = rohan.url();

  const hema = await (await browser.newContext(phone)).newPage();
  await resident(hema, "host@example.com");
  await hema.goto(address);
  await heading(hema, "Blue bicycle");
  await inspect(hema, "phone-advert");
  await hema.getByRole("button", { name: /^Write to Rohan/ }).click();
  await hema.getByLabel("Your message").fill("Can I look at it this evening?");
  await hema.getByRole("dialog").getByRole("button", { name: "Send" }).click();
  await heading(hema, /^Rohan/);
  await expect(hema.getByText("Can I look at it this evening?")).toBeVisible();

  await rohan.reload();
  await rohan.getByRole("link", { name: /^Hema/ }).click();
  await heading(rohan, /^Hema/);
  const talk = rohan.url();
  await rohan.getByLabel("Your message").fill("Yes, at six, at the gate of block A.");
  await rohan.getByRole("button", { name: "Send" }).click();
  await expect(rohan.getByRole("listitem").getByText("Yes, at six")).toBeVisible();
  await expect(rohan.getByLabel("Your message")).toHaveValue("");
  await inspect(rohan, "phone-advert-talk");
  await rohan.getByRole("button", { name: "Stop the conversation" }).click();
  await rohan.getByRole("dialog").getByRole("button", { name: "Stop the conversation" }).click();
  await expect(rohan.getByText("Nobody can write in it any more.")).toBeVisible();

  // Hema reports it, and the office decides.
  await hema.goto(address);
  await hema.getByRole("button", { name: "Report it to the office" }).click();
  await hema.getByLabel("Reason").selectOption("Something else");
  await hema.getByRole("dialog").getByRole("button", { name: "Report it" }).click();
  await expect(hema.getByText("Write what is wrong.")).toBeVisible();
  await hema.getByLabel("In your words (optional)").fill("This bicycle is mine.");
  await inspect(hema, "phone-advert-report");
  await hema.getByRole("dialog").getByRole("button", { name: "Report it" }).click();
  await heading(hema, "Buy and sell");
  // And they show the conversation to it.
  await hema.goto(talk);
  await hema.getByRole("button", { name: "Report it to the office" }).click();
  await hema.getByLabel("Reason").selectOption("Someone may be cheating");
  await inspect(hema, "phone-talk-report");
  await hema.getByRole("dialog").getByRole("button", { name: "Report it" }).click();
  await expect(hema.getByText("You showed this conversation to the office.")).toBeVisible();

  // Rohan blocks Hema, and nothing of theirs shows any more.
  await rohan.goto("/adverts");
  await rohan.getByRole("link", { name: "Baby clothes, up to one year" }).click();
  await rohan.getByRole("button", { name: "Block Hema Host" }).click();
  await inspect(rohan, "phone-block");
  await rohan.getByRole("dialog").getByRole("button", { name: "Block" }).click();
  await heading(rohan, "Buy and sell");
  await expect(rohan.getByRole("link", { name: "Blue bicycle" })).toBeVisible();
  await expect(rohan.getByRole("link", { name: "Baby clothes, up to one year" })).toHaveCount(0);
  await rohan.goto(talk);
  await expect(rohan.getByText("You blocked Hema Host.")).toBeVisible();
  await rohan.getByRole("link", { name: "house rules" }).click();
  await heading(rohan, "House rules");
  await expect(rohan.getByText("Stay polite.")).toBeVisible();
  await inspect(rohan, "phone-house-rules");
  await rohan.getByRole("button", { name: "Unblock Hema Host" }).click();
  await rohan.getByRole("dialog").getByRole("button", { name: "Unblock" }).click();
  await expect(rohan.getByText("Hema Host is no longer blocked.")).toBeVisible();
  await rohan.context().close();
  await hema.context().close();
});

test("the office reads a conversation that somebody showed to it", async ({ page }) => {
  await signIn(page, "secretary@example.com");
  await page.getByRole("link", { name: "1 message was reported" }).click();
  await heading(page, "Reported messages");
  await inspect(page, "posts-reported");
  await page.getByRole("link", { name: "Conversation about: Blue bicycle" }).click();
  await heading(page, "Blue bicycle");
  await expect(page.getByText("Yes, at six, at the gate of block A.")).toBeVisible();
  await inspect(page, "post-reported");
  await page.getByRole("button", { name: "Nothing is wrong" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Nothing is wrong" }).click();
  await expect(page.getByText("It stays, and the report is settled.")).toBeVisible();
  await page.goto("/reported-posts");
  await expect(page.getByText("Nothing waits for you.")).toBeVisible();
  await page.getByRole("button", { name: "Show what was decided" }).click();
  await expect(page.getByText("Nothing was wrong")).toBeVisible();
});

test("the office removes an advert and recommends a plumber", async ({ page }) => {
  await signIn(page, "secretary@example.com");
  await page.getByRole("link", { name: "1 advert was reported" }).click();
  await heading(page, "Reported adverts");
  await expect(page.getByText("Reported by 1 home")).toBeVisible();
  await inspect(page, "adverts-reported");
  await page.getByRole("link", { name: "Blue bicycle" }).click();
  await expect(page.getByText("This bicycle is mine.")).toBeVisible();
  // What the two wrote to each other is not for the office.
  await expect(page.getByText("Who wrote to you")).toHaveCount(0);
  await inspect(page, "advert-office");
  await page.getByRole("button", { name: "Remove the advert" }).click();
  await page.getByLabel("Reason").fill("It belongs to somebody else.");
  await page.getByRole("dialog").getByRole("button", { name: "Remove the advert" }).click();
  await expect(page.getByText("The advert was removed.")).toBeVisible();
  await expect(page.getByText("Removed by the office")).toBeVisible();

  const tabs = page.getByRole("navigation", { name: "Buy, sell and services" });
  await tabs.getByRole("link", { name: "Local services" }).click();
  await heading(page, "Local services");
  await expect(page.getByRole("link", { name: /^Maths lessons/ })).toBeVisible();
  await page.getByRole("button", { name: "Recommend a service" }).click();
  const form = page.getByRole("dialog");
  await form.getByLabel("Title").fill("Plumber: Ravi and Sons");
  await form
    .getByLabel("Description")
    .fill("They repaired the pump room, and come on Sundays too.");
  await form.getByLabel("Price in INR (optional)").fill("300");
  await form.getByLabel("The price is").selectOption("for a visit");
  await form.getByRole("button", { name: "Publish" }).click();
  await expect(
    form.getByText("Enter the number under which people reach this service."),
  ).toBeVisible();
  await form.getByLabel("Phone").fill("98450 11111");
  await form.getByRole("button", { name: "Publish" }).click();
  await heading(page, "Plumber: Ravi and Sons");
  await expect(page.getByRole("link", { name: "98450 11111" })).toHaveAttribute(
    "href",
    "tel:9845011111",
  );
  await tabs.getByRole("link", { name: "Local services" }).click();
  await expect(page.getByText("Recommended by the office", { exact: false })).toBeVisible();
  await inspect(page, "services");

  await tabs.getByRole("link", { name: "Reported adverts" }).click();
  await page.getByRole("button", { name: "Change the rules" }).click();
  await page.getByLabel("Words that nobody may write (optional)").fill("Firecrackers");
  await inspect(page, "adverts-rules");
  await page.getByRole("dialog").getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByText("The rules were saved.")).toBeVisible();
  await expect(
    page.getByText("Not allowed besides common swear words: Firecrackers"),
  ).toBeVisible();
  await page.getByRole("button", { name: "Show removed adverts" }).click();
  await expect(page.getByRole("link", { name: "Blue bicycle" })).toBeVisible();
});

test("a home enters a pet and rates its cook", async ({ browser }) => {
  const page = await (await browser.newContext(phone)).newPage();
  await resident(page, "resident@example.com");
  await menu(page, "Pets");
  await heading(page, "Pets");
  await expect(page.getByText("Simba")).toBeVisible();
  await page.getByRole("button", { name: "Add a pet" }).click();
  const form = page.getByRole("dialog");
  await form.getByLabel("Name").fill("Mia");
  await form.getByLabel("Kind").selectOption("Cat");
  await form.getByLabel("Last vaccination (optional)").fill("2020-01-01");
  await form.getByLabel("Next vaccination (optional)").fill("2021-01-01");
  await inspect(page, "phone-pet-form");
  await form.getByRole("button", { name: "Add a pet" }).click();
  await expect(page.getByText("Mia was added.")).toBeVisible();
  await expect(page.getByText(/^Vaccination was due on/)).toBeVisible();
  await page.getByRole("button", { name: "Add a photo Mia" }).click();
  await form.getByLabel("File").setInputFiles(picture);
  await form.getByRole("button", { name: "Add a photo" }).click();
  await expect(page.getByRole("button", { name: "Another photo Mia" })).toBeVisible();
  await inspect(page, "phone-pets");
  await page.getByRole("button", { name: "Edit Mia" }).click();
  await form.getByLabel("Show it to neighbours").check();
  await form.getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByText("Neighbours see it")).toBeVisible();
  await page.getByRole("button", { name: "Remove Mia" }).click();
  await form.getByRole("button", { name: "Remove" }).click();
  await expect(page.getByText("Mia was removed.")).toBeVisible();

  await menu(page, "Household help");
  await page.getByRole("link", { name: "Find someone" }).click();
  await heading(page, "Find someone");
  await expect(page.getByText("Has time: Weekday mornings")).toBeVisible();
  await expect(page.getByText("Not enough ratings yet")).toBeVisible();
  await page.getByRole("button", { name: /^Rate Lakshmi for/ }).click();
  await form.getByRole("button", { name: "Save" }).click();
  await expect(form.getByRole("alert")).toHaveText("Choose from one to five stars.");
  await form.getByLabel("4 of 5 stars").check({ force: true });
  await inspect(page, "phone-rate");
  await form.getByRole("button", { name: "Save" }).click();
  await expect(page.getByText("Your rating was saved.")).toBeVisible();
  await expect(page.getByRole("button", { name: /gave Lakshmi 4 of 5 stars/ })).toBeVisible();
  await inspect(page, "phone-find-help");
  await page.context().close();
});

test("a guard asks a helper whether homes may find them", async ({ browser }) => {
  const page = await (await browser.newContext(phone)).newPage();
  const start = page.getByRole("heading", { name: "Start your shift" });
  await signIn(page, "guard.back@example.com");
  await expect(start).toBeVisible();
  // Before the shift nobody is shown to them.
  await page.goto("/find-help");
  await expect(page.getByText("Start your shift first.")).toBeVisible();
  await page.goto("/");
  await page.getByRole("button", { name: "Back gate" }).click();
  await heading(page, "Back gate");
  await menu(page, "Household help");
  await heading(page, "Find someone");
  await page.getByRole("button", { name: "Ask again Lakshmi" }).click();
  const form = page.getByRole("dialog");
  await form.getByLabel("When they have time (optional)").fill("Every evening");
  await inspect(page, "phone-helper-agrees");
  await form.getByRole("button", { name: "Yes, they agree" }).click();
  await expect(page.getByText("Homes can find Lakshmi now.")).toBeVisible();
  await expect(page.getByText("Has time: Every evening")).toBeVisible();
  await page.getByRole("button", { name: "No longer show Lakshmi" }).click();
  await form.getByRole("button", { name: "No longer show" }).click();
  await expect(page.getByText("Not shown to others")).toBeVisible();
  await inspect(page, "phone-find-help-guard");
  // The other tests start with nobody on shift.
  await menu(page, "Gate");
  await page.getByRole("button", { name: "End shift" }).click();
  await form.getByRole("button", { name: "End shift" }).click();
  await expect(start).toBeVisible();
  await page.context().close();
});

test("a neighbour orders from a small shop, and opens one", async ({ browser }) => {
  const rohan = await (await browser.newContext(phone)).newPage();
  await resident(rohan, "resident@example.com");
  await menu(rohan, "Buy, sell and services");
  const tabs = rohan.getByRole("navigation", { name: "Buy, sell and services" });
  await tabs.getByRole("link", { name: "Small shops" }).click();
  await heading(rohan, "Small shops");
  await inspect(rohan, "phone-shops");
  await rohan.getByRole("link", { name: "Hema's kitchen" }).click();
  await heading(rohan, "Hema's kitchen");
  await expect(rohan.getByText("₹180.00 for 1 jar")).toBeVisible();
  await inspect(rohan, "phone-shop");
  await rohan.getByRole("button", { name: "Order something" }).click();
  const form = rohan.getByRole("dialog");
  await form.getByRole("button", { name: "Send the order" }).click();
  await expect(form.getByText("Choose something to order.")).toBeVisible();
  await form.getByLabel("Mango pickle").fill("2");
  await form.getByLabel("Coconut laddu").fill("1");
  await expect(form.getByText("Together ₹480.00")).toBeVisible();
  await form.getByLabel("Note to the shop (optional)").fill("Less chilli, please.");
  await inspect(rohan, "phone-shop-order-form");
  await form.getByRole("button", { name: "Send the order" }).click();
  await heading(rohan, /^Order \d+$/);
  await expect(rohan.getByText("Waits for the shop")).toBeVisible();
  await inspect(rohan, "phone-shop-order");
  const order = new URL(rohan.url()).pathname;

  const hema = await (await browser.newContext(phone)).newPage();
  await resident(hema, "host@example.com").catch(() => heading(hema, /^Hello/));
  await hema.goto("/shop-orders?list=shop");
  await hema.getByRole("link", { name: /Mango pickle/ }).click();
  await expect(hema.getByText("Less chilli, please.")).toBeVisible();
  const answer = hema.getByRole("dialog");
  for (const [step, said] of [
    ["Accept the order", "The order was accepted."],
    ["It is ready", "The buyer knows that it is ready."],
    ["It is finished", "The order is finished."],
  ] as const) {
    await hema.getByRole("button", { name: step }).click();
    await answer.getByRole("button", { name: step }).click();
    await expect(hema.getByText(said)).toBeVisible();
  }
  await inspect(hema, "phone-shop-order-sold");
  await hema.goto("/shop-orders?list=shop");
  await expect(hema.getByText("Finished", { exact: true })).toBeVisible();
  await inspect(hema, "phone-shop-orders");
  await rohan.reload();
  await expect(rohan.getByText("Finished", { exact: true })).toBeVisible();

  await rohan.goto("/shops");
  await rohan.getByRole("button", { name: "Open your shop" }).click();
  await form.getByLabel("Name of the shop").fill("Rohan's lamps");
  await form.getByLabel("What you make or sell").fill("Paper lamps, made by hand.");
  await inspect(rohan, "phone-shop-form");
  await form.getByRole("button", { name: "Open the shop" }).click();
  await heading(rohan, "Rohan's lamps");
  await rohan.getByRole("button", { name: "Add something" }).click();
  await form.getByLabel("What it is").fill("Round lamp");
  await form.getByLabel("The price is for").fill("1 lamp");
  await form.getByRole("button", { name: "Add", exact: true }).click();
  await expect(form.getByText("Enter a price, such as 120.")).toBeVisible();
  await form.getByLabel("Price in INR").fill("450");
  await inspect(rohan, "phone-shop-item");
  await form.getByRole("button", { name: "Add", exact: true }).click();
  await expect(rohan.getByText("₹450.00 for 1 lamp")).toBeVisible();
  await rohan.getByRole("button", { name: /^Add a photo/ }).click();
  await form.getByLabel("File").setInputFiles(picture);
  await form.getByRole("button", { name: "Add a photo" }).click();
  await expect(rohan.getByRole("img", { name: "Round lamp" })).toBeVisible({ timeout: 20_000 });
  await inspect(rohan, "phone-shop-own");
  const shop = new URL(rohan.url()).pathname;

  // Somebody reports it, and the office removes it.
  await hema.goto(shop);
  await hema.getByRole("button", { name: "Report it to the office" }).click();
  await hema.getByLabel("Reason").selectOption("Someone may be cheating");
  await answer.getByRole("button", { name: "Report it" }).click();
  await expect(hema.getByText("The office was told.")).toBeVisible();

  const sara = await (await browser.newContext()).newPage();
  await signIn(sara, "secretary@example.com");
  await heading(sara, /^Hello/);
  // An order is between the two of them.
  await sara.goto(order);
  await expect(sara.getByText(/does not exist or you cannot see it/)).toBeVisible();
  await sara.goto("/reported-adverts");
  const reported = sara.getByRole("region", { name: "Small shops that were reported or removed" });
  await expect(reported.getByText("Reported by 1 person")).toBeVisible();
  await reported.getByRole("link", { name: "Rohan's lamps" }).click();
  await heading(sara, "Rohan's lamps");
  await inspect(sara, "shop-reported");
  await sara.getByRole("button", { name: "Remove the shop" }).click();
  await sara.getByLabel("Reason").fill("It is not his own work.");
  await sara.getByRole("dialog").getByRole("button", { name: "Remove the shop" }).click();
  await expect(sara.getByText("The shop was removed.")).toBeVisible();
  await rohan.reload();
  await expect(rohan.getByText("Removed by the office")).toBeVisible();
  await expect(rohan.getByText("It is not his own work.")).toBeVisible();
});
