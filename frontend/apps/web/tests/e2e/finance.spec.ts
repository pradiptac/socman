import type { Browser, BrowserContextOptions, Page } from "@playwright/test";

import { expect, inspect, signIn, test, turnOnTwoStep } from "./kit";
import { readInHindi } from "./hindi";

test.describe.configure({ mode: "serial" });
test.setTimeout(120_000);

const timeZone = "Asia/Kolkata";
const phone = { viewport: { width: 360, height: 740 }, hasTouch: true };

async function as(browser: Browser, email: string, options?: BrowserContextOptions) {
  const page = await (await browser.newContext({ timezoneId: timeZone, ...options })).newPage();
  await signIn(page, email);
  await expect(page.getByRole("heading", { name: /^Hello/ })).toBeVisible();
  return page;
}

const heading = (page: Page, name: string | RegExp) =>
  expect(page.getByRole("heading", { level: 1, name })).toBeVisible();

/** Opens one of the screens of the accounts by the tabs above them. */
async function tab(page: Page, name: string) {
  await page.getByRole("navigation", { name: "Accounts" }).getByRole("link", { name }).click();
  await heading(page, name === "Settings" ? "Settings of the accounts" : name);
}

/** The date at the society, which is ahead of the clock of a test server for a part of each day. */
const today = () => new Date().toLocaleDateString("en-CA", { timeZone });

// The office works through all of it in one go, so that two-step verification is set up once.
let accountant: Page;
let treasurer: Page;

test("an owner sees what to pay, a bill and a receipt", async ({ browser }) => {
  const owner = await as(browser, "owner@example.com", phone);
  await expect(owner.getByText(/ to pay for your unit, of which .* is late/)).toBeVisible();
  await owner.getByRole("link", { name: / to pay$/ }).click();
  await heading(owner, "Your bills");
  await expect(owner.getByText("City Bank, account 0000 0000 4321")).toBeVisible();
  await expect(owner.getByRole("link", { name: /^Bill \d+, / })).toHaveCount(4);
  await inspect(owner, "phone-my-bills");

  const partly = owner.getByRole("row").filter({ hasText: "₹1,636.00" });
  await partly.getByRole("link").click();
  await heading(owner, /^Bill \d+$/);
  await expect(owner.getByText("Lakeview Residency Owners Association").first()).toBeVisible();
  await expect(owner.getByRole("row", { name: "Maintenance (888 sq ft) ₹2,886.00" })).toBeVisible();
  await expect(owner.getByRole("row", { name: "Left to pay ₹1,636.00" })).toBeVisible();
  await expect(owner.getByRole("button", { name: "Cancel this bill" })).toHaveCount(0);
  await inspect(owner, "phone-bill");

  await owner.getByRole("link", { name: /^Receipt/ }).click();
  await heading(owner, /^Receipt \d+$/);
  await expect(owner.getByText("Oscar Owner")).toBeVisible();
  await expect(owner.getByText("In the books")).toHaveCount(0);
  await inspect(owner, "phone-receipt");

  // The accounts of the society stay closed to them.
  await owner.goto("/statements");
  await expect(owner.getByText(/not allowed|cannot|permission/i).first()).toBeVisible();
  await owner.context().close();
});

test("a tenant learns that bills go to the owner", async ({ browser }) => {
  const page = await (await browser.newContext()).newPage();
  await signIn(page, "resident@example.com");
  await page.getByRole("button", { name: /^Lakeview Residency/ }).click();
  await heading(page, /^Hello/);
  await page.goto("/my-bills");
  await expect(page.getByText("Bills go to the owners of a unit.")).toBeVisible();
  await inspect(page, "my-bills-tenant");
  await page.context().close();
});

test("the office records a payment", async ({ browser }) => {
  accountant = await as(browser, "accountant@example.com");
  await turnOnTwoStep(accountant);
  await accountant.getByRole("link", { name: "Accounts" }).click();
  await heading(accountant, "Dues");
  await expect(accountant.getByRole("link", { name: "A-201" })).toBeVisible();
  await inspect(accountant, "dues");
  await accountant.getByLabel("Only those that are late").check();
  await expect(accountant.getByRole("link", { name: "B-201" })).toHaveCount(0);

  await accountant.getByRole("button", { name: "Record a payment", exact: true }).click();
  const form = accountant.getByRole("dialog");
  await form.getByRole("button", { name: "Record payment" }).click();
  await expect(form.getByText("Enter more than zero.")).toBeVisible();
  await expect(form.getByLabel("Paid by")).toBeFocused(); // It moves there a moment later.
  await form.getByLabel("Unit").fill("a-20");
  await form.getByRole("button", { name: /^A-201/ }).click();
  await form.getByLabel("Paid by").fill("Sara Secretary");
  await form.getByLabel("Amount in INR").fill("7,000");
  await form.getByLabel("How", { exact: true }).selectOption("Cheque");
  await form.getByLabel("Arrived in").selectOption("City Bank");
  await form.getByRole("button", { name: "Record payment" }).click();
  await expect(form.getByText("Enter the number of the cheque.")).toBeVisible();
  await form.getByLabel("Cheque number").fill("770012");
  await expect(form.getByLabel("Settles first")).toBeVisible();
  await inspect(accountant, "record-payment");
  await form.getByRole("button", { name: "Record payment" }).click();
  await expect(
    accountant.getByText("₹7,000.00 from Sara Secretary was recorded for A-201."),
  ).toBeVisible();

  // It settled the oldest bill, and the rest went to the next one.
  await accountant.getByRole("link", { name: "A-201" }).click();
  await heading(accountant, "Dues of A-201");
  await expect(accountant.getByRole("row").filter({ hasText: "₹6,420.00" })).toContainText("Paid");
  await expect(accountant.getByRole("row").filter({ hasText: "₹2,556.00" })).toHaveCount(1);
  await inspect(accountant, "unit-dues");
  await accountant.getByRole("link", { name: /^Receipt/ }).click();
  await heading(accountant, /^Receipt/);
  await expect(accountant.getByText(/Anita Accountant recorded it in “City Bank”/)).toBeVisible();
  await inspect(accountant, "receipt");
  await accountant.emulateMedia({ media: "print" });
  await expect(accountant.getByRole("link", { name: "All payments" })).toBeHidden();
  await expect(accountant.getByRole("navigation", { name: "Main" })).toBeHidden();
  await inspect(accountant, "receipt-printed");
  await accountant.emulateMedia({ media: "screen" });
  await tab(accountant, "Payments");
  await expect(accountant.getByText("770012")).toBeVisible();
  await inspect(accountant, "payments");
});

