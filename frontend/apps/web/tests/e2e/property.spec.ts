import type { Browser, Page } from "@playwright/test";

import { emailedLink, expect, inspect, signIn, test, turnOnTwoStep } from "./kit";
import { readInHindi } from "./hindi";

test("a flat from its first owner to the next, and what its owner can see", async ({
  page,
  browser,
}) => {
  test.setTimeout(330_000);
  const email = `nina-${Date.now()}@example.com`;
  const secret = "four unrelated words here";
  const menu = page.getByRole("navigation", { name: "Main" });
  const dialog = page.getByRole("dialog");
  await signIn(page, "lakeview.admin@example.com");
  await turnOnTwoStep(page);
  await menu.getByRole("link", { name: "Home" }).click();
  await expect(page.getByText(/decisions? waits? for you/)).toBeVisible();
  await inspect(page, "admin-home");

  // A tower and its units.
  await menu.getByRole("link", { name: "Units" }).click();
  await expect(page.getByRole("row", { name: /A-101.*Omana Owner, Oscar Owner/ })).toBeVisible();
  await inspect(page, "units");
  await page.getByRole("link", { name: "Buildings and new units" }).click();
  await page.getByRole("button", { name: "Add building" }).click();
  await dialog.getByLabel("Name").fill("Cedar");
  await dialog.getByLabel("Code").fill("C");
  await dialog.getByRole("button", { name: "Add building" }).click();
  await expect(page.getByText("Cedar was added.")).toBeVisible();
  await page.getByRole("button", { name: "Add several units to Cedar" }).click();
  await dialog.getByLabel("Last floor").fill("2");
  await dialog.getByLabel("Units per floor").fill("2");
  await expect(dialog.getByText("This adds 4 units: C-101, C-102, C-201, C-202.")).toBeVisible();
  await inspect(page, "add-units");
  await dialog.getByRole("button", { name: "Add units" }).click();
  await expect(page.getByText("4 units were added to Cedar.")).toBeVisible();
  await page.getByRole("button", { name: "Add one unit to Cedar" }).click();
  await dialog.getByLabel("Number").fill("C-101");
  await dialog.getByRole("button", { name: "Add unit" }).click();
  await expect(dialog.getByText("The number C-101 is already used in this society.")).toBeVisible();
  await dialog.getByLabel("Number").fill("C-001");
  await dialog.getByLabel("Floor").fill("0");
  await dialog.getByRole("button", { name: "Add unit" }).click();
  await page.getByRole("button", { name: "Name a floor of Cedar" }).click();
  await dialog.getByLabel("Floor").selectOption("Ground floor");
  await dialog.getByLabel("Name", { exact: true }).fill("Podium");
  await dialog.getByRole("button", { name: "Save name" }).click();
  await expect(page.getByText("The floor is now called Podium.")).toBeVisible();
  await inspect(page, "buildings");

  // Its first owner.
  await menu.getByRole("link", { name: "Residents" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Residents" })).toBeVisible();
  await inspect(page, "residents");
  await page.getByRole("button", { name: "Add resident" }).click();
  await dialog.getByLabel("Name").fill("Nina Neighbour");
  await dialog.getByLabel("Email").fill(email);
  await dialog.getByRole("button", { name: "Add resident" }).click();
  await expect(page.getByRole("heading", { name: "Nina Neighbour" })).toBeVisible();
  const person = page.url();

  await menu.getByRole("link", { name: "Units" }).click();
  await page.getByRole("searchbox").fill("c-101");
  await page.getByRole("link", { name: "C-101" }).click();
  await expect(page.getByText("The unit is vacant.")).toBeVisible();
  const unit = page.url();
  await page.getByRole("button", { name: "Add owner" }).click();
  await dialog.getByRole("button", { name: "Add owner" }).click();
  await expect(dialog.getByText("Choose a person.")).toBeVisible();
  await dialog.getByRole("searchbox").fill("nina");
  await inspect(page, "add-owner");
  await dialog.getByRole("button", { name: /Nina Neighbour/ }).click();
  await dialog.getByLabel("Share").fill("100");
  await dialog.getByLabel("Owner since").fill("2024-01-01");
  await dialog.getByRole("button", { name: "Add owner" }).click();
  await expect(page.getByText("Waiting for verification")).toBeVisible();
  await page.getByRole("button", { name: "Attach proof for Nina Neighbour" }).click();
  await dialog.getByLabel("File").setInputFiles({
    name: "sale deed.pdf",
    mimeType: "application/pdf",
    buffer: Buffer.from("%PDF-1.4\n%%EOF\n"),
  });
  await inspect(page, "attach-proof");
  await dialog.getByRole("button", { name: "Attach proof" }).click();
  await expect(page.getByText("The proof was attached.")).toBeVisible();
  const download = page.waitForEvent("download");
  await page.getByRole("button", { name: "Download proof for Nina Neighbour" }).click();
  expect((await download).suggestedFilename()).toBe("sale deed.pdf");

  await menu.getByRole("link", { name: "Approvals" }).click();
  await expect(page.getByRole("row", { name: /Ownership of C-101/ })).toBeVisible();
  await inspect(page, "approvals");
  await page.getByRole("link", { name: "Ownership of C-101" }).click();
  await page.getByRole("button", { name: "Verify Nina Neighbour" }).click();
  await dialog.getByRole("button", { name: "Verify owner" }).click();
  await expect(page.getByText("Nina Neighbour is a verified owner of C-101.")).toBeVisible();

  // The owner gets a login and sees the flat, and nobody else's.
  await page.goto(person);
  await page.getByRole("button", { name: "Invite to sign in" }).click();
  await dialog.getByRole("button", { name: "Send invitation" }).click();
  await expect(page.getByText("Invited, no password yet")).toBeVisible();
  await inspect(page, "resident");
  const owner = await (await browser.newContext()).newPage();
  await owner.goto(await emailedLink(email));
  await owner.getByLabel("New password").fill(secret);
  await owner.getByLabel("Repeat the password").fill(secret);
  await owner.getByRole("button", { name: "Save password" }).click();
  await expect(owner.getByRole("heading", { name: "Your password is set" })).toBeVisible();
  await signIn(owner, email, secret);
  await expect(owner.getByRole("heading", { name: "Hello, Nina Neighbour" })).toBeVisible();
  await owner.getByRole("link", { name: "C-101" }).click();
  await expect(owner.getByText("Since Jan 1, 2024")).toBeVisible();
  await expect(owner.getByRole("button", { name: /owner/i })).toHaveCount(0);
  await inspect(owner, "own-unit");
  await owner.getByRole("navigation").getByRole("link", { name: "Your units" }).click();
  await expect(owner.getByRole("heading", { name: "Your units" })).toBeVisible();
  await expect(owner.getByRole("row")).toHaveCount(2); // Its heading and C-101.

  // They move in with someone, and later sell and move out.
  await page.goto(unit);
  await page.getByRole("button", { name: "Record a move-in" }).click();
  await dialog.getByLabel("Day of the move").fill("2024-02-01");
  await dialog.getByRole("searchbox").fill("nina");
  await dialog.getByRole("button", { name: /Nina Neighbour/ }).click();
  await dialog.getByRole("searchbox").fill("ira");
  await dialog.getByRole("button", { name: /Ira Resident/ }).click();
  await dialog.getByLabel("Relationship of Ira Resident").selectOption("Flatmate");
  await inspect(page, "move-in");
  await dialog.getByRole("button", { name: "Record move-in" }).click();
  await expect(page.getByRole("row", { name: /Ira Resident Flatmate/ })).toBeVisible();
  await inspect(page, "unit");
  const desktop = page.viewportSize()!;
  await page.setViewportSize({ width: 360, height: 740 });
  await inspect(page, "phone-unit-admin");
  await page.setViewportSize(desktop);
  await owner.goto(unit);
  await expect(owner.getByRole("row", { name: /Ira Resident/ })).toBeVisible();

  await page.getByRole("button", { name: "Transfer ownership" }).click();
  await dialog.getByLabel("Date of transfer").fill("2025-06-01");
  await dialog.getByRole("searchbox").fill("bright");
  await dialog.getByRole("button", { name: /Bright Homes LLP/ }).click();
  await inspect(page, "transfer");
  await dialog.getByRole("button", { name: "Transfer ownership" }).click();
  await expect(page.getByText("C-101 was transferred.")).toBeVisible();
  await page.getByText("Earlier owners and rejected entries (1)").click();
  await expect(
    page.getByRole("row", { name: /Nina Neighbour 100% Jan 1, 2024 to Jun 1, 2025/ }),
  ).toBeVisible();
  await owner.goto(unit); // Still lives there.
  await expect(owner.getByRole("heading", { name: "C-101" })).toBeVisible();
  await page.getByRole("button", { name: "Record a move-out" }).click();
  await dialog.getByRole("button", { name: "Record move-out" }).click();
  await expect(page.getByText("The unit is vacant.")).toBeVisible();
  await expect(page.getByText("Earlier occupants (1)")).toBeVisible();
  await owner.goto(unit);
  await expect(owner.getByRole("heading", { name: "Choose a workspace" })).toBeVisible();
  await expect(owner.getByText("C-101")).toHaveCount(0);
  await inspect(owner, "no-workspace");

  // Every step is on record, the look at the document included.
  await menu.getByRole("link", { name: "Audit trail" }).click();
  await expect(page.getByText("Opened a proof of ownership: C-101")).toBeVisible();
  await expect(page.getByText("Transferred a unit to new owners: C-101")).toBeVisible();

  await keepsAnAgreement(page, browser);
  await readInHindi(page, ["/"], true);
});

test("a resident reads their flat on a phone", async ({ browser }) => {
  const context = await browser.newContext({
    viewport: { width: 360, height: 740 },
    hasTouch: true,
  });
  const page = await context.newPage();
  await signIn(page, "owner@example.com");
  await expect(page.getByRole("heading", { name: "Hello, Omana Owner" })).toBeVisible();
  await inspect(page, "phone-resident-home");
  await page.getByRole("link", { name: "A-101" }).click();
  await expect(page.getByText("Oscar Owner")).toBeVisible();
  await expect(page.getByText("Rented")).toBeVisible();
  // They own the flat but do not live there, so who does is not theirs to read.
  await expect(page.getByText("Rohan Resident")).toHaveCount(0);
  await inspect(page, "phone-unit");
});

/** The office keeps a rental agreement, and sees what is open before a move. */
async function keepsAnAgreement(office: Page, browser: Browser) {
  const dialog = office.getByRole("dialog");
  await office.getByRole("link", { name: "Rental agreements" }).click();
  const row = office.getByRole("row", { name: /^A-101/ });
  await expect(row).toContainText("None entered");
  await inspect(office, "rental-agreements");
  await row.getByRole("link", { name: "A-101" }).click();
  await office.getByRole("button", { name: "Enter an agreement" }).click();
  const day = (ahead: number) =>
    new Date(Date.now() + ahead * 86_400_000).toISOString().slice(0, 10);
  await dialog.getByLabel("First day").fill(day(30));
  await dialog.getByLabel("Last day").fill(day(-300));
  await dialog.getByRole("button", { name: "Save agreement" }).click();
  await expect(dialog.getByText("Choose a day after the first one.")).toBeVisible();
  await dialog.getByLabel("First day").fill(day(-300));
  await dialog.getByLabel("Last day").fill(day(30));
  await inspect(office, "add-agreement");
  await dialog.getByRole("button", { name: "Save agreement" }).click();
  await expect(office.getByText("The agreement was entered.")).toBeVisible();
  await office.getByRole("button", { name: /^Attach the signed copy/ }).click();
  await dialog.getByLabel("File").setInputFiles({
    name: "agreement.pdf",
    mimeType: "application/pdf",
    buffer: Buffer.from("%PDF-1.7 agreement"),
  });
  await dialog.getByRole("button", { name: "Attach" }).click();
  await expect(office.getByText("The signed copy was attached.")).toBeVisible();
  await inspect(office, "unit-agreement");

  // Nothing holds a household back. The office only sees what is open.
  await office.getByRole("button", { name: "Record a move-out" }).click();
  await expect(dialog.getByText("You can go on all the same.")).toBeVisible();
  await dialog.getByRole("button", { name: /^Cancel (1 booking|\d+ bookings)$/ }).click();
  await expect(dialog.getByText(/^Cancel .* without a charge\?/)).toBeVisible();
  await inspect(office, "move-out-open");
  await dialog.getByRole("button", { name: "Keep them" }).click();
  await dialog.getByRole("button", { name: "Cancel", exact: true }).click();

  const tenant = await (
    await browser.newContext({ viewport: { width: 360, height: 740 }, hasTouch: true })
  ).newPage();
  await signIn(tenant, "resident@example.com");
  await tenant.getByRole("button", { name: /^Lakeview Residency/ }).click();
  await tenant.getByRole("link", { name: "A-101" }).first().click();
  await expect(tenant.getByRole("heading", { name: "Rental agreement" })).toBeVisible();
  await expect(tenant.getByText("Ends soon")).toBeVisible();
  await expect(tenant.getByRole("button", { name: /^Remove/ })).toHaveCount(0);
  await inspect(tenant, "phone-agreement");

  await office.getByRole("button", { name: /^Remove the agreement/ }).click();
  await dialog.getByLabel(/reason|why/i).fill("It was for another home.");
  await dialog.getByRole("button", { name: "Remove" }).click();
  await expect(office.getByText("Entered by mistake")).toBeVisible();
}
