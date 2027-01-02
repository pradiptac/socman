import { emailedLink, expect, inspect, signIn, test, turnOnTwoStep } from "./kit";

test("a resident keeps their details and asks the office for a change", async ({ browser }) => {
  test.setTimeout(90_000);
  const phone = await browser.newContext({
    viewport: { width: 360, height: 740 },
    hasTouch: true,
  });
  const page = await phone.newPage();
  const dialog = page.getByRole("dialog");
  const open = async (name: string | RegExp) => {
    await page.getByRole("button", { name: "Menu" }).click();
    await page.locator("#menu").getByRole("link", { name }).click();
    await expect(page.getByRole("button", { name: "Menu" })).toHaveAttribute(
      "aria-expanded",
      "false",
    );
  };
  await signIn(page, "resident@example.com");
  await page.getByRole("button", { name: /Lakeview Residency/ }).click();
  await expect(page.getByRole("heading", { name: "Hello, Rohan Resident" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Repainting: choosing a quote" })).toBeVisible();
  await inspect(page, "phone-tenant-home");

  await page.getByRole("link", { name: /new messages?/ }).click();
  await expect(page.getByRole("link", { name: "New notice: Harvest lunch" })).toBeVisible();
  await inspect(page, "phone-messages");
  await page.getByRole("link", { name: "New notice: Harvest lunch" }).click();
  await expect(page.getByRole("heading", { name: "Harvest lunch" })).toBeVisible();
  await open(/^Messages/);
  await expect(
    page
      .getByRole("listitem")
      .filter({ hasText: "Harvest lunch" })
      .getByText("New", { exact: true }),
  ).toHaveCount(0);

  await page.getByRole("link", { name: "Choose how messages reach you" }).click();
  await page.getByRole("checkbox", { name: "Meetings" }).click();
  await expect(page.getByText("Saved.", { exact: true })).toBeVisible();
  await expect(page.getByRole("checkbox", { name: "Decisions" })).toHaveCount(0);
  await page.reload();
  await expect(page.getByRole("checkbox", { name: "Meetings" })).not.toBeChecked();
  await inspect(page, "phone-message-choices");

  // Their own record.
  await open("Your details");
  await page.getByRole("button", { name: "Change your phone number" }).click();
  await dialog.getByLabel("Phone").fill("+91 98000 22222");
  await dialog.getByRole("button", { name: "Save number" }).click();
  await expect(page.getByText("+91 98000 22222")).toBeVisible();
  await page.getByRole("button", { name: "Add an emergency contact" }).click();
  await dialog.getByLabel("Name").fill("Dr Dev");
  await dialog.getByLabel("Phone").fill("+91 98000 33333");
  await inspect(page, "phone-add-contact");
  await dialog.getByRole("button", { name: "Add contact" }).click();
  await expect(page.getByText("Dr Dev was added.")).toBeVisible();
  await page.getByRole("button", { name: "Remove Reena Relative" }).click();
  await dialog.getByRole("button", { name: "Remove contact" }).click();
  await expect(page.getByText("Reena Relative was removed.")).toBeVisible();
  const mine = page.getByRole("checkbox", { name: "Show my phone number" });
  await expect(mine).toBeDisabled();
  await page.getByRole("checkbox", { name: "List me among the neighbours" }).click();
  await expect(mine).toBeEnabled();
  await mine.click();
  await expect(mine).toBeChecked();
  await expect(page.getByText("Saved.", { exact: true })).toBeVisible();
  await page.evaluate(() => window.scrollTo(0, 0)); // Nothing may lie half under the header.
  await inspect(page, "phone-details");

  await open("Neighbours");
  await expect(page.getByRole("row", { name: /Rohan Resident.*22222/ })).toBeVisible();
  await expect(page.getByRole("row", { name: /Omana Owner.*Not shared/ })).toBeVisible();
  await expect(page.getByText("Sara Secretary")).toHaveCount(0);
  await inspect(page, "phone-neighbours");

  await open("Vehicles");
  await expect(page.getByRole("row", { name: /Red, with a basket.*Ira Resident/ })).toBeVisible();
  await expect(page.getByText("KA05XY77")).toHaveCount(0);
  await page.getByRole("button", { name: "Add vehicle" }).click();
  await dialog.getByRole("button", { name: "Add vehicle" }).click();
  await expect(dialog.getByText("Enter the registration number.")).toBeVisible();
  await dialog.getByLabel("Registration number").fill("ka 05 xy 77");
  await dialog.getByRole("button", { name: "Add vehicle" }).click();
  await expect(dialog.getByText("This number is already registered here.")).toBeVisible();
  await dialog.getByLabel("Registration number").fill("ka 09 zz 1");
  await inspect(page, "phone-add-vehicle");
  await dialog.getByRole("button", { name: "Add vehicle" }).click();
  await expect(page.getByText("The vehicle was added.")).toBeVisible();
  await inspect(page, "phone-vehicles");
  await page.getByRole("button", { name: "Remove KA09ZZ1" }).click();
  await dialog.getByRole("button", { name: "Remove vehicle" }).click();
  await expect(page.getByText("KA09ZZ1 was removed.")).toBeVisible();

  // Someone joins the household, and the office decides.
  await open("Your units");
  await page.getByRole("link", { name: "A-101" }).click();
  await expect(page.getByRole("button", { name: "Record a move-in" })).toHaveCount(0);
  await inspect(page, "phone-own-home");
  await page.getByRole("button", { name: "Tell the office about a change" }).click();
  await expect(dialog.getByRole("option", { name: "A household moves in" })).toHaveCount(0);
  await dialog.getByRole("button", { name: "Send to the office" }).click();
  await expect(dialog.getByText("This is required.")).toBeVisible();
  await dialog.getByLabel("Lives here from").fill("2026-03-01");
  await dialog.getByLabel("Name").fill("Ishaan Resident");
  await dialog.getByLabel("Relationship to the main contact").selectOption("Child");
  await inspect(page, "phone-ask");
  await dialog.getByRole("button", { name: "Send to the office" }).click();
  await expect(page.getByText("Waiting for the office")).toBeVisible();
  await inspect(page, "phone-request");

  const office = await (await browser.newContext()).newPage();
  const box = office.getByRole("dialog");
  const menu = office.getByRole("navigation", { name: "Main" });
  await signIn(office, "lakeview.office@example.com");
  await turnOnTwoStep(office);
  await menu.getByRole("link", { name: "Household requests" }).click();
  await expect(office.getByRole("heading", { level: 1, name: "Household requests" })).toBeVisible();
  await inspect(office, "requests");
  await office.getByRole("link", { name: "Someone joins the household" }).click();
  await expect(
    office.getByRole("heading", { level: 1, name: "Someone joins the household" }),
  ).toBeVisible();
  await inspect(office, "request");
  await office.getByRole("button", { name: "Approve" }).click();
  await box.getByRole("button", { name: "Already on the register" }).click();
  await expect(box.getByRole("button", { name: "Approve" })).toBeDisabled();
  await inspect(office, "approve-request");
  await box.getByRole("button", { name: "Add as someone new instead" }).click();
  await box.getByRole("button", { name: "Approve" }).click();
  await expect(office.getByText("Approved. The household is up to date.")).toBeVisible();

  await menu.getByRole("link", { name: "Residents" }).click();
  await expect(office.getByRole("row", { name: /Ishaan Resident A-101/ })).toBeVisible();
  await office.getByRole("link", { name: "Rohan Resident" }).click();
  await office.getByRole("button", { name: "Record an identity check" }).click();
  await box.getByLabel("Document you saw").selectOption("Driving licence");
  await inspect(office, "identity-check");
  await box.getByRole("button", { name: "Record check" }).click();
  await expect(office.getByText(/Leela Office saw a driving licence/)).toBeVisible();
  await office.getByRole("button", { name: "Show emergency contacts" }).click();
  await expect(office.getByRole("button", { name: "Edit Dr Dev" })).toBeVisible();
  await inspect(office, "resident-contacts");
  await menu.getByRole("link", { name: "Vehicles" }).click();
  await office.getByRole("searchbox").fill("ka05");
  await expect(office.getByRole("row", { name: /KA05XY77/ })).toBeVisible();
  await expect(office.getByText("KA01AB1234")).toHaveCount(0);
  await inspect(office, "vehicles");
  await menu.getByRole("link", { name: "Audit trail" }).click();
  await expect(
    office.getByText("Looked at the emergency contacts of a resident").first(),
  ).toBeVisible();

  // The answer arrives by email, while they look at their other society.
  const link = await emailedLink("resident@example.com", "Approved");
  await page.getByRole("button", { name: /Change workspace/ }).click();
  await dialog.getByRole("button", { name: /Palm Grove Heights/ }).click();
  await expect(page.getByRole("link", { name: "P-101" })).toBeVisible();
  await page.goto(link);
  await expect(page.getByRole("heading", { name: "This is in Lakeview Residency" })).toBeVisible();
  await inspect(page, "phone-elsewhere");
  await page.getByRole("button", { name: "Change to Lakeview Residency" }).click();
  await expect(page.getByText(/Leela Office approved it/)).toBeVisible();
});

test("an owner announces the household that moves in, and takes it back", async ({ browser }) => {
  const page = await (await browser.newContext()).newPage();
  const dialog = page.getByRole("dialog");
  await signIn(page, "resident@example.com");
  await page.getByRole("button", { name: /Palm Grove Heights/ }).click();
  await page.getByRole("link", { name: "P-101" }).click();
  await page.getByRole("button", { name: "Tell the office about a change" }).click();
  await expect(dialog.getByLabel("What changes")).toHaveValue("move_in");
  await dialog.getByLabel("Day of the move").fill("2027-02-01");
  await dialog.getByLabel("Name of person 1").fill("Tenant One");
  await dialog.getByLabel("Email of person 1 (optional)").fill("not an address");
  await dialog.getByRole("button", { name: "Add another person" }).click();
  await dialog.getByLabel("Name of person 2").fill("Tenant Two");
  await dialog.getByLabel("Role of person 2").selectOption("Main contact");
  await dialog.getByRole("button", { name: "Send to the office" }).click();
  await expect(dialog.getByText("Enter a valid email address.")).toBeVisible();
  await expect(dialog.getByText("Make exactly one person the main contact.")).toBeVisible();
  await dialog.getByLabel("Email of person 1 (optional)").fill("one@example.com");
  await dialog.getByLabel("Role of person 2").selectOption("Flatmate");
  await inspect(page, "ask-move-in");
  await dialog.getByRole("button", { name: "Send to the office" }).click();
  await expect(
    page.getByRole("row", { name: /Tenant One Main contact one@example.com/ }),
  ).toBeVisible();
  await page.getByRole("navigation").getByRole("link", { name: "Home" }).click();
  await page.getByRole("link", { name: "A household moves in" }).click();
  await page.getByRole("button", { name: "Take back" }).click();
  await dialog.getByRole("button", { name: "Take back" }).click();
  await expect(page.getByText("The request was taken back.")).toBeVisible();
  // Contact details of people who are not on the register go with the request.
  await expect(page.getByText("one@example.com")).toHaveCount(0);
});

test("without a connection the app says so and keeps nothing personal", async ({ browser }) => {
  const context = await browser.newContext();
  const page = await context.newPage();
  await signIn(page, "owner@example.com");
  await expect(page.getByRole("heading", { name: "Hello, Omana Owner" })).toBeVisible();
  await page.evaluate(() => navigator.serviceWorker.ready);
  await page.goto("/notices");
  await expect(page.getByRole("link", { name: "Water off on Tuesday" })).toBeVisible();

  await context.setOffline(true);
  await page.goto("/units");
  await expect(page.getByRole("heading", { name: "You are offline" })).toBeVisible();
  await inspect(page, "offline");
  const kept = await page.evaluate(async () => {
    const found: string[] = [];
    for (const name of await caches.keys()) {
      for (const request of await (await caches.open(name)).keys()) {
        found.push(new URL(request.url).pathname);
      }
    }
    return found;
  });
  expect(kept).toEqual(["/offline.html"]);

  await context.setOffline(false);
  await expect(page.getByRole("heading", { name: "Your units" })).toBeVisible({ timeout: 20_000 });

  const manifest = await (await page.request.get("/manifest.webmanifest")).json();
  expect(manifest).toMatchObject({ display: "standalone", start_url: "/" });
});
