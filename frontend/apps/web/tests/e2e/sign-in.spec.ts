import { expect, inspect, signIn, test } from "./kit";

test("explains a wrong password and keeps the email", async ({ page }) => {
  await page.goto("/login");
  await inspect(page, "login");
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page.getByLabel("Email")).toBeFocused();
  await signIn(page, "resident@example.com", "wrong password");
  await expect(page.getByRole("alert").first()).toHaveText("The email or password is not correct.");
  await expect(page.getByLabel("Email")).toHaveValue("resident@example.com");
});

test("a person of two societies chooses one and can change it", async ({ page }) => {
  await signIn(page, "resident@example.com");
  await expect(page.getByRole("heading", { name: "Choose a workspace" })).toBeVisible();
  await inspect(page, "workspaces");
  await page.getByRole("button", { name: "Lakeview Residency" }).click();
  await expect(page.getByRole("heading", { name: "Hello, Rohan Resident" })).toBeVisible();
  await expect(page.getByText("You are signed in to Lakeview Residency")).toBeVisible();
  await inspect(page, "resident-home");

  await page.getByRole("button", { name: "Change workspace" }).click();
  await inspect(page, "switch-workspace");
  await page.getByRole("button", { name: "Palm Grove Heights" }).click();
  await expect(page.getByText("You are signed in to Palm Grove Heights")).toBeVisible();
});

test("another tab follows when the workspace changes", async ({ context, page }) => {
  await signIn(page, "resident@example.com");
  await page.getByRole("button", { name: "Lakeview Residency" }).click();
  await expect(page.getByText("You are signed in to Lakeview Residency")).toBeVisible();
  const other = await context.newPage();
  await other.goto("/security");
  await expect(other.getByRole("button", { name: "Lakeview Residency" })).toBeVisible();

  await page.getByRole("button", { name: "Change workspace" }).click();
  await page.getByRole("button", { name: "Palm Grove Heights" }).click();
  await expect(other.getByRole("button", { name: "Palm Grove Heights" })).toBeVisible();
});

test("renews an expired session without a new sign-in", async ({ context, page }) => {
  await signIn(page, "resident@example.com");
  await page.getByRole("button", { name: "Lakeview Residency" }).click();
  await expect(page.getByRole("heading", { name: "Hello, Rohan Resident" })).toBeVisible();

  // A renewal that is cut off by leaving the page asks for a new sign-in (see docs/architecture/threat-model.md).
  await page.waitForLoadState("networkidle");
  await page.goto("about:blank");
  await context.clearCookies({ name: "cos_access" });
  await page.goto("/security");
  await expect(page.getByText("(this device)")).toBeVisible();

  await context.clearCookies();
  await page.reload();
  await expect(page).toHaveURL("/login?next=%2Fsecurity");
  await signIn(page, "resident@example.com");
  await page.goto("/login?next=%2F%2Fevil.example");
  await page.getByLabel("Email").fill("resident@example.com");
  await page.getByLabel("Password").fill("communityos-dev");
  await page.getByRole("button", { name: "Sign in" }).click();
  await page.getByRole("button", { name: "Lakeview Residency" }).click();
  await expect(page).toHaveURL("/");
});

test("a used or invented password link offers a new one", async ({ page }) => {
  await page.goto("/set-password#token=invented");
  await page.getByLabel("New password").fill("a perfectly good password");
  await page.getByLabel("Repeat the password").fill("a different password");
  await page.getByRole("button", { name: "Save password" }).click();
  await expect(page.getByText("The two passwords are different.")).toBeVisible();
  await page.getByLabel("Repeat the password").fill("a perfectly good password");
  await page.getByRole("button", { name: "Save password" }).click();
  await expect(page.getByRole("heading", { name: "This link no longer works" })).toBeVisible();
  await page.getByRole("link", { name: "Email me a new link" }).click();
  await page.getByLabel("Email").fill("nobody@example.com");
  await page.getByRole("button", { name: "Email me a link" }).click();
  await expect(page.getByRole("heading", { name: "Check your email" })).toBeVisible();
});

test("finds a screen by its name, and moves around on a phone", async ({ page, browser }) => {
  await signIn(page, "secretary@example.com");
  await expect(page.getByRole("link", { name: "Accounts" })).toBeVisible();
  const dialog = page.getByRole("dialog", { name: "Find a screen" });
  // The links are there a moment before the page answers to keys.
  await expect(async () => {
    await page.keyboard.press("Control+k");
    await expect(dialog).toBeVisible({ timeout: 1000 });
  }).toPass();
  await dialog.getByRole("combobox").fill("nothing like this");
  await expect(dialog.getByText("There is no such screen for you here.")).toBeVisible();
  await dialog.getByRole("combobox").fill("statem");
  await expect(dialog.getByRole("option")).toHaveCount(1);
  await inspect(page, "find-screen");
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL(/\/statements/);
  await expect(dialog).toBeHidden();

  const context = await browser.newContext({ viewport: { width: 360, height: 740 } });
  const phone = await context.newPage();
  await signIn(phone, "secretary@example.com");
  await expect(phone.getByRole("heading", { name: /^Hello/ })).toBeVisible();
  const menu = phone.getByRole("button", { name: "Menu" });
  await menu.click();
  await expect(
    phone.locator("#menu").getByRole("link", { name: "Reports", exact: true }),
  ).toBeVisible();
  await inspect(phone, "phone-menu-society");
  await phone.keyboard.press("Escape");
  await expect(menu).toHaveAttribute("aria-expanded", "false");
  await phone
    .getByRole("navigation", { name: "Shortcuts" })
    .getByRole("link", { name: /^Messages/ })
    .click();
  await expect(phone.getByRole("heading", { level: 1, name: "Messages" })).toBeVisible();
});