test("bills of a month are prepared, approved by someone else and sent", async ({ browser }) => {
  await tab(accountant, "Monthly bills");
  const dialog = accountant.getByRole("dialog");
  await expect(accountant.getByText("₹3.25 for each square foot")).toBeVisible();
  await inspect(accountant, "billing");

  await accountant.getByRole("button", { name: "Add a charge" }).click();
  await dialog.getByLabel("Name").fill("Storage room");
  await dialog.getByLabel("How much").selectOption("An amount for each unit that you choose");
  await dialog.getByLabel("Goes to").selectOption("Other income");
  await dialog.getByLabel("Units and amounts in INR").fill("A-101 300\nZ-999 300");
  await dialog.getByRole("button", { name: "Add charge" }).click();
  await expect(dialog.getByText("Line 2: there is no unit Z-999 in use.")).toBeVisible();
  await dialog.getByLabel("Units and amounts in INR").fill("A-101 300\nA-102\t1,300.50");
  await inspect(accountant, "add-charge");
  await dialog.getByRole("button", { name: "Add charge" }).click();
  await expect(accountant.getByText("Storage room was added.")).toBeVisible();
  await expect(accountant.getByText("Set for 2 units").first()).toBeVisible();

  await accountant.getByRole("button", { name: "Add a charge" }).click();
  await dialog.getByLabel("Name").fill("Lift of Aster");
  await dialog.getByLabel("Goes to").selectOption("Other income");
  await dialog.getByLabel("Amount in INR each month").fill("100");
  await dialog.getByRole("checkbox", { name: "Rented" }).check();
  await dialog.getByRole("checkbox", { name: /Aster/ }).check();
  await inspect(accountant, "add-charge-some");
  await dialog.getByRole("button", { name: "Add charge" }).click();
  await expect(accountant.getByText("Lift of Aster was added.")).toBeVisible();

  const [year, month] = today().split("-").map(Number);
  const next = new Date(Date.UTC(year!, month!, 1)).toISOString().slice(0, 7);
  await accountant.getByRole("button", { name: "Prepare a month" }).click();
  await dialog.getByLabel("Month").fill(next);
  await dialog.getByRole("button", { name: "Prepare bills" }).click();
  await heading(accountant, /^Bills for /);
  await expect(
    accountant.getByText("No owner is recorded, so the bill names nobody."),
  ).toBeVisible();
  await expect(accountant.getByRole("row").filter({ hasText: "₹4,436.50" })).toContainText("A-102");
  await inspect(accountant, "billing-run");
  await accountant.getByRole("button", { name: "Ask for approval" }).click();
  await dialog.getByRole("button", { name: "Ask for approval" }).click();
  await expect(accountant.getByText("The bills now wait for approval.")).toBeVisible();
  await expect(accountant.getByRole("button", { name: "Approve and send" })).toHaveCount(0);
  const title = (await accountant.getByRole("heading", { level: 1 }).innerText()).slice(10);

  treasurer = await as(browser, "treasurer@example.com");
  await turnOnTwoStep(treasurer);
  await treasurer.getByRole("link", { name: "Home" }).click();
  // The figures of the overview are those of the screens that they lead to.
  const owed = treasurer.getByRole("link", { name: /^Homes still owe/ });
  const [amount] = (await owed.innerText()).match(/₹[\d,]+/)!;
  await expect(treasurer.getByRole("heading", { name: "Spent of the budget" })).toBeVisible();
  await inspect(treasurer, "overview");
  await owed.click();
  await heading(treasurer, "Dues");
  await expect(treasurer.getByText(amount, { exact: false }).first()).toBeVisible();
  await treasurer.getByRole("link", { name: "Home" }).click();
  await treasurer.getByRole("link", { name: /decisions wait for you$/ }).click();
  await heading(treasurer, "Approvals");
  await inspect(treasurer, "approvals-accounts");
  await treasurer.getByRole("link", { name: new RegExp(title) }).click();
  await treasurer.getByRole("button", { name: "Approve and send" }).click();
  await expect(treasurer.getByRole("dialog")).toContainText("get their numbers");
  await treasurer.getByRole("dialog").getByRole("button", { name: "Approve and send" }).click();
  await expect(treasurer.getByText("The bills were sent.")).toBeVisible();
  await expect(treasurer.getByText(/^Tara Treasurer approved it/)).toBeVisible();
  await inspect(treasurer, "billing-run-sent");

  // The treasurer owns A-102, and gets a bill like everyone else.
  await treasurer.getByRole("link", { name: "Your bills" }).click();
  await expect(treasurer.getByRole("row").filter({ hasText: title })).toContainText("₹4,436.50");

  // They find any bill by its unit.
  await tab(accountant, "Dues");
  await accountant.getByRole("link", { name: "Find a bill" }).click();
  await accountant.getByLabel("Search bills").fill("A-103");
  await accountant.getByLabel("Which bills").selectOption("Not fully paid");
  await expect(accountant.getByRole("cell", { name: "A-103" })).toHaveCount(2);
  await inspect(accountant, "bills");
});

test("money goes back only after someone else approved it", async () => {
  await tab(accountant, "Corrections");
  await accountant.getByRole("link", { name: /^Pay back from payment/ }).click();
  await expect(accountant.getByRole("button", { name: "Take back" })).toBeVisible();
  await expect(accountant.getByRole("button", { name: "Approve" })).toHaveCount(0);

  await treasurer.getByRole("link", { name: "Accounts" }).click();
  await tab(treasurer, "Corrections");
  await inspect(treasurer, "corrections");
  await treasurer.getByRole("link", { name: /^Pay back from payment/ }).click();
  await inspect(treasurer, "correction");
  await treasurer.getByRole("button", { name: "Approve" }).click();
  await treasurer.getByRole("dialog").getByRole("button", { name: "Approve" }).click();
  await expect(treasurer.getByText("It was approved and is in the books.")).toBeVisible();
  await treasurer.getByRole("link", { name: "Open the payment" }).click();
  await expect(treasurer.getByRole("row", { name: "Paid back ₹5,000.00" })).toBeVisible();
});

test("an expense gets its receipt, and a mistake is undone", async () => {
  await tab(accountant, "Expenses");
  await expect(accountant.getByText("New door roller for the lift in Aster")).toBeVisible();
  await inspect(accountant, "expenses");
  const dialog = accountant.getByRole("dialog");
  await accountant.getByRole("button", { name: "Record an expense" }).click();
  await dialog.getByLabel("What for").fill("Light bulbs");
  await dialog.getByLabel("Paid to").fill("Lake Road Hardware");
  await dialog.getByLabel("Amount in INR").fill("840.50");
  await dialog.getByLabel("Account").selectOption("Repairs and maintenance");
  await dialog.getByLabel("Paid from").selectOption("Cash in hand");
  await dialog.getByLabel("How", { exact: true }).selectOption("Cash");
  await inspect(accountant, "record-expense");
  await dialog.getByRole("button", { name: "Record expense" }).click();
  await heading(accountant, "Light bulbs");
  await accountant.getByRole("button", { name: "Add the receipt" }).click();
  await dialog.getByRole("button", { name: "Add receipt" }).click();
  await expect(dialog.getByText("Choose a file.")).toBeVisible();
  const picture = await accountant.screenshot({ type: "png" });
  await dialog
    .getByLabel("File")
    .setInputFiles([{ name: "bulbs.png", mimeType: "image/png", buffer: picture }]);
  await dialog.getByRole("button", { name: "Add receipt" }).click();
  await expect(accountant.getByRole("button", { name: "Download the receipt" })).toBeVisible();
  await accountant.getByRole("button", { name: "Undo this expense" }).click();
  await dialog.getByLabel("Reason").fill("Recorded twice");
  await inspect(accountant, "undo-expense");
  await dialog.getByRole("button", { name: "Ask for approval" }).click();
  await expect(accountant.getByText("Someone asked to undo this expense.")).toBeVisible();
  await inspect(accountant, "expense");
  await accountant.getByRole("link", { name: "See the request" }).click();
  await heading(accountant, /^Undo expense/);
  const address = new URL(accountant.url()).pathname;
  await treasurer.goto(address);
  await treasurer.getByRole("button", { name: "Turn down" }).click();
  await treasurer.getByLabel("Reason").fill("The other one was for March");
  await treasurer.getByRole("dialog").getByRole("button", { name: "Turn down" }).click();
  await expect(
    treasurer.getByText(/turned it down on .*: The other one was for March/),
  ).toBeVisible();
});

