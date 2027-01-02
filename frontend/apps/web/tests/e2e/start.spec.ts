import { expect, inspect, signIn, test, turnOnTwoStep } from "./kit";
import { readInHindi } from "./hindi";

const csv = (name: string, ...rows: string[]) => ({
  name,
  mimeType: "text/csv",
  buffer: Buffer.from(rows.join("\r\n")),
});

test("a society begins with its lists", async ({ page, browser }) => {
  test.setTimeout(90_000);
  await signIn(page, "willow.admin@example.com");
  await turnOnTwoStep(page);
  await page.getByRole("link", { name: "Bring in lists" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Bring in lists" })).toBeVisible();
  const template = page.waitForEvent("download");
  await page.getByRole("button", { name: "Get the empty table" }).click();
  expect((await template).suggestedFilename()).toBe("units.csv");
  await inspect(page, "bring-in");

  // Mistakes are named, and nothing is saved.
  const file = page.getByLabel("Your file", { exact: true });
  await file.setInputFiles(
    csv("wrong.csv", "Building,Unit,Type", "Elm,E-1,castle", "Elm,E-1,", ",E-3,"),
  );
  await expect(page.getByText("wrong.csv has 3 mistakes, so nothing was saved.")).toBeVisible();
  await expect(page.getByRole("row", { name: /3 Unit E-1 is in row 2 too/ })).toBeVisible();
  await inspect(page, "bring-in-mistakes");
  await page.setViewportSize({ width: 360, height: 740 });
  await inspect(page, "phone-bring-in-mistakes");
  await page.setViewportSize({ width: 1280, height: 720 });

  await file.setInputFiles(
    csv(
      "units.csv",
      "Building,Unit,Floor,Type,Area sq ft",
      "Elm,E-1,0,flat,900",
      "Elm,E-2,1,flat,900",
    ),
  );
  await expect(page.getByText("It brings 1 new building, 2 units.")).toBeVisible();
  await page.getByRole("button", { name: "Save all of it" }).click();
  await expect(page.getByText("Saved: 1 new building, 2 units.")).toBeVisible();

  await page.getByRole("radio", { name: "Owners and residents" }).check();
  await file.setInputFiles(
    csv(
      "people.csv",
      "Unit,Name,Email,Phone,Owner,Lives here,Relationship",
      "E-1,Asha Elm,asha.elm@example.com,9800000001,yes,yes,",
      "E-1,Arun Elm,,9800000002,no,yes,spouse",
      "E-2,Asha Elm,asha.elm@example.com,,yes,no,",
    ),
  );
  await expect(page.getByText("It brings 2 new people, 2 owners, 1 household.")).toBeVisible();
  await expect(page.getByRole("button", { name: "Save all of it" })).toBeDisabled();
  await page.getByRole("checkbox", { name: /We compared these owners/ }).check();
  await inspect(page, "bring-in-people");
  await page.getByRole("button", { name: "Save all of it" }).click();
  await expect(page.getByText("Saved: 2 new people")).toBeVisible();
  await page.getByRole("button", { name: "Invite everyone without a login" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Send invitations" }).click();
  await expect(page.getByText("1 invitation is on the way.")).toBeVisible();

  await page.getByRole("radio", { name: "Vehicles" }).check();
  await file.setInputFiles(csv("cars.csv", "Unit,Registration", "E-1,KA 05 W 1"));
  await page.getByRole("button", { name: "Save all of it" }).click();
  await expect(page.getByText("Saved: 1 vehicle.")).toBeVisible();

  // The unpaid dues wait for a second person like all bills.
  const treasurer = await (await browser.newContext()).newPage();
  await signIn(treasurer, "willow.treasurer@example.com");
  await turnOnTwoStep(treasurer);
  await treasurer.getByRole("link", { name: "Bring in lists" }).click();
  await expect(treasurer.getByText("The society has no books yet.")).toBeVisible();
  await treasurer.getByRole("link", { name: "Open them first" }).click();
  await treasurer.getByRole("button", { name: "Open the books" }).click();
  const dialog = treasurer.getByRole("dialog");
  await dialog.getByLabel("Registered name").fill("Willow Park Association");
  await dialog.getByRole("button", { name: "Open the books" }).click();
  await expect(treasurer.getByText("The books are open.")).toBeVisible();
  await treasurer.getByRole("link", { name: "Bring in lists" }).click();
  await treasurer
    .getByLabel("Your file", { exact: true })
    .setInputFiles(csv("dues.csv", "Unit,To pay", 'E-1,"12,500.50"', "E-2,0"));
  await expect(treasurer.getByText("It brings 1 bill of ₹12,500.50.")).toBeVisible();
  await inspect(treasurer, "bring-in-dues");
  await treasurer.getByRole("button", { name: "Save all of it" }).click();
  await treasurer.getByRole("link", { name: "Look at the bills" }).click();
  await expect(
    treasurer.getByRole("heading", { level: 1, name: "Dues from before" }),
  ).toBeVisible();

  await treasurer.getByRole("link", { name: "Bring in lists" }).click();
  await treasurer.getByRole("radio", { name: "Payments" }).check();
  await treasurer.getByLabel(/^Where the money arrived/).selectOption({ index: 1 });
  await treasurer
    .getByLabel("Your file", { exact: true })
    .setInputFiles(csv("paid.csv", "Unit,Amount,Date,Method", "E-1,5000,2026-12-30,cash"));
  await expect(treasurer.getByText(/It brings 1 payment/)).toBeVisible();
  await inspect(treasurer, "bring-in-payments");
  await treasurer.getByRole("button", { name: "Save all of it" }).click();
  await expect(treasurer.getByText(/^Saved: 1 payment/)).toBeVisible();

  // The bills of a month that another program made.
  await treasurer.getByRole("link", { name: "Bring in lists" }).click();
  await treasurer.getByRole("radio", { name: "Bills of a month" }).check();
  await treasurer
    .getByLabel("Your file", { exact: true })
    .setInputFiles(
      csv("bills.csv", "Unit,For,Amount", "E-1,Other income,100", "E-2,Other income,120.50"),
    );
  await inspect(treasurer, "bring-in-bills");
  await treasurer.getByRole("button", { name: "Save all of it" }).click();
  await treasurer.getByRole("link", { name: "Look at the bills" }).click();
  await expect(treasurer.getByRole("heading", { level: 1, name: /^Bills for/ })).toBeVisible();
  await expect(treasurer.getByRole("button", { name: "Prepare again" })).toHaveCount(0);
  await expect(treasurer.getByRole("button", { name: "Ask for approval" })).toBeVisible();
  await inspect(treasurer, "billing-run-file");
});

test("a society makes a role of its own", async ({ page }) => {
  await signIn(page, "willow.office@example.com");
  await turnOnTwoStep(page);

  // What a new society still has to enter. Lists of the test before have ticked off some of it.
  await page.getByRole("link", { name: "Home", exact: true }).click();
  await page.getByRole("link", { name: /of the first steps (is|are) open$/ }).click();
  await expect(page.getByRole("heading", { level: 1, name: "First steps" })).toBeVisible();
  const step = (name: string) => page.getByRole("listitem").filter({ hasText: name });
  await expect(step("Enter the homes").getByText("Done", { exact: true })).toBeVisible();
  await inspect(page, "setup");
  await expect(step("Send the first bills").getByText("The treasurer does this.")).toBeVisible();
  await expect(step("Send the first bills").getByRole("link")).toHaveCount(0);
  await step("Enter the emergency numbers").getByRole("button", { name: /^Skip/ }).click();
  await expect(step("Enter the emergency numbers").getByText("Skipped")).toBeVisible();
  await step("Enter the emergency numbers")
    .getByRole("button", { name: /^Take up/ })
    .click();
  await expect(
    step("Enter the emergency numbers").getByText("Open", { exact: true }),
  ).toBeVisible();
  await page.setViewportSize({ width: 360, height: 740 });
  await inspect(page, "phone-setup");
  await page.setViewportSize({ width: 1280, height: 720 });
  await page.getByRole("link", { name: "Roles" }).click();
  await page.getByRole("button", { name: "Make your own role" }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel("Name", { exact: true }).fill("Festival committee");
  await dialog.getByRole("button", { name: "Make role" }).click();
  await expect(dialog.getByText("Choose what this role may do.")).toBeVisible();
  await dialog.getByRole("group", { name: "Society" }).getByRole("checkbox").first().check();
  await inspect(page, "own-role");
  await dialog.getByRole("button", { name: "Make role" }).click();
  await expect(page.getByText("Festival committee was made.")).toBeVisible();
  await page.getByText("Festival committee", { exact: true }).click();
  await expect(page.getByText("Nobody has it now.")).toBeVisible();
  await inspect(page, "roles-own");
  await page.getByRole("button", { name: "Change this role" }).click();
  await dialog.getByLabel("Name", { exact: true }).fill("Festivals");
  await dialog.getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByText("Festivals was changed for everyone who has it.")).toBeVisible();

  await page.getByRole("link", { name: "People", exact: true }).click();
  await page.getByRole("button", { name: "Give a role to Wim Treasurer" }).click();
  await expect(dialog.getByLabel("Role").locator("option", { hasText: "Festivals" })).toHaveCount(
    1,
  );
  await dialog.getByRole("button", { name: "Cancel" }).click();

  await page.getByRole("link", { name: "Roles" }).click();
  await page.getByText("Festivals", { exact: true }).click();
  await page.getByRole("button", { name: "End this role" }).click();
  await dialog.getByRole("button", { name: "End role" }).click();
  await expect(page.getByText("The role Festivals has ended.")).toBeVisible();
  await readInHindi(page, ["/setup"]);
});

test("a notice and a document reach one unit", async ({ page, browser }) => {
  test.setTimeout(60_000);
  await signIn(page, "palm.secretary@example.com");
  const dialog = page.getByRole("dialog");
  const pick = async (code: string) => {
    await dialog.getByRole("searchbox").fill(code);
    await dialog.getByRole("button", { name: new RegExp(`^${code}`) }).click();
  };
  const write = async (title: string, unit: string) => {
    await page.getByRole("navigation").getByRole("link", { name: "Notices" }).click();
    await page.getByRole("button", { name: "Write a notice" }).click();
    await dialog.getByLabel("Title").fill(title);
    await dialog.getByLabel("Text", { exact: true }).fill("The plumber comes at ten.");
    await dialog.getByRole("radio", { name: "Only in some buildings or units" }).check();
    await pick(unit);
    await expect(dialog.getByRole("button", { name: `Take ${unit} out` })).toBeVisible();
    if (unit === "P-102") await inspect(page, "notice-places");
    await dialog.getByRole("button", { name: "Save draft" }).click();
    await expect(
      page.getByText(`For everyone in Palm Court ${unit}. 1 person with a login today.`),
    ).toBeVisible();
    await page.getByRole("button", { name: "Publish" }).click();
    await dialog.getByRole("button", { name: "Publish" }).click();
    await expect(page.getByText("The notice was published.")).toBeVisible();
  };
  await write("Water off in P-102", "P-102");
  await inspect(page, "notice-for-a-unit");
  await write("Water off in P-202", "P-202");

  await page.getByRole("navigation").getByRole("link", { name: "Documents" }).click();
  await page.getByRole("button", { name: "Add a document" }).click();
  await dialog.getByLabel("Title").fill("Water test of P-102");
  await dialog.getByLabel("Who can open it").selectOption("The people of one unit");
  await dialog.getByRole("button", { name: "Continue to the file" }).click();
  await expect(dialog.getByText("Choose a unit.")).toBeVisible();
  await pick("P-102");
  await inspect(page, "document-for-a-unit");
  await dialog.getByRole("button", { name: "Continue to the file" }).click();
  await dialog.locator("input[type=file]").setInputFiles({
    name: "test.pdf",
    mimeType: "application/pdf",
    buffer: Buffer.from("%PDF-1.4\n%%EOF\n"),
  });
  await dialog.getByRole("button", { name: "Add the file" }).click();
  await expect(page.getByText("The people of P-102", { exact: true })).toBeVisible();

  const harini = await (await browser.newContext()).newPage();
  await signIn(harini, "palm.host@example.com");
  await expect(harini.getByRole("heading", { name: /^Hello/ })).toBeVisible();
  await harini.goto("/notices");
  await expect(harini.getByRole("link", { name: "Water off in P-102" })).toBeVisible();
  await expect(harini.getByRole("link", { name: "Water off in P-202" })).toHaveCount(0);
  await harini.goto("/documents");
  await expect(harini.getByRole("link", { name: "Water test of P-102" })).toBeVisible();
  await expect(harini.getByText("For P-102")).toBeVisible();
});
