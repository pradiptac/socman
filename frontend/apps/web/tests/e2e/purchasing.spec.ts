import type { Browser, Page } from "@playwright/test";

import { expect, inspect, signIn, test, turnOnTwoStep } from "./kit";
import { readInHindi } from "./hindi";

test.setTimeout(420_000);

const phone = { viewport: { width: 360, height: 740 }, hasTouch: true };
const heading = (page: Page, name: string | RegExp) =>
  page.getByRole("heading", { level: 1, name });
const screens = (page: Page) => page.getByRole("navigation", { name: "Purchasing" });
const go = async (page: Page, tab: string, title = tab) => {
  await screens(page).getByRole("link", { name: tab, exact: true }).click();
  await expect(heading(page, title)).toBeVisible();
};
const dayFromNow = (days: number) =>
  new Date(Date.now() + days * 86_400_000).toLocaleDateString("en-CA", {
    timeZone: "Asia/Kolkata",
  });

/** Opens a dialog with a button and gives it back. */
async function press(page: Page, button: string | RegExp) {
  await page.getByRole("button", { name: button, exact: true }).click();
  return page.getByRole("dialog");
}

async function confirm(page: Page, button: string, words: string | RegExp) {
  await page.getByRole("dialog").getByRole("button", { name: button, exact: true }).click();
  await expect(page.getByText(words)).toBeVisible();
}

async function vendor(browser: Browser, email: string, name: string) {
  const page = await (await browser.newContext(phone)).newPage();
  await signIn(page, email);
  await expect(heading(page, name)).toBeVisible();
  return page;
}

async function office(browser: Browser, email: string) {
  const page = await (await browser.newContext()).newPage();
  await signIn(page, email);
  return page;
}