test("an entry by hand counts once it is posted", async () => {
  await tab(accountant, "Entries");
  await inspect(accountant, "entries");
  await accountant.getByRole("button", { name: "Write an entry" }).click();
  const dialog = accountant.getByRole("dialog");
  await dialog.getByLabel("What happened").fill("Money moved to the reserve fund");
  const [first, second] = [1, 2].map((n) => dialog.getByRole("group", { name: `Line ${n}` }));
  await first!.getByLabel("Account").selectOption("3100 Opening balances");
  await first!.getByLabel("Debit").fill("50,000");
  await second!.getByLabel("Account").selectOption("3200 Reserve fund");
  await second!.getByLabel("Credit").fill("5000");
  await dialog.getByRole("button", { name: "Save as draft" }).click();
  await expect(dialog.getByText("The debits and credits have to be equal.")).toBeVisible();
  await second!.getByLabel("Credit").fill("50000");
  await expect(dialog.getByText("Debits ₹50,000.00, credits ₹50,000.00")).toBeVisible();
  await inspect(accountant, "write-entry");
  await dialog.getByRole("button", { name: "Save as draft" }).click();
  await heading(accountant, "Entry, not posted yet");
  await expect(accountant.getByText(/above ₹1,000.00, so someone else has/)).toBeVisible();
  await expect(accountant.getByRole("button", { name: "Post", exact: true })).toHaveCount(0);
  await inspect(accountant, "entry-draft");

  await treasurer.goto(new URL(accountant.url()).pathname);
  await treasurer.getByRole("button", { name: "Post", exact: true }).click();
  await treasurer.getByRole("dialog").getByRole("button", { name: "Post", exact: true }).click();
  await expect(treasurer.getByText("The entry was posted.")).toBeVisible();
  await heading(treasurer, /^Entry \d+$/);
  await inspect(treasurer, "entry");
});

test("the books are compared with the statement of the bank", async () => {
  await tab(accountant, "Bank and cash");
  await inspect(accountant, "bank");
  await accountant.getByRole("link", { name: "City Bank" }).click();
  await heading(accountant, "City Bank");
  await inspect(accountant, "bank-account");
  const balance = await accountant.locator("dd").first().innerText();
  await accountant.getByRole("button", { name: "Compare with the statement" }).click();
  const dialog = accountant.getByRole("dialog");
  await dialog.getByLabel("Last day of the statement").fill(today());
  await dialog.getByLabel(/^Balance on that day/).fill(balance.replace("₹", ""));
  await dialog.getByRole("button", { name: "Start" }).click();
  await heading(accountant, /^City Bank up to/);
  await expect(accountant.getByRole("button", { name: "Finish" })).toBeDisabled();
  await accountant.getByRole("checkbox").first().click();
  await expect(accountant.getByRole("checkbox").first()).toBeChecked();
  await inspect(accountant, "comparison");
  await accountant.getByRole("button", { name: /^Tick all/ }).click();
  await expect(accountant.getByRole("button", { name: "Finish" })).toBeEnabled();
  await accountant.getByRole("button", { name: "Finish" }).click();
  await dialog.getByRole("button", { name: "Finish" }).click();
  await expect(accountant.getByText("The books agree with the statement.")).toBeVisible();
});

test("reports lead to what is behind them, and months close in order", async ({ browser }) => {
  await tab(treasurer, "Statements");
  await expect(treasurer.getByRole("cell", { name: "Surplus" })).toBeVisible();
  await inspect(treasurer, "report-result");
  await treasurer.getByLabel("Statement", { exact: true }).selectOption("What it owns and owes");
  await expect(treasurer.getByText("Owed and funds together")).toBeVisible();
  await expect(treasurer.getByText("The two sides differ.")).toHaveCount(0);
  await inspect(treasurer, "report-position");
  await treasurer.getByLabel("Statement", { exact: true }).selectOption("Balances of all accounts");
  await expect(treasurer.getByRole("columnheader", { name: "At the end" })).toBeVisible();
  await inspect(treasurer, "report-balances");
  const download = treasurer.waitForEvent("download");
  await treasurer.getByRole("link", { name: /^Download all entries/ }).click();
  expect((await download).suggestedFilename()).toMatch(/\.csv$/);
  await treasurer.getByRole("link", { name: "1002 City Bank" }).click();
  await heading(treasurer, "City Bank");
  await inspect(treasurer, "ledger");

  await tab(treasurer, "Settings");
  await inspect(treasurer, "book-settings");
  const dialog = treasurer.getByRole("dialog");
  const store = treasurer.getByRole("region", { name: "Store in the accounts" });
  await store.getByRole("button", { name: "Switch on" }).click();
  await inspect(treasurer, "book-store-switch");
  await dialog.getByRole("button", { name: "Switch on" }).click();
  await expect(store.getByRole("button", { name: "Switch off" })).toBeVisible();
  await inspect(treasurer, "book-store");
  await treasurer
    .getByRole("button", { name: /^Close / })
    .first()
    .click();
  await dialog.getByRole("button", { name: "Close the month" }).click();
  await expect(treasurer.getByText(/ is closed\.$/)).toBeVisible();
  await treasurer.getByRole("button", { name: "Change the rules" }).click();
  await dialog.getByLabel("Late fee").selectOption("A percentage of what is late, each month");
  await dialog.getByLabel("Late fee in percent a month").fill("1.5");
  await dialog.getByRole("button", { name: "Save changes" }).click();
  await expect(
    dialog.getByText("Say who confirmed that the society may charge this."),
  ).toBeVisible();
  await inspect(treasurer, "book-rules");
  await dialog.getByLabel("Who confirmed it").fill("Bylaw 71, checked by our accountant");
  await dialog.getByRole("button", { name: "Save changes" }).click();
  await expect(treasurer.getByText("1.5% each month, 0 days after the due date")).toBeVisible();

  // Reports for the committee, and the file to go with them.
  await treasurer.getByRole("link", { name: "Reports", exact: true }).click();
  await heading(treasurer, "Reports");
  await inspect(treasurer, "reports");
  await treasurer.getByRole("link", { name: "Dues" }).last().click();
  await expect(treasurer.getByText(/^Lakeview Residency\. As of/)).toBeVisible();
  await expect(treasurer.getByRole("row", { name: /^Total/ })).toBeVisible();
  await inspect(treasurer, "report-dues");
  await treasurer.getByRole("button", { name: "Make a file for Excel" }).click();
  await expect(treasurer.getByText("Your file is ready.")).toBeVisible({ timeout: 15_000 });
  const file = treasurer.waitForEvent("download");
  await treasurer.getByRole("button", { name: /^Download/ }).click();
  expect((await file).suggestedFilename()).toMatch(/^dues-.*\.csv$/);
  await treasurer.getByRole("checkbox", { name: /^Tell me each month/ }).click();
  await expect(treasurer.getByRole("checkbox", { name: /^Tell me each month/ })).toBeChecked();
  await inspect(treasurer, "report-file");
  await treasurer.getByRole("link", { name: "All reports" }).click();
  await expect(treasurer.getByText("Each month", { exact: true })).toBeVisible();
  await expect(treasurer.getByText(/^Kept until/)).toBeVisible();
  await inspect(treasurer, "reports-with-file");
  await treasurer.getByRole("link", { name: "Accounts" }).click();

  // The same screens on a phone, for someone who only reads them.
  const secretary = await as(browser, "secretary@example.com", phone);
  await secretary.getByRole("button", { name: "Menu" }).click();
  await secretary.locator("#menu").getByRole("link", { name: "Accounts" }).click();
  await heading(secretary, "Expenses");
  await expect(secretary.getByRole("button", { name: "Record an expense" })).toHaveCount(0);
  await inspect(secretary, "phone-expenses");
  for (const [name, shot] of [
    ["Bank and cash", "bank"],
    ["Statements", "statements"],
    ["Settings", "settings"],
  ] as const) {
    await tab(secretary, name);
    await expect(secretary.getByText("Loading…")).toHaveCount(0);
    await inspect(secretary, `phone-${shot}`);
  }
  await secretary.goto("/reports");
  await secretary
    .getByRole("link", { name: /^Expenses/ })
    .last()
    .click();
  await expect(secretary.getByLabel("From")).toBeVisible();
  await expect(secretary.getByRole("button", { name: "Make a file for Excel" })).toHaveCount(0);
  await inspect(secretary, "phone-report");
  await secretary.context().close();

  await treasurer.setViewportSize(phone.viewport);
  for (const [name, shot] of [
    ["Dues", "dues"],
    ["Monthly bills", "billing"],
    ["Payments", "payments"],
    ["Entries", "entries"],
    ["Corrections", "corrections"],
  ] as const) {
    await tab(treasurer, name);
    await expect(treasurer.getByText("Loading…")).toHaveCount(0);
    await inspect(treasurer, `phone-office-${shot}`);
  }
});

