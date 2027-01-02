import { emailed, expect, inspect, signIn, test, turnOnTwoStep } from "./kit";

test("a society administrator manages people and roles, in their society only", async ({
  page,
  browser,
}) => {
  test.setTimeout(120_000);
  await signIn(page, "palm.admin@example.com");
  await turnOnTwoStep(page);
  await page.getByRole("link", { name: "People" }).click();
  await expect(page.getByRole("row", { name: /Priya Admin/ })).toBeVisible();
  // People of the other society of the same company stay invisible here.
  await expect(page.getByRole("row", { name: /Tara Treasurer/ })).toHaveCount(0);

  await page.getByRole("button", { name: "Invite someone" }).click();
  await page.getByLabel("Name", { exact: true }).fill("Vikram Secretary");
  await page.getByLabel("Email").fill("vikram@example.com");
  await page.getByRole("checkbox", { name: "Secretary" }).check();
  await inspect(page, "invite");
  await page.getByRole("button", { name: "Invite", exact: true }).click();
  await expect(page.getByText("Vikram Secretary was added to Palm Grove Heights.")).toBeVisible();
  await expect(page.getByText("Has not set a password yet")).toBeVisible();
  await inspect(page, "people");

  await page.getByRole("button", { name: "Give a role to Vikram Secretary" }).click();
  await page.getByLabel("Role", { exact: true }).selectOption("Secretary");
  await page.getByRole("button", { name: "Give role" }).click();
  await expect(page.getByText("This person already has this role.")).toBeVisible();
  await page.getByLabel("Role", { exact: true }).selectOption("Committee member");
  await page.getByRole("button", { name: "Give role" }).click();
  await expect(page.getByText("Vikram Secretary now has the role Committee member.")).toBeVisible();

  await page.getByRole("link", { name: "Roles" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Roles" })).toBeVisible();
  await inspect(page, "roles");
  await page
    .getByRole("button", { name: "Take away Committee member from Vikram Secretary" })
    .click();
  await inspect(page, "take-away");
  await page.getByRole("button", { name: "Take role away" }).click();
  await expect(
    page.getByRole("button", { name: "Take away Committee member from Vikram Secretary" }),
  ).toHaveCount(0);
  await expect(page.getByRole("button", { name: /from Priya Admin/ })).toHaveCount(0);

  await page.getByRole("link", { name: "People" }).click();
  await page.getByRole("button", { name: "Remove Vikram Secretary" }).click();
  await page.keyboard.press("Escape");
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Remove Vikram Secretary" })).toBeFocused();
  await page.getByRole("button", { name: "Remove Vikram Secretary" }).click();
  await page.getByRole("button", { name: "Remove person" }).click();
  await expect(
    page.getByText("Vikram Secretary was removed from Palm Grove Heights."),
  ).toBeVisible();

  // The administrator adds a club and hands it over. The role counts for that club only.
  await page.getByRole("link", { name: "Clubs" }).click();
  await expect(page.getByText("There is no club yet.")).toBeVisible();
  await page.getByRole("button", { name: "Add a club" }).click();
  await inspect(page, "club-new");
  await page.getByLabel("Name", { exact: true }).fill("Palm Swimmers");
  await page.getByRole("dialog").getByRole("button", { name: "Add club" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Palm Swimmers" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Its accounts" })).toHaveCount(0);
  await page.getByRole("link", { name: "People" }).click();
  await page.getByRole("button", { name: "Invite someone" }).click();
  await page.getByLabel("Name", { exact: true }).fill("Cara Coach");
  await page.getByLabel("Email").fill("cara@example.com");
  await page.getByRole("checkbox", { name: "Club manager" }).check();
  await page.getByRole("button", { name: "Invite", exact: true }).click();
  await expect(page.getByText("Choose the club.")).toBeVisible();
  await page.getByLabel("Club", { exact: true }).selectOption("Palm Swimmers");
  await page.getByRole("button", { name: "Invite", exact: true }).click();
  await expect(page.getByText("Cara Coach was added to Palm Grove Heights.")).toBeVisible();

  // A guard works at one gate, so the role asks for it.
  await page.getByRole("link", { name: "Gates" }).click();
  await page.getByRole("button", { name: "Add a gate" }).click();
  await page.getByLabel("Name").fill("North gate");
  await page.getByRole("dialog").getByRole("button", { name: "Add gate" }).click();
  await expect(page.getByText("North gate was added.")).toBeVisible();
  await page.getByRole("link", { name: "People" }).click();
  await page.getByRole("button", { name: "Invite someone" }).click();
  await page.getByLabel("Name", { exact: true }).fill("Gita Guard");
  await page.getByLabel("Email").fill("gita@example.com");
  await page.getByRole("checkbox", { name: "Gate guard" }).check();
  await page.getByRole("button", { name: "Invite", exact: true }).click();
  await expect(page.getByText("Choose the gate.")).toBeVisible();
  await page.getByRole("dialog").getByLabel("Gate", { exact: true }).selectOption("North gate");
  await page.getByRole("button", { name: "Invite", exact: true }).click();
  await expect(page.getByText("Gita Guard was added to Palm Grove Heights.")).toBeVisible();
  await page.getByRole("link", { name: "Roles" }).click();
  await expect(page.getByRole("row", { name: /Gita Guard/ })).toContainText(
    "Gate guard, North gate",
  );

  // A maintenance supervisor runs one team.
  await page.getByRole("link", { name: "Maintenance", exact: true }).click();
  await page.getByRole("navigation", { name: "Maintenance" }).getByText("Teams").click();
  await page.getByRole("button", { name: "Add a team" }).click();
  await page.getByLabel("Name").fill("Repairs");
  await page.getByRole("dialog").getByRole("button", { name: "Add team" }).click();
  await expect(page.getByText("Repairs was added.")).toBeVisible();
  await page.getByRole("link", { name: "People" }).first().click();
  await page.getByRole("button", { name: "Give a role to Gita Guard" }).click();
  await page.getByLabel("Role", { exact: true }).selectOption("Technician");
  await expect(page.getByLabel("Maintenance team")).toContainText("All teams");
  await page.getByLabel("Role", { exact: true }).selectOption("Maintenance supervisor");
  await page.getByRole("button", { name: "Give role" }).click();
  await expect(page.getByText("Choose the team.")).toBeVisible();
  await page.getByLabel("Maintenance team").selectOption("Repairs");
  await page.getByRole("button", { name: "Give role" }).click();
  await expect(page.getByText("Gita Guard now has the role Maintenance supervisor.")).toBeVisible();

  // How long records are kept is for the society to say.
  await page.getByRole("link", { name: "Documents" }).click();
  await page.getByRole("link", { name: "How long records are kept" }).click();
  await expect(page.getByRole("row", { name: /Visits at the gates/ })).toContainText("1 year");
  await expect(page.getByText("Nothing is deleted yet.")).toBeVisible();
  await page.getByRole("button", { name: "Change the periods" }).click();
  await page.getByLabel("Visits at the gates").fill("0");
  await page.getByRole("button", { name: "Save the periods" }).click();
  await expect(page.getByText("Enter a number of months from 1 to 240.")).toBeVisible();
  await page.getByLabel("Visits at the gates").fill("18");
  await inspect(page, "retention-edit");
  await page.getByRole("button", { name: "Save the periods" }).click();
  await expect(page.getByRole("row", { name: /Visits at the gates/ })).toContainText(
    "1 year and 6 months",
  );
  await inspect(page, "retention");

  // SMS go out only after the society turned them on, and only to those who then agree.
  const tanvi = await (
    await browser.newContext({ viewport: { width: 360, height: 740 }, hasTouch: true })
  ).newPage();
  await signIn(tanvi, "palm.resident@example.com");
  await expect(tanvi.getByRole("heading", { name: /^Hello/ })).toBeVisible();
  await tanvi.goto("/emails");
  await expect(tanvi.getByRole("heading", { name: "By email" })).toBeVisible();
  await expect(tanvi.getByRole("button", { name: "Give a number" })).toHaveCount(0);

  await page.getByRole("link", { name: /Messages/ }).click();
  await page.getByRole("link", { name: "SMS and WhatsApp" }).click();
  await page.getByRole("checkbox", { name: "Send SMS messages" }).click();
  await expect(page.getByText("Saved.", { exact: true })).toBeVisible();
  await inspect(page, "message-channels");

  await tanvi.reload();
  await tanvi.getByRole("button", { name: "Give a number" }).click();
  const dialog = tanvi.getByRole("dialog");
  await expect(dialog.getByRole("option")).toHaveText(["SMS"]);
  await dialog.getByLabel("Your number").fill("+91 98765 43210");
  await inspect(tanvi, "phone-give-number");
  await dialog.getByRole("button", { name: "Send me a code" }).click();
  await dialog.getByLabel("Code").fill("000000");
  await dialog.getByRole("button", { name: "Agree to urgent messages" }).click();
  await expect(dialog.getByRole("alert").first()).toBeVisible();
  const code = (await emailed("919876543210@sms.example.com")).match(/\b\d{6}\b/)![0];
  await dialog.getByLabel("Code").fill(code);
  await inspect(tanvi, "phone-enter-code");
  await dialog.getByRole("button", { name: "Agree to urgent messages" }).click();
  await expect(tanvi.getByText("SMS to the number that ends in")).toBeVisible();
  await inspect(tanvi, "phone-urgent-messages");
  await page.reload();
  await expect(page.getByText("1 person agreed to them.")).toBeVisible();
  await tanvi.getByRole("button", { name: "Stop these messages" }).click();
  await dialog.getByRole("button", { name: "Stop them" }).click();
  await expect(tanvi.getByText("Your number was removed.")).toBeVisible();

  // Another customer's administrator opens the address of this society.
  await page.getByRole("link", { name: "Society details" }).click();
  await expect(page.getByRole("heading", { name: "Palm Grove Heights" })).toBeVisible();
  const address = page.url();

  // Its logo stands above every screen of everybody, and goes again.
  await page.getByRole("button", { name: "Add a logo" }).click();
  await page
    .getByRole("dialog")
    .locator("input[type=file]")
    .setInputFiles({
      name: "logo.png",
      mimeType: "image/png",
      buffer: await page.screenshot({ clip: { x: 0, y: 0, width: 80, height: 80 } }),
    });
  await page.getByRole("dialog").getByRole("button", { name: "Use this logo" }).click();
  await expect(page.getByText(/^The logo was saved/)).toBeVisible();
  const plate = { name: /^Palm Grove Heights/ };
  const logo = page.getByRole("button", plate).locator("img");
  await expect(logo).toBeVisible({ timeout: 15_000 });
  await inspect(page, "society-logo");
  await tanvi.reload();
  await expect(tanvi.getByRole("button", plate).locator("img")).toBeVisible({ timeout: 15_000 });
  await page.getByRole("button", { name: "Remove the logo" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Remove", exact: true }).click();
  await expect(page.getByText("There is no logo yet.")).toBeVisible();
  await expect(logo).toHaveCount(0);

  const stranger = await (await browser.newContext()).newPage();
  await signIn(stranger, "sunrise.admin@example.com");
  await turnOnTwoStep(stranger);
  await stranger.goto(address);
  await expect(
    stranger.getByText("This society does not exist or you cannot see it."),
  ).toBeVisible();
  await expect(stranger.getByText("Palm Grove Heights")).toHaveCount(0);
});

test("works on a phone", async ({ browser }) => {
  const context = await browser.newContext({
    viewport: { width: 360, height: 740 },
    hasTouch: true,
  });
  const page = await context.newPage();
  await signIn(page, "manager@example.com");
  await page.getByRole("button", { name: "Greenfield Property Management All societies" }).click();
  await expect(page.getByText("Your role needs two-step verification.")).toBeVisible();
  await inspect(page, "phone-two-step");
  await turnOnTwoStep(page);
  await expect(page.locator("#menu").getByRole("link", { name: "People" })).toBeHidden();
  await page.getByRole("button", { name: "Menu" }).click();
  await inspect(page, "phone-menu");
  await page.locator("#menu").getByRole("link", { name: "People" }).click();
  await expect(page.getByText("Meera Manager (you)")).toBeVisible();
  await expect(page.locator("#menu").getByRole("link", { name: "People" })).toBeHidden();
  await inspect(page, "phone-people");
  await page.getByRole("button", { name: "Menu" }).click();
  await page.locator("#menu").getByRole("link", { name: "Societies", exact: true }).click();
  await expect(page.getByRole("link", { name: "Lakeview Residency" })).toBeVisible();
  await inspect(page, "phone-societies");
});
