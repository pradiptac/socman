import { expect, inspect, signIn, test } from "./kit";

test("everybody arranges their own start page", async ({ page }) => {
  await signIn(page, "palm.resident@example.com");
  await page.getByRole("button", { name: "Arrange this page" }).click();
  const dialog = page.getByRole("dialog");
  // What waits for the person can move, but not go.
  await expect(dialog.getByLabel("For you", { exact: true })).toBeDisabled();
  await dialog.getByLabel("What you need most", { exact: true }).uncheck();
  await dialog.getByRole("button", { name: "Move up: Notices" }).click();
  await inspect(page, "arrange-home");
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(page.getByText("Your page was arranged.")).toBeVisible();
  await page.reload();
  await expect(page.getByRole("heading", { name: "Notices" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Ask for a repair" })).toHaveCount(0);
  await expect(page.getByRole("link", { name: /^Emergency/ })).toBeVisible();

  await page.setViewportSize({ width: 360, height: 740 });
  await page.getByRole("button", { name: "Arrange this page" }).click();
  await inspect(page, "phone-arrange-home");
  await dialog.getByRole("button", { name: "Back to the usual order" }).click();
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(page.getByRole("link", { name: "Ask for a repair" })).toBeVisible();
});