test("an owner reports a payment, and the office finds it in the bank", async ({ browser }) => {
  const owner = await as(browser, "owner@example.com", phone);
  await owner.goto("/my-bills");
  await expect(owner.getByRole("link", { name: "5310 4482 7719" })).toBeVisible();
  await inspect(owner, "phone-my-bills-reported");
  await owner
    .getByRole("link", { name: /^Bill \d+, / })
    .first()
    .click();
  await expect(owner.getByRole("img", { name: /^QR code to pay/ })).toBeVisible();
  await expect(owner.getByText("lakeview.owners@citybank")).toBeVisible();
  await inspect(owner, "phone-bill-upi");
  await owner.getByRole("button", { name: "I have paid this" }).click();
  const dialog = owner.getByRole("dialog");
  await dialog.getByRole("button", { name: "Send to the office" }).click();
  await expect(dialog.getByText("This is required.")).toBeVisible();
  await dialog.getByLabel("Number of the transfer").fill("6620 1187 3345");
  await inspect(owner, "phone-report-payment");
  await dialog.getByRole("button", { name: "Send to the office" }).click();
  await heading(owner, "Payment for A-101");
  await owner.getByRole("button", { name: "Add a photo" }).click();
  await dialog.getByLabel("File").setInputFiles([
    {
      name: "paid.png",
      mimeType: "image/png",
      buffer: await owner.screenshot({ type: "png" }),
    },
  ]);
  await dialog.getByRole("button", { name: "Add photo" }).click();
  await expect(owner.getByText("The photo was added.")).toBeVisible();
  await inspect(owner, "phone-reported-payment");
  const report = new URL(owner.url()).pathname;

  await accountant.goto("/payment-reports");
  await inspect(accountant, "payment-reports");
  await accountant.goto(report);
  await accountant.getByRole("button", { name: "It arrived" }).click();
  await inspect(accountant, "confirm-payment");
  await accountant.getByRole("dialog").getByRole("button", { name: "Record payment" }).click();
  await expect(accountant.getByText("The payment was recorded.")).toBeVisible();
  await inspect(accountant, "payment-report");

  await owner.reload();
  await owner.getByRole("link", { name: "Open the receipt" }).click();
  await heading(owner, /^Receipt \d+$/);
  await owner.context().close();
});

test("a bill is lowered with a reason", async () => {
  await accountant.goto("/bills");
  // An open bill is late or not paid yet, which depends on the day.
  await accountant.getByLabel("Search bills").fill("A-103");
  await accountant
    .getByRole("row")
    .filter({ hasText: "A-103" })
    .filter({ hasNotText: "₹0.00" })
    .first()
    .getByRole("link")
    .first()
    .click();
  await accountant.getByRole("button", { name: "Take something off" }).click();
  const dialog = accountant.getByRole("dialog");
  await dialog.getByLabel("Water").fill("120");
  await dialog.getByLabel("Reason").fill("No water for three days");
  await inspect(accountant, "reduce-bill");
  await dialog.getByRole("button", { name: "Take it off" }).click();
  await expect(accountant.getByRole("row", { name: /−₹120\.00/ })).toBeVisible();
  await inspect(accountant, "bill-reduced");
});

test("a deposit is kept apart and goes back after approval", async () => {
  await accountant.goto("/deposits");
  await expect(accountant.getByText("New kitchen")).toBeVisible();
  await inspect(accountant, "deposits");
  await accountant.getByRole("button", { name: "Record a deposit" }).click();
  const dialog = accountant.getByRole("dialog");
  await dialog.getByLabel("Unit").fill("b-20");
  await dialog.getByRole("button", { name: /^B-201/ }).click();
  await dialog.getByLabel("What for").fill("New bathroom");
  await dialog.getByLabel("Paid by").fill("Hema Host");
  await dialog.getByLabel("Arrived in").selectOption("City Bank");
  await dialog.getByLabel("Amount in INR").fill("10,000");
  await dialog.getByLabel("Arrived in").selectOption("City Bank");
  await inspect(accountant, "take-deposit");
  await dialog.getByRole("button", { name: "Record deposit" }).click();
  await heading(accountant, /^Deposit \d+$/);
  await accountant.getByRole("button", { name: "Pay back" }).click();
  await dialog.getByLabel("Paid from").selectOption("City Bank");
  await dialog.getByLabel("Reason").fill("The work is done and nothing was broken");
  await inspect(accountant, "return-deposit");
  await dialog.getByRole("button", { name: "Ask for approval" }).click();
  await accountant.getByRole("link", { name: "See the request" }).click();
  await heading(accountant, /^Pay back/);
  await treasurer.setViewportSize({ width: 1280, height: 720 });
  await treasurer.goto(new URL(accountant.url()).pathname);
  await inspect(treasurer, "deposit-request");
  await treasurer.getByRole("button", { name: "Approve" }).click();
  await treasurer.getByRole("dialog").getByRole("button", { name: "Approve" }).click();
  await expect(treasurer.getByText("It was approved and is in the books.")).toBeVisible();
  await treasurer.getByRole("link", { name: "Open the deposit" }).click();
  await expect(treasurer.getByRole("row", { name: "Still held ₹0.00" })).toBeVisible();
  await inspect(treasurer, "deposit");
});

