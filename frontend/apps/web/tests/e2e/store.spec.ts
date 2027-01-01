import type { Page } from "@playwright/test";

import { emailed, expect, inspect, signIn, test } from "./kit";

test.setTimeout(120_000);

const phone = { viewport: { width: 360, height: 740 }, hasTouch: true };
const heading = (page: Page, name: string | RegExp) =>
  expect(page.getByRole("heading", { level: 1, name })).toBeVisible();

test("anybody can read about privacy and how to delete an account", async ({ browser }) => {
  const page = await (await browser.newContext(phone)).newPage();
  await page.goto("/login");
  await page.getByRole("link", { name: "Privacy" }).click();
  await heading(page, "Privacy");
  await expect(page.getByText("This is a draft.")).toBeVisible();
  await inspect(page, "phone-privacy");
  await page.getByRole("link", { name: "Delete your account" }).click();
  await heading(page, "Delete your account");
  await inspect(page, "phone-delete-account");
  // It leads to the sign-in, and from there to the screen that does it.
  await page.getByRole("link", { name: "Sign in and delete it" }).click();
  await heading(page, "Sign in");
  await page.context().close();
});

test("somebody deletes their account and cannot sign in again", async ({ page }) => {
  await signIn(page, "driver@example.com");
  await heading(page, "My work");
  await page.goto("/security");
  await page.getByRole("link", { name: "Delete your account" }).click();
  await heading(page, "Delete your account");
  await expect(page.getByText("Bills and payments, because")).toBeVisible();
  await inspect(page, "delete-my-account");
  await page.getByRole("button", { name: "Delete your account" }).click();
  const form = page.getByRole("dialog");
  await form.getByLabel("Password").fill("not my password");
  await form.getByRole("button", { name: "Delete the account" }).click();
  await expect(form.getByText(/password/i).nth(1)).toBeVisible();
  await inspect(page, "delete-my-account-form");
  await form.getByLabel("Password").fill("communityos-dev");
  await form.getByRole("button", { name: "Delete the account" }).click();
  await heading(page, "Your account is deleted");
  await inspect(page, "account-deleted");
  expect(await emailed("driver@example.com", "account is deleted")).toContain(
    "You deleted your account.",
  );
  await signIn(page, "driver@example.com");
  await expect(page.getByRole("alert")).toBeVisible();
});

test("a resident agrees to the house rules before the first advert", async ({ page }) => {
  await signIn(page, "owner@example.com");
  await heading(page, /^Hello/);
  await page.goto("/adverts");
  await page.getByRole("button", { name: "Write an advert" }).click();
  const form = page.getByRole("dialog");
  await expect(form.getByRole("heading", { name: "Before you write" })).toBeVisible();
  await expect(form.getByText("No medicine, no alcohol and no weapons.")).toBeVisible();
  await inspect(page, "rules-first");
  await form.getByRole("button", { name: "I agree" }).click();
  await form.getByLabel("Title").fill("Chair");
  await form
    .getByLabel("Description")
    .fill("Only an idi0t would not take it. What a b1tch of a chair.");
  await form.getByRole("button", { name: "Publish" }).click();
  await expect(form.getByText(/^This word is not allowed here:/)).toBeVisible();
  await inspect(page, "word-refused");
  await form.getByRole("button", { name: "Cancel" }).click();
  await page.getByRole("button", { name: "Write an advert" }).click();
  await expect(form.getByLabel("Title")).toBeVisible();
});
