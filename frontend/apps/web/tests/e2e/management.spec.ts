import { expect, inspect, signIn, test, turnOnTwoStep } from "./kit";
import { readInHindi } from "./hindi";

test("a society hires a management company and ends it again", async ({ page, browser }) => {
  test.setTimeout(180_000);
  await signIn(page, "sunrise.office@example.com");
  await turnOnTwoStep(page);
  const dialog = page.getByRole("dialog");
  await page.getByRole("link", { name: "Society details" }).click();
  await page.getByRole("button", { name: "Give a company access" }).click();
  await dialog.getByLabel("Company code").fill("sunrise");
  await dialog.getByRole("button", { name: "Offer access" }).click();
  await expect(dialog.getByText("No other management company uses this code.")).toBeVisible();
  await inspect(page, "offer-access");
  await dialog.getByLabel("Company code").fill("bright-homes");
  await dialog.getByRole("button", { name: "Offer access" }).click();
  await expect(page.getByText("Has not accepted yet")).toBeVisible();

  const company = await (await browser.newContext()).newPage();
  await signIn(company, "bright.admin@example.com");
  await turnOnTwoStep(company);
  const answer = company.getByRole("dialog");
  await company.getByRole("link", { name: "Companies" }).click();
  await company.getByRole("button", { name: "Add company" }).click();
  await answer.getByLabel("Company name").fill("Bright Homes South");
  await answer.getByRole("button", { name: "Add company" }).click();
  await expect(company.getByRole("row", { name: /Bright Homes South/ })).toBeVisible();
  await inspect(company, "companies");
  await company.getByRole("link", { name: "Societies of others" }).click();
  await expect(company.getByText("bright-homes")).toBeVisible();
  await inspect(company, "offered-society");
  await company.getByRole("button", { name: "Accept" }).click();
  await answer.getByRole("button", { name: "Accept" }).click();
  await company.getByRole("button", { name: "Send someone" }).click();
  await answer.getByLabel("Person").selectOption("Wasim Worker");
  await answer.getByLabel(/Role in Sunrise/).selectOption("Maintenance manager");
  await inspect(company, "send-someone");
  await answer.getByRole("button", { name: "Send" }).click();
  await expect(company.getByText("Wasim Worker: Maintenance manager")).toBeVisible();
  await inspect(company, "managed-societies");

  const worker = await (await browser.newContext()).newPage();
  await signIn(worker, "bright.staff@example.com");
  await worker.getByRole("button", { name: /Sunrise Cooperative Housing Society/ }).click();
  await expect(worker.getByRole("heading", { name: "Hello, Wasim Worker" })).toBeVisible();

  await page.reload();
  await expect(page.getByText("Wasim Worker: Maintenance manager")).toBeVisible();
  await inspect(page, "society-management");
  await page.getByRole("link", { name: "People" }).click();
  await expect(
    page.getByRole("row", { name: /Wasim Worker.*Sent by the management company/ }),
  ).toBeVisible();
  await page.getByRole("link", { name: "Society details" }).click();
  await page.getByRole("button", { name: "End access" }).click();
  await dialog.getByLabel("Reason").fill("The contract ended");
  await dialog.getByRole("button", { name: "End access" }).click();
  await expect(page.getByText("Bright Homes Management no longer has access.")).toBeVisible();

  await worker.reload();
  await expect(worker.getByText("Sunrise Cooperative Housing Society")).toHaveCount(0);
  await company.reload();
  await expect(company.getByText("Reason: The contract ended")).toBeVisible();
  await readInHindi(company, ["/"], true);
});
