import { emailed, expect, inspect, signIn, test, turnOnTwoStep } from "./kit";

test("two of our staff let somebody back in who lost their phone", async ({ page, browser }) => {
  test.setTimeout(60_000);
  const someone = async (email: string) => {
    const context = await browser.newContext();
    const theirs = await context.newPage();
    await signIn(theirs, email);
    return theirs;
  };
  const auditor = await someone("auditor@example.com");
  await turnOnTwoStep(auditor);
  await auditor.context().close();
  // Later. The request stops if somebody is seen after it.
  await page.waitForTimeout(1500);

  await signIn(page, "helpdesk@example.com");
  await turnOnTwoStep(page);
  const dialog = page.getByRole("dialog");
  await page.getByRole("link", { name: "Account recovery" }).click();
  await page.getByRole("button", { name: "Let somebody back in" }).click();
  await dialog.getByLabel("Email they sign in with").fill("auditor@example.com");
  await dialog.getByLabel("What happened").fill("The phone fell into a lake");
  await dialog.getByLabel("How you checked who it is").fill("Met in the office");
  await inspect(page, "ask-recovery");
  await dialog.getByRole("button", { name: "Ask a colleague" }).click();
  await expect(page.getByText("The person was told, and a colleague has to decide.")).toBeVisible();
  await expect(page.getByRole("button", { name: /^Let in/ })).toHaveCount(0);
  expect(
    await emailed("auditor@example.com", "asked to remove your two-step verification"),
  ).toContain("If it was not you, sign in as usual now");

  await page.getByRole("link", { name: "Customer accounts" }).click();
  await page.getByRole("link", { name: "Coastal Property Services" }).click();
  await page.getByRole("button", { name: "Name a new administrator" }).click();
  await inspect(page, "new-administrator");
  await dialog.getByRole("button", { name: "Cancel" }).click();

  const operations = await someone("operations@example.com");
  await turnOnTwoStep(operations);
  await operations.getByRole("link", { name: "Account recovery" }).click();
  await operations.setViewportSize({ width: 390, height: 844 });
  await inspect(operations, "recoveries");
  await operations.getByRole("button", { name: "Let in Asif Auditor" }).click();
  await inspect(operations, "let-in");
  await operations.getByRole("dialog").getByRole("button", { name: "Let in" }).click();
  await expect(
    operations.getByText("Asif Auditor got an email with a link to choose a new password."),
  ).toBeVisible();

  await expect
    .poll(() => emailed("auditor@example.com", "Reset your CommunityOS password"))
    .toContain("/set-password#token=");
});