test("a large expense counts once someone else approved it", async () => {
  await tab(accountant, "Expenses");
  await accountant.getByRole("button", { name: "Record an expense" }).click();
  const dialog = accountant.getByRole("dialog");
  await dialog.getByLabel("What for").fill("Paint for the gate");
  await dialog.getByLabel("Paid to").fill("Lake Road Hardware");
  await dialog.getByLabel("Amount in INR").fill("4,200");
  await dialog.getByLabel("Account").selectOption("Repairs and maintenance");
  await dialog.getByLabel("Paid from").selectOption("City Bank");
  await dialog.getByRole("button", { name: "Record expense" }).click();
  await heading(accountant, "Paint for the gate");
  await expect(accountant.getByText("You recorded this, so someone else has to")).toHaveCount(0);
  await expect(accountant.getByText(/It is above the limit/)).toBeVisible();
  await expect(accountant.getByRole("button", { name: "Take back" })).toBeVisible();
  await inspect(accountant, "expense-waits");
  await treasurer.goto(new URL(accountant.url()).pathname);
  await inspect(treasurer, "expense-to-approve");
  await treasurer.getByRole("button", { name: "Approve" }).click();
  await treasurer.getByRole("dialog").getByRole("button", { name: "Approve" }).click();
  await expect(treasurer.getByText("It was approved and is in the books.")).toBeVisible();
});

test("meters are read and their use is charged", async () => {
  await tab(accountant, "Monthly bills");
  await accountant.getByRole("link", { name: "Meters" }).click();
  await heading(accountant, "Meters");
  await inspect(accountant, "meters");
  await accountant.getByRole("link", { name: "Gas" }).click();
  await expect(accountant.getByRole("row", { name: /^A-101 .* 11\.4 m³/ })).toBeVisible();
  await inspect(accountant, "meter");
  await accountant.getByRole("button", { name: "Enter readings" }).click();
  await accountant.getByLabel("A-101", { exact: true }).fill("121");
  await accountant.getByLabel("A-102", { exact: true }).fill("440.75");
  await accountant.getByRole("button", { name: "Save readings" }).click();
  await expect(accountant.getByText(/less than/)).toBeVisible();
  await inspect(accountant, "enter-readings");
  await accountant.getByLabel("A-101", { exact: true }).fill("330");
  await accountant.getByRole("button", { name: "Save readings" }).click();
  await expect(accountant.getByText("2 readings were saved.")).toBeVisible();

  // The same from Excel. Mistakes come first.
  await accountant.getByRole("link", { name: "Bring in from Excel" }).click();
  await expect(accountant.getByRole("radio", { name: "Meter readings" })).toBeChecked();
  await expect(accountant.getByLabel("Meter", { exact: true })).toHaveValue(/./);
  const file = accountant.getByLabel("Your file", { exact: true });
  const readings = (...rows: string[]) => ({
    name: "gas.csv",
    mimeType: "text/csv",
    buffer: Buffer.from(["Unit,Reading,New meter", ...rows].join("\r\n")),
  });
  await file.setInputFiles(readings("A-201,abc", "Z-999,5"));
  await expect(accountant.getByText("gas.csv has 2 mistakes, so nothing was saved.")).toBeVisible();
  await inspect(accountant, "bring-in-readings");
  await file.setInputFiles(readings("A-201,331.125"));
  await expect(accountant.getByText("It brings 1 reading.")).toBeVisible();
  await accountant.getByRole("button", { name: "Save all of it" }).click();
  await expect(accountant.getByText("Saved: 1 reading.")).toBeVisible();
  await accountant.getByRole("link", { name: "Look at the readings" }).click();
  await expect(accountant.getByRole("row", { name: /^A-201 .*331\.125/ })).toBeVisible();

  await tab(treasurer, "Monthly bills");
  await treasurer.getByRole("button", { name: "Add a charge" }).click();
  const dialog = treasurer.getByRole("dialog");
  await dialog.getByLabel("Name").fill("Gas by meter");
  await dialog.getByLabel("Goes to").selectOption("Maintenance charges");
  await dialog
    .getByLabel("How much", { exact: true })
    .selectOption({ label: "By use, from the readings of a meter" });
  await dialog.getByLabel("What is counted").selectOption("Gas, in m³");
  await dialog.getByLabel("Price in INR").fill("52.50");
  await dialog.getByRole("button", { name: "Add a step" }).click();
  const step = dialog.getByRole("group", { name: "Step 1" });
  await step.getByLabel(/^Above/).fill("10");
  await step.getByLabel(/^Price/).fill("60");
  await inspect(treasurer, "charge-by-meter");
  await dialog.getByRole("button", { name: "Add charge" }).click();
  await expect(treasurer.getByText("₹52.50 for each m³", { exact: false })).toBeVisible();
});

test("a place to park costs something each month", async () => {
  await treasurer.getByRole("button", { name: "Add a charge" }).click();
  const dialog = treasurer.getByRole("dialog");
  await dialog.getByLabel("Name").fill("Parking");
  await dialog.getByLabel("Goes to").selectOption("Other income");
  await dialog
    .getByLabel("How much", { exact: true })
    .selectOption({ label: "For each parking place of a home" });
  await dialog.getByLabel(/^(Amount|Price) in INR/).fill("300");
  await inspect(treasurer, "charge-for-parking");
  await dialog.getByRole("button", { name: "Add charge" }).click();
  await expect(treasurer.getByText("₹300.00 for each parking place")).toBeVisible();
});

