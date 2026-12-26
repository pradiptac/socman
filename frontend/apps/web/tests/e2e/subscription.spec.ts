import { emailed, emailedLink, expect, inspect, signIn, test, turnOnTwoStep } from "./kit";

// Hilltop did not choose a plan in its trial. It does now, gets an invoice and pays it.
test("a customer chooses a plan and pays for it", async ({ page, browser }) => {
  test.setTimeout(90_000);
  await signIn(page, "prices@example.com");
  await turnOnTwoStep(page);
  const dialog = page.getByRole("dialog");
  await page.getByRole("link", { name: "Plans and prices" }).click();
  await expect(page.getByRole("heading", { name: "Complete" })).toBeVisible();
  await inspect(page, "pricing");
  await page.getByRole("button", { name: "Change Basic" }).click();
  await dialog.getByLabel("Clubs").check();
  await dialog.getByRole("button", { name: "Save changes" }).click();
  await expect(dialog.getByText(/does not work without/)).toBeVisible();
  await inspect(page, "change-plan");
  await dialog.getByLabel("Clubs").uncheck();
  await dialog.getByLabel("Description").fill("Units, residents, notices and the gate");
  await dialog.getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByText("Basic was changed.")).toBeVisible();
  await page.getByRole("button", { name: "Enter a price for Basic" }).click();
  await dialog.getByRole("button", { name: "Enter price" }).click();
  await expect(dialog.getByText("Enter an amount, such as 12.50.")).toBeVisible();
  await inspect(page, "enter-price");
  await dialog.getByLabel("For one unit each month").fill("12.50");
  await dialog.getByLabel("A society pays at least, each month").fill("100");
  await dialog.getByRole("button", { name: "Enter price" }).click();
  await expect(page.getByText("The price of Basic was entered.")).toBeVisible();
  const included = page.getByRole("region", { name: "On the invoices" });
  await included.getByRole("button", { name: "Change" }).click();
  await dialog.getByLabel("Days to pay").fill("120");
  await dialog.getByRole("button", { name: "Save changes" }).click();
  await expect(dialog.getByText("Enter a number from 0 to 90.")).toBeVisible();
  await inspect(page, "invoice-settings");
  await dialog.getByRole("button", { name: "Cancel" }).click();

  const customer = await (await browser.newContext()).newPage();
  const ask = customer.getByRole("dialog");
  await signIn(customer, "hilltop.admin@example.com");
  await customer.getByRole("button", { name: /All societies of this account/ }).click();
  await turnOnTwoStep(customer);
  await customer.getByRole("link", { name: "Societies", exact: true }).click();
  await expect(customer.getByText(/no plan was chosen.*The gate keeps working/)).toBeVisible();
  await customer.getByRole("link", { name: "See plan and invoices" }).click();
  await expect(customer.getByText("With your units: ₹150.00 a month")).toBeVisible();
  await inspect(customer, "plan-needed");
  await customer.getByRole("button", { name: "Choose Basic" }).click();
  await expect(ask.getByText(/Then .*Clubs.* can no longer be used/)).toBeVisible();
  await inspect(customer, "choose-plan");
  await ask.getByRole("button", { name: "Choose it" }).click();
  await expect(customer.getByText("Basic was chosen.")).toBeVisible();
  await expect(customer.getByText("Basic, paid monthly")).toBeVisible();
  await inspect(customer, "plan");
  await customer.setViewportSize({ width: 390, height: 844 });
  await customer.evaluate(() => window.scrollTo(0, 0)); // Nothing may lie half under the header.
  await inspect(customer, "phone-plan");
  await customer.setViewportSize({ width: 1280, height: 720 });
  const link = customer.getByRole("link", { name: /^DEV-/ });
  const number = await link.innerText();
  await link.click();
  await expect(customer.getByRole("heading", { name: `Invoice ${number}` })).toBeVisible();
  await expect(customer.getByText("12 units on")).toBeVisible();
  await inspect(customer, "plan-invoice");
  expect(await emailedLink("hilltop.admin@example.com", number)).toContain("/plan/invoices/");

  const billing = await (await browser.newContext()).newPage();
  const enter = billing.getByRole("dialog");
  await signIn(billing, "billing@example.com");
  await turnOnTwoStep(billing);
  await billing.getByRole("link", { name: "Invoices", exact: true }).click();
  await expect(billing.getByRole("row", { name: new RegExp(number) })).toBeVisible();
  await inspect(billing, "all-invoices");
  await billing.getByRole("link", { name: "Customer accounts" }).click();
  await billing.getByRole("link", { name: "Hilltop Court" }).click();
  await expect(billing.getByRole("heading", { name: "Hilltop Court" })).toBeVisible();
  await billing.getByRole("button", { name: "Enter a transfer" }).click();
  await enter.getByLabel("Amount in INR").fill("200");
  await enter.getByLabel("Reference").fill("NEFT 5511");
  await inspect(billing, "enter-transfer");
  await enter.getByRole("button", { name: "Enter transfer" }).click();
  await expect(billing.getByText("The transfer was entered.")).toBeVisible();
  await expect(billing.getByRole("row", { name: /NEFT 5511.*₹200.00.*₹50.00/ })).toBeVisible();
  await expect(billing.getByRole("row", { name: new RegExp(`${number}.*Paid`) })).toBeVisible();
  await inspect(billing, "account");
  await billing.setViewportSize({ width: 390, height: 844 });
  await inspect(billing, "phone-account");
  await billing.setViewportSize({ width: 1280, height: 720 });
  await billing.getByRole("button", { name: "Choose who gets the invoices" }).click();
  await expect(enter.getByLabel("Invoices go to")).toContainText("Coastal Property Services");
  await inspect(billing, "choose-reseller");
  await enter.getByRole("button", { name: "Cancel" }).click();
  await billing.getByRole("link", { name: number }).click();
  await billing.getByRole("button", { name: "Cancel this invoice" }).click();
  await enter.getByLabel("What happens then").selectOption("Let the customer off for this time");
  await enter.getByLabel("Reason").fill("Agreed on the phone");
  await inspect(billing, "cancel-invoice");
  await enter.getByRole("button", { name: "Cancel invoice" }).click();
  await expect(billing.getByText("The invoice was cancelled.")).toBeVisible();

  await customer.reload();
  await expect(customer.getByText("There is nothing to pay.")).toBeVisible();

  await page.getByRole("link", { name: "Installations" }).click();
  await expect(page.getByText("No customer has a system of their own.")).toBeVisible();
  await page.getByRole("button", { name: "Add installation" }).click();
  await dialog.getByLabel("Customer").selectOption("Hilltop Court");
  await dialog.getByLabel("Name").fill("Hilltop on its own");
  await dialog.getByLabel("Web address").fill("https://community.hilltop.example");
  await dialog.getByLabel("Region").fill("Mumbai");
  await dialog.getByLabel("Gate", { exact: true }).check();
  await inspect(page, "add-installation");
  await dialog.getByRole("button", { name: "Add installation" }).click();
  await expect(page.getByText("Hilltop on its own was added.")).toBeVisible();
  await page.getByRole("button", { name: "Enter a release for Hilltop" }).click();
  await dialog.getByLabel("Release").fill("0.11.0");
  await dialog.getByLabel("Database version").fill("19");
  await dialog.getByRole("button", { name: "Enter release" }).click();
  await expect(dialog.getByText("Make a backup and try it before you upgrade.")).toBeVisible();
  await inspect(page, "enter-release");
  await dialog.getByLabel("A backup was made before, and it was tried").check();
  await dialog.getByRole("button", { name: "Enter release" }).click();
  await expect(page.getByRole("row", { name: /0\.11\.0.*Omar Platform/ })).toBeVisible();
  await inspect(page, "installations");
  await page.setViewportSize({ width: 390, height: 844 });
  await inspect(page, "phone-installations");
});

