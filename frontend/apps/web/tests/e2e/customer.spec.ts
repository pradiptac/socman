import { emailedLink, expect, inspect, signIn, test, turnOnTwoStep } from "./kit";
import { readInHindi } from "./hindi";

// One story, from a new customer to its suspension. It runs in two browsers: platform staff and customer.
test("platform staff create a customer, whose administrator sets it up", async ({
  page,
  browser,
}) => {
  test.setTimeout(150_000);
  const admin = `admin-${Date.now()}@example.com`;
  const chosen = "four unrelated words here";

  await signIn(page, "platform@example.com");
  await expect(page.getByText("Your role needs two-step verification.")).toBeVisible();
  await expect(page.getByRole("navigation").getByRole("link")).toHaveCount(0);
  await turnOnTwoStep(page);
  await page.getByRole("link", { name: "Customer accounts" }).click();
  await expect(page.getByRole("row", { name: /Greenfield Property/ })).toBeVisible();
  await inspect(page, "accounts");

  await page.getByRole("button", { name: "Create account" }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel("Account name").fill("Hillside Estates");
  await dialog.getByLabel("Code").fill("greenfield");
  await dialog.getByLabel("Name", { exact: true }).fill("Harini Admin");
  await dialog.getByLabel("Email").fill(admin);
  await inspect(page, "create-account");
  await dialog.getByRole("button", { name: "Create account" }).click();
  await expect(dialog.getByText("This code is already used.")).toBeVisible();
  await dialog.getByLabel("Code").fill("hillside");
  await dialog.getByRole("button", { name: "Create account" }).click();
  await expect(page.getByText("Hillside Estates was created.")).toBeVisible();
  await page.getByRole("button", { name: "Activate Hillside Estates" }).click();
  await page.getByRole("button", { name: "Activate account" }).click();
  await expect(page.getByText("Hillside Estates is active.")).toBeVisible();

  const customer = await (await browser.newContext()).newPage();
  await customer.goto(await emailedLink(admin));
  await inspect(customer, "set-password");
  await customer.getByLabel("New password").fill(chosen);
  await customer.getByLabel("Repeat the password").fill(chosen);
  await customer.getByRole("button", { name: "Save password" }).click();
  await expect(customer.getByRole("heading", { name: "Your password is set" })).toBeVisible();
  expect(customer.url()).not.toContain("token");
  await signIn(customer, admin, chosen);
  const codes = await turnOnTwoStep(customer, chosen);
  expect(codes.length).toBeGreaterThanOrEqual(8);
  await customer.getByRole("link", { name: "Societies", exact: true }).click();
  await expect(customer.getByText("There are no societies yet.")).toBeVisible();
  await customer.getByRole("button", { name: "Add society" }).click();
  await customer.getByLabel("Society name").fill("Hillside One");
  await customer.getByLabel("Code", { exact: true }).fill("hillside-one");
  await customer.getByLabel("Region code").fill("Karnataka");
  await customer.getByRole("dialog").getByRole("button", { name: "Add society" }).click();
  await expect(customer.getByText("Use a country or region code, such as IN-KA.")).toBeVisible();
  await customer.getByLabel("Region code").fill("IN-KA");
  await customer.getByRole("dialog").getByRole("button", { name: "Add society" }).click();
  await customer.getByRole("link", { name: "Hillside One" }).click();
  await customer.getByLabel("Registered name").fill("Hillside One Owners Association");
  await customer.getByRole("button", { name: "Save changes" }).click();
  await expect(customer.getByText("Changes saved.")).toBeVisible();
  await inspect(customer, "society-details");
  await customer.getByRole("link", { name: "Audit trail" }).click();
  await expect(customer.getByText("Added a society: Hillside One")).toBeVisible();
  await inspect(customer, "audit");

  // A recovery code replaces the phone, once.
  await customer.getByRole("button", { name: "Sign out" }).click();
  await signIn(customer, admin, chosen);
  await expect(customer.getByRole("heading", { name: "Enter your code" })).toBeVisible();
  await inspect(customer, "verify");
  await customer.getByLabel("Code").fill("000000");
  await customer.getByRole("button", { name: "Continue" }).click();
  await expect(customer.getByText("This code is not correct.")).toBeVisible();
  await customer.getByLabel("Code").fill(codes[0]!);
  await customer.getByRole("button", { name: "Continue" }).click();
  await customer.getByRole("button", { name: "All societies of this account" }).click();
  await expect(customer.getByRole("heading", { name: "Societies" })).toBeVisible();

  await page.getByRole("button", { name: "Suspend Hillside Estates" }).click();
  await page.getByLabel("Reason").fill("Contract ended");
  await page.getByRole("button", { name: "Suspend account" }).click();
  await expect(page.getByText("Hillside Estates is suspended.")).toBeVisible();
  await customer.reload();
  await expect(customer.getByText("This account is suspended.")).toBeVisible();
  await expect(customer.getByRole("button", { name: "Add society" })).toHaveCount(0);
  await inspect(customer, "suspended");

  // How each society gets on, in numbers.
  await page.getByRole("link", { name: "Societies in use" }).click();
  await inspect(page, "societies-in-use");
  await page.getByRole("link", { name: "Lakeview Residency" }).click();
  await expect(page.getByRole("heading", { name: "What they use" })).toBeVisible();
  await expect(page.getByText("Visits at the gate")).toBeVisible();
  await inspect(page, "society-in-use");

  await page.getByRole("link", { name: "Audit trail" }).click();
  await expect(page.getByText("Reason: Contract ended")).toBeVisible();
  await readInHindi(page, ["/"], true);
});