test("a shop gets its bill and pays it", async () => {
  await tab(accountant, "Shops and others");
  await inspect(accountant, "payers-empty");
  const form = accountant.getByRole("dialog");
  await accountant.getByRole("button", { name: "Add somebody" }).click();
  await form.getByLabel("Name").fill("Fresh Bakery");
  await form.getByLabel("Address on the bills (optional)").fill("Shop 1, main gate");
  await inspect(accountant, "payer-add");
  await form.getByRole("button", { name: "Add", exact: true }).click();
  await heading(accountant, "Fresh Bakery");
  await accountant.getByRole("button", { name: "Add an amount" }).click();
  await form.getByLabel("What for").fill("Rent of shop 1");
  await form.getByLabel("Amount in INR each month").fill("12,000");
  await form.getByLabel("Goes to").selectOption("Other income");
  await form.getByLabel("First month").fill(today().slice(0, 7));
  await form.getByRole("button", { name: "Add amount" }).click();
  await expect(accountant.getByText("Rent of shop 1 is on the bills from")).toBeVisible();
  await inspect(accountant, "payer");

  await tab(accountant, "Shops and others");
  await accountant.getByRole("button", { name: "Prepare the bills of a month" }).click();
  await form.getByLabel("Month", { exact: true }).fill(today().slice(0, 7));
  await form.getByRole("button", { name: "Prepare bills" }).click();
  await heading(accountant, /^Bills for shops and others/);
  await expect(accountant.getByRole("button", { name: "Approve" })).toHaveCount(0);
  const run = new URL(accountant.url()).pathname;
  await treasurer.goto("/approvals");
  await treasurer.getByRole("link", { name: /shops and others/i }).click();
  await expect(treasurer).toHaveURL(new RegExp(`${run}$`));
  await inspect(treasurer, "payer-run");
  await treasurer.getByRole("button", { name: "Approve" }).click();
  await treasurer.getByRole("dialog").getByRole("button", { name: "Approve" }).click();
  await expect(treasurer.getByText("The bills have their numbers now.")).toBeVisible();

  await accountant.reload();
  await accountant.getByRole("row").filter({ hasText: "Fresh Bakery" }).getByRole("link").click();
  await heading(accountant, /^Bill N/);
  await accountant.getByRole("button", { name: "Record a payment" }).click();
  await form.getByLabel("Amount in INR").fill("5,000");
  await form.getByLabel("Arrived in").selectOption("City Bank");
  await inspect(accountant, "payer-pay");
  await form.getByRole("button", { name: "Record payment" }).click();
  await expect(accountant.getByText("₹5,000.00 was recorded.")).toBeVisible();
  await expect(accountant.getByRole("row", { name: "Left to pay ₹7,000.00" })).toBeVisible();
  await inspect(accountant, "payer-bill");

  // A mistake is undone only after somebody else agreed.
  await accountant.getByRole("button", { name: /^Undo the payment/ }).click();
  await form.getByLabel(/^(Reason|Why)/).fill("It was for another shop");
  await form.getByRole("button", { name: "Ask for approval" }).click();
  await expect(accountant.getByText("Someone asked to undo it")).toBeVisible();
  await accountant.getByRole("link", { name: "Someone asked to undo it" }).click();
  await expect(accountant.getByText("Fresh Bakery").first()).toBeVisible();
  await inspect(accountant, "payer-correction");
  await treasurer.goto(new URL(accountant.url()).pathname);
  await treasurer.getByRole("button", { name: "Approve" }).click();
  await treasurer.getByRole("dialog").getByRole("button", { name: "Approve" }).click();
  await accountant.goBack();
  await accountant.reload();
  await expect(accountant.getByRole("row", { name: "Left to pay ₹12,000.00" })).toBeVisible();

  // Less to pay, once somebody else agreed.
  const bill = new URL(accountant.url()).pathname;
  await accountant.getByRole("button", { name: "Take something off" }).click();
  await form.getByLabel("Rent of shop 1").fill("12,000.01");
  await form.getByLabel("Reason").fill("The shop was closed for a week");
  await form.getByRole("button", { name: "Ask for approval" }).click();
  await expect(form.getByText("This is more than what is left of it.")).toBeVisible();
  await inspect(accountant, "payer-lower");
  await form.getByLabel("Rent of shop 1").fill("2,000");
  await form.getByRole("button", { name: "Ask for approval" }).click();
  await accountant.getByRole("link", { name: "See the request" }).click();
  await expect(accountant.getByText("The shop was closed for a week")).toBeVisible();
  await treasurer.goto(new URL(accountant.url()).pathname);
  await treasurer.getByRole("button", { name: "Approve" }).click();
  await treasurer.getByRole("dialog").getByRole("button", { name: "Approve" }).click();
  await expect(treasurer.getByText("The bill is lower now.")).toBeVisible();
  await accountant.goto(bill);
  await expect(accountant.getByRole("row", { name: "Left to pay ₹10,000.00" })).toBeVisible();
  await expect(accountant.getByRole("button", { name: "Cancel this bill" })).toHaveCount(0);
  await inspect(accountant, "payer-bill-lowered");
});

test("a shop sees its own bills through a link", async ({ browser }) => {
  const form = accountant.getByRole("dialog");
  await tab(accountant, "Shops and others");
  await accountant.getByRole("link", { name: "Fresh Bakery" }).click();
  await accountant.getByRole("button", { name: "Make a link" }).click();
  await form.getByRole("button", { name: "Make the link" }).click();
  const address = await form.getByLabel("Link", { exact: true }).inputValue();
  await inspect(accountant, "payer-link");
  await form.getByRole("button", { name: "Close", exact: true }).last().click();
  await expect(accountant.getByText("Nobody has opened it yet.", { exact: false })).toBeVisible();

  const shop = await (await browser.newContext()).newPage();
  await shop.goto("/shop-bills");
  await expect(shop.getByText("This link is not complete. Ask for it again.")).toBeVisible();
  await shop.goto(address);
  await heading(shop, "Bills for Fresh Bakery");
  await expect(shop.getByText("₹10,000.00 is not paid yet.")).toBeVisible();
  await inspect(shop, "shop-bills");
  await shop.setViewportSize({ width: 360, height: 740 });
  await inspect(shop, "phone-shop-bills");
  await shop.getByRole("button", { name: /^Open/ }).click();
  await heading(shop, /^Bill N/);
  await expect(
    shop.getByRole("row", { name: /^Taken off on .* The shop was closed for a week −₹2,000\.00$/ }),
  ).toBeVisible();
  await inspect(shop, "shop-bill");
  await shop.getByRole("button", { name: "All bills" }).click();

  await accountant.reload();
  await expect(accountant.getByText("It was last opened on", { exact: false })).toBeVisible();
  await inspect(accountant, "payer-with-link");
  await accountant.getByRole("button", { name: "Stop the link" }).click();
  await form.getByRole("button", { name: "Stop the link" }).click();
  await expect(accountant.getByText("The link no longer works.")).toBeVisible();
  await shop.reload();
  await expect(shop.getByText(/^This link no longer works/)).toBeVisible();
});

test("the budget of a year is planned by month", async () => {
  await tab(treasurer, "Budget");
  await expect(treasurer.getByRole("heading", { name: "Month by month" })).toBeVisible();
  await inspect(treasurer, "budget-months");
  const account = treasurer.getByLabel("Account", { exact: true });
  await account.selectOption({ index: 1 });
  await treasurer.getByRole("button", { name: "Change the months" }).click();
  const form = treasurer.getByRole("dialog");
  await form.getByRole("textbox").first().fill("100");
  await inspect(treasurer, "budget-months-change");
  await form.getByRole("button", { name: "Save months" }).click();
  await expect(treasurer.getByText(/^The months of .* were saved\.$/)).toBeVisible();
  await expect(treasurer.getByText("Set by hand")).toHaveCount(1);
});