test("a pump is asked for, compared, ordered, delivered and paid", async ({ browser }) => {
  // Two vendors send a price. Neither sees that of the other.
  const pumps = await vendor(browser, "pumps@example.com", "Kaveri Pumps");
  await inspect(pumps, "phone-vendor");
  await pumps.getByRole("link", { name: "New pump for the basement" }).click();
  await expect(heading(pumps, "New pump for the basement")).toBeVisible();
  await inspect(pumps, "phone-vendor-quotation");
  let form = await press(pumps, /^(Send|Change) (your|the) price$/);
  await form.getByLabel(/^Water pump/).fill("41000");
  await form.getByLabel(/^Fitting and testing/).fill("4000");
  await form.getByLabel("Days to deliver (optional)").fill("5");
  await inspect(pumps, "phone-vendor-price");
  await confirm(pumps, "Send price", "Your price was sent.");

  const hardware = await vendor(browser, "hardware@example.com", "City Hardware");
  await hardware.getByRole("link", { name: "New pump for the basement" }).click();
  await expect(heading(hardware, "New pump for the basement")).toBeVisible();
  await expect(hardware.getByText("Kaveri")).toHaveCount(0);
  form = await press(hardware, /^(Send|Change) (your|the) price$/);
  await form.getByLabel(/^Water pump/).fill("48000");
  await form.getByLabel(/^Fitting and testing/).fill("5000");
  await confirm(hardware, "Send price", "Your price was sent.");

  // Purchasing looks at them after closing, and has to explain why there are only two.
  const manoj = await office(browser, "purchasing@example.com");
  await turnOnTwoStep(manoj);
  await manoj.goto("/purchasing/requests");
  await expect(heading(manoj, "Requests")).toBeVisible();
  await expect(manoj.getByRole("link", { name: "New pump for the basement" })).toBeVisible();
  await inspect(manoj, "purchasing-requests");
  await manoj.getByRole("link", { name: "New pump for the basement" }).click();
  await expect(heading(manoj, "New pump for the basement")).toBeVisible();
  await expect(manoj.getByText("45,000")).toHaveCount(0);
  await inspect(manoj, "purchasing-request-open");
  await press(manoj, "Close now");
  await confirm(manoj, "Close now", "Closed. Compare the prices below.");
  const comparison = manoj.getByRole("region", { name: "Comparison of prices" });
  await expect(comparison.getByText("₹45,000.00")).toBeVisible();
  await expect(comparison.getByText("₹53,000.00")).toBeVisible();
  await inspect(manoj, "purchasing-comparison");
  form = await press(manoj, "Make the order");
  await expect(form.getByLabel("Why fewer than 3 prices?")).toBeVisible();
  await form.getByLabel("Deliver by").fill(dayFromNow(10));
  await inspect(manoj, "purchasing-make-order");
  await form.getByRole("button", { name: "Send for approval" }).click();
  await expect(form.getByText(/needs 3 quotations, and there are 2/)).toBeVisible();
  await form.getByLabel("Why fewer than 3 prices?").fill("Nobody else here repairs this make.");
  await form.getByRole("button", { name: "Send for approval" }).click();
  await expect(manoj.getByText("Things ordered")).toBeVisible();
  const order = manoj.url();
  // Whoever made it does not approve it.
  await expect(manoj.getByRole("button", { name: "Approve", exact: true })).toHaveCount(0);

  // Above the first limit, the treasurer and then the president.
  const treasurer = await office(browser, "joint.treasurer@example.com");
  await turnOnTwoStep(treasurer);
  await treasurer.goto("/approvals");
  await expect(heading(treasurer, /approval/i)).toBeVisible();
  await expect(treasurer.getByText("New pump for the basement")).toBeVisible();
  await inspect(treasurer, "approvals-purchasing");
  await treasurer.goto(order);
  await expect(heading(treasurer, "New pump for the basement")).toBeVisible();
  await inspect(treasurer, "purchasing-order");
  await press(treasurer, "Approve");
  await confirm(treasurer, "Approve", "You approved the order.");
  await expect(treasurer.getByRole("button", { name: "Approve", exact: true })).toHaveCount(0);

  const president = await office(browser, "vice.president@example.com");
  await expect(president.getByRole("link", { name: "Purchasing" })).toBeVisible();
  await president.goto(order);
  await expect(heading(president, "New pump for the basement")).toBeVisible();
  await press(president, "Approve");
  await confirm(president, "Approve", "You approved the order.");

  // Now the vendor sees it, agrees, and sends the bill with its file.
  await pumps.goto("/vendor");
  await expect(heading(pumps, "Kaveri Pumps")).toBeVisible();
  const orders = pumps
    .getByRole("region", { name: "Orders for you" })
    .or(pumps.locator("section", { hasText: "Orders for you" }));
  await orders.getByRole("link", { name: /New pump for the basement/ }).click();
  await expect(pumps.getByText("Things to deliver")).toBeVisible();
  await inspect(pumps, "phone-vendor-order");
  await press(pumps, "Agree to this order");
  await confirm(pumps, "Agree", "Thank you. They know that you will deliver.");
  const link = pumps.url();
  // The other vendor finds nothing there.
  await hardware.goto(link);
  await expect(hardware.getByText(/not found|does not exist|no longer/i).first()).toBeVisible();

  await manoj.reload();
  await press(manoj, "Something arrived");
  await expect(manoj.getByRole("dialog").getByLabel("Water pump, 5 HP")).toHaveValue("1");
  await inspect(manoj, "purchasing-delivery");
  await confirm(manoj, "Save delivery", /delivery was saved|was recorded/i);

  await pumps.goto("/vendor");
  form = await press(pumps, "Send a bill");
  await form.getByLabel("For which order or contract?").selectOption({ index: 1 });
  await form.getByLabel("Number on the bill").fill("KP-2207");
  await form.getByLabel("Amount in INR, with taxes").fill("45000");
  await form.getByLabel("Pay by").fill(dayFromNow(14));
  await form.getByLabel("What it is for").fill("Pump with fitting");
  await inspect(pumps, "phone-vendor-bill");
  await form.getByRole("button", { name: "Next, add the file" }).click();
  await expect(form.getByRole("heading", { name: "Add the bill" })).toBeVisible();
  const picture = await pumps.screenshot({ type: "png" });
  const file = [{ name: "bill.png", mimeType: "image/png", buffer: picture }];
  await form.getByLabel("File").setInputFiles(file);
  await confirm(pumps, "Add file", "The bill was sent with its file.");

  await go(treasurer, "Bills of vendors");
  await inspect(treasurer, "purchasing-bills");
  await treasurer.getByRole("link", { name: /KP-2207/ }).click();
  await expect(heading(treasurer, "Bill KP-2207")).toBeVisible();
  await press(treasurer, "Approve");
  await confirm(treasurer, "Approve", "You approved the bill.");
  // The vendor enters a bank account. Nothing goes there before someone has compared it.
  await pumps.goto("/vendor");
  form = await press(pumps, /^(Add|Change) (the )?bank details$/);
  await form.getByLabel("Name on the account").fill("Kaveri Pumps");
  await form.getByLabel("Bank", { exact: true }).fill("Canara Bank");
  await form.getByLabel("Bank code").fill("CNRB0001234");
  await form.getByLabel("Account number", { exact: true }).fill("1234 5678 9012");
  await form.getByLabel("Account number again").fill("123456789012");
  await form.getByRole("button", { name: "Next, add the proof" }).click();
  await form.getByLabel("File").setInputFiles(file);
  await form.getByRole("button", { name: "Add file" }).click();
  await expect(pumps.getByText(/ending in 9012/)).toBeVisible();
  await inspect(pumps, "phone-vendor-bank");
  await go(treasurer, "Vendors");
  await treasurer.getByRole("link", { name: "Kaveri Pumps" }).click();
  await expect(heading(treasurer, "Kaveri Pumps")).toBeVisible();
  await inspect(treasurer, "purchasing-vendor");
  form = await press(treasurer, "Approve these details");
  await form.getByLabel("Account number").fill("123456789013");
  await form.getByRole("button", { name: "Approve" }).click();
  await expect(form.getByText(/^This is not the number that was entered/)).toBeVisible();
  await form.getByLabel("Account number").fill("123456789012");
  await confirm(treasurer, "Approve", "From now on, the vendor is paid to this account.");

  await go(treasurer, "Bills of vendors");
  await treasurer.getByRole("link", { name: /KP-2207/ }).click();
  form = await press(treasurer, "Record a payment");
  await expect(form.getByText(/^Approved account: Kaveri Pumps/)).toBeVisible();
  await form.getByLabel("From").selectOption({ index: 2 });
  await inspect(treasurer, "purchasing-payment");
  await confirm(treasurer, "Save payment", "The payment was saved. The vendor was told.");
  await inspect(treasurer, "purchasing-bill");

  // The other screens of purchasing.
  await go(manoj, "Vendors");
  await expect(manoj.getByRole("link", { name: "Bright Paints" })).toBeVisible();
  await inspect(manoj, "purchasing-vendors");
  await press(manoj, "Add a vendor");
  await inspect(manoj, "purchasing-vendor-form");
  await manoj.keyboard.press("Escape");
  await go(manoj, "Contracts");
  await inspect(manoj, "purchasing-contracts");
  await manoj.getByRole("link", { name: "Pest control for all buildings" }).click();
  await expect(heading(manoj, "Pest control for all buildings")).toBeVisible();
  await inspect(manoj, "purchasing-contract");
  await press(manoj, "Renew");
  await inspect(manoj, "purchasing-contract-renew");
  await manoj.keyboard.press("Escape");
  await go(manoj, "Orders");
  await expect(manoj.getByText("Valves for the water tank")).toBeVisible();
  await inspect(manoj, "purchasing-orders");
  await go(manoj, "Settings", "Purchasing settings");
  await inspect(manoj, "purchasing-settings");

  await treasurer.goto("/budget");
  await expect(heading(treasurer, "Budget")).toBeVisible();
  await inspect(treasurer, "budget");
  await press(treasurer, "Change the budget");
  await inspect(treasurer, "budget-form");

  // Of the pay, the treasurer sees what it comes to, and not what each person gets.
  await treasurer.goto("/staff/people");
  await treasurer.getByRole("link", { name: "Pay", exact: true }).click();
  await expect(heading(treasurer, "Pay")).toBeVisible();
  await treasurer
    .getByRole("row", { name: /Approved/ })
    .getByRole("link")
    .click();
  await expect(heading(treasurer, /^Pay for/)).toBeVisible();
  await expect(treasurer.getByText(/^You see only the sums/)).toBeVisible();
  await expect(treasurer.getByText("Ganesh")).toHaveCount(0);
  await inspect(treasurer, "staff-pay-sums");

  await expect(treasurer.getByRole("region", { name: "In the accounts" })).toBeVisible();

  await readInHindi(pumps, ["/"], true);
  await readInHindi(manoj, ["/"], true);
});

test("someone asks for something and follows it on the phone", async ({ browser }) => {
  const page = await (await browser.newContext(phone)).newPage();
  await signIn(page, "vice.president@example.com");
  await expect(page.getByRole("button", { name: "Menu" })).toBeVisible();
  await page.goto("/purchasing/requests");
  await expect(heading(page, "Requests")).toBeVisible();
  await inspect(page, "phone-purchasing-requests");
  await go(page, "Orders");
  await page.getByRole("link", { name: "Valves for the water tank" }).click();
  await expect(heading(page, "Valves for the water tank")).toBeVisible();
  await inspect(page, "phone-purchasing-order");
  await press(page, "Do not approve");
  await page.getByRole("dialog").getByLabel("Reason").fill("The plumber can still repair them.");
  await confirm(
    page,
    "Do not approve",
    "The order was not approved. Purchasing can make another one.",
  );
});