test("a reseller chooses for a customer and gets the invoices", async ({ page }) => {
  await signIn(page, "coastal.admin@example.com");
  await turnOnTwoStep(page);
  await page.getByRole("link", { name: "Plan and invoices" }).click();
  await expect(page.getByRole("row", { name: /Maple Gardens.*None yet.*Trial/ })).toBeVisible();
  await inspect(page, "reseller-customers");
  await page.getByRole("link", { name: "Maple Gardens" }).click();
  await page.getByLabel("Yearly").check();
  await page.getByRole("button", { name: "Choose Standard" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Choose it" }).click();
  await expect(page.getByText("Standard was chosen for Maple Gardens.")).toBeVisible();
  await expect(page.getByText(/Then Standard, paid yearly, starts/)).toBeVisible();
  await inspect(page, "customer-of-reseller");
});

test("support looks into a society only after its administrator agrees", async ({
  page,
  browser,
}) => {
  test.setTimeout(60_000);
  await signIn(page, "support@example.com");
  await turnOnTwoStep(page);
  const dialog = page.getByRole("dialog");
  await page.getByRole("link", { name: "Customer accounts" }).click();
  await page.getByRole("link", { name: "Maple Gardens" }).click();
  // Support sees neither prices nor invoices.
  await expect(page.getByRole("heading", { name: "Invoices" })).toHaveCount(0);
  await page.getByRole("button", { name: "Ask to look inside" }).click();
  await dialog.getByLabel("Society").selectOption("Maple Gardens");
  await dialog.getByLabel("Why you have to look").fill("You told us that a unit is missing");
  await inspect(page, "ask-support-access");
  await dialog.getByRole("button", { name: "Ask", exact: true }).click();
  await expect(page.getByText("The administrators of the account were asked.")).toBeVisible();
  await page.getByRole("link", { name: "Support access" }).click();
  await expect(page.getByText("Waits for an answer")).toBeVisible();
  await expect(page.getByRole("button", { name: /Look inside/ })).toHaveCount(0);

  expect(await emailed("maple.admin@example.com", "support asks to look into")).toContain(
    "You told us that a unit is missing",
  );
  const customer = await (await browser.newContext()).newPage();
  const answer = customer.getByRole("dialog");
  await signIn(customer, "maple.admin@example.com");
  await customer.getByRole("button", { name: /All societies of this account/ }).click();
  await turnOnTwoStep(customer);
  await customer.getByRole("link", { name: "Plan and invoices" }).click();
  await expect(customer.getByText("Coastal Property Services")).toBeVisible();
  await expect(customer.getByText("₹")).toHaveCount(0);
  await customer.getByRole("link", { name: "Support access" }).click();
  await inspect(customer, "support-request");
  await customer.getByRole("button", { name: "Agree to Sana Support" }).click();
  await inspect(customer, "agree-to-support");
  await answer.getByRole("button", { name: "Agree" }).click();
  await expect(customer.getByText("Open now")).toBeVisible();

  await page.reload();
  await page.getByRole("button", { name: "Look inside Maple Gardens" }).click();
  await expect(page.getByText("You are here as support")).toBeVisible();
  await inspect(page, "support-inside");
  await page.getByRole("link", { name: "Units" }).click();
  await expect(page.getByRole("link", { name: "M-101" })).toBeVisible();
  await expect(page.getByRole("button", { name: /Add/ })).toHaveCount(0);

  await customer.reload();
  await customer.getByRole("button", { name: "See what was opened in Maple Gardens" }).click();
  await expect(answer.getByText("See buildings and units").first()).toBeVisible();
  await inspect(customer, "support-looks");
  await answer.getByRole("button", { name: "Close" }).click();
  await customer.getByRole("button", { name: "End it now for Sana Support" }).click();
  await answer.getByRole("button", { name: "End it now" }).click();
  await expect(customer.getByText("The access has ended.")).toBeVisible();

  await page.reload();
  await expect(page.getByRole("link", { name: "M-101" })).toHaveCount(0);
});