test("the statement of the bank is matched line by line", async () => {
  await tab(accountant, "Bank and cash");
  await accountant.getByRole("link", { name: "City Bank" }).click();
  await accountant.getByRole("link", { name: /^Bring in a statement/ }).click();
  await heading(accountant, "Statement of City Bank");
  await inspect(accountant, "statement-empty");
  await accountant.getByRole("button", { name: "Bring in a statement" }).click();
  const dialog = accountant.getByRole("dialog");
  const day = today().split("-").reverse().join("/");
  const file = `Date,Description,Withdrawal,Deposit\n${day},NEFT PAINT GATE,4200.00,\n${day},IMPS A-102 TARA TREASURER 99812,,"2,000.00"\n${day},SMS CHARGES,17.70,\n`;
  await dialog
    .getByLabel("File")
    .setInputFiles([{ name: "july.csv", mimeType: "text/csv", buffer: Buffer.from(file) }]);
  await inspect(accountant, "statement-file");
  await dialog.getByRole("button", { name: "Read the file" }).click();
  await expect(accountant.getByText("3 lines are new.")).toBeVisible();
  await inspect(accountant, "statement-lines");

  await accountant
    .getByRole("button", { name: /^That is it ?: Entry \d+ .*Paint for the gate/ })
    .click();
  await expect(accountant.getByText("The line and the entry belong together.")).toBeVisible();
  await accountant.getByRole("button", { name: /^Set aside ?: SMS CHARGES/ }).click();
  await dialog.getByLabel("Reason").fill("The bank takes it back next month");
  await dialog.getByRole("button", { name: "Set aside" }).click();
  await expect(accountant.getByText("The line was set aside.")).toBeVisible();
  await accountant.getByRole("button", { name: /^Record it as a payment ?: IMPS/ }).click();
  await dialog.getByLabel("Unit").fill("a-10");
  await dialog.getByRole("button", { name: /^A-102/ }).click();
  await dialog.getByLabel("Paid by").fill("Tara Treasurer");
  await dialog.getByLabel("Amount in INR").fill("1,500");
  await expect(dialog.getByText("₹500.00 is not given to a unit yet.")).toBeVisible();
  await inspect(accountant, "record-line");
  await dialog.getByLabel("Amount in INR").fill("2,000");
  await dialog.getByRole("button", { name: "Record payment" }).click();
  await expect(accountant.getByText(/^The payment was recorded, and the line/)).toBeVisible();
  await expect(accountant.getByText(/^Every line is dealt with/)).toBeVisible();
  await accountant.getByLabel("Which lines").selectOption("Matched");
  await expect(accountant.getByText("NEFT PAINT GATE", { exact: true })).toBeVisible();
  await inspect(accountant, "statement-matched");
});

test("the society chooses how its bills look and are paid", async () => {
  await tab(treasurer, "Settings");
  await treasurer.getByRole("button", { name: "Add a logo" }).click();
  const dialog = treasurer.getByRole("dialog");
  await dialog.getByLabel("File").setInputFiles([
    {
      name: "logo.png",
      mimeType: "image/png",
      buffer: await treasurer
        .getByRole("navigation", { name: "Accounts" })
        .screenshot({ type: "png" }),
    },
  ]);
  await dialog.getByRole("button", { name: "Use this logo" }).click();
  await expect(treasurer.getByRole("button", { name: "Change the logo" })).toBeVisible();
  await treasurer.getByRole("button", { name: "Change how bills work" }).click();
  await dialog.getByLabel("Prepare the monthly bills").selectOption("On day 1 of each month");
  await dialog.getByLabel(/^For moving in/).fill("2,500");
  await dialog.getByLabel(/^What stands before the number/).fill("LV/");
  await dialog.getByRole("button", { name: "Save changes" }).click();
  await expect(dialog.getByText("Choose which income this is.")).toBeVisible();
  await inspect(treasurer, "bill-settings-form");
  await dialog.getByLabel("The charge for moving goes to").selectOption("Other income");
  await dialog.getByRole("button", { name: "Save changes" }).click();
  await expect(treasurer.getByText("Prepared on day 1 of each month")).toBeVisible();
  await expect(treasurer.getByText("LV/1, LV/2 and so on")).toBeVisible();
  await inspect(treasurer, "bill-settings");

  await tab(treasurer, "Statements");
  const file = treasurer.waitForEvent("download");
  await treasurer.getByRole("link", { name: "Download them for Tally" }).click();
  expect((await file).suggestedFilename()).toMatch(/\.xml$/);
  await treasurer.setViewportSize(phone.viewport);
  for (const [path, shot] of [
    ["/payment-reports", "payment-reports"],
    ["/deposits", "deposits"],
    ["/meters", "meters"],
  ] as const) {
    await treasurer.goto(path);
    await expect(treasurer.getByRole("heading", { level: 1 })).toBeVisible();
    await expect(treasurer.getByText("Loading…")).toHaveCount(0);
    await inspect(treasurer, `phone-office-${shot}`);
  }
  await accountant.setViewportSize(phone.viewport);
  await inspect(accountant, "phone-office-statement");
});

test("money put away in a bank is a fixed deposit", async () => {
  await tab(accountant, "Bank");
  await accountant.getByRole("link", { name: "Fixed deposits" }).click();
  await heading(accountant, "Fixed deposits");
  await inspect(accountant, "fixed-deposits-none");
  const form = accountant.getByRole("dialog");
  await accountant.getByRole("button", { name: "Add a fixed deposit" }).click();
  await form.getByRole("button", { name: "Add fixed deposit" }).click();
  await expect(form.getByText("This is required.").first()).toBeVisible();
  await form.getByLabel("Bank", { exact: true }).fill("Union Bank");
  await form.getByLabel("Amount in INR").fill("900");
  await form.getByLabel("Interest expected in INR").fill("60");
  await form.getByLabel("Placed on").fill(today());
  const [year, rest] = [
    Number(today().slice(0, 4)) + 1,
    today().slice(4).replace("02-29", "02-28"),
  ];
  await form.getByLabel("Ends on").fill(`${year}${rest}`);
  await form.getByLabel("Where the money came from").selectOption({ label: "City Bank" });
  await inspect(accountant, "fixed-deposit-form");
  await form.getByRole("button", { name: "Add fixed deposit" }).click();
  await heading(accountant, "Fixed deposit at Union Bank");
  await inspect(accountant, "fixed-deposit");

  await accountant.getByRole("button", { name: "Interest was paid" }).click();
  await form.getByLabel("Interest in INR").fill("20");
  await form.getByLabel("Arrived in").selectOption({ label: "City Bank" });
  await inspect(accountant, "fixed-deposit-interest");
  await form.getByRole("button", { name: "Save", exact: true }).click();
  await expect(accountant.getByRole("cell", { name: "₹20.00" })).toBeVisible();
  await accountant.getByRole("link", { name: "Fixed deposits" }).first().click();
  await expect(accountant.getByRole("row").filter({ hasText: "Union Bank" })).toContainText(
    "₹900.00",
  );
  await inspect(accountant, "fixed-deposits");
});

test("money paid ahead for one purpose waits for its bills", async () => {
  await tab(accountant, "Dues");
  await accountant.getByRole("button", { name: "Record a payment", exact: true }).click();
  const form = accountant.getByRole("dialog");
  await form.getByLabel("Unit").fill("A-103");
  await form.getByRole("button", { name: /^A-103/ }).click();
  await form.getByLabel("Paid by").fill("Somebody of A-103");
  await form.getByLabel("Amount in INR").fill("600");
  await form.getByLabel("How", { exact: true }).selectOption("Cash");
  await form.getByLabel("Arrived in").selectOption({ index: 1 });
  await form.getByLabel("Counts for").selectOption("Other income");
  await inspect(accountant, "record-payment-purpose");
  await form.getByRole("button", { name: "Record payment" }).click();
  await expect(accountant.getByText(/₹600.00 from Somebody of A-103 was recorded/)).toBeVisible();
  await tab(accountant, "Payments");
  await accountant
    .getByRole("row")
    .filter({ hasText: "Somebody of A-103" })
    .getByRole("link")
    .first()
    .click();
  await heading(accountant, /^Receipt/);
  await expect(accountant.getByText("Only for")).toBeVisible();
  await inspect(accountant, "receipt-purpose");
  await accountant.getByRole("button", { name: "Use it for every bill" }).click();
  await form.getByRole("button", { name: "Use it for every bill" }).click();
  await expect(accountant.getByText("Only for")).toHaveCount(0);
});

test("the accountant takes the deposit for a booked hall", async () => {
  await accountant.setViewportSize({ width: 1280, height: 800 });
  await accountant.goto("/place-bookings");
  await heading(accountant, "Bookings");
  await accountant
    .getByRole("listitem")
    .filter({ hasText: "B-201, 60 people" })
    .getByRole("link", { name: "Party hall" })
    .click();
  await heading(accountant, "Party hall");
  // Deciding belongs to the office.
  await expect(accountant.getByRole("button", { name: "Confirm the booking" })).toHaveCount(0);
  await accountant.getByRole("button", { name: "Record the deposit" }).click();
  const dialog = accountant.getByRole("dialog");
  await expect(dialog.getByLabel("Amount in INR")).toHaveValue("5000.00");
  await dialog.getByLabel("Paid by").fill("Hema Host");
  await dialog.getByLabel("Arrived in").selectOption("City Bank");
  await inspect(accountant, "place-deposit");
  await dialog.getByRole("button", { name: "Record deposit" }).click();
  await expect(accountant.getByText("The deposit was recorded.")).toBeVisible();
  await expect(accountant.getByText("Deposit: the society holds ₹5,000.00.")).toBeVisible();
  await accountant.getByRole("link", { name: /^Deposit \d+$/ }).click();
  await expect(accountant.getByText(/^Party hall, /).first()).toBeVisible();
});

test("a society opens its books", async ({ browser }) => {
  const page = await as(browser, "palm.treasurer@example.com");
  await turnOnTwoStep(page);
  await page.getByRole("link", { name: "Accounts" }).click();
  await expect(page.getByText("The books of this society are not open yet")).toBeVisible();
  await page.getByRole("link", { name: "Open the books" }).click();
  await heading(page, "Open the books");
  await inspect(page, "books-not-open");
  await page.getByRole("button", { name: "Open the books" }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByRole("button", { name: "Open the books" }).click();
  await expect(dialog.getByText("This is required.")).toBeVisible();
  await dialog.getByLabel("Registered name").fill("Palm Grove Welfare Association");
  await inspect(page, "open-books");

  // Until then, owners learn why there are no bills.
  const owner = await (await browser.newContext()).newPage();
  await signIn(owner, "resident@example.com");
  await owner.getByRole("button", { name: /^Palm Grove/ }).click();
  await heading(owner, /^Hello/);
  await owner.getByRole("link", { name: "Your bills" }).click();
  await expect(owner.getByText("does not send its bills through CommunityOS yet")).toBeVisible();
  await inspect(owner, "my-bills-no-books");

  await dialog.getByRole("button", { name: "Open the books" }).click();
  await expect(page.getByText(/^The books are open\./)).toBeVisible();
  await tab(page, "Bank and cash");
  await page.getByRole("button", { name: "Add an account" }).click();
  await dialog.getByLabel("Name", { exact: true }).fill("Harbour Bank");
  await dialog.getByLabel(/^Last digits/).fill("123456789");
  await dialog.getByRole("button", { name: "Add account" }).click();
  await expect(dialog.getByText("Enter only the last 2 to 4 digits.")).toBeVisible();
  await dialog.getByLabel(/^Last digits/).fill("6789");
  await dialog.getByRole("button", { name: "Add account" }).click();
  await expect(page.getByText("Harbour Bank was added.")).toBeVisible();
  await expect(page.getByText("ending in 6789")).toBeVisible();
  await tab(page, "Dues");
  await expect(page.getByText("No unit owes anything, and nobody has paid ahead.")).toBeVisible();
});

test("the office lowers what a home pays for cancelling late", async ({ browser }) => {
  const hema = await (await browser.newContext()).newPage();
  await signIn(hema, "host@example.com");
  await heading(hema, /^Hello/);
  await hema.goto("/places");
  await hema.getByRole("link", { name: "Guest room" }).click();
  await hema.getByRole("group", { name: "Days" }).getByRole("button").nth(1).click();
  await hema.getByRole("button", { name: /^Book / }).click();
  await hema.getByRole("dialog").getByLabel("How many people").fill("2");
  await hema.getByRole("dialog").getByRole("button", { name: "Book", exact: true }).click();
  await hema.getByRole("button", { name: "Cancel this booking" }).click();
  await expect(hema.getByRole("dialog").getByText(/₹1,200.00/)).toBeVisible();
  await hema.getByRole("dialog").getByRole("button", { name: "Cancel the booking" }).click();
  await expect(hema.getByText("The booking was cancelled.")).toBeVisible();

  const manoj = await (await browser.newContext()).newPage();
  await signIn(manoj, "maintenance@example.com");
  await heading(manoj, /^Hello/);
  await manoj.goto(new URL(hema.url()).pathname);
  await manoj.getByRole("button", { name: "Lower the costs" }).click();
  const dialog = manoj.getByRole("dialog");
  await expect(dialog.getByText("It cancelled late and has to pay ₹1,200.00 now.")).toBeVisible();
  await dialog.getByLabel("Reason").fill("An illness in the family");
  await inspect(manoj, "place-lower-costs");
  await dialog.getByRole("button", { name: "Lower the costs" }).click();
  await expect(manoj.getByText("The home was told that it pays less.")).toBeVisible();
  await expect(manoj.getByRole("button", { name: "Lower the costs" })).toHaveCount(0);
  await expect(manoj.getByText("Costs lowered")).toBeVisible();
});

test("the pay of the staff comes into the books and is paid out", async () => {
  await treasurer.goto("/staff/payroll");
  await treasurer
    .getByRole("row", { name: /Approved/ })
    .getByRole("link")
    .click();
  // The approval made the entry, and somebody else posts it.
  await treasurer.getByRole("link", { name: "Open the waiting entry" }).click();
  const dialog = treasurer.getByRole("dialog");
  await treasurer.getByRole("button", { name: "Post", exact: true }).click();
  await dialog.getByRole("button", { name: "Post", exact: true }).click();
  await expect(treasurer.getByRole("button", { name: "Post", exact: true })).toHaveCount(0);
  await treasurer.goBack();
  await expect(treasurer.getByText(/^Counted as owed to the staff on/)).toBeVisible();
  await inspect(treasurer, "staff-pay-in-books");
  await treasurer.getByRole("button", { name: "Enter that it was paid out" }).click();
  await dialog.getByLabel(/^Paid from/).selectOption({ index: 1 });
  await inspect(treasurer, "staff-pay-paid-out");
  await dialog.getByRole("button", { name: "Make the entry" }).click();
  await expect(treasurer.getByText(/^The entry that it was paid out waits/)).toBeVisible();
});

test("the treasurer reads their screens in Hindi", async () => {
  test.setTimeout(240_000);
  await readInHindi(treasurer, ["/"], true);
});
